package handlers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tonk/warmdesk/database"
	"github.com/tonk/warmdesk/middleware"
	"github.com/tonk/warmdesk/models"
	"github.com/tonk/warmdesk/services"
	"github.com/tonk/warmdesk/testutil"
)

func useTestDB(t *testing.T) {
	t.Helper()
	db, cleanup := testutil.SetupTestDB()
	prev := database.DB
	database.DB = db
	t.Cleanup(func() { database.DB = prev; cleanup() })
}

// Without base_url, the reset link may only use a Host that the operator
// configured (allowed_origins) or a loopback name: the Host header is chosen
// by whoever sends the request.
func TestTrustedBaseURL(t *testing.T) {
	gin.SetMode(gin.TestMode)
	prevBase, prevHosts := configuredBaseURL, allowedOriginHosts
	t.Cleanup(func() { configuredBaseURL, allowedOriginHosts = prevBase, prevHosts })

	ctx := func(host string) *gin.Context {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
		c.Request.Host = host
		return c
	}

	configuredBaseURL = ""
	SetAllowedOrigins("https://desk.example.com, http://localhost:5173")

	for host, want := range map[string]string{
		"desk.example.com": "http://desk.example.com",
		"DESK.example.com": "http://DESK.example.com",
		"localhost:8080":   "http://localhost:8080",
		"127.0.0.1:8080":   "http://127.0.0.1:8080",
		"[::1]:8080":       "http://[::1]:8080",
	} {
		got, ok := trustedBaseURL(ctx(host))
		assert.True(t, ok, host)
		assert.Equal(t, want, got, host)
	}
	for _, host := range []string{"evil.example", "desk.example.com.evil.example", "localhost.evil.example", ""} {
		_, ok := trustedBaseURL(ctx(host))
		assert.False(t, ok, host)
	}

	configuredBaseURL = "https://desk.example.com/"
	got, ok := trustedBaseURL(ctx("evil.example"))
	assert.True(t, ok)
	assert.Equal(t, "https://desk.example.com", got, "base_url wins over the Host header")
}

