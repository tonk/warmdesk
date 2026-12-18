package middleware

import (
	"net/url"
	"sync/atomic"

	"github.com/gin-gonic/gin"
)

// liveKitConnectSrc holds the http(s) origin of the configured LiveKit server.
// After a failed WebSocket connect livekit-client fetches <origin>/rtc/validate
// to learn why (bad token vs unreachable); `connect-src wss: ws:` does not cover
// that http(s) request, so without it every failure looked like "unreachable".
var liveKitConnectSrc atomic.Value // string

// SetLiveKitURL derives the extra connect-src origin from livekit_url
// (wss://host → https://host, ws://host → http://host). Call it at startup.
func SetLiveKitURL(raw string) {
	liveKitConnectSrc.Store(liveKitOrigin(raw))
}

func liveKitOrigin(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return ""
	}
	switch u.Scheme {
	case "wss", "https":
		return "https://" + u.Host
	case "ws", "http":
		return "http://" + u.Host
	}
	return ""
}

// SecurityHeaders adds a baseline set of security-related response headers.
func SecurityHeaders() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("X-Frame-Options", "SAMEORIGIN")
		c.Header("X-XSS-Protection", "1; mode=block")
		c.Header("Referrer-Policy", "strict-origin-when-cross-origin")
		c.Header("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		connect := "'self' wss: ws: https://api.github.com"
		if lk, _ := liveKitConnectSrc.Load().(string); lk != "" {
			connect += " " + lk
		}
		c.Header("Content-Security-Policy", "default-src 'self'; script-src 'self' 'unsafe-inline' 'unsafe-eval'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob: https:; font-src 'self' data:; connect-src "+connect+"; frame-ancestors 'none'; base-uri 'self'; form-action 'self'; object-src 'none'")
		c.Next()
	}
}
