# WarmDesk — Developer Guide for Claude

Cursor loads the same content automatically via [.cursor/rules/warmdesk-developer-guide.mdc](.cursor/rules/warmdesk-developer-guide.mdc). Update both files when you change this documentation.

WarmDesk is a self-hosted project management tool (Kanban boards, team chat with one-to-one WebRTC voice & video, LiveKit-based group calls for conversations with 3+ members, discussions, time reporting). It has a Go backend and a Vue 3 frontend; both live in this repository. A Tauri wrapper produces native desktop apps from the same frontend code.

---

## Development

```bash
# Backend — runs on http://localhost:8080
cd backend
go run .

# Frontend — runs on http://localhost:5173, proxies /api to :8080
cd frontend
npm install
npm run dev
```

No database setup required: SQLite is the default and the file (`warmdesk.db`) is created automatically.

---

## Build

### Prerequisites

| Tool | Min version | Notes |
|---|---|---|
| Go | 1.26 | Install from go.dev/dl; add `/usr/local/go/bin` to `PATH` |
| Node.js | 20 LTS | Via NodeSource or nvm; npm is bundled |
| Rust + Cargo | 1.85 | Already present on most systems; needed for AppImage/desktop |

AppImage additionally requires these system libraries (Debian/Ubuntu):
```bash
sudo apt install libwebkit2gtk-4.1-dev libgtk-3-dev librsvg2-dev \
                 libayatana-appindicator3-dev libssl-dev \
                 patchelf squashfs-tools \
                 gstreamer1.0-tools gstreamer1.0-plugins-base \
                 gstreamer1.0-plugins-good gstreamer1.0-plugins-bad \
                 gstreamer1.0-pulseaudio
```
The `gstreamer1.0-*` packages are not linked at build time — `make appimage`'s
`_bundle-gst-appimage` step copies them from the build host straight into the
AppImage after `tauri build` (`linuxdeploy-plugin-gstreamer` doesn't reliably
invoke, so this project post-processes the AppImage directly instead). Without
`plugins-base`/`plugins-good`/`pulseaudio`, camera/microphone selection in the
built app silently shows no devices — WebKitGTK's bundled GStreamer core has no
`v4l2src`/`pulsesrc`/`autoaudiosrc` elements to enumerate with. Without
**`plugins-bad`** specifically (which provides the `webrtcbin` element),
`RTCPeerConnection` is **entirely undefined** in the built app — calls fail
with `ReferenceError: Can't find variable: RTCPeerConnection` even though
device selection itself still works fine, since that only needs the
`good`/`base`/`pulseaudio` plugins. `_bundle-gst-appimage` prints a warning if
no `webrtc*.so` plugin ends up bundled, precisely to catch this. Must be built
on Ubuntu 24.04 so the copied plugins are ABI-compatible with the webkit2gtk
GStreamer core also bundled from this host (e.g. Fedora's GStreamer is a
different major version and cannot be mixed in).

### Targets

```bash
make build          # builds frontend + backend → dist/ (includes user + admin guide PDFs)
make docs-pdf-guides  # user-guide.pdf + admin-guide.pdf only (also run by make build)
make docs-pdf       # alias for docs-pdf-guides
make run            # build then run
make appimage       # Linux AppImage (requires Rust + system libs above)
make dmg            # macOS universal DMG
make windows-installer  # Windows NSIS installer
```

Guide PDFs are embedded in the server binary (`staticweb/files/docs/`) and copied to `dist/docs/`.
Authenticated users download the user and admin guides via the avatar menu → **Downloads** (`GET /api/v1/docs/user-guide.pdf` and `/docs/admin-guide.pdf`).

Production:
```bash
cd dist
WEB_DIR=./web ./warmdesk
```

### Testing on Windows

Full per-OS toolchain install steps live in `docs/dev-setup.md`. Notes specific to standing up a Windows test environment:

- **VM**: on Fedora/RHEL, `qemu-kvm` + `virt-manager` (native KVM) outperforms VirtualBox — `sudo dnf install qemu-kvm libvirt virt-manager && sudo systemctl enable --now libvirtd`, then create a VM from a Windows ISO or import Microsoft's free [Windows 11 dev environment VM](https://developer.microsoft.com/en-us/windows/downloads/virtual-machines/) (90-day eval, no product key needed).
- **Rust/Tauri builds require the MSVC C++ Build Tools** (`Microsoft.VisualStudio.2022.BuildTools` with the `VCTools` workload) — `rustup` offers to install this automatically if it's missing.
- **WebView2** is required to run the desktop app (`npm run tauri:dev` or a built installer) — pre-installed on Windows 11 and modern Windows 10; otherwise `winget install Microsoft.EdgeWebView2Runtime`.
- **`make` must be run from Git Bash, not PowerShell/cmd.** GnuWin32 `make` needs a POSIX `sh` on `PATH` to execute the Makefile's Unix-shell-syntax recipes; without one it silently falls back to `cmd.exe`, which mangles the `git describe` version stamp into the literal string `"dev"` — Tauri then rejects that as invalid semver (`tauri.conf.json > version must be a semver string`). Symptom: `The system cannot find the path specified.` near the start of the build. Fix: launch `make` from a Git Bash terminal (Git for Windows ships its own `sh.exe`) — see `docs/dev-setup.md` for the full writeup, or use WSL instead.

---

## Configuration

Config is loaded in priority order: CLI flag `--config` → `CONFIG_FILE` env var → `warmdesk.yaml` in CWD → built-in defaults. Every YAML key has a matching environment variable override.

Key settings (`warmdesk.yaml.example` has full documentation):

| Setting | Env var | Default |
|---|---|---|
| `port` | `PORT` | `8080` |
| `db_driver` | `DB_DRIVER` | `sqlite` |
| `db_dsn` | `DB_DSN` | `./warmdesk.db` |
| `db_log` | `DB_LOG` | `info` (silent / error / warn / info) |
| `db_tls_mode` | `DB_TLS_MODE` | `disable` (see Database TLS section) |
| `db_tls_ca_cert` / `db_tls_cert` / `db_tls_key` | `DB_TLS_*` | *(empty)* |
| `jwt_secret` | `JWT_SECRET` | *(server refuses to start at default)* |
| `secrets_key` | `SECRETS_KEY` | *(empty — secret settings stored as plain text; min. 32 characters, else the server refuses to start)* |
| `web_dir` | `WEB_DIR` | *(empty — falls back to embedded frontend in `staticweb`)* |
| `upload_dir` | `UPLOAD_DIR` | `./uploads` |
| `max_upload_mb` | `MAX_UPLOAD_MB` | `25` |
| `redis_url` | `REDIS_URL` | *(optional — enables horizontal scaling)* |
| `allowed_origins` | `ALLOWED_ORIGINS` | `http://localhost:5173` — `*` blocked in `release` mode |
| `trusted_proxies` | `TRUSTED_PROXIES` | *(empty — trust no proxy headers; comma-separated CIDRs/IPs). `middleware.ProxyHeaderWarning` logs a one-time warning when `X-Forwarded-For`/`X-Real-IP` arrive from a peer not listed here — then every user shares the proxy's rate-limit bucket.* |
| `tls_cert` / `tls_key` | `TLS_CERT` / `TLS_KEY` | *(empty — set both to enable HTTPS directly)* |
| `base_url` | `BASE_URL` | *(empty — used in Swagger host and email links)* |
| `default_locale` | `DEFAULT_LOCALE` | `en` |
| `api_log` | `API_LOG` | `true` |
| `gin_mode` | `GIN_MODE` | `release` — set to `debug` for local development |
| `app_mode` | `APP_MODE` | *(empty — full WarmDesk); set to `timetracking` to run as a time-tracking-only server: boards, chat, and helpdesk routes are disabled, and the time-tracking logos replace the default WarmDesk logos everywhere (web UI, PDFs). Also available as `--mode=timetracking` CLI flag. Set to `ticketsystem` for a helpdesk-only server: boards, chat, and time-tracking routes (and their UI/admin sections) are disabled, the ticket-on-desk logos (`ticketsystem*.svg`) replace the defaults, the login page shows a "Ticket system only" badge, and `/` lands on the tickets. Also available as `--mode=ticketsystem`. Set to `board` for a board-only server: time-tracking (incl. reports/invoices) and helpdesk routes (and their UI/admin sections) are disabled, boards/topics/chat stay, default logos are kept, and the login page shows a "Board only" badge. Also available as `--mode=board`.* |
| `instance_mode` | `INSTANCE_MODE` | *(empty — production); set to `test` to serve the orange, "TEST"-ribboned logo variants everywhere (web UI, PDFs) instead of the default green ones, so a test/staging instance is never mistaken for production. Combines independently with `app_mode` — e.g. `timetracking` + `test` serves the orange time-tracking logo. Also available as `--instance-mode=test` CLI flag.* |
| `smtp.host` / `.port` / `.from` / `.username` / `.password` / `.use_tls` | — | port `587`, rest empty (overridable via system settings) |
| `livekit_url` / `livekit_api_key` / `livekit_api_secret` / `livekit_room_prefix` | `LIVEKIT_*` | *(empty — required for voice/video calls)* |
| `oauth2.google_client_id` / `.google_client_secret` / `.office_client_id` / `.office_client_secret` | — | *(empty — required for IMAP OAuth2 auth)* |

---

## Architecture decisions

### Database
- **GORM AutoMigrate runs on every startup** — no separate migration files. Adding a new field to a model struct is all that is needed; the column appears on next boot.
- Supported drivers: `sqlite`, `postgres`, `mysql`. The driver string goes in `db_driver`, the DSN in `db_dsn`.
- Card numbering (`PRJ-1`, `PRJ-2`, …) is maintained by an atomic `card_counter` increment on the `projects` table.

### Backup / restore
`handlers/backup.go` creates backups as a `warmdesk_backup_<timestamp>_<hex>.tar.gz` in `./backups/`, bundling the database dump (SQLite `VACUUM INTO`, `pg_dump`, or `mysqldump` depending on `db_driver`) together with a copy of `upload_dir` (attachments, avatars, customer logos, company branding) under a `db/` and `uploads/` path inside the archive. Bundling the upload directory can be disabled via the `backup_include_uploads` system setting (default `true`) for deployments with very large upload directories.

`POST /api/v1/admin/system/backups/upload` (`AdminUploadBackup`) accepts a `.tar.gz`/`.db`/`.sql` file — e.g. one downloaded from a different WarmDesk server — and saves it into `./backups/` under a normalised name (`validateBackupArchive`/`validateSQLiteFile` do a light content sanity check) so it's listed and restorable alongside locally created backups.

`AdminRestoreBackup` takes a `mode`: `"replace"` (default) or `"merge"`.
- **replace** extracts the archive to a temp dir, restores the database, then replaces `upload_dir` wholesale with the archived copy (`replaceDir` — removes existing contents first). Backups created before archive-bundling was added (`warmdesk_db_<timestamp>_<hex>.db`/`.sql`, database only) are still listable, downloadable, and restorable — `isBackupFile`/`backupSortKey` handle both filename formats so old and new backups sort chronologically together in the admin UI and during pruning (`backup_keep`).
- **merge** adds the backup's data to what's already there instead of wiping it: uploaded files are copied in without deleting existing ones (`mergeDir` — collision-free since filenames are random hex), and (SQLite only) `mergeSQLiteDatabase` `ATTACH`es the backup's database file and runs `INSERT OR IGNORE` per common table/column, so rows are added only when their primary key doesn't already exist locally. This is a genuine limitation for cross-server merges: two independently-run servers have no shared ID space, so a row whose ID collides with an unrelated existing row is silently skipped, never overwritten. Postgres/MySQL report `db_merge_unsupported` for the database portion but still merge uploads.

Triggered manually via `POST /api/v1/admin/system/backup` (admin) or `POST /api/v1/backup` (admin or `backup`-role API key, for CI/CD automation — see `middleware.BackupAuth()`), or automatically by `StartBackupScheduler()` per the `backup_schedule`/`backup_start_time` settings.

