package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

func TestLiveKitOrigin(t *testing.T) {
	assert.Equal(t, "https://lk.example.nl", liveKitOrigin("wss://lk.example.nl"))
	assert.Equal(t, "https://lk.example.nl:7443", liveKitOrigin("https://lk.example.nl:7443/path"))
	assert.Equal(t, "http://127.0.0.1:7880", liveKitOrigin("ws://127.0.0.1:7880"))
	assert.Equal(t, "", liveKitOrigin(""))
	assert.Equal(t, "", liveKitOrigin("ftp://x"))
	assert.Equal(t, "", liveKitOrigin("not a url"))
}

func TestCSPConnectSrcIncludesLiveKit(t *testing.T) {
	gin.SetMode(gin.TestMode)
	csp := func() string {
		r := gin.New()
		r.Use(SecurityHeaders())
		r.GET("/", func(c *gin.Context) { c.Status(http.StatusOK) })
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
		return w.Header().Get("Content-Security-Policy")
	}
	t.Cleanup(func() { SetLiveKitURL("") })

	SetLiveKitURL("")
	assert.NotContains(t, csp(), "https://lk.example.nl")
	SetLiveKitURL("wss://lk.example.nl")
	got := csp()
	assert.True(t, strings.Contains(got, "connect-src 'self' wss: ws: https://api.github.com https://lk.example.nl;"), got)
}
