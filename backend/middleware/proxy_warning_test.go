package middleware

import (
	"bytes"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProxyHeaderWarning(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var buf bytes.Buffer
	prevOut, prevFlags := log.Writer(), log.Flags()
	log.SetOutput(&buf)
	log.SetFlags(0)
	t.Cleanup(func() { log.SetOutput(prevOut); log.SetFlags(prevFlags) })

	newEngine := func(trusted []string) *gin.Engine {
		r := gin.New()
		require.NoError(t, r.SetTrustedProxies(trusted))
		r.Use(ProxyHeaderWarning())
		r.GET("/", func(c *gin.Context) { c.Status(http.StatusOK) })
		return r
	}
	call := func(r *gin.Engine, xff string) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = "127.0.0.1:5555"
		if xff != "" {
			req.Header.Set("X-Forwarded-For", xff)
		}
		r.ServeHTTP(httptest.NewRecorder(), req)
	}

	t.Run("no proxy headers: silent", func(t *testing.T) {
		buf.Reset()
		call(newEngine(nil), "")
		assert.Empty(t, buf.String())
	})
	t.Run("trusted proxy: silent", func(t *testing.T) {
		buf.Reset()
		call(newEngine([]string{"127.0.0.1"}), "203.0.113.7")
		assert.Empty(t, buf.String())
	})
	t.Run("untrusted proxy: warns once", func(t *testing.T) {
		buf.Reset()
		r := newEngine(nil)
		call(r, "203.0.113.7")
		call(r, "203.0.113.8")
		assert.Equal(t, 1, strings.Count(buf.String(), "WARNING"))
		assert.Contains(t, buf.String(), "trusted_proxies")
	})
}