### Authentication
- **JWT access token**: 15 min expiry, HS256. Claims: `UserID`, `Username`, `GlobalRole`.
- **JWT refresh token**: 7 day expiry. Auto-refreshes silently on 401. Refresh tokens carry the user's `TokenVersion` (`tv` claim); `Refresh` rejects a token whose version differs from `User.TokenVersion`, and any token of a deactivated user. The version is bumped on password change (`ChangePassword` then hands the current session a fresh pair, so only the *other* sessions end), password reset, and an admin setting a password or deactivating the user (`AdminUpdateUser`). Tokens issued before this existed have no `tv` (= 0) and stay valid until the first bump.
- **Browser transport**: tokens are issued as **httpOnly + SameSite=Strict cookies** (`access_token`, `refresh_token`) by `setAuthCookies` in `handlers/auth.go`. JavaScript never sees the token; the browser attaches it to every request automatically. On startup the SPA calls `authStore.initSession()` → `GET /me` to hydrate user state from the cookie.
- **Tauri transport**: there is no httpOnly cookie jar in the WebView, so tokens are kept in `sessionStorage` and attached as an `Authorization: Bearer …` header by `api/client.js`. This is the security limitation described later in this document.
- **MFA enforcement**: with the `mfa_required` system setting on, `Auth()` (`middleware/mfa_enrollment.go`, `mfaGate`) lets a cookie/Bearer session of a user without `totp_enabled` reach only `mfaSetupRoutes` (`GET /auth/me`, `PUT /auth/me/password`, `GET /auth/mfa/setup`, `POST /auth/mfa/enable`) and answers everything else `403 {code: "mfa_setup_required"}`; the WebSocket handlers check `middleware.MFAEnrollmentMissing` too, and `MFADisable` refuses (`mfa_required_by_admin`). API keys are not gated. The setting is read through `middleware.MFARequiredFn` (wired by `handlers`) with a 15 s cache that `AdminUpdateSystemSettings` clears. `User.MFASetupRequired` (`/auth/me`, computed) drives the frontend: the router guard keeps the user on `/settings?mfasetup=1`, and `api/client.js` reloads there on a `mfa_setup_required` 403.
- **MFA / TOTP**: optional per-user. When enabled, password and passkey login return `{mfa_required: true, mfa_token}` (a 5-minute purpose-restricted JWT from `IssueMFAToken`) and the frontend posts the 6-digit code back to complete login. TOTP secret generation/verification lives in `services/auth_service.go` (`GenerateTOTPSecret`, `VerifyTOTP`). Login and enrolment use `ConsumeTOTP`, which records the code's 30-second step in `User.TOTPLastStep` with a conditional update, so a code is accepted once (reset to 0 when a new secret is generated).
- **Login responses**: an unknown login name still runs a bcrypt comparison (`dummyPasswordHash`), and the password is checked before `is_active`, so neither timing nor `account deactivated` reveals accounts. The first registered user becomes admin only if it has the lowest user id after creation (no race on an empty database). Changing the e-mail address via `PUT /auth/me` requires `current_password` (`403 current_password_required`).
- **MFA trusted devices**: after a successful MFA challenge users may elect to skip MFA for 7 or 30 days (subject to the admin `mfa_remember_devices` policy: `disabled`, `week`, `week_month`). Browser clients store the trust token in an httpOnly `mfa_trust` cookie; Tauri clients receive `mfa_trust_token` in the MFA verify response and persist it in `localStorage`, sending it back via the `X-MFA-Trust` header on login. Tightening the admin policy revokes incompatible trust records in `mfa_trusted_devices`.
- **WebSocket tickets**: 30-second purpose-`"ws"` JWTs from `IssueWSTicket`, used by Tauri so the long-lived access token never appears in the WebSocket URL. Browser clients rely on the cookie and don't need a ticket.
- **Media tickets**: 5-minute purpose-`"media"` JWTs from `IssueMediaTicket`, used to grant attachment downloads to `<img>`/`<video>` elements that can't send the `Authorization` header.
- **API keys**: SHA-256 hash stored in DB. Optional `APIKey.ExpiresAt` (settable by admins on `POST /admin/users/:id/api-keys`; the migration importer sets 24 h on its temporary keys) is enforced by `AuthenticateAPIKey`. Auth via `X-API-Key` header or `Authorization: ApiKey <key>` (for tools that can only set `Authorization`, e.g. Prometheus) — there is no query-param form (`?api_key=` was removed deliberately). Keys work on all authenticated endpoints; project-scoped keys only on routes containing their own `:projectSlug`. Used for the Ticket API (CI/CD automation).
- **Passwords**: hashed with bcrypt, cost factor 12 (pinned in `services/auth_service.go`).
- Middleware sets context keys consumed by handlers: `middleware.GetUserID(c)`, `middleware.GetGlobalRole(c)`, `middleware.GetUsername(c)`. `middleware.AdminOnly()` gates admin-only routes; `middleware.MetricsAuth()` and `BackupAuth()` protect the metrics and backup endpoints; `/swagger` requires authentication (session cookie, Bearer token or API key) and is restricted to admins and the dedicated `apidocs` global role by `SwaggerLoginRedirect()` + `Auth()` + `SwaggerAuth()` — `Auth` calls `c.Next()` itself, so the role check must be its own middleware *after* it, never a wrapper around it (anonymous browser requests are redirected to `/login`); like `metrics`/`backup`, `apidocs` users carry no feature flags (cleared at startup and on role change); `middleware.BlockCustomerRole()` is applied to project, chat, and time-tracking route groups to restrict the `customer` global role to helpdesk access only.

### Security hardening

**Startup checks** — the server refuses to start if any of these conditions is true:
- `jwt_secret` is still `"change-me-in-production"` (the default).
- `jwt_secret` is shorter than 32 characters.
- `gin_mode` is `"release"` and `allowed_origins` contains `"*"`.
- `db_driver` is `"mysql"` and `db_dsn` doesn't include `parseTime=true` (checked via `go-sql-driver/mysql`'s `ParseDSN` in `database.Init`) — without it, `DATETIME` columns fail to scan into Go's `time.Time`, so every read of a row with a timestamp column silently fails while writes keep succeeding, which otherwise surfaces as confusing "invalid credentials" / "user not found" errors that have nothing to do with the actual data.

**Response headers** (`middleware/security_headers.go`) — every response includes:
- `Strict-Transport-Security: max-age=31536000; includeSubDomains`
- `X-Frame-Options: SAMEORIGIN` and `frame-ancestors 'none'` in CSP
- `Content-Security-Policy` — allows `unsafe-inline` and `unsafe-eval` in `script-src` because Vite injects an inline bootstrap script and vue-i18n uses `Function()` for compiled message functions; restricts everything else to same-origin
  `connect-src` also lists the http(s) origin of `livekit_url` (`middleware.SetLiveKitURL`, called in `main.go`): after a failed WebSocket connect livekit-client fetches `<origin>/rtc/validate` to learn *why*, and `wss: ws:` does not cover that request — without it every failure looked like "unreachable" and a wrong API secret could not be told apart.

**CORS** (`middleware/cors.go`) — wildcard origin (`*`) is blocked both at startup (release mode) and at middleware level; a request arriving with a wildcard config receives no `Access-Control-Allow-Origin` header at all.

**Rate limiting** (`middleware/ratelimit.go`) — applied to:
- Auth endpoints (login, register, password reset)
- Message-send endpoints: `POST /direct-messages/:userId` and `POST /conversations/:id/messages` (60 req/min per IP via `MessageRateLimit()`)

`AuthRateLimit()` (10 requests / 15 min per IP) is shared across `/auth/login`, `/auth/refresh`, `/auth/mfa/verify`, and `/auth/passkey/login/{begin,finish}` — a single passkey login attempt costs 2 requests (begin + finish), 3 if MFA is also required. Every successful authentication (`Login`, `MFAVerify`, `PasskeyLoginFinish`, `Refresh`) calls `middleware.ClearAuthRateLimit(c)` to wipe that IP's bucket, so a legitimate correct login is never blocked by, or left stuck behind, its own earlier failed attempts. A brute-force attacker never reaches this call since it only fires after successful authentication, so this doesn't weaken the limit's effectiveness against guessing attacks.

**Attachment access control** (`handlers/attachment.go`) — `DownloadAttachment` calls `checkAttachmentAccess` after loading the record. It walks the ownership chain (`card` → project membership, `card_comment` → card → project membership, `chat_message` → project membership, `conv_message` → conversation membership) and returns 403 if the requesting user has no access. Admins bypass all checks.

**Password-reset links** (`handlers/base_url.go`) — `ForgotPassword` builds the link with `trustedBaseURL`: `base_url` when set, otherwise the request's Host only if it is the host of an `allowed_origins` entry (`SetAllowedOrigins`, called by the router) or a loopback name; else no token is created and no mail is sent (logged as `password_reset_skipped`). Never build links in mail from `c.Request.Host` directly, and resolve them before starting a goroutine — the gin context must not be used after the handler returns.

**Public settings** — `GET /system/settings` is unauthenticated; company address, VAT/CoC, IBAN/BIC and invoice defaults are only in `GET /admin/system`.

**Webhook payloads** — the Gitea/GitHub/GitLab handlers read the body through `readWebhookBody` (`handlers/webhook_body.go`, 5 MB cap, 413). Git webhooks have a signing secret separate from the URL token (`ProjectWebhook.Secret`, plaintext since HMAC needs it; returned once by create/regenerate): `webhookSignatureOK`/`gitlabTokenOK` require a valid signature when it is set. Hooks from before v0.57.0 have none and stay optional-signature (checked against the URL token) until regenerated.

**Passkeys** — `webAuthnFromRequest` (`handlers/passkey.go`) uses `base_url` as relying party when set (RPID = its host, origins = it plus `allowed_origins`); without it the browser `Origin` is only accepted when it is the request host or an `allowed_origins` host (`errUntrustedOrigin` → 403).

**Config** — `config.Load` stops the process (`log.Fatalf`) when the YAML file cannot be parsed; `loadFile` returns the error.

**Multi-step ticket writes are transactions** — `SaveTicketStatus` (returns an error; `TransitionOptions.Also` adds columns such as `is_spam` to the same update), `RecordApprovalDecision`/`settleApproval` (settles a round with a conditional `UPDATE … WHERE approval_status = 'pending' AND approval_round = ?`, so concurrent decisions settle and notify once), `warnTicket`/`escalateTicket` (claim + reassignment + history) and `AutoCloseTickets` (`WHERE status = <read status>`). Inside a transaction only use `tx` — the in-memory SQLite test DB gives every pool connection its own empty database — and send notifications after the commit.

**Sensitive data in logs** — the password-reset audit log entry includes only the first 8 characters of the token followed by `...`; the full token is never written to logs.

### Outgoing mail
`EmailService.deliver` sends through `sendMailTimeout` (60 s deadline on the whole SMTP session, at most 4 concurrent sessions via `smtpSlots`) instead of `smtp.SendMail`, which has no timeout — notification mails are sent from goroutines, and a hanging SMTP server used to pin every one of them.

### File uploads
MIME type is detected server-side from the first 512 bytes of the saved file (`net/http.DetectContentType`) — the client-supplied `Content-Type` header is ignored.

### System settings
Settings (SMTP, locale defaults, company branding, session timeout, …) are stored as key/value rows in `system_settings`. They are read at request time via `loadAllSettings()` so changes take effect **without a restart**. `handlers/system.go` owns all setting keys as package-level constants.

**Secret settings** (`secretSettingKeys`: SMTP/IMAP password, IMAP OAuth access/refresh token) are encrypted by `saveSetting` and decrypted by `loadAllSettings` through the `secrets` package (AES-256-GCM, key = SHA-256 of `secrets_key`, stored as `enc:v1:` + base64). Always write them through `saveSetting` — never `database.SaveSetting` or a raw update. Without a key they stay plain text; `EncryptStoredSecrets()` (startup) encrypts plain values once a key is set; an undecryptable value (other key, no key) reads as empty and is logged once per key.

