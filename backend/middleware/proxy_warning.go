package middleware

import (
	"log"
	"sync"

	"github.com/gin-gonic/gin"
)

// ProxyHeaderWarning logs a one-time warning when requests arrive with
// X-Forwarded-For / X-Real-IP from a peer that trusted_proxies does not
// cover. Gin then ignores those headers, so ClientIP() is the proxy's own
// address for every user: the per-IP rate limits (login: 10 per 15 minutes)
// become one bucket for the whole instance, and the API-key IP allowlist only
// ever sees the proxy. The deploy/ templates document the setting, but a
// missing value otherwise fails silently.
func ProxyHeaderWarning() gin.HandlerFunc {
	var once sync.Once
	return func(c *gin.Context) {
		if c.GetHeader("X-Forwarded-For") != "" || c.GetHeader("X-Real-IP") != "" {
			if remote := c.RemoteIP(); c.ClientIP() == remote {
				once.Do(func() {
					log.Printf("WARNING: request from %s carries X-Forwarded-For/X-Real-IP, but %s is not in trusted_proxies — "+
						"client IPs are ignored, so rate limits and the IP allowlist see only the proxy. "+
						"Set trusted_proxies (TRUSTED_PROXIES) to the proxy's address.", remote, remote)
				})
			}
		}
		c.Next()
	}
}
