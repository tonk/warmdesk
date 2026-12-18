package config

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestDefaults(t *testing.T) {
	cfg := defaults()

	assert.Equal(t, "8080", cfg.Port)
	assert.Equal(t, "sqlite", cfg.DBDriver)
	assert.Equal(t, "./warmdesk.db", cfg.DBDSN)
	assert.Equal(t, "change-me-in-production", cfg.JWTSecret)
	assert.Equal(t, "http://localhost:5173", cfg.AllowedOrigins)
	assert.Equal(t, "", cfg.WebDir)
	assert.Equal(t, "release", cfg.GinMode)
	assert.Equal(t, "en", cfg.DefaultLocale)
	assert.Equal(t, true, cfg.APILog)
	assert.Equal(t, "./uploads", cfg.UploadDir)
	assert.Equal(t, int64(25), cfg.MaxUploadMB)
	assert.Equal(t, "", cfg.RedisURL)
	assert.Equal(t, "", cfg.DBLog)
	assert.Equal(t, "", cfg.BaseURL)
	assert.Equal(t, "", cfg.LiveKitURL)
	assert.Equal(t, "", cfg.LiveKitAPIKey)
	assert.Equal(t, "", cfg.LiveKitAPISecret)
	assert.Equal(t, "", cfg.LiveKitRoomPrefix)
	assert.Equal(t, "", cfg.TrustedProxies)

	assert.Equal(t, 587, cfg.SMTP.Port)
	assert.Equal(t, "", cfg.SMTP.Host)
	assert.Equal(t, "", cfg.SMTP.From)
	assert.Equal(t, "", cfg.SMTP.Username)
	assert.Equal(t, "", cfg.SMTP.Password)
	assert.Equal(t, false, cfg.SMTP.UseTLS)

	assert.Equal(t, "", cfg.DBTLSMode)
	assert.Equal(t, "", cfg.DBTLSCACert)
	assert.Equal(t, "", cfg.DBTLSCert)
	assert.Equal(t, "", cfg.DBTLSKey)
	assert.Equal(t, "", cfg.TLSCert)
	assert.Equal(t, "", cfg.TLSKey)
}

// A config file that cannot be parsed is an error, never a silent fallback
// to the defaults (which would drop TLS, trusted_proxies, the database DSN…).
func TestLoadFileParseError(t *testing.T) {
	dir := t.TempDir()
	bad := dir + "/bad.yaml"
	if err := os.WriteFile(bad, []byte("port: 9000\ntls_cert: [unclosed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := defaults()
	err := loadFile(cfg, bad)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "cannot parse")

	good := dir + "/good.yaml"
	if err := os.WriteFile(good, []byte("port: \"9000\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg = defaults()
	assert.NoError(t, loadFile(cfg, good))
	assert.Equal(t, "9000", cfg.Port)

	assert.Error(t, loadFile(defaults(), dir+"/missing.yaml"), "an explicitly named file must exist")
}