### WebSocket
- One project `Hub` per project, created on first connection and destroyed when empty (`ws/hub.go`). A hub has **no goroutine of its own**: `Register`/`Unregister`/`fanout` work directly under `Hub.mu` (lock order: `hubsMu` before `Hub.mu`), and every send to a client goes through `Client.trySend`, which never blocks and never sends on a closed channel (`Client.close` closes it exactly once). `Register` puts the client in the hub that is *current* for the project, so a client can't end up in a hub that was removed between `GetOrCreateHub` and `Register`.
- Per-user notification hubs are stored in the same map under `userID | 0x80000000` so they don't collide with project IDs. Use `ws.GetOrCreateUserHub(userID)` and the convenience helpers `ws.BroadcastToUser(userID, msg)`, `ws.IsUserOnline(userID)`, `ws.GetAllOnlineUsers()`.
- Messages are JSON `{type, payload}`. Handlers call `ws.BroadcastToProject(projectID, msg)` for board/chat/topic events.
- For horizontal scaling, set `redis_url`: broadcasts route through a Redis pub/sub channel instead of in-process memory (`ws/pubsub_redis.go`).

### Frontend state
- **Pinia stores** own all shared state; components read from stores and call store actions. Stores live in `frontend/src/stores/`: `auth`, `board`, `chat`, `customers`, `notifications`, `project`, `sidebar`, `sprint`, `system`, `topics`, `ui`.
- **`board.js`** owns columns + cards and applies WebSocket updates (`board.card.*`, `board.column.*`, checklist events). Drag-and-drop reordering is implemented in the components themselves and pushed via the API.
- **`useWebSocket.js`** establishes one connection per project view and routes messages to the appropriate store by type prefix (`board.*` → `boardStore`, `sprint.*` → `sprintStore`, `chat.*` → `chatStore`, `topic.*` → `topicsStore`, `presence.*` is handled inline).

---

## Backend conventions

### Project access control
```go
project, err := services.GetProjectBySlug(slug)   // 404 if not found
services.RequireProjectRole(project.ID, userID, middleware.GetGlobalRole(c), "member")
// role levels: "viewer" < "member" < "owner" (admins bypass all checks)
```

### Project closed state
Projects have an `IsClosed` field (`is_closed` in JSON). A closed board is hidden from the sidebar (both "All Projects" and "Starred") and excluded from `GET /api/v1/projects` by default. It remains accessible via direct URL and can be reopened from **Project Settings → General → Danger Zone** or the **Admin Panel → Projects** table. Only project owners/admins and global admins can close/reopen a project.

- `ListProjects` (`handlers/project.go`) adds `WHERE is_closed = false` unless `?include_closed=true`.
- `ListStarredProjects` (`handlers/starred.go`) filters out closed projects.
- `AdminListProjects` (`handlers/admin_project.go`) supports `?closed=true` (only closed) and `?closed=hide` (only open).

### Moving cards between projects
`transferCard` (`handlers/card_transfer.go`) backs both `POST /projects/:slug/cards/:id/transfer` and the Ticket API's `POST /ticket/:slug/cards/:id/transfer`. A move keeps the same `cards` row (comments, checklist, attachments, history and links stay attached by `card_id`) and renumbers it in the target project; the old key is kept as a `CardKeyAlias` row (prefix string + number → card id). **Every card-key lookup must go through `services.FindCardByKey`** (live key first, then alias) — not a raw `key_prefix`/`card_number` join — or references to moved cards silently stop resolving. Labels are remapped by name, epic/sprint cleared, assignees/watchers without target access removed, sub-cards moved or detached. All reads happen before the transaction because the in-memory SQLite test DB has one database per pool connection.

Project-scoped API keys are only checked against the `:projectSlug` path parameter by `AuthenticateAPIKey`; a handler that writes to a second project named in the body must call `middleware.APIKeyAllowsProject(c, projectID)` for it.

### Adding a new route
1. Add handler function to the appropriate `handlers/*.go` file (or a new file).
2. Register the route in `router/router.go` under the correct group (`protected`, `admin`, `projects`, etc.).

### Adding a new model field
1. Add the field to the struct in `models/`.
2. If it needs a non-zero default, add `gorm:"default:..."` tag.
3. AutoMigrate picks it up on next startup.
4. Update the relevant handler(s) to accept / return the field.

---

## Frontend conventions

### API calls
All HTTP calls go through `src/api/client.js` (Axios with token refresh). Each domain has its own API file in `src/api/`.

### i18n
**All language files must be kept in sync.** When adding a key to `en.json`, add the same key (with a translated value or a placeholder) to all other language files (`nl`, `de`, `fr`, `es`, `da`, `sv`, `nb`, `fi`, `is`, `pt`, `it`). Keys are namespaced by feature: `board.*`, `report.*`, `admin.*`, `common.*`, etc.

### Theming
Theme is controlled by a `data-theme` attribute on `<html>`. CSS custom properties (`--color-primary`, `--color-surface`, `--color-text`, etc.) are defined in `src/styles/` for both light and dark. Never use hard-coded colour values in components.

### Component patterns
- **Modals** use `<BaseModal>` with a `#footer` slot for action buttons.
- **Toast notifications** go through `useUIStore().success(msg)` / `.error(msg)`.
- **Locked / read-only state** in `CardDetail.vue` is controlled by `locked` ref; viewer-role users see plain text instead of inputs.

---

## File uploads

Files are stored in `upload_dir` (default `./uploads`) with randomised hex names. The original filename and MIME type are recorded in the `attachments` table. Ownership is by `owner_type` + `owner_id` (`card`, `card_comment`, `chat_message`, `conv_message`, `ticket`, `ticket_message`). Images are served inline; other files are forced as downloads.

