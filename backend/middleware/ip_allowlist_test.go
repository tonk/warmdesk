package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tonk/warmdesk/database"
	"github.com/tonk/warmdesk/models"
	"github.com/tonk/warmdesk/testutil"
)

func TestIPAllowlist(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, cleanup := testutil.SetupTestDB()
	prev := database.DB
	database.DB = db
	t.Cleanup(func() { database.DB = prev; cleanup() })

	r := gin.New()
	r.Use(IPAllowlist())
	r.GET("/x", func(c *gin.Context) { c.Status(http.StatusOK) })

	call := func(remote string, hdr map[string]string) int {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/x", nil)
		req.RemoteAddr = remote + ":1234"
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		r.ServeHTTP(w, req)
		return w.Code
	}
	xKey := map[string]string{"X-API-Key": "k"}
	authKey := map[string]string{"Authorization": "ApiKey k"}

	t.Run("no setting allows API keys", func(t *testing.T) {
		assert.Equal(t, http.StatusOK, call("203.0.113.9", xKey))
	})

	require.NoError(t, db.Create(&models.SystemSetting{Key: "allowed_ips", Value: "10.0.0.0/8"}).Error)

	t.Run("listed IP with X-API-Key", func(t *testing.T) {
		assert.Equal(t, http.StatusOK, call("10.1.2.3", xKey))
	})
	t.Run("unlisted IP with X-API-Key", func(t *testing.T) {
		assert.Equal(t, http.StatusForbidden, call("203.0.113.9", xKey))
	})
	t.Run("unlisted IP with Authorization ApiKey", func(t *testing.T) {
		assert.Equal(t, http.StatusForbidden, call("203.0.113.9", authKey))
	})
	t.Run("non-API-key requests are not restricted", func(t *testing.T) {
		assert.Equal(t, http.StatusOK, call("203.0.113.9", map[string]string{"Authorization": "Bearer x"}))
	})

	t.Run("database error fails closed", func(t *testing.T) {
		sqlDB, err := db.DB()
		require.NoError(t, err)
		require.NoError(t, sqlDB.Close())
		assert.Equal(t, http.StatusServiceUnavailable, call("10.1.2.3", xKey))
		assert.Equal(t, http.StatusOK, call("203.0.113.9", nil))
	})
}
