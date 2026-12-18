package handlers

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tonk/warmdesk/database"
	"github.com/tonk/warmdesk/models"
	"github.com/tonk/warmdesk/testutil"
)

// New webhooks store only TokenHash (the plaintext Token column is legacy and
// cleared), so the provider handlers must authenticate on the hash.
func TestProviderWebhooksAuthenticateOnTokenHash(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, cleanup := testutil.SetupTestDB()
	prev := database.DB
	database.DB = db
	t.Cleanup(func() { database.DB = prev; cleanup() })

	providers := []struct {
		typ     string
		handler gin.HandlerFunc
	}{
		{"gitea", IncomingGiteaWebhook},
		{"github", IncomingGitHubWebhook},
		{"gitlab", IncomingGitLabWebhook},
	}
	for i, p := range providers {
		token := strings.Repeat(string(rune('a'+i)), 48)
		require.NoError(t, db.Create(&models.ProjectWebhook{
			ProjectID: 1, Name: p.typ, TokenHash: hashWebhookToken(token), Type: p.typ, CreatedByID: 1,
		}).Error)

		r := gin.New()
		r.POST("/hook/:token", p.handler)
		call := func(tok string) *httptest.ResponseRecorder {
			w := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/hook/"+tok, strings.NewReader(`{}`))
			req.Header.Set("Content-Type", "application/json")
			r.ServeHTTP(w, req)
			return w
		}

		t.Run(p.typ+" valid token", func(t *testing.T) {
			w := call(token)
			assert.NotContains(t, w.Body.String(), "invalid token")
		})
		t.Run(p.typ+" wrong token", func(t *testing.T) {
			w := call(strings.Repeat("z", 48))
			assert.Equal(t, http.StatusUnauthorized, w.Code)
			assert.Contains(t, w.Body.String(), "invalid token")
		})
	}
}

// The provider secret is the webhook's URL token (docs/api.md), so a signed
// delivery must verify against it — not against the cleared legacy column.
func TestProviderWebhookSecretIsURLToken(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, cleanup := testutil.SetupTestDB()
	prev := database.DB
	database.DB = db
	t.Cleanup(func() { database.DB = prev; cleanup() })

	ghToken := strings.Repeat("g", 48)
	glToken := strings.Repeat("l", 48)
	require.NoError(t, db.Create(&models.ProjectWebhook{ProjectID: 1, Name: "gh", TokenHash: hashWebhookToken(ghToken), Type: "github", CreatedByID: 1}).Error)
	require.NoError(t, db.Create(&models.ProjectWebhook{ProjectID: 1, Name: "gl", TokenHash: hashWebhookToken(glToken), Type: "gitlab", CreatedByID: 1}).Error)

	r := gin.New()
	r.POST("/gh/:token", IncomingGitHubWebhook)
	r.POST("/gl/:token", IncomingGitLabWebhook)
	post := func(path string, hdr map[string]string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{}`))
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		r.ServeHTTP(w, req)
		return w
	}
	sign := func(secret string) string {
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write([]byte(`{}`))
		return "sha256=" + hex.EncodeToString(mac.Sum(nil))
	}

	w := post("/gh/"+ghToken, map[string]string{"X-Hub-Signature-256": sign(ghToken), "X-GitHub-Event": "ping"})
	assert.NotContains(t, w.Body.String(), "invalid signature")
	assert.Equal(t, http.StatusUnauthorized, post("/gh/"+ghToken, map[string]string{"X-Hub-Signature-256": sign("wrong"), "X-GitHub-Event": "ping"}).Code)

	w = post("/gl/"+glToken, map[string]string{"X-Gitlab-Token": glToken})
	assert.NotContains(t, w.Body.String(), "invalid token")
	assert.Equal(t, http.StatusUnauthorized, post("/gl/"+glToken, map[string]string{"X-Gitlab-Token": "wrong"}).Code)
}