`/uploads/*` is **not** a plain static route: `handlers.ServeUploads` serves only URL-referenced files (avatars, logos) without authentication, answers 404 for any file that is an `attachments.stored_name` (those must go through `DownloadAttachment`'s access checks), for directories and for dotfiles, and sends a `sandbox` CSP (`uploadsCSP`) so a user-uploaded SVG opened directly cannot run script on the app origin.

`DownloadAttachment` verifies project membership or conversation participation before serving the file (see Security hardening above). Uploading needs more than read access (`checkAttachmentWrite`): `member` role for cards, authorship for comments and chat/DM/ticket messages. `DeleteAttachment` requires the uploader to still have read access (admins always). Ticket attachments (`ticket`, `ticket_message`) follow `ticketAttachmentAccess`: non-customer users need `helpdesk_enabled` (the download route is outside the helpdesk route group) plus `canSeeTicket`; `customer`-role users never get attachments of private messages, problem tickets or inbox tickets. The `Content-Disposition` filename is escaped to prevent header injection.

Avatars, customer/company logos, and project/group avatars are not `attachments` rows — they're plain files referenced directly by a URL column on their owning record (`User.AvatarURL`, `Customer.LogoURL`, etc.). Those columns are free text, so anyone can point theirs at someone else's file: `deleteOldUpload` (called *after* the new value is saved) only removes the old file when `uploadReferenced` finds no attachment, URL column or setting still pointing at it. `backend/cmd/gc-uploads` is a standalone CLI that scans `upload_dir` for files no longer referenced by any user/customer/project/group/system-setting/attachment row and lists them (dry run by default) or deletes them with `--delete` — useful for reclaiming orphans left behind by replace-without-delete bugs in earlier releases (fixed in v0.16.4 for new replacements going forward).

---

## Call guest links
Someone without a WarmDesk account can join a conversation's LiveKit call through a guest link. `models.CallGuestLink` stores only the SHA-256 of a 32-byte random token (plaintext is returned once, as `url`, by `POST /conversations/:id/guest-links`; any conversation member may create one, `expires_in_hours` default 24, max 168; `GET` lists active links without tokens, `DELETE /:linkId` revokes). The link is `<trustedBaseURL>/guest-call/<token>` — without a trusted `base_url`/allowed origin creation fails with `base_url_not_configured`. The public, rate-limited (`GuestCallRateLimit`, 30 / 15 min / IP) endpoints `GET /guest/call/:token` (conversation name + expiry only, no member data) and `POST /guest/call/:token/join {name}` (`handlers/call_guest.go`) check that the link is neither revoked nor expired and return a LiveKit token for the same room as members (`livekitRoomName`) with a throwaway identity `guest-<hex>`, the sanitised display name, `canPublishData` = the link's `allow_chat` (set at creation, default off, one link per invitee — LiveKit itself drops data from a guest without it), and a TTL of min(6 h, link expiry). A guest reaches nothing else: no session, no stored chat, no API. **In-call chat** with `allow_chat` runs over the LiveKit data channel (topics `guest-chat` guest→all, `member-chat` member→guests), is ephemeral, and trusts the LiveKit-set sender identity (`guest-` prefix) rather than anything in the payload: `useLiveKitGroupCall.js` collects guest messages (`guestChat`), `CallChatSidebar.vue` shows them inline with a Guest badge and relays the member's own messages via `sendToGuests`. Member tokens carry the display name so guests can label tiles. Guests type their own name, so labels are never taken at face value: `utils/callGuestLabels.js` (`decorateGuestNames`, used for tiles and chat on both sides) adds a `· Guest` badge to every `guest-` identity — a guest calling themselves a member's name is still badged — and numbers guests with the same name in join order (`Gwen (1) · Guest`, `gwen (2) · Guest`). Create/revoke/join are written to the auth log (`call_guest_*`). **Call errors** (`utils/livekitErrors.js`, `classifyLiveKitError`): `joinGroupCall` tells *why* a call failed — `livekit_unreachable` (shows the host; also what a TLS certificate that doesn't match the name looks like, as browsers hide that), `livekit_token_rejected` (key/secret mismatch), `livekit_media_failed` (signal ok, ICE/UDP/TCP 7881 not), `webrtc_unsupported` (no `RTCPeerConnection`, e.g. WebKitGTK without webrtcbin), `no_mic`. Failure paths must call `_clearToIdle()` *before* setting `errorMsg` — the reset clears it, which once made failures completely silent. Frontend: `GuestCallView.vue` (public route `/guest-call/:token`, its own lean LiveKit client — attaches remote audio itself) and a link button in `ActiveCallBar.vue`'s group-call controls (popover with an *Allow chat* checkbox that resets to off after every link) that copies the URL. `api/client.js` `PUBLIC_PATHS` lists the pages a logged-out visitor may open (`/login`, `/register`, `/forgot-password`, `/reset-password`, `/connect`, `/guest-call/:token`): a 401 there no longer hard-redirects to `/login` (it used to, which broke those pages — and the guest page — for logged-out browsers); add new public routes to it. Guests only meet members in a LiveKit call; a normal 1:1 call runs over peer-to-peer WebRTC and never enters the room. The *Meeting* button in the conversation header (`DirectMessagesView.vue` `startMeeting`) therefore joins the conversation's LiveKit room directly — in any conversation, 1:1 included, without the "someone else must be online" check of `initiateGroupCall` — and asks `ActiveCallBar.vue` to open the guest-link popover (`guestMenu.requested` in `useLiveKitGroupCall.js`, set through `joinGroupCall`'s `opts.openGuestMenu`).

---

## Helpdesk (ticketing)

The helpdesk module is gated by the `helpdesk_enabled` user flag (default `false`). Admins always have access. The feature middleware is `middleware.RequireFeature("helpdesk_enabled")`.

Users with the `customer` global role bypass the `helpdesk_enabled` flag and go straight to ticket access — but are blocked from everything else (boards, chat, time tracking) by `middleware.BlockCustomerRole()` on those route groups.

### Access control

**Customer visibility is a strict allowlist.** Non-admin users with no `CustomerAccess` rows (direct or via group) see no customers at all — there is no "see everything" fallback for unprivileged users. Global admins always see all customers.

`getAccessibleCustomerRoles(userID)` in `handlers/customer.go` builds the effective role map for a user by combining direct `CustomerAccess` rows with `GroupCustomerAccess` rows (highest role wins). This function is used by `ListCustomers`, `GetCustomer`, and `requireCustomerAccess`.

`requireCustomerAccess` in `handlers/ticket.go` calls `getAccessibleCustomerRoles` and returns `ErrForbidden` if the customer is not in the result — so both direct and group-based assignments grant ticket access. The `customer` global role passes through this check (they still need a `CustomerAccess` row) but is then restricted to read and comment operations by `requireNotCustomerRole()`, which is applied to every write handler (create/update/delete ticket, tags, links, macros, spam, checklists). Customer-role users cannot mark messages as private.

`AdminSetUserProjects` keeps a membership in which the user is the project's only owner and lists those projects in `kept_sole_owner` (the admin UI shows a warning).

`ListCustomerMembers` (`handlers/customer_access.go`) only returns **direct** `CustomerAccess` rows — not group-based access. The ticket assignee dropdown in the UI depends on this endpoint, so every customer that uses tickets must have at least one direct `CustomerAccess` row per user who should appear as an assignee.

### SLA policies

All SLA and lifecycle logic lives in `services/` (not `handlers/`) so the IMAP poller and the scheduler can use it too:

- **`services/ticket_sla.go`** — `MatchSlaPolicy(ticket)` (every non-empty filter — priority, type, customer, category incl. subcategories — must match; most filters wins, ties → lowest ID), `ComputeSlaDeadlines(policy, cal, createdAt, pausedMinutes)`, `ApplySla(ticket)` (re-matches and recomputes, **always from `created_at`** — a priority change must never hand out a fresh deadline), and `EvaluateSlaBreaches`/`RefreshSlaBreaches`, which derive breach flags purely from timestamps (`first_response_at`, `resolved_at`, `sla_paused_at`) so a ticket closed late is breached even if nobody viewed it in between. Business calendars (`models.BusinessCalendar` + holidays, `WorkCalendar`, `AddBusinessMinutes`/`BusinessMinutesBetween`); `nil` calendar = 24×7.
- **`services/ticket_lifecycle.go`** — `TransitionTicketStatus(ticket, status, now, opts)` returns the column updates for a status change: stamps `resolved_at`/`closed_at`, pauses the resolution clock in `pending` (`sla_paused_at`) and banks the paused business minutes in `sla_paused_minutes` on resume (pushing the resolution deadline back), clears the stamps and bumps `reopen_count` on reopen (`CountReopen` — off for spam/unspam). **Every status write must go through it** (or `SaveTicketStatus`): `applyTicketUpdate`, macros, spam, auto-close, IMAP replies, resolve-linked. Also `LoadHelpdeskSettings` (priority matrix, resolved auto-close days, require resolution code, major-incident group — keys in `system_settings`), `DerivePriority`, `AutoCloseTickets`, `BackfillTicketTimestamps` (one-off fill of `resolved_at`/`closed_at` from history), `SeedResolutionCodes`.
- **`services/ticket_escalation.go`** — `StartTicketSlaScheduler()` (started from `main.go` unless `app_mode=timetracking`) runs every minute: auto-close, breach refresh, warning at `WarningPercent`, escalation on first breach (notify + optionally reassign to `EscalationGroupID`/`EscalationUserID`). `claimTicketAlert` sets `sla_warned_at`/`sla_escalated_at` with a conditional `UPDATE … WHERE col IS NULL` so only one instance alerts when several share a DB. Alerts go out as a `ticket.alert` WS message (`kind`: `sla_warning` | `sla_breach` | `major_incident`) or email to offline users.

Statuses: `new`, `open`, `in_progress`, `pending`, `resolved`, `pending_close`, `closed`; `services.IsResolvedStatus` = resolved | pending_close | closed. A `customer`-role reply (portal or IMAP) reopens resolved tickets / resumes pending ones. `first_response_at` is set on the first public non-customer reply regardless of SLA.

SLA policies are managed by admins via `GET/POST/PUT/DELETE /api/v1/admin/sla-policies` (no feature flag — always visible to admins).

### ITIL incident and problem management

Ticket updates from both `PUT /customers/:cid/tickets/:id` and `PUT /tickets/inbox/:id` (and macros, resolve-linked) share `applyTicketUpdate` in `handlers/ticket_update.go`, which returns a `*ticketUpdateError` instead of writing the response. Fields: `impact`/`urgency` (derive `priority` via the matrix unless `priority` is sent explicitly), `category_id` (two-level `TicketCategory`), `resolution_code_id` (`TicketResolutionCode`, required for resolving when `helpdesk_require_resolution_code` is on — error code `resolution_code_required`), `resolution_notes`, `is_major_incident` (notifies the major-incident group), and for `type = problem`: `problem_status`, `root_cause`, `workaround`, `is_known_error`. For the optional FKs, `0` clears.

`TicketLink.LinkType` is directional (`source <type> target`): `related`, `duplicate_of`, `caused_by` (incident → problem), `parent_of`; `ListTicketLinks` returns `direction` (`outgoing`/`incoming`). Link targets must be accessible to the caller (`canSeeTicket`), which also hides problem tickets from `customer`-role users everywhere (lists, detail, links). `GET /problems` is the cross-customer problem list / known error database; `POST /customers/:cid/tickets/:id/resolve-linked` resolves all `caused_by` incidents of a problem. `GET /helpdesk/reports/tickets` (+ `/pdf`, `/xlsx`) is the KPI report (`handlers/ticket_report*.go`, own 12-language label table `ticketReportTranslations`); FCR counts agent replies as public, non-`inbound` messages without `from_name` by non-customer users — IMAP replies set `TicketMessage.Inbound`. Admin config: `/admin/ticket-categories`, `/admin/ticket-resolution-codes`, `/admin/business-calendars` (+ `/:id/import-holidays`), `/admin/public-holidays?year=&locale=` (holidays without storing them, for the calendar editor) — the per-country holiday tables live in `services/public_holidays.go` (`services.PublicHolidays`), shared with the time-tracking holiday import and the seed, `PUT /admin/helpdesk/settings`; readable by agents: `GET /helpdesk/settings`, `/ticket-categories`, `/ticket-resolution-codes`.

### Knowledge, service requests, approvals, changes, CMDB

- **Knowledge base** (`handlers/knowledge.go`, `models.KnowledgeArticle`, `TicketArticleLink`): `/kb/articles` CRUD, `/kb/suggest`, `/:id/feedback`. `canReadArticle`/`articleScope`: agents read everything; `customer`-role users only `status=published AND visibility=public` with `customer_id` NULL or one of their customers. Search is portable `LIKE` per term plus in-Go scoring (`scoreArticle`); list responses blank the body.
- **Service catalogue** (`handlers/service_catalog.go`, `models.ServiceCatalogItem` with JSON `Fields`): `POST /customers/:cid/service-requests` validates answers against the fields (`validateAnswers`), renders them into the description, stores `Ticket.RequestData`, routes to `GroupID`, applies the checklist template, and opens an approval round when `ApprovalsRequired > 0`. Customer-role users may order.
- **Approvals** (`services/ticket_approval.go`, `models.TicketApproval`, handlers in `handlers/approval.go`): one shared N-of-M model for service requests and changes. `Ticket.ApprovalStatus` (`""|pending|approved|rejected`), `ApprovalGroupID`, `ApprovalsRequired`, `ApprovalRound` (bumped per round; decisions are unique per ticket+round+user). Any rejection rejects; group members (and admins) decide via `/approvals/:ticketId` — approvers need no customer access, so `/approvals` carries the ticket context. `ApprovalBlocksStatus` stops `in_progress`/`resolved`/`pending_close` while pending or rejected (checked in `applyTicketUpdate`).
- **Changes** (`services/ticket_change.go`, `handlers/change.go`): change fields on `Ticket` (`ChangeType`, `ChangeStatus`, `Risk`, `PlannedStart/End`, plans, `ReviewNotes`, `ChangeOutcome`); `TransitionChange` enforces `changeTransitions` and returns `*ChangeError{Code}` — submitting opens a CAB round (`change_cab_group_id`, `change_approvals_required`, `change_emergency_approvals_required` in `system_settings`, exposed under `change` in `/helpdesk/settings`), standard changes skip to approved, scheduling checks freeze windows (`ChangeFreezeWindow`; emergency may override), `implementing` sets the ticket in progress, `completed`/`failed` resolve it, `cancelled` closes it. `CheckChangeSchedule` reports freezes and overlapping changes sharing a CI. `/changes` is the calendar feed.
- **CMDB** (`handlers/cmdb.go`, `models.CIType`, `ConfigurationItem`, `CIRelation`, `TicketCI` → table `ticket_cis`): agents only; `customer_id` NULL = internal (all agents), otherwise customer access rules. Relations are directional (`source <type> target`); `impactedCIs` walks `depends_on`/`runs_on`/`part_of` edges *towards* their sources (what breaks if this CI fails), max depth 6. `SeedCITypes` runs at startup.

Notifications for these features are synchronous calls (`services.NotifyApprovers`, `NotifyMajorIncident`) — the e-mail send inside `NotifyTicketAlert` is the only goroutine, so handler tests don't race the test DB teardown.

### Pending reminder

A ticket in `"pending"` status may have a `ReminderAt` timestamp. `ListTickets` orders pending tickets with a due reminder (`reminder_at <= now`) to the top. The frontend stores only a `YYYY-MM-DD` date string and normalises it to `T12:00:00Z` UTC before sending to the API.

### Pending close

A ticket in `"pending_close"` status has a `CloseAt` timestamp. `services.AutoCloseTickets()` (run by the SLA scheduler every minute and inline from `ListTickets`/`GetTicket`) closes any ticket whose `close_at` has passed, and `resolved` tickets older than `helpdesk_resolved_autoclose_days` (default 5, 0 = never).

### Date title prefix

When a reminder date (`pending`) or close date (`pending_close`) is set or changed, the ticket title is automatically prefixed with `[YYYY-mm-dd]`. Clearing the date removes the prefix. The logic lives in `titleWithDatePrefix()` in `TicketDetailView.vue` and fires on status change (if a date already exists) and on date update.

### Macros

Macros are reusable action sequences that agents can apply to tickets in one click. They are managed by admins and applied by any helpdesk user.

**Model** (`models/macro.go`): `Name`, `Description`, `Actions` (JSON array of `MacroAction{Type, Value}`), `IsActive`, `SortOrder`.

**Action types:**

| Type | Effect |
|---|---|
| `set_status` | Sets ticket status (`new`, `open`, `in_progress`, `pending`, `resolved`, `pending_close`, `closed`) |
| `set_priority` | Sets priority (`low`, `medium`, `high`, `critical`) |
| `set_type` | Sets type (`incident`, `problem`, `service_request`, `change_request`) |
| `set_impact` / `set_urgency` | Sets impact / urgency (`low`, `medium`, `high`) |
| `set_category` / `set_resolution` | Sets category / resolution code (value = ID) |
| `add_tag` | Adds a tag (idempotent via `FirstOrCreate`) |
| `add_message` | Appends a message body; supports placeholders `{email}`, `{fname}`, `{name}`, `{subject}`, `{ticket_id}`, `{agent}`, `{agent_fname}` |

**Frontend:** `components/admin/MacrosTab.vue` (admin CRUD with drag-and-drop placeholder insertion). Apply dropdown lives in `TicketDetailView.vue`.

**Apply response:** `{ticket, macro_messages}` — `macro_messages` is a list of expanded message bodies for `add_message` actions; the frontend POSTs them as ticket messages.

### Private messages

`TicketMessage` has an `IsPrivate bool` field (GORM default `false`). A private message is an **internal note** — it is:

- **Not emailed** to the ticket's original sender (`sendEmailReply` is skipped; `first_response_at` is not set).
- **Hidden from `customer`-role users** — `GetTicket` adds `WHERE is_private = false OR is_private IS NULL` to the messages preload when the requester has the `customer` global role.
- Shown in the UI with an amber highlight and a 🔒 badge.

`CreateTicketMessage` accepts `{ "body": "...", "is_private": true }`. If a `customer`-role user sends `is_private: true` it is silently reset to `false` server-side.

### Spam marking

Marking a ticket as spam closes it and hides it from the default list view (filtered by `include_spam=true` query param).

- `POST /api/v1/customers/:customerId/tickets/:ticketId/spam` — sets `is_spam=true`, `status=closed`
- `DELETE /api/v1/customers/:customerId/tickets/:ticketId/spam` — sets `is_spam=false`, `status=open`
- `POST/DELETE /api/v1/tickets/inbox/:ticketId/spam` — same for inbox tickets

**Model field:** `IsSpam bool` (default `false`). `ListTickets` excludes spam by default; pass `?include_spam=true` to include them.

### Routes

All ticket routes live under `/api/v1/customers/:customerId/tickets` and require `RequireFeature("helpdesk_enabled")`. SLA policy routes live under `/api/v1/admin/sla-policies` and require `AdminOnly`.

### Frontend

- **`components/common/DatePicker.vue`** — custom calendar picker; does **not** use a native `<input type="date">`. Respects `auth.user.date_time_format` and `auth.user.week_start`. Emits `update:modelValue` with a `YYYY-MM-DD` string (or `null` on clear).
- **`components/common/DashboardNews.vue`** — manages dismissed news IDs in `localStorage` under key `dashboard_news_dismissed_ids`.

### User setting: `dashboard_default`

Stored on `User.DashboardDefault` (GORM default `"boards"`). Values: `"boards"` | `"tickets"`. Set via `PUT /auth/me`. In `DashboardView.vue`, if `dashboard_default === "tickets"` and `helpdeskEnabled`, the component immediately redirects to the first starred customer's tickets page (or first customer, or `/customers` as fallback). The setting is exposed in **Settings → Dashboard shows**.

---

## IMAP polling — how processed mail is handled

After the IMAP poller creates a ticket from an incoming email it **moves** the message to a separate folder so it is never processed twice. The destination defaults to `"Processed"` and is configurable via `processed_mailbox` in `warmdesk.yaml`. The folder is created automatically if it does not exist.

**The poller only watches the source mailbox** (default `INBOX`, configurable via `mailbox`). Emails in the `Processed` folder are never re-scanned — this is intentional. If a user cannot find a message in their inbox, it was successfully picked up and will be in `Processed`.

**Replies are only threaded onto a ticket the sender may reply to.** A mail matched to an existing ticket (via `X-WarmDesk-Ticket-Id`, `In-Reply-To`/`References` or `[#N]` in the subject) is added there only when `senderMayReplyToTicket` allows it: the ticket's `from_email`, a `CustomerContact` of the ticket's customer, a global admin, or an active user with (direct or group) access to that customer — for a ticket without customer, an active helpdesk agent. Otherwise the mail becomes a new ticket, so a guessed ticket number can't be used to write into (and reopen) someone else's ticket.

If the IMAP server does not support `MOVE` (RFC 6851), the service falls back to marking the message as `\Seen` in place rather than relocating it.

**Deduplication** — every handled mail is recorded in `imap_processed_messages` (`models.IMAPProcessedMessage`, `dedup_key` = `mid:`+SHA-256 of the Message-ID without `<>`, or `raw:`+SHA-256 of the raw message when there is none). `poll()` first fetches only envelopes + UIDs and fetches bodies (`UidFetch`) only for unknown Message-IDs; `processMessage` checks the key (and, for older imports, `tickets.email_message_id`) and records it after success. Already handled mails still in the source mailbox are moved (or `\Seen`-marked via `UidStore`) again.

Key config keys (all under `smtp:` / system settings in the admin UI):

| Key | Default | Notes |
|---|---|---|
| `mailbox` | `INBOX` | Source folder the poller reads |
| `processed_mailbox` | `Processed` | Destination after a ticket is created |

---

## IMAP OAuth2

The IMAP polling service supports OAuth2 authentication via the XOAUTH2 SASL mechanism (with OAUTHBEARER as fallback). This requires registering an OAuth 2.0 application with the email provider.

### Configuration (`warmdesk.yaml`)

Application-level client credentials are configured in the YAML file (not the database):

```yaml
oauth2:
  google_client_id: "xxxx.apps.googleusercontent.com"
  google_client_secret: "GOCSPX-xxxx"
  office_client_id: "xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx"
  office_client_secret: "xxxx~xxxx"
```

**Google (Gmail):**
1. [Google Cloud Console](https://console.cloud.google.com/apis/credentials) → Create project → OAuth consent screen (External, scope `https://mail.google.com/`)
2. Credentials → Create OAuth 2.0 Client ID → Web application
3. Authorized Redirect URI: `https://your-domain/api/v1/admin/imap/oauth2/callback`

**Office 365 (Outlook):**
1. [Azure Portal → App registrations](https://portal.azure.com/#view/Microsoft_AAD_RegisteredApps) → New registration
2. Accounts in any organizational directory + personal Microsoft accounts
3. Redirect URI: Web → `https://your-domain/api/v1/admin/imap/oauth2/callback`
4. API permissions → Microsoft Graph → Delegated → `IMAP.AccessAsUser.All` + `offline_access`

### UI flow (Admin → Settings → Incoming Mail)

1. Set **Authentication** to **OAuth2**
2. Select the **Email Provider** (Google or Office 365)
3. Click **Authorize** — a popup opens to the provider's consent screen
4. After granting access, the popup closes and tokens are stored in the database
5. The polling service automatically refreshes the access token via the stored refresh token before it expires

Tokens are stored in `system_settings`. Access tokens are masked in admin API responses (returned as `imap_access_token_set: "true"`). Token refresh happens automatically in `RefreshIMAPOAuth2Token()` up to 5 minutes before expiry.

---

## Migration tools (`backend/migrate/`, `cmd/importer`, `cmd/export`)

`warmdesk-import`/`warmdesk-export` move projects to/from Jira, Trello, OpenProject, or Ryver — see the admin guide's "Migration Tools" section for user-facing config. Ryver is the deepest-implemented platform; its real OData API differs from what you'd guess in several ways that cost real debugging time to discover:

- **Entity set names are lowercase** (`workrooms`, `posts`, `tasks`, `taskBoards`, `taskComments`) even though bound action names stay PascalCase (`Chat.PostMessage()`, `TaskBoard.Create()`). A team only has tasks once a task board is explicitly set up (`GET workrooms(id)/board` 404s if not); tasks then live under `taskBoards(id)/tasks`, never queried directly by workroom.
- **Columns are task board categories, not tags.** Each task's `category` nav property is the WarmDesk-column equivalent; tags are a separate, unrelated concept that now maps to WarmDesk Labels (case-insensitive dedup against existing labels, including auto-created project defaults, before creating a new one — same pattern used for reusing default columns).
- **Nested `$expand` on a collection query silently truncates** to a small page size independent of the outer collection's own (50-item) page cap — task attachments and task-comment attachments are each fetched as their own dedicated paginated query (`ryverFetchAttachments`), never via inline expand on the parent.
- **Timestamp formats vary per entity** and don't parse with one layout: task/topic dates use `2021-09-22T15:07:53+0000`; chat message `when` uses fractional seconds with a literal `Z` (`2022-06-01T08:01:27.588852Z`, parsed with `time.RFC3339Nano`). A task is "done" via a nullable `completeDate`, not an `isComplete` field (which doesn't exist).
- **Chat messages only carry a bare author user ID** (`from.id`), unlike every other entity which inlines a `createUser` object — resolve authors via one org-wide `GET /users` lookup instead of a request per message.
- **DMs are unreachable from a Custom Integration token.** `Chat.History()` on a `users(id)` entity is implicitly scoped to "the caller's own conversation with that user" — an integration has no personal DMs of its own. Only real per-user Basic Auth credentials can recover a given person's DM history, and only for threads they were part of. Not implemented.

**Author attribution on import** (`authorHeaders`/`mintTempAPIKey` in `warmdesk.go`): `user_map` resolves an external display name to a WarmDesk account, then a short-lived personal API key is minted for that user (the same admin capability behind Admin → Users → API Keys — requires `warmdesk.username` to be a global admin), used to post the comment/message/topic-reply as them, then revoked once the whole import finishes. Falls back to a `*[Name]* ...` text prefix under the importer's own account when unresolvable. `include.cards`/`include.chat` gate which categories `ImportFromRyver` fetches at all.

**Chat backfill needed new backend surface**: project chat previously had no REST create path, only the WebSocket `TypeChatSend` handler, which always stamps `time.Now()`. `POST /projects/:slug/chat/messages` (`handlers/chat.go`, `CreateChatMessage`) adds an optional `created_at` override — when set, the message is treated as a backfill and skips the WS broadcast/mention notification, since flooding online users with years-old imported history would be worse than silence. `CreateComment`/`CreateTopicReply` similarly no longer require a non-empty `body`, since a comment/message can legitimately be just an attachment (the web UI's own compose boxes still block empty submissions client-side, so this doesn't open a new footgun there).

**`card_comment` attachments were a dead end until this release**: `UploadAttachment` always accepted and stored them (`owner_type: "card_comment"` was already valid), but nothing ever called `LoadAttachments("card_comment", ...)` on read — not `GetCard`, not `ListComments`, not `CreateComment`. Fixed via a shared `attachComments()` helper in `handlers/card_comment.go`, called from all of those plus `UpdateComment`.

**Project chat's own UI was deleted as dead code** (`ChatPanel.vue`, in a prior cleanup, after an earlier release removed its slide-in panel from the board page without ever shipping the promised replacement page) — only the backend, the `chat` Pinia store, and unread-badge plumbing (`useProjectChatUnread`) survived. Revived as a "Project Chat" entry in the Topics page sidebar (`TopicsView.vue`) rather than a new dedicated route, reusing `FileUploadButton`/`AttachmentList` from the DM compose pattern. No message-edit or reaction UI yet — those only exist over WebSocket, not REST.

---

## Time reporting

All reporting lives in **`TimeTrackingView.vue`** under `/time-tracking`, which has three tabs:

- **Log Time** — weekly time sheet (requires `time_tracking_enabled`). Has two sub-views, `logTimeView` ref: `'table'` (the weekly grid) or `'calendar'` (see Calendar view below), toggled via a button next to the macro editor. Defaults to `User.TimeTrackingViewDefault` (`"table"` | `"calendar"`, settable in Settings → General, same pattern as `DashboardDefault`).
- **Report** — personal time-tracking report. Uses `/api/v1/time-entries/*` endpoints (requires `time_tracking_enabled`).
- **Board** — project-board time report extracted into `BoardReportPanel.vue`. `GET /api/v1/reports/time` returns JSON; the table is rendered in Vue. Exports call the backend PDF/XLSX endpoints (requires `can_view_reports`).

The `/reports` route redirects to `/time-tracking?tab=board-report`. `ReportView.vue` is no longer a standalone route.

### Calendar view

An alternate renderer for the Log Time tab's data — no new backend endpoints, it reuses the existing `/time-entries` CRUD. Components live in `frontend/src/components/timetracking/`:

- **`TimeTrackingCalendar.vue`** — owns the `ContextMenu` and `TimeEntryModal` instances, zoom state (`pxPerHour`, persisted in `localStorage` under `tt_calendar_zoom`), and per-customer color assignment (`assignCustomerColors`, `frontend/src/utils/calendarColors.js`).
- **`TimeTrackingCalendarWeekGrid.vue`** / **`TimeTrackingCalendarDay.vue`** / **`TimeTrackingCalendarBlock.vue`** — the week grid, one day column each, and the draggable/resizable time blocks. Pixel/time conversions are in `frontend/src/utils/calendarLayout.js` (`topOffsetPx`, `heightPx`, `pxToWallClock`).
- Drag-move and drag-resize use native Pointer Events with `setPointerCapture`, not SortableJS (SortableJS is list-reorder only; the calendar needs free 2D positioning + resize, which it has no concept of). Day-column boundaries for cross-day drag detection are measured **live** via `getColumnRects()` at drop time, not cached — the calendar panel is `display:none` when the table view is active (`v-show`), so a cached measurement taken at mount would freeze every column at a zero-size rect.
- Every drag/resize has a keyboard-operable equivalent: `TimeEntryModal.vue` (reachable via Tab + Enter on a block) exposes date/start/end time directly, mirroring `CardDetail.vue`'s "Transfer card" panel pattern (a separate explicit affordance instead of trying to make the drag gesture itself keyboard-operable).
- Click-and-drag on an empty slot opens the create modal pre-filled with the dragged range (a plain click defaults to a 1-hour span); right-click gives an edit/delete (existing entry) or create (empty slot) menu via `frontend/src/components/common/ContextMenu.vue` (generic, reusable elsewhere).
- **Multi-select, copy and paste**: Ctrl/Cmd/Shift+click (or +Enter/Space) toggles a block in the selection held by `TimeTrackingCalendar.vue` (`selectedIds`, cleared on week change); clicking a day header selects that whole day (modifier adds/removes it). Right-clicking a selected block acts on the whole selection; Ctrl+C copies it, Esc clears it. The clipboard (`copiedEntries`) survives week navigation. `buildPastePayloads()` (`frontend/src/utils/calendarClipboard.js`) positions a paste: onto a slot, the group shifts so its earliest entry starts at the clicked time, keeping relative day/time offsets; "Paste at original times" (slot or day-header menu) only shifts the date. Several entries go to the parent as one `create-entries`/`delete-entries` event (one confirm, one error toast).
- **Click-to-create position must not be computed from the scrolled day column's own `getBoundingClientRect()`** (nor from a pointer event's `offsetY`, which is computed relative to that same rect) — on the Tauri Linux desktop build, WebKitGTK has been observed returning a stale `getBoundingClientRect().top` for a day column once `.cal-scroll` (`TimeTrackingCalendarWeekGrid.vue`) has been scrolled, one that doesn't reflect how far the view has actually scrolled. Using it (directly, or via `offsetY`) throws the click position off by roughly the scrolled distance — reproducible at any zoom level, not just when zoomed in. `TimeTrackingCalendarDay.vue`'s `pxFromEvent()` instead combines `.cal-scroll`'s own `getBoundingClientRect()` (stable — it doesn't move when its own content scrolls) with its `scrollTop` (a plain numeric DOM property, unaffected by the same bug) to compute the click offset within the day column, sidestepping the bad geometry query entirely.
- **`clientY`/`getBoundingClientRect()` can also disagree with the CSS pixel space `pxPerHour` is defined in, by a constant multiple** — observed on at least one real Tauri Linux desktop machine (not reproducible in a plain, non-HiDPI test environment, so it's suspected to be tied to the display's OS-level scale factor), present even unscrolled and at any zoom level, unlike the staleness bug above. A raw `(clientY - scrollRect.top)` is off by this ratio in every direction, so the click position drifts by a fixed *fraction* of the offset from the day's top — smaller in absolute minutes at higher zoom, larger when zoomed out, which is what makes it easy to mistake for a scroll or zoom-specific bug. `pxFromEvent()`'s `visualScale()` recovers the live ratio at click time from two `.cal-hour-label` elements (positioned by a pure `top: N*pxPerHour` inline style with no geometry query in their own layout, so they aren't subject to either bug) and divides it out of the `(clientY - scrollRect.top)` term — rather than assuming that ratio is always `1`, which would only hold on displays that don't trigger it.
- `.cal-grid-body` (`TimeTrackingCalendarWeekGrid.vue`) has a `GRID_TOP_INSET_PX` (`calendarLayout.js`, currently `4`) top padding so the `00:00` label/gridline stands visually clear of the border separating the day-header row from the scrollable grid, instead of sitting right on it. `pxFromEvent()` subtracts this same constant back out — it's a deliberate, known offset (unlike the two bugs above), so it's safe to hardcode identically on both sides rather than measuring it live.

### Command-line timer (`warmdesk-timer`)
`backend/cmd/timer` is a thin client (no server packages, ~6 MB) for `GET/POST/DELETE /api/v1/timer*` (`handlers/timer.go`). One `TimeTimer` row per user holds the running timer; `stopTimer` turns it into `TimeEntry` rows via `timerSegments()`, which rounds the duration **up** to `timerRoundMinutes` (15) counted from the start truncated to the minute, then splits the rounded span at each local midnight in the timer's IANA zone (`TimeTimer.TimeZone`, sent by the CLI from `$TZ`/`/etc/localtime`, else `User.Timezone`). A segment running to midnight has `end_time` `"00:00"` — `TimeTrackingCalendarWeekGrid.vue` treats `endM === 0` as "until midnight", not overnight. `POST /timer/start` books a running timer first (task switching). Which projects/customers are allowed mirrors the Log Time tab (`loadTimerTargets`). **Web button**: `components/layout/TimerButton.vue` (in `AppHeader.vue`, shown when `time_tracking_enabled` or admin) drives `stores/timer.js`. Every start/stop/cancel broadcasts `timer.changed` to the user's hub (`notifyTimerChanged`); `App.vue` forwards it to `timerStore.onChanged()`, and `TimeTrackingView.vue` reloads the week whenever `timerStore.bookedVersion` bumps — so a timer stopped from the CLI updates open browser tabs immediately. **Tray**: `composables/useTrayTimer.js` (desktop only) pushes a translated timer section to the Rust `set_tray_timer` command (`src-tauri/src/lib.rs`, `build_tray_menu`) whenever the timer, language, or last pick changes; tray clicks come back as the `tray-timer` event (`stop`, `switch`, `start`, `start-last`) and run through the same `timerStore` — `start`/`switch` bring the window up and `timerStore.requestPanel()` opens the button's panel. Tray menu mutation must happen on the main thread (`run_on_main_thread`), like `set_tray_unread`. `timerStore.available` hides the button until the server has answered `GET /timer`, and for good on a 404 — the desktop app bundles its own frontend and can be newer than a pre-v0.33.0 server. Its config file format is documented by the repo-root `timer.yaml.example` (shipped in the server tarballs, attached to each release, and installed as `/usr/share/doc/warmdesk/timer.yaml.example` by the `.deb`/`.rpm`); `TestExampleConfig` keeps it parseable. Optional `project:`/`customer:` (or `WARMDESK_PROJECT`/`WARMDESK_CUSTOMER`) are defaults for `start`; `resolveStart()` lets an explicit command-line value beat a conflicting default (a default customer yields to a board project's own customer, a default project that doesn't fit an explicit `-c` is dropped). The CLI is released standalone for linux/darwin/windows × amd64/arm64 by `release.yml`, in addition to the server tarballs, and the Linux desktop `.deb`/`.rpm` install it as `/usr/bin/warmdesk-timer`: Tauri's `beforeBuildCommand` runs `frontend/scripts/build-timer.mjs`, which compiles it for `TAURI_ENV_ARCH` into `src-tauri/bin/` (gitignored) — so **every Linux Tauri build now needs Go**, including the AppImage (built in the same run); on macOS/Windows the script is a no-op.

### Card timers and timed columns

The timer can run on a board card: `TimeTimer.CardID` / `TimeEntry.CardID` (nullable, `stopTimer` copies it onto the booked entries). `POST /timer/start` accepts `card_id`; `startUserTimer` (`handlers/timer.go`, shared by `StartTimer` and the move hook) takes the card's project and, when no description is sent, `cardTimerDescription` resumes the one the user last booked on that card, else `KEY-n title`. Access is the project's own timer-target rule (`loadTimerTargets`), not a separate card check.

`Column.Timed` (`timed` on create/update; omitting it on update leaves it alone) makes `MoveCard` call `applyTimedColumn` (`handlers/card_timer.go`) for **the mover only**: into a timed column starts (or switches) their timer on the card, timed → timed keeps it running, out to an untimed column stops and books it — and only if their running timer is on this card. It never fails the move: no time tracking (`timeTrackingAvailable` — user flag/admin, and not `app_mode=board`/`ticketsystem`), an unbookable project or an expired contract just skip it. Clients learn about it through the usual `timer.changed` user-hub message.

`GET /projects/:slug/cards/:id/time` (`GetCardTime`, project viewer) returns booked time per user + description and the timers running on the card. Frontend: `BoardCard.vue` has a ▶/■ button beside the card (the tile is a `role="button"` wrapper, so the button sits in `.board-card-wrap`, not inside it) driving `timerStore.start({ cardId })`; `CardDetail.vue`'s *Time* section shows that endpoint plus wall-clock time per column computed client-side from the card history by `columnDurations()` (`utils/cardColumnTime.js`) — calendar time, never booked as time entries.

### Weekly contract hours

`Contract.HoursPerWeek` (`*float64`, 0–168, `validHoursPerWeek` in `handlers/customer.go`) is optional. Usage is counted **server-side** by `contractWeekUsage()` (`handlers/contract_usage.go`): the sum of `minutes` of all users' non-holiday `TimeEntry` rows with that `contract_id` in the ISO week (Monday 00:00 UTC, `isoWeekMonday`) of the given date. `CreateTimeEntry`/`UpdateTimeEntry` return the entry plus a `contract_usage` object (`{contract_id, week_start, booked_minutes, limit_minutes, exceeded}`, omitted when the contract has no hours per week); `GET /time-entries/contract-usage?date=&contract_ids=1,2` serves the same for the week grid, skipping contracts the caller has no customer access to.

Frontend: `timeEntriesApi.create`/`update` (`src/api/timeEntries.js`) hand every response to `stores/contractUsage.js` (`onEntrySaved`), so **every** save path — grid, calendar modal, macros, paste, fill-from-slots — warns without per-call-site code. The store warns on each save while `exceeded`, debouncing a burst into one `ui.warning()` toast per contract. `timeEntriesApi.remove` calls `refresh()`. `TimeTrackingView.vue` loads the counters (`rowContractUsage`) for the ISO week of the grid's Monday (second column with a Sunday week start) and refreshes them on every `loadWeek()`.

### Time overviews (year norm, checks, travel, vacation)

`handlers/time_overview.go` serves four read-only overviews of one user's year plus their settings, all under `/api/v1/time-entries/overview/` and `RequireFeature("time_tracking_enabled")`: `GET /norm`, `/checks`, `/travel`, `/vacation`, and `GET`/`PUT /settings`. Every call takes `?year=` (default: now) and, for admins/`time_tracking_viewer` users, `?user_id=` (a plain user's `user_id` is ignored; `PUT /settings` writes the caller's own settings, admins may pass `?user_id=`). They share one scope (`loadOverviewScope`) so the rules cannot drift apart:

- **Norm day** = Monday–Friday that is not one of the user's own holiday entries (`is_holiday`) — a holiday *entry* is what makes a day free, and a holiday on a weekend costs no norm day. Norm per day = `hours_per_week / 5` (default 40 h → 480 min). "Booked day" = a date with at least one non-holiday entry, so **days are always distinct dates, never summed from rows** (a day with several entries counts once; the report's `total_days` is not the sum of the groups' `days`).
- **Settings** (`models.TimeNormYear`, one row per user+year, `hours_per_week`, `vacation_hours`, `carry_over_hours`): a year without a row inherits `hours_per_week` and `vacation_hours` from the nearest earlier year (else 40 h / 0), but `carry_over_hours` (vacation left over from previous years) is **per year and never inherited**; a `null` clears the year's own value. `GET /vacation` returns `suggested_carry_over_minutes` = the previous year's remaining vacation when that year has a settings row or vacation entries.
- **Categories**: entries count as `sick`, `vacation` or `travel` by project (`models.TimeCategoryProject`, per user); every other entry is worked time, and travel is a *part of* worked time. With no mapping stored the category is guessed from the project name (`guessOverviewCategory`: Ziek/Sick, Vrij/Verlof/Vacation, Reistijd/Travel…); sending a `categories` object to `PUT /settings` replaces the mapping, `{}` returns to guessing.
- **Travel** (`GET /travel`): own time = `projUndecl(entry)` (the project's `UndeclarableMinutes`, never more than the entry), declarable = the rest; kilometres are `TimeEntry.Distance` of **every** non-holiday entry, not only travel — a non-travel entry adds just its distance (`travelAcc.addKm`) to the month, total, direction (usually `no_direction`), customer and route, never its entries, days or minutes, so every table's kilometres add up to the same total. Direction and route come from the description suffix `<route> - Heen|Terug` (`travelDirection`) — descriptions without it land in `no_direction`.
- **Odometer / business vs private km**: `TimeNormYear.OdometerStart`/`OdometerEnd` (km on 1 Jan / 31 Dec, per year, never inherited, partial-save rules as above, entered inline on the Travel tab or in the settings modal). `GET /travel` adds `total_km` (end − start), `business_km` (the km on travel-category entries only; with the checkbox setting `business_km_all_entries` — inherited from the nearest earlier year — `total.distance`, i.e. every non-holiday entry) and `private_km` (total − business, only when both readings exist; may be negative → UI warns) plus `suggested_odometer_start` (previous year's end). Car changes: `TimeNormYear.OdometerChanges` (JSON, `{date, old_end, new_start}`, ordered by date, per year, max 20, sent as `odometer_changes`, `[]` clears); `odometerCars()` splits the year per car, `total_km` is the sum and is nil while any reading is missing, `odometer_cars` is empty without changes.
- **Checks** (`GET /checks`): `overlap`, `duration_mismatch` (start/end vs minutes; `00:00` end = midnight), `time_format`, `no_times` (sick/vacation exempt), `missing_distance` (travel only), `no_contract` (only when the customer has a contract), `weekend_entries`, `day_over_norm`/`day_under_norm` (worked minutes *excluding travel* vs norm), `day_without_entries` (past norm days only), plus `description_variants` per project.
- "To date" figures use the user's timezone for today; entries after today count as `planned`.

**Net booked / net difference**: `normMonthRow`/`normDayRow`/the total carry `net_booked_minutes` = booked − (travel − travel declarable), i.e. booked without the travel projects' own time (`netBooked`), and `net_diff_minutes` = net booked − norm; shown as columns (month and day tables, PDF) and cards. The frontend's `netBooked()`/`netDiff()` (`utils/timeOverviewFormat.js`) compute the same when an older server leaves them out. `buildTravelOverview` calls `buildNormOverview` for the same scope and copies these figures as `travelNet` (`norm_minutes`, `booked_minutes`, `net_booked_minutes`, `net_diff_minutes`) into `net`, every month and every `per_day` row, so the Travel tab and PDF always agree with Norm; the Travel screen shows them only when `net` is present.

**Norm per day**: every `normMonthRow` of `buildNormOverview` carries `days` (`normDayRow`, one per calendar day, filled in the same loops as the month so they always add up; the year `total` has none). `NormPanel.vue` makes a month name a button (only when the server sends `days`) that opens `NormMonthDetail.vue` in place of the month table (prev/next month, *Back to the year*, focus on the month heading and back on the month button). The Travel overview does the same in `TravelPanel.vue` → `TravelMonthDetail.vue`, from `travelMonthRow.PerDay` (JSON `per_day`, not `days`, which is the embedded day count of `travelAcc`): only the days with travel or kilometres, with `customers` and `routes` (travel entries only), always an array so the client can tell a newer server apart. Both detail views share `OverviewMonthNav.vue` (heading + back/prev/next + focus). The Norm PDF adds a page per month (`drawNormMonthPage`) with `?months=1`, set by the *Norm PDF* radio group that `OverviewTab.vue` puts in the default slot of `PdfExportOptionsMenu` (localStorage `timeOverview.pdfNormMonths`). The Travel PDF does the same (`drawTravelMonthPage`, only months with `per_day` rows; routes grouped by `travelDayRoutes` like the screen), with its own choice (`pdfMonthPages.travel`, localStorage `timeOverview.pdfTravelMonths`). The Travel PDF shows the `travelNet` figures as a card row, as columns in the month table and per day on the month pages (whose net totals sum the days shown).

**Overview PDFs**: `GET /overview/norm/pdf` and `/overview/travel/pdf` (`handlers/time_overview_pdf.go`, *PDF* button on those sub-tabs of `OverviewTab.vue`, `pdfExporters`) render `buildNormOverview`/`buildTravelOverview` as landscape A4 PDFs with the grid-PDF helpers (`newLandscapePDF`, `drawGridDocHeader`, `setGridFooter`) via the shared `loadOverviewPDFContext`/`startOverviewPDF`/`drawOverviewTableHeader`; the travel PDF opens with the odometer cards of the Travel tab (`drawOdometerSection`: readings, total, business, private — red plus the `odometer_negative` warning when private is negative), drawn with the same `drawOverviewCards` helper as the Norm PDF's year cards, and its tables break across pages and repeat their header. Their labels come from `overviewPDFTranslations` (`time_overview_pdf_i18n.go`), a copy of the `timeOverview.*` frontend strings in all 12 languages — update it when those keys change (`TestNormPDFTranslationsComplete` checks every field is filled); month and weekday names come from `pdfI18n`. Header labels wrap with `wrapWords`, not gofpdf's `SplitLines`, which measures UTF-8 fonts per byte and breaks words like "Viðmiðsdagar" in the middle. They honour the shared PDF export options: `font`, `lang` and `show_page_numbers` (`setGridFooter(…, showPageNumbers)`, also used by the grid PDF) come from `composables/usePdfExportOptions.js` — module-level refs persisted under the `timeTracking.pdf*` localStorage keys, shared by `TimeTrackingView.vue` and `OverviewTab.vue`'s `components/common/PdfExportOptionsMenu.vue`, so a choice on either tab applies to both. `distance_unit` (`overviewDistanceUnit`, default the requester's `User.DistanceUnit`) only changes labels, never numbers — distances are stored as entered, like in the report and invoices: `lb.forUnit()` fills the `{unit}` placeholder and swaps `Kilometres` for `Miles`. In the frontend, `{unit}` is a parameter of the abbreviated `timeOverview.*` labels, and keys where the unit is a word (often inside a compound) have a `_mi` twin picked by `distanceKey()` (`utils/timeOverviewFormat.js`).

**PDF language `auto`**: every PDF/XLSX export resolves `?lang=` through `pdfLang(c)` (`handlers/pdf_lang.go`) — empty or `auto` (the "Auto (UI language)" export option) becomes the requesting user's `Locale`, then `default_locale`, then `en`. Read `lang` through it in new export handlers; a raw `c.Query("lang")` turns `auto` into English.

The existing report (`GET /time-entries/report` and its PDF/XLSX) also carries the distinct day count: `days` per group, `total_days` overall, a "Days" line under the PDF grand total (`pdfI18n.Days`, all 12 languages) and a "Days" row in the XLSX.

**Settings writes are partial**: `PUT /overview/settings` only touches the keys that are present (`null` clears, a missing key is left alone), so saving just the carry-over does not pin the inherited weekly hours and vacation.

**Frontend**: the *Overview* tab of `TimeTrackingView.vue` (`?tab=overview`) hosts `components/timetracking/overview/` — `OverviewTab.vue` (year selector + sub-tabs, one request per sub-tab, passes `user_id` when an employee is selected), `NormPanel.vue`, `ChecksPanel.vue`, `TravelPanel.vue`, `VacationPanel.vue` (carry-over input with a "use previous year's remainder" button) and `OverviewSettingsModal.vue` (weekly hours, vacation hours, carry-over, project → category mapping; "Reset" sends `categories: {}`). Formatting helpers live in `utils/timeOverviewFormat.js`; strings are under `timeOverview.*` in all 12 language files. The Report tab shows `days` per group and `total_days` in the grand total.

**Seed data**: `backend/cmd/seed/overview.go` (`seedOverviewYear`) books a year for `demo.admin` — Dutch holiday entries, work days, on-site days with a Heen/Terug travel pair and distance, sick days, vacation (also planned after today and last year), settings with a carry-over and an explicit category mapping — plus a few deliberate problems for the checks overview. It is booked on `demo.admin` because `--reset` removes demo users' entries and settings (`tonk` is not reset).

### Customer colors

`Customer.Color` (`backend/models/customer.go`, `gorm:"size:7"`, same convention as `Project.Color`) is optional and editable from three places that must be kept in sync: `CustomersView.vue`/`CustomerDetailView.vue` (regular customers), `AdminView.vue`'s Customers tab and its separate Time Tracking tab (both regular and time-tracking-only customers), and `TimeTrackingView.vue`'s manage-projects modal (time-tracking-only customers only). `assignCustomerColors()` (`frontend/src/utils/calendarColors.js`) resolves the calendar's per-block color: a customer's own `Color` wins; customers without one get the first palette color not already used by another customer (explicit or auto-assigned), falling back to a hash once the 10-color palette is exhausted.

### Customer locations and travel distance auto-fill

`CustomerLocation` (`backend/models/customer_location.go`) is a customer-scoped, one-to-many child model (`Name`, address line 1/2, city, postal code, region, country, phone, contact name/email/phone, `TravelDistance *float64`) with full CRUD (`backend/handlers/customer_location.go`, routes under `/customers/:customerId/locations`, same `requireCustomerAccess`/`canManageCustomer` pattern as `CustomerContact`). Managed from the customer detail view's **Locations** tab. `Name` is the label shown in time-tracking location dropdowns (falls back to address when empty).

`TimeEntry.Distance` predates this feature (see Contract.PricePerKm below) but had no default-value mechanism — `CustomerLocation.TravelDistance` fills that gap: picking a location copies its `travel_distance` into the distance input (which stays a normal editable value from then on) **and** stamps `TimeEntry.LocationID` (`backend/models/time_entry.go`, `*uint` FK to `CustomerLocation`, nullable) so the picked location itself is remembered, not just the number it produced. Before this field existed, the association was frontend-only and silently forgotten on reopen — picking a location, then reopening the same popup, showed "Choose location" again even though the distance had saved correctly.

- **`TimeTrackingView.vue`** (weekly grid): `locationsByCustomer`/`loadLocationsForCustomer` (lazy-loaded per customer, mirrors `contractsByCustomer`) backs a **Location** `<select>` in the add-row form, the edit-row form, and the per-cell distance popup — shown only when the row's customer has a location with `travel_distance` set. `openDistPopup` seeds the popup's select from the entry's own `location_id` on reopen. `rowLocationDistance`/`rowLocationId` (both keyed by `row.key`, session-only) remember the last-picked distance/location for a row so newly created day-cells (`onCellBlur`'s create branch) get both stamped as their default, without needing to reopen the popup each time. `startEditRow` prefers an actual saved `location_id` off one of the row's own entries (survives reload) over the session cache.
- Re-picking a row's location also retroactively fixes entries: `confirmEditRow` (rename/reassign) and the popup's `applyDistPopupLocation`/`syncRowDistance` both push the newly picked distance **and** `location_id` to every *other* entry this week on that row that **already has a non-null `distance`** — days deliberately left blank are never touched.
- **`TimeEntryModal.vue`** (calendar view) has the same **Location** select tied to `form.customer_id`, seeded from `entry.location_id` on open and unconditionally overwriting both `form.distance` and `form.location_id` on pick (no "already has a value" guard — there's no sibling-entry concept in a single-entry modal); changing the customer clears both. `saveCalendarEntry` and the drag-move/resize path (`applyCalendarEntryTimes`) both forward `location_id` in their update payloads.
- **Macro editor** (`TimeTrackingView.vue`'s `macroEditorOpen` modal, see Time macros below) has the same pattern per row: `day1_location_id` (single-day mode) or `day1_location_id`/`day2_location_id` (alternating A/B mode) back a **Location** `<select>` next to each distance input, populated the same way via `macroLocationsForRow`/`loadLocationsForCustomer`. `onMacroLocationChange` copies the picked location's `travel_distance` into the matching `day1_distance`/`day2_distance` field. `applyMacroTemplate` passes both `day1_distance`/`day2_distance` **and** `day1_location_id`/`day2_location_id` through to `upsertMacroCell`, which includes `location_id` in the create/update payload — so macro-applied entries get both `distance` and `location_id` stamped, and each one is then independently editable afterward (location and distance both freely re-editable per-entry via the per-cell popup or the calendar modal, same as any manually-created entry). The location id itself is also saved as part of the macro template (client-side only — `backend/models/time_entry.go`'s `TimeMacroLibrary.Payload` is an opaque JSON blob with no server-side schema), so a saved macro remembers its per-row location across sessions, not just for the current run.
- `backend/handlers/time_entry.go`'s `UpdateTimeEntry`/`CreateTimeEntry` treat an **omitted** `distance`/`location_id` (or `contract_id`/`start_time`/`end_time`) key as an explicit *clear to NULL*, not "leave unchanged" — `ShouldBindJSON` can't distinguish the two for a `*uint`/`*float64`. Every write path in `TimeTrackingView.vue` that updates an existing entry (`onCellBlur`, `confirmEditRow`, `applyDistPopup`/`clearDistPopup`, `restoreCellChange`, `pasteCellDataOne`) must therefore always resend the entry's current `location_id` alongside `distance`, not just the fields it's actually changing, or it silently wipes them. `applyTimePopup`/`clearTimePopup`, `toggleCellHoliday`, `applyStandbyShift`, and the contract-slot auto-fill path are pre-existing exceptions to this rule — they already omit `distance`/`contract_id` entirely on every save (a separate, longstanding gap, not touched here), so they were left as-is rather than adding a `location_id` guard that would only be partially effective.

### Undeclarable time

Time-tracking-only projects (`Project.TimeTrackingOnly = true`) carry an `UndeclarableMinutes int` field (GORM default 0). This represents time that cannot be billed — e.g. a "Travel" project with 45 undeclarable minutes means every entry logs the full time but only `max(0, entry.minutes − 45)` counts as declarable.

- **Per-entry declarable** = `max(0, entry.minutes − project.undeclarable_minutes)` (capped so it never goes negative).
- **Per-group totals** — `TotalMinutes`, `UndeclarableMinutes`, `DeclarableMinutes` are all carried in `timeEntryGroup` (handlers/time_entry.go) and in `TimeEntryReportResponse`.
- **On-screen report** — group headers and entry rows show declarable time; when `group_by=customer` an undeclarable line appears below each customer subtotal and below the grand total.
- **PDF** (`handlers/time_entry_pdf.go`) — same display logic; when `?page_break=customer` each customer gets its own page with the full document header (`drawDocHeader` closure) repeated via `SetHeaderFunc` registered *after* the first page so it fires only on explicit `AddPage()` calls; grand total is omitted in page-per-customer mode.
- **XLSX** (`handlers/time_entry_xlsx.go`) — undeclarable and declarable rows appended after the grand total when `UndeclarableMinutes > 0`.
- **`pdfI18n`** (`handlers/report_pdf.go`) — `Undeclarable` and `Declarable` string fields, populated for all 12 languages.

All PDF and XLSX files are **generated server-side** (Go/excelize for XLSX, Go/gofpdf for PDF) and downloaded as binary. The frontend never builds documents itself.

Binary downloads go through `fetchBinary` (`src/api/client.js`):
- **Browser**: Axios `GET` with `responseType: 'arraybuffer'` — returns `ArrayBuffer`.
- **Tauri**: invokes the `fetch_binary_b64` Rust command (`src-tauri/src/lib.rs`) which fetches via reqwest and returns base64. JavaScript decodes with `atob()`. This bypasses WebKit GTK2's broken `ReadableStream`-backed `Response` body methods (`arrayBuffer()`, `text()`, etc. all throw `TypeError` on Linux).

Saving in Tauri uses `@tauri-apps/plugin-dialog` `save()` + `@tauri-apps/plugin-fs` `writeFile()`. The last-used export directory is persisted in `localStorage` under `warmdesk_last_export_dir`; falls back to `homeDir()` on first use.

---

## Update banner

`useUpdateCheck.js` fetches `https://api.github.com/repos/tonk/warmdesk/releases/latest` on login and every hour thereafter. If the latest tag is semver-greater than `__APP_VERSION__` (set at Vite build time via `git describe`), an `UpdateBanner` appears at the top of the page with a "Download" button that picks the right binary by platform + architecture (`navigator.platform`). The download link only appears in the Tauri desktop app (`window.__TAURI_INTERNALS__`); the web interface shows "View release notes" only.

The CSP in `backend/middleware/security_headers.go` must list `https://api.github.com` in `connect-src` for this to work.

### Testing locally

Inject a fake cache entry in DevTools console, then reload:

```js
sessionStorage.removeItem('update_dismissed')
sessionStorage.setItem('update_check', JSON.stringify({
  tag: 'v99.99.99',
  url: 'https://github.com/tonk/warmdesk/releases/tag/v99.99.99',
  assets: [
    {name: 'WarmDesk-v99.99.99-x86_64.AppImage',  browser_download_url: 'https://github.com/tonk/warmdesk/releases/download/v99.99.99/WarmDesk-v99.99.99-x86_64.AppImage'},
    {name: 'WarmDesk-v99.99.99-universal.dmg',     browser_download_url: 'https://github.com/tonk/warmdesk/releases/download/v99.99.99/WarmDesk-v99.99.99-universal.dmg'},
    {name: 'WarmDesk-v99.99.99-x64-portable.zip',  browser_download_url: 'https://github.com/tonk/warmdesk/releases/download/v99.99.99/WarmDesk-v99.99.99-x64-portable.zip'},
    {name: 'warmdesk-v99.99.99-linux-amd64.tar.gz', browser_download_url: 'https://github.com/tonk/warmdesk/releases/download/v99.99.99/warmdesk-v99.99.99-linux-amd64.tar.gz'}
  ],
  expires: Date.now() + 3600000
}))
location.reload()
```

Both the `update_dismissed` key (which hides the banner) and the `update_check` key (which caches the GitHub API response) live in `sessionStorage` and reset on tab close.

---

## Versioning

As of **v0.13.0**, WarmDesk follows real semver discipline within the `0.MINOR.PATCH` range:

- **PATCH** — bug fixes only. No new features, no additive config/API surface.
- **MINOR** — new backwards-compatible features (new endpoint, new config key with a sane default, new UI capability). Resets PATCH to 0.
- **MAJOR** — reserved for the eventual `1.0.0` stability milestone, or a genuine breaking change before then (removed/renamed config key or API field, a DB change that isn't safely reversible, a changed response shape).

When preparing a release, classify every commit since the last tag as fix / feat / breaking first, then pick the version bump accordingly — don't just increment the last number. See `.claude/commands/release.md` for the full release checklist.

Releases through **v0.12.42** used a flat incrementing counter on the last digit regardless of change type — that range is not semver-accurate, so don't infer change-type history from old tags.

---

## Tests

### Running

```bash
make test             # backend + frontend
make test-backend     # go test ./...
make test-frontend    # vitest run

# Backend — single package or test
cd backend
go test ./...                    # all packages
go test ./services/ -v -run TestMidPosition   # single test by name

# Frontend
cd frontend
npm test              # vitest run
npm run test:watch    # vitest watch mode
```

Test dependencies: `github.com/stretchr/testify` (Go assertions), `vitest` / `@vue/test-utils` / `jsdom` (frontend).

The `testutil` package (`backend/testutil/db.go`) provides `SetupTestDB()` which returns an in-memory SQLite database with all models migrated — use it in tests that need a real database.

Config lives in `frontend/vitest.config.ts`. Component tests use `@vue/test-utils` `mount()`/`shallowMount()`, store tests use `@pinia/testing`. Pure functions are exported for direct testing.

### E2E screenshots (Playwright)

Playwright-driven screenshot specs live in `frontend/e2e/`. They produce the 24 reference PNGs under `screenshots/` used for documentation/README.

```bash
# Full run — seed DB, start servers, capture screenshots, clean up
make screenshots
# or: cd frontend && npm run screenshots

# Run against already-running servers (faster for iteration)
cd frontend && npm run screenshots:dev
```

**Prerequisites:** Go, Node.js, Chrome/Chromium (installed automatically by Playwright). The first full run will install the Playwright browser binary via `npx playwright install chromium`.

The spec (`frontend/e2e/screenshots.spec.js`) logs in via the API (cookie session) as `demo.admin` / `demo1234` and captures each view. Auth state is saved/reused via Playwright `storageState`. Screenshot 24 logs in as `tonk` and captures the undeclarable-time grid alignment.

`screenshots.sh` runs `go run ./cmd/seed --reset` so time-entry dates stay relative to the current week.

**Screenshots 11–12 (chat reactions)** require interaction in the embedded chat panel and are not yet automated — capture manually or run with `DEBUG=pw:api` to verify selectors.

**Adding a new screenshot:** add a new test in `frontend/e2e/screenshots.spec.js` following the existing pattern (create context from `AUTH_FILE`, navigate, wait, screenshot). To update all reference PNGs, run `make screenshots`. For individual updates, point your test at the specific view and use Playwright's `--update-snapshots` if using `toHaveScreenshot` assertions.

---

## Deployment notes

- `deploy/` has ready-made templates for systemd, nginx (with SSL), and Apache. The nginx/Apache configs set `X-Forwarded-Proto` so httpOnly auth and MFA-trust cookies get the `Secure` flag when TLS terminates at the proxy.
- For multi-instance deployments set `redis_url` — this routes WebSocket broadcasts through Redis pub/sub instead of in-process memory.
- First-run with an empty DB: register the first user normally—they receive `admin` automatically; use a direct DB update only to recover if every admin is lost.

### Tauri desktop — known security limitation

This applies **only to the Tauri desktop build**. Browser clients use httpOnly cookies (see Authentication above) and are not affected.

In the desktop app (Tauri), JWT tokens are stored in the WebView's `sessionStorage` because the WebView has no httpOnly cookie jar shared with the Go backend. `sessionStorage` is readable by any JavaScript running in the WebView, so a malicious npm dependency or an XSS in the app itself could exfiltrate the token.

Mitigations already in place:
- CSP (`Content-Security-Policy` in the proxy templates) blocks external script sources.
- `withGlobalTauri: false` in `tauri.conf.json` avoids polluting the global namespace.
- WebSocket connections use a 30-second `ws` ticket (`IssueWSTicket`) instead of the access token in the URL.

**Proper fix (not yet implemented):** move token storage into Rust `tauri::State`, intercept all API requests at the Rust/reqwest layer to inject the `Authorization` header, and never expose the raw token to JavaScript. This requires replacing the Axios-based `api/client.js` Tauri path with `invoke('api_request', …)` calls routed through a custom Rust command — a significant refactor of the HTTP client layer.

### Tauri desktop — WebKit binary download workaround

On Linux, WebKit GTK2 constructs `Response` objects with a `ReadableStream` body (via tauri-plugin-http / reqwest). All body-reading methods on such a `Response` (`arrayBuffer()`, `text()`, `blob()`, `body.getReader()`) throw `TypeError("Type error")` — this affects Axios's fetch adapter regardless of `responseType`.

**Workaround:** `fetchBinary` in `src/api/client.js` detects Tauri and calls `invoke('fetch_binary_b64', { url, headers })`. The `fetch_binary_b64` command in `src-tauri/src/lib.rs` performs the HTTP request using reqwest directly (no WebKit involved), encodes the response bytes as base64, and returns the string to JS. JavaScript decodes with `atob()` — no WebKit HTTP API needed at any point.

---

### Database TLS — strongly advised for remote databases

`db_tls_mode` defaults to `"disable"`. This is acceptable only when the database runs on the same host (Unix socket or loopback). For any remote PostgreSQL or MySQL instance, **set `db_tls_mode: "verify-full"`** (plus `db_tls_ca_cert`) so the connection is encrypted and the server certificate is verified. Without TLS, credentials and query data travel in plaintext.

---

### Horizontal scaling limitations

When running more than one WarmDesk instance behind a load balancer, two subsystems are **in-memory only** and do not share state across instances:

| Subsystem | Limitation | Fix |
|---|---|---|
| **WebSocket broadcasts** | Board/chat updates only reach clients connected to the same instance | Set `redis_url` — broadcasts are routed through Redis pub/sub |
| **Rate limiter** (`middleware/ratelimit.go`) | Login/register/reset attempt counts are per-instance; an attacker can hit multiple instances to bypass the limit | Set `redis_url` — currently no Redis-backed rate limiter is implemented; this is a known gap for multi-instance deployments |

---

## Accessibility

**All frontend changes must be WCAG 2.1 AA compliant.** Check every new or modified UI element against the following before considering it done:

- **Icon-only buttons** — always add `aria-label` (not just `title`)
- **Modals / dialogs** — `role="dialog"`, `aria-modal="true"`, `aria-labelledby` pointing to a heading element (`<h2>`/`<h3>`); Escape closes the dialog; focus moves to the first focusable element on open
- **Inputs** — always paired with a `<label>` (use a `.sr-only` visually-hidden label when space is tight); `placeholder` alone is not a label
- **Color inputs** — need both a `<label>` and an `aria-label`
- **Custom tabs** — `role="tablist"` on the container, `role="tab"` + `aria-selected` + `aria-controls` on each tab, `role="tabpanel"` + `aria-labelledby` on each panel
- **Hover-only visibility** — elements revealed only via `opacity`/`visibility` on a parent hover are invisible to keyboard users; keep the hover CSS but also add a `:focus-visible` or `:focus-within` rule that sets the same visible state (e.g. `.fav-btn:focus-visible { opacity: 1; }`, `.msg-hover-actions:focus-within { opacity: 1; }`)
- **Decorative elements** — add `aria-hidden="true"` to purely visual icons and decorative spans
- **Every interactive element** must have a programmatic accessible name: visible text, `aria-label`, or `aria-labelledby`

Key success criteria: 1.3.1 Info and Relationships, 2.1.1 Keyboard, 2.4.3 Focus Order, 3.3.2 Labels or Instructions, 4.1.2 Name / Role / Value.
