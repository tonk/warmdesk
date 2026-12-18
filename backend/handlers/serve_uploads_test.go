package handlers

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tonk/warmdesk/database"
	"github.com/tonk/warmdesk/models"
	"github.com/tonk/warmdesk/testutil"
)

func TestServeUploads(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, cleanup := testutil.SetupTestDB()
	prev := database.DB
	database.DB = db
	t.Cleanup(func() { database.DB = prev; cleanup() })

	dir := t.TempDir()
	write := func(name, body string) {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644))
	}
	write("avatar.png", "png")
	write("logo.svg", `<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`)
	write("secret.pdf", "attachment")
	write(".hidden", "x")
	require.NoError(t, os.Mkdir(filepath.Join(dir, "sub"), 0o755))
	require.NoError(t, db.Create(&models.Attachment{
		OwnerType: "card", OwnerID: 1, UploaderID: 1, Filename: "secret.pdf", StoredName: "secret.pdf", MimeType: "application/pdf",
	}).Error)

	r := gin.New()
	r.GET("/uploads/*filepath", ServeUploads(dir))
	get := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		return w
	}

	t.Run("serves an avatar with a sandboxing CSP", func(t *testing.T) {
		w := get("/uploads/avatar.png")
		assert.Equal(t, http.StatusOK, w.Code)
		assert.Equal(t, "png", w.Body.String())
		assert.Contains(t, w.Header().Get("Content-Security-Policy"), "sandbox")
	})
	t.Run("svg is sandboxed", func(t *testing.T) {
		w := get("/uploads/logo.svg")
		assert.Equal(t, http.StatusOK, w.Code)
		assert.Equal(t, uploadsCSP, w.Header().Get("Content-Security-Policy"))
	})
	for _, p := range []string{"/uploads/secret.pdf", "/uploads/", "/uploads/sub", "/uploads/sub/", "/uploads/.hidden", "/uploads/../go.mod", "/uploads/missing.png"} {
		t.Run("404 for "+p, func(t *testing.T) {
			assert.Equal(t, http.StatusNotFound, get(p).Code)
		})
	}
}
