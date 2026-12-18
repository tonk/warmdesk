// Package main is the entry point for the WarmDesk server.
//
// @title           WarmDesk API
// @version         1.0
// @description     Self-hosted project management tool — Kanban boards, team chat, discussions, and time reporting.
//
// @contact.name    WarmDesk
// @contact.url     https://github.com/tonk/warmdesk
//
// @license.name    MIT
//
// @host            localhost:8080
// @BasePath        /api/v1
//
// @securityDefinitions.apikey BearerAuth
// @in header
// @name Authorization
// @description Type "Bearer " followed by your JWT access token.
//
// @securityDefinitions.apikey ApiKeyAuth
// @in header
// @name X-API-Key
// @description API key for the Ticket API (CI/CD automation).
package main

import (
	"crypto/tls"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"mime"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/tonk/warmdesk/config"
	"github.com/tonk/warmdesk/database"
	"github.com/tonk/warmdesk/docs"
	"github.com/tonk/warmdesk/handlers"
	"github.com/tonk/warmdesk/middleware"
	"github.com/tonk/warmdesk/router"
	"github.com/tonk/warmdesk/secrets"
	"github.com/tonk/warmdesk/services"
	"github.com/tonk/warmdesk/staticweb"
	"github.com/tonk/warmdesk/ws"
)

// version is set at build time via -ldflags "-X main.version=<tag>".
var version = "dev"

func init() {
	// Ensure module/script assets are served with browser-accepted MIME types.
	_ = mime.AddExtensionType(".js", "text/javascript; charset=utf-8")
	_ = mime.AddExtensionType(".mjs", "text/javascript; charset=utf-8")
	_ = mime.AddExtensionType(".css", "text/css; charset=utf-8")
	_ = mime.AddExtensionType(".json", "application/json; charset=utf-8")
	_ = mime.AddExtensionType(".map", "application/json; charset=utf-8")
}

// notifySystemdReady tells systemd (when running under a Type=notify unit,
// i.e. NOTIFY_SOCKET is set) that startup has finished successfully. Called
// only after the HTTP listener is bound, so a startup failure (bad config,
// port already in use) makes `systemctl start` fail synchronously instead of
// reporting success right before the process crashes. No-op outside systemd.
func notifySystemdReady() {
	socket := os.Getenv("NOTIFY_SOCKET")
	if socket == "" {
		return
	}
	if strings.HasPrefix(socket, "@") {
		socket = "\x00" + socket[1:]
	}
	conn, err := net.Dial("unixgram", socket)
	if err != nil {
		log.Printf("systemd notify failed: %v", err)
		return
	}
	defer conn.Close()
	if _, err := conn.Write([]byte("READY=1")); err != nil {
		log.Printf("systemd notify failed: %v", err)
	}
}

type overlayFS struct {
	primary  fs.FS
	fallback fs.FS
}

