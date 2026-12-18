package handlers

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tonk/warmdesk/config"
	"github.com/tonk/warmdesk/database"
	"github.com/tonk/warmdesk/middleware"
	"github.com/tonk/warmdesk/models"
	"github.com/tonk/warmdesk/services"
)

// Removing a user from a project they alone own would leave the project
// without an owner: that membership is kept and reported.
func TestAdminSetUserProjectsKeepsSoleOwner(t *testing.T) {
	gin.SetMode(gin.TestMode)
	useTestDB(t)
	db := database.DB
	alice := models.User{Username: "alice", Email: "alice@example.com", PasswordHash: "x"}
	bob := models.User{Username: "bob", Email: "bob@example.com", PasswordHash: "x"}
	require.NoError(t, db.Create(&alice).Error)
	require.NoError(t, db.Create(&bob).Error)
	solo := models.Project{Name: "Solo", Slug: "solo", KeyPrefix: "SOL", CreatedByID: alice.ID}
	shared := models.Project{Name: "Shared", Slug: "shared", KeyPrefix: "SHA", CreatedByID: alice.ID}
	member := models.Project{Name: "Member", Slug: "member", KeyPrefix: "MEM", CreatedByID: alice.ID}
	for _, p := range []*models.Project{&solo, &shared, &member} {
		require.NoError(t, db.Create(p).Error)
	}
	require.NoError(t, db.Create(&models.ProjectMember{ProjectID: solo.ID, UserID: alice.ID, Role: "owner"}).Error)
	require.NoError(t, db.Create(&models.ProjectMember{ProjectID: shared.ID, UserID: alice.ID, Role: "owner"}).Error)
	require.NoError(t, db.Create(&models.ProjectMember{ProjectID: shared.ID, UserID: bob.ID, Role: "owner"}).Error)
	require.NoError(t, db.Create(&models.ProjectMember{ProjectID: member.ID, UserID: alice.ID, Role: "member"}).Error)

	c, w := ginTestContext(t, http.MethodPut, "/x", `{"project_ids": []}`)
	c.Params = gin.Params{{Key: "id", Value: itoaUint(alice.ID)}}
	AdminSetUserProjects(c)
	require.Equal(t, http.StatusOK, w.Code)

	var resp struct {
		ProjectIDs    []uint `json:"project_ids"`
		KeptSoleOwner []uint `json:"kept_sole_owner"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, []uint{solo.ID}, resp.KeptSoleOwner)
	assert.Equal(t, []uint{solo.ID}, resp.ProjectIDs, "shared (other owner) and member are removed")
}

func itoaUint(n uint) string {
	b, _ := json.Marshal(n)
	return string(b)
}

// A soft-deleted project still holds its slug and key prefix in the unique
// indexes, so a new project with the same name must get another one.
func TestGenerateSlugSkipsSoftDeleted(t *testing.T) {
	useTestDB(t)
	old := models.Project{Name: "Alpha", Slug: "alpha", KeyPrefix: "ALP", CreatedByID: 1}
	require.NoError(t, database.DB.Create(&old).Error)
	require.NoError(t, database.DB.Delete(&old).Error)

	assert.Equal(t, "alpha-2", services.GenerateSlug("Alpha"))
	assert.Equal(t, "ALP2", services.GenerateKeyPrefix("Alpha"))
}

// Logo URLs are free text: neither the upload branch nor the static-asset
// branch may read a file outside its directory.
func TestResolveLogoBytesStaysInside(t *testing.T) {
	root := t.TempDir()
	uploads := filepath.Join(root, "uploads")
	web := filepath.Join(root, "web")
	require.NoError(t, os.MkdirAll(uploads, 0o755))
	require.NoError(t, os.MkdirAll(web, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(root, "secret.yaml"), []byte("jwt_secret: x"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(uploads, "logo.png"), []byte("png"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(web, "logo.svg"), []byte("<svg/>"), 0o600))

	prevCfg, prevFS := reportCfg, reportWebFS
	reportCfg, reportWebFS = &config.Config{UploadDir: uploads, WebDir: web}, nil
	t.Cleanup(func() { reportCfg, reportWebFS = prevCfg, prevFS })

	_, _, ok := resolveLogoBytes("/uploads/logo.png")
	assert.True(t, ok)
	_, _, ok = resolveLogoBytes("/logo.svg")
	assert.True(t, ok)
	for _, u := range []string{"/uploads/../secret.yaml", "/uploads/sub/../../secret.yaml", "/../secret.yaml", "/web/../../secret.yaml"} {
		_, _, ok := resolveLogoBytes(u)
		assert.False(t, ok, u)
	}

	assert.False(t, isValidAvatarURL("/uploads/../warmdesk.yaml"))
	assert.False(t, isValidAvatarURL("/uploads/.hidden"))
	assert.False(t, isValidAvatarURL("/uploads/sub/file.png"))
	assert.True(t, isValidAvatarURL("/uploads/abc123.png"))
}

// The passkey relying party follows base_url when it is set; without it only
// the request's own host or an allowed origin may be used.
func TestWebAuthnRelyingParty(t *testing.T) {
	gin.SetMode(gin.TestMode)
	prevBase, prevHosts, prevList := configuredBaseURL, allowedOriginHosts, allowedOriginsList
	t.Cleanup(func() { configuredBaseURL, allowedOriginHosts, allowedOriginsList = prevBase, prevHosts, prevList })
	SetAllowedOrigins("https://app.example.com")

	ctx := func(host, origin string) *gin.Context {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
		c.Request.Host = host
		if origin != "" {
			c.Request.Header.Set("Origin", origin)
		}
		return c
	}

	configuredBaseURL = "https://desk.example.com"
	w, err := webAuthnFromRequest(ctx("evil.example", "https://evil.example"))
	require.NoError(t, err)
	assert.Equal(t, "desk.example.com", w.Config.RPID, "base_url decides, not the Origin header")
	assert.Contains(t, w.Config.RPOrigins, "https://desk.example.com")
	assert.NotContains(t, w.Config.RPOrigins, "https://evil.example")

	configuredBaseURL = ""
	w, err = webAuthnFromRequest(ctx("desk.example.com", "https://desk.example.com"))
	require.NoError(t, err)
	assert.Equal(t, "desk.example.com", w.Config.RPID)
	_, err = webAuthnFromRequest(ctx("desk.example.com", "https://app.example.com"))
	assert.NoError(t, err, "an allowed origin")
	_, err = webAuthnFromRequest(ctx("desk.example.com", "https://evil.example"))
	assert.ErrorIs(t, err, errUntrustedOrigin)
}

// Git webhooks get a signing secret of their own. With it a valid signature
// is required; hooks created before (no secret) keep accepting unsigned
// requests, and regenerating gives them a secret.
func TestGitWebhookSecret(t *testing.T) {
	gin.SetMode(gin.TestMode)
	useTestDB(t)
	db := database.DB
	owner := models.User{Username: "owner", Email: "o@example.com", PasswordHash: "x", GlobalRole: "admin"}
	require.NoError(t, db.Create(&owner).Error)
	proj := models.Project{Name: "Hooks", Slug: "hooks", KeyPrefix: "HOO", CreatedByID: owner.ID}
	require.NoError(t, db.Create(&proj).Error)

	create := func(typ string) map[string]any {
		c, w := ginTestContext(t, http.MethodPost, "/x", `{"name":"h","type":"`+typ+`"}`)
		c.Params = gin.Params{{Key: "projectSlug", Value: "hooks"}}
		c.Set(middleware.ContextUserID, owner.ID)
		c.Set(middleware.ContextGlobalRole, "admin")
		CreateWebhook(c)
		require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
		var out map[string]any
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &out))
		return out
	}
	assert.NotContains(t, create("generic"), "secret", "generic webhooks are not signed")

	gh := create("github")
	token, secret := gh["token"].(string), gh["secret"].(string)
	require.NotEmpty(t, secret)
	assert.NotEqual(t, token, secret)
	assert.Equal(t, true, gh["signature_required"])

	sign := func(key, body string) string {
		m := hmac.New(sha256.New, []byte(key))
		m.Write([]byte(body))
		return "sha256=" + hex.EncodeToString(m.Sum(nil))
	}
	r := gin.New()
	r.POST("/gh/:token", IncomingGitHubWebhook)
	r.POST("/gl/:token", IncomingGitLabWebhook)
	post := func(path, header, value string) int {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{}`))
		req.Header.Set("Content-Type", "application/json")
		if header != "" {
			req.Header.Set(header, value)
		}
		r.ServeHTTP(w, req)
		return w.Code
	}
	assert.Equal(t, http.StatusUnauthorized, post("/gh/"+token, "", ""), "unsigned")
	assert.Equal(t, http.StatusUnauthorized, post("/gh/"+token, "X-Hub-Signature-256", sign(token, "{}")), "signed with the URL token")
	assert.NotEqual(t, http.StatusUnauthorized, post("/gh/"+token, "X-Hub-Signature-256", sign(secret, "{}")))

	gl := create("gitlab")
	glToken, glSecret := gl["token"].(string), gl["secret"].(string)
	assert.Equal(t, http.StatusUnauthorized, post("/gl/"+glToken, "", ""))
	assert.Equal(t, http.StatusUnauthorized, post("/gl/"+glToken, "X-Gitlab-Token", glToken))
	assert.NotEqual(t, http.StatusUnauthorized, post("/gl/"+glToken, "X-Gitlab-Token", glSecret))

	// A hook from before secrets existed keeps working unsigned.
	legacyToken := strings.Repeat("c", 64)
	require.NoError(t, db.Create(&models.ProjectWebhook{ProjectID: proj.ID, Name: "old", TokenHash: hashWebhookToken(legacyToken), Type: "github", CreatedByID: owner.ID}).Error)
	assert.NotEqual(t, http.StatusUnauthorized, post("/gh/"+legacyToken, "", ""))

	var hooks []models.ProjectWebhook
	require.NoError(t, db.Where("project_id = ?", proj.ID).Order("id").Find(&hooks).Error)
	assert.False(t, hooks[0].SignatureRequired)
	assert.True(t, hooks[1].SignatureRequired)
}