// A reset request whose Host cannot be trusted creates no token and sends no
// mail, but still answers 200 like every other reset request.
func TestForgotPasswordUntrustedHost(t *testing.T) {
	gin.SetMode(gin.TestMode)
	useTestDB(t)
	prevBase, prevHosts := configuredBaseURL, allowedOriginHosts
	t.Cleanup(func() { configuredBaseURL, allowedOriginHosts = prevBase, prevHosts })
	configuredBaseURL = ""
	SetAllowedOrigins("https://desk.example.com")

	user := models.User{Username: "bob", Email: "bob@example.com", PasswordHash: "x", IsActive: true}
	require.NoError(t, database.DB.Create(&user).Error)

	req := httptest.NewRequest(http.MethodPost, "/auth/forgot-password", strings.NewReader(`{"email":"bob@example.com"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Host = "evil.example"
	c, w := newAuthTestContext(req)
	NewAuthHandler(services.NewAuthService(testJWTSecret)).ForgotPassword(c)

	assert.Equal(t, http.StatusOK, w.Code)
	var got models.User
	require.NoError(t, database.DB.First(&got, user.ID).Error)
	assert.Empty(t, got.PasswordResetToken, "no reset token may be created for an untrusted Host")
}

// The settings endpoint needs no login, so it must not hand out the
// company's bank details, VAT/CoC numbers or address.
func TestPublicSettingsOmitCompanyDetails(t *testing.T) {
	gin.SetMode(gin.TestMode)
	useTestDB(t)
	for k, v := range map[string]string{
		settingCompanyName: "ACME", settingCompanyIBAN: "NL91ABNA0417164300", settingCompanyBIC: "ABNANL2A",
		settingCompanyVATNumber: "NL001", settingCompanyCOCNumber: "123", settingCompanyAddress: "Street 1",
	} {
		saveSetting(k, v)
	}
	c, w := ginTestContext(t, http.MethodGet, "/system/settings", "")
	GetSystemSettings(c)
	require.Equal(t, http.StatusOK, w.Code)

	var body map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	assert.Equal(t, "ACME", body["company_name"], "the login page still gets the company name")
	for _, k := range []string{"company_iban", "company_bic", "company_vat_number", "company_coc_number",
		"company_address", "company_city", "company_postal_code", "company_country",
		"company_payment_terms", "invoice_number_prefix", "default_vat_rate", "invoice_vat_exempt"} {
		assert.NotContains(t, body, k)
	}
	assert.NotContains(t, w.Body.String(), "NL91ABNA0417164300")
}

// With "MFA required" on, a session of a user without TOTP can only reach
// the setup routes until TOTP is enabled, and TOTP cannot be switched off.
func TestMFARequiredIsEnforced(t *testing.T) {
	gin.SetMode(gin.TestMode)
	useTestDB(t)
	t.Cleanup(middleware.InvalidateMFARequiredCache)

	authSvc := services.NewAuthService(testJWTSecret)
	h := NewAuthHandler(authSvc)
	hash, err := authSvc.HashPassword("Passw0rd!long")
	require.NoError(t, err)

	plain := models.User{Username: "plain", Email: "plain@example.com", PasswordHash: hash, GlobalRole: "user", IsActive: true}
	withTOTP := models.User{Username: "totp", Email: "totp@example.com", PasswordHash: hash, GlobalRole: "user", IsActive: true, TOTPEnabled: true}
	require.NoError(t, database.DB.Create(&plain).Error)
	require.NoError(t, database.DB.Create(&withTOTP).Error)

	r := gin.New()
	g := r.Group("/api/v1")
	g.Use(middleware.Auth(authSvc))
	g.GET("/auth/me", h.Me)
	g.GET("/auth/mfa/setup", h.MFASetup)
	g.POST("/auth/mfa/disable", h.MFADisable)
	g.GET("/projects", func(c *gin.Context) { c.Status(http.StatusOK) })

	call := func(u models.User, method, path, body string) *httptest.ResponseRecorder {
		tokens, err := h.issueTokens(u)
		require.NoError(t, err)
		req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+tokens.AccessToken)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}
	setRequired := func(on bool) {
		v := "false"
		if on {
			v = "true"
		}
		saveSetting(settingMFARequired, v)
		middleware.InvalidateMFARequiredCache()
	}

	setRequired(false)
	assert.Equal(t, http.StatusOK, call(plain, http.MethodGet, "/api/v1/projects", "").Code, "not required: no gate")

	setRequired(true)
	w := call(plain, http.MethodGet, "/api/v1/projects", "")
	assert.Equal(t, http.StatusForbidden, w.Code)
	assert.Contains(t, w.Body.String(), `"code":"mfa_setup_required"`)

	w = call(plain, http.MethodGet, "/api/v1/auth/me", "")
	require.Equal(t, http.StatusOK, w.Code, "the setup flow can still read the user")
	assert.Contains(t, w.Body.String(), `"mfa_setup_required":true`)
	assert.Equal(t, http.StatusOK, call(plain, http.MethodGet, "/api/v1/auth/mfa/setup", "").Code)

	assert.Equal(t, http.StatusOK, call(withTOTP, http.MethodGet, "/api/v1/projects", "").Code)
	w = call(withTOTP, http.MethodGet, "/api/v1/auth/me", "")
	assert.NotContains(t, w.Body.String(), "mfa_setup_required")

	w = call(withTOTP, http.MethodPost, "/api/v1/auth/mfa/disable", `{"password":"Passw0rd!long"}`)
	assert.Equal(t, http.StatusForbidden, w.Code)
	assert.Contains(t, w.Body.String(), "mfa_required_by_admin")
	var still models.User
	require.NoError(t, database.DB.First(&still, withTOTP.ID).Error)
	assert.True(t, still.TOTPEnabled)

	assert.True(t, middleware.MFAEnrollmentMissing(plain.ID), "WebSocket handlers use the same check")
	assert.False(t, middleware.MFAEnrollmentMissing(withTOTP.ID))
}

func TestWebhookBodyLimit(t *testing.T) {
	gin.SetMode(gin.TestMode)
	read := func(n int) (*httptest.ResponseRecorder, bool) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(make([]byte, n)))
		_, ok := readWebhookBody(c)
		return w, ok
	}
	_, ok := read(1024)
	assert.True(t, ok)
	_, ok = read(maxWebhookBodyBytes)
	assert.True(t, ok)
	w, ok := read(maxWebhookBodyBytes + 1)
	assert.False(t, ok)
	assert.Equal(t, http.StatusRequestEntityTooLarge, w.Code)
}