func (o overlayFS) Open(name string) (fs.File, error) {
	if o.primary != nil {
		f, err := o.primary.Open(name)
		if err == nil {
			return f, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}
	if o.fallback != nil {
		return o.fallback.Open(name)
	}
	return nil, fs.ErrNotExist
}

func main() {
	configFile := flag.String("config", "", "path to config file (overrides CONFIG_FILE env var)")
	showVersion := flag.Bool("version", false, "print version and exit")
	appMode := flag.String("mode", "", "application mode: '' (full), 'timetracking', 'ticketsystem' or 'board'")
	instanceMode := flag.String("instance-mode", "", "instance mode: '' (production) or 'test'")
	portFlag := flag.String("port", "", "port to listen on (overrides config file and PORT env var)")
	flag.Parse()

	if *showVersion {
		fmt.Println(version)
		os.Exit(0)
	}

	setupSyslog("warmdesk")

	cfg := config.Load(*configFile)
	if *appMode != "" {
		cfg.AppMode = *appMode
	}
	if *instanceMode != "" {
		cfg.InstanceMode = *instanceMode
	}
	if *portFlag != "" {
		cfg.Port = *portFlag
	}
	if cfg.AppMode != "" && cfg.AppMode != "timetracking" && cfg.AppMode != "ticketsystem" && cfg.AppMode != "board" {
		log.Fatalf("invalid --mode %q: valid values are '' (full), 'timetracking', 'ticketsystem' and 'board'", cfg.AppMode)
	}
	if cfg.InstanceMode != "" && cfg.InstanceMode != "test" {
		log.Fatalf("invalid --instance-mode %q: valid values are '' (production) and 'test'", cfg.InstanceMode)
	}
	if cfg.AppMode == "timetracking" {
		log.Printf("Starting WarmDesk - Time Tracking %s", version)
		log.Println("Running in time-tracking-only mode: boards, chat, and helpdesk routes are disabled")
	} else if cfg.AppMode == "ticketsystem" {
		log.Printf("Starting WarmDesk - Ticket System %s", version)
		log.Println("Running in ticket-system-only mode: boards, chat, and time-tracking routes are disabled")
	} else if cfg.AppMode == "board" {
		log.Printf("Starting WarmDesk - Board %s", version)
		log.Println("Running in board-only mode: time-tracking and helpdesk routes are disabled")
	} else {
		log.Printf("Starting WarmDesk %s", version)
	}
	if cfg.InstanceMode == "test" {
		log.Println("Running in TEST instance mode: test-branded (orange) logos will be served")
	}

	if cfg.JWTSecret == "change-me-in-production" {
		log.Fatal("refusing to start: jwt_secret is still the default value — set a strong random secret via JWT_SECRET or jwt_secret in your config file")
	}
	if len(cfg.JWTSecret) < 32 {
		log.Fatal("jwt_secret must be at least 32 characters")
	}
	if err := secrets.Configure(cfg.SecretsKey); err != nil {
		log.Fatalf("refusing to start: %v", err)
	}
	if cfg.SecretsKey == "" {
		log.Println("WARNING: secrets_key is not set — SMTP/IMAP passwords and OAuth tokens are stored as plain text in the database (and in backups). Set secrets_key (SECRETS_KEY) to encrypt them.")
	}
	if cfg.GinMode == "release" && strings.Contains(cfg.AllowedOrigins, "*") {
		log.Fatal("refusing to start: allowed_origins contains '*' which disables CORS protection — remove the wildcard or restrict to specific origins")
	}
	if (cfg.DBDriver == "postgres" || cfg.DBDriver == "mysql") && cfg.DBTLSMode == "disable" {
		log.Println("WARNING: remote database is configured without TLS (db_tls_mode=disable) — set db_tls_mode=verify-full for production to encrypt database connections")
	}

	if cfg.BaseURL != "" {
		// Strip scheme so Swagger host is just "host" or "host:port"
		host := cfg.BaseURL
		if i := strings.Index(host, "://"); i >= 0 {
			host = host[i+3:]
		}
		host = strings.TrimRight(host, "/")
		docs.SwaggerInfo.Host = host
	}

	handlers.SetVersion(version)
	handlers.SetAppMode(cfg.AppMode)
	handlers.SetInstanceMode(cfg.InstanceMode)
	handlers.InitSystemDefaults(cfg)
	handlers.InitAttachments(cfg)
	handlers.SetOAuth2Config(&cfg.OAuth2)
	handlers.InitBackup(cfg)
	handlers.InitLiveKit(cfg)
	middleware.SetLiveKitURL(cfg.LiveKitURL)
	handlers.InitWebRTC(cfg)

	emailSvc := services.NewEmailService(cfg.SMTP)
	// Allow the email service to read live SMTP settings from the DB after startup
	services.SetSMTPConfigReader(handlers.GetSMTPSettings)
	// Allow the email template system to read live branding/version/URL info
	services.SetAppInfoReader(handlers.GetEmailBranding)
	services.SetEmailService(emailSvc)
	notifSvc := services.NewNotificationService(emailSvc)
	handlers.InitNotifications(notifSvc)
	handlers.SetBaseURL(cfg.BaseURL)
	if cfg.BaseURL == "" {
		log.Printf("WARNING: base_url is not set — password-reset mails are only sent for requests whose Host is in allowed_origins or a loopback name. Set base_url (BASE_URL) to the public URL.")
	}

	if cfg.GinMode != "debug" {
		gin.SetMode(gin.ReleaseMode)
	}

	if err := database.Init(cfg); err != nil {
		log.Fatalf("database init failed: %v", err)
	}
	handlers.MigrateWebhookTokenHashes()
	handlers.EncryptStoredSecrets()
	handlers.StartBackupScheduler()
	if cfg.AppMode != "timetracking" && cfg.AppMode != "board" {
		services.SeedResolutionCodes()
		handlers.SeedCITypes()
		services.StartTicketSlaScheduler()
	}

	// IMAP incoming mail polling
	imapSvc := services.NewIMAPService()
	services.SetIMAPConfigReader(handlers.GetIMAPSettings)
	services.SetDefaultService(imapSvc)
	services.SetIMAPOAuth2TokenRefresher(handlers.RefreshIMAPOAuth2Token)
	imapStop := make(chan struct{})
	go imapSvc.StartPolling(imapStop)
	_ = imapStop // server runs for its full lifetime; stop channel is a clean-shutdown hook

	// Initialise pub/sub backend (Redis for horizontal scaling, memory for single instance)
	if cfg.RedisURL != "" {
		rps, err := ws.NewRedisPubSub(cfg.RedisURL)
		if err != nil {
			log.Fatalf("Redis pub/sub init failed: %v", err)
		}
		ws.InitPubSub(rps)
	}
	ws.StartPubSubListener()

	authSvc := services.NewAuthService(cfg.JWTSecret)

	var trustedProxies []string
	for _, p := range strings.Split(cfg.TrustedProxies, ",") {
		if p = strings.TrimSpace(p); p != "" {
			trustedProxies = append(trustedProxies, p)
		}
	}
	var webFS fs.FS
	if cfg.WebDir != "" {
		if _, err := os.Stat(cfg.WebDir); err == nil {
			primary := os.DirFS(cfg.WebDir)
			if staticweb.FS != nil {
				// Serve from configured web_dir first, but fall back to embedded
				// assets for any missing chunk to avoid hard failures after updates.
				webFS = overlayFS{primary: primary, fallback: staticweb.FS}
			} else {
				webFS = primary
			}
		} else {
			log.Printf("web_dir %q not found, falling back to embedded frontend", cfg.WebDir)
			webFS = staticweb.FS
		}
	} else {
		webFS = staticweb.FS
	}
	handlers.InitReport(cfg, webFS)
	handlers.InitDocs(cfg, webFS)
	r := router.Setup(authSvc, cfg.AllowedOrigins, webFS, cfg.APILog, cfg.UploadDir, trustedProxies, cfg.AppMode, cfg.InstanceMode)

	addr := ":" + cfg.Port
	// Bound the slow parts of a connection (slowloris). There is deliberately
	// no ReadTimeout/WriteTimeout: those cover the whole request/response and
	// would cut off WebSockets, large uploads and backup downloads.
	srv := &http.Server{
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatalf("failed to bind to %s: %v", addr, err)
	}
	if cfg.TLSCert != "" && cfg.TLSKey != "" {
		cert, err := tls.LoadX509KeyPair(cfg.TLSCert, cfg.TLSKey)
		if err != nil {
			log.Fatalf("failed to load TLS certificate: %v", err)
		}
		ln = tls.NewListener(ln, &tls.Config{Certificates: []tls.Certificate{cert}})
		log.Printf("Starting server (HTTPS) on %s", addr)
		notifySystemdReady()
		if err := srv.Serve(ln); err != nil {
			log.Fatalf("server failed: %v", err)
		}
	} else {
		log.Printf("Starting server on %s", addr)
		notifySystemdReady()
		if err := srv.Serve(ln); err != nil {
			log.Fatalf("server failed: %v", err)
		}
	}
}
