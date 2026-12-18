package middleware

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/tonk/warmdesk/database"
	"github.com/tonk/warmdesk/services"
	"sync/atomic"
)

const (
	ContextUserID     = "user_id"
	ContextUsername   = "username"
	ContextGlobalRole = "global_role"
)

// Global role constants — canonical list; use these instead of bare string literals.
const (
	RoleAdmin    = "admin"
	RoleUser     = "user"
	RoleViewer   = "viewer"
	RoleMetrics  = "metrics"
	RoleBackup   = "backup"
	RoleAPIDocs  = "apidocs"
	RoleCustomer = "customer"
)

func Auth(authSvc *services.AuthService) gin.HandlerFunc {
	apiKeyAuth := APIKeyAuth()
	return func(c *gin.Context) {
		// 1. httpOnly cookie — browser clients
		if cookieToken, err := c.Cookie("access_token"); err == nil && cookieToken != "" {
			claims, err := authSvc.ValidateToken(cookieToken)
			if err != nil {
				c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": err.Error()})
				return
			}
			c.Set(ContextUserID, claims.UserID)
			c.Set(ContextUsername, claims.Username)
			c.Set(ContextGlobalRole, claims.GlobalRole)
			if !mfaGate(c, claims.UserID) {
				return
			}
			c.Next()
			return
		}

		// 2. Authorization: Bearer header (API / Tauri clients)
		header := c.GetHeader("Authorization")
		if strings.HasPrefix(header, "Bearer ") {
			tokenStr := strings.TrimPrefix(header, "Bearer ")
			claims, err := authSvc.ValidateToken(tokenStr)
			if err != nil {
				c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": err.Error()})
				return
			}
			c.Set(ContextUserID, claims.UserID)
			c.Set(ContextUsername, claims.Username)
			c.Set(ContextGlobalRole, claims.GlobalRole)
			if !mfaGate(c, claims.UserID) {
				return
			}
			c.Next()
			return
		}

		// 3. X-API-Key header (CI/CD ticket API)
		if c.GetHeader("X-API-Key") != "" {
			apiKeyAuth(c)
			return
		}

		// 4. Authorization: ApiKey <key> — for scrapers/tools that set the
		// Authorization header but cannot send arbitrary headers (e.g. Prometheus).
		if strings.HasPrefix(header, "ApiKey ") {
			raw := strings.TrimPrefix(header, "ApiKey ")
			if AuthenticateAPIKey(c, raw) {
				c.Next()
			}
			return
		}

		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "missing token"})
	}
}

func AdminOnly() gin.HandlerFunc {
	return func(c *gin.Context) {
		role, _ := c.Get(ContextGlobalRole)
		if role != "admin" {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "admin only"})
			return
		}
		c.Next()
	}
}

var metricsDeniedAt atomic.Int64

// MetricsAuth allows admin and metrics roles (read-only Prometheus scraper accounts).
func MetricsAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		role, _ := c.Get(ContextGlobalRole)
		if role != "admin" && role != "metrics" {
			// Record the refusal at most once a minute: any logged-in user
			// can call this endpoint, and two setting writes per request
			// would let them load the database at will.
			now := time.Now()
			if last := metricsDeniedAt.Load(); now.Unix()-last >= 60 && metricsDeniedAt.CompareAndSwap(last, now.Unix()) {
				database.SaveSetting("metrics_last_access", now.UTC().Format(time.RFC3339))
				database.SaveSetting("metrics_last_access_success", "false")
			}
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "forbidden"})
			return
		}
		c.Next()
	}
}

// BackupAuth allows admin and backup roles (automated backup accounts).
func BackupAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		role, _ := c.Get(ContextGlobalRole)
		if role != "admin" && role != "backup" {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "forbidden"})
			return
		}
		c.Next()
	}
}

// SwaggerLoginRedirect sends an anonymous browser request for the Swagger UI to
// the login page instead of a bare JSON 401. Use it before Auth.
func SwaggerLoginRedirect() gin.HandlerFunc {
	return func(c *gin.Context) {
		_, cookieErr := c.Cookie("access_token")
		hasCreds := cookieErr == nil || c.GetHeader("Authorization") != "" || c.GetHeader("X-API-Key") != ""
		if !hasCreds && strings.Contains(c.GetHeader("Accept"), "text/html") {
			c.Redirect(http.StatusFound, "/login")
			c.Abort()
			return
		}
		c.Next()
	}
}

// SwaggerAuth allows only admins and the dedicated "apidocs" role to open the
// Swagger UI. It must run after Auth (which itself calls c.Next()).
func SwaggerAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		role, _ := c.Get(ContextGlobalRole)
		if role != RoleAdmin && role != RoleAPIDocs {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "forbidden"})
			return
		}
		c.Next()
	}
}

// BlockCustomerRole returns 403 for users with the "customer" global role.
// Apply to route groups that customer-portal users must not access
// (boards, chat, time tracking, etc.). Ticket read/comment routes are exempt.
func BlockCustomerRole() gin.HandlerFunc {
	return func(c *gin.Context) {
		role, _ := c.Get(ContextGlobalRole)
		if role == "customer" {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "forbidden"})
			return
		}
		c.Next()
	}
}

func GetUserID(c *gin.Context) uint {
	v, _ := c.Get(ContextUserID)
	id, _ := v.(uint)
	return id
}

func GetGlobalRole(c *gin.Context) string {
	v, _ := c.Get(ContextGlobalRole)
	role, _ := v.(string)
	return role
}

func GetUsername(c *gin.Context) string {
	v, _ := c.Get(ContextUsername)
	username, _ := v.(string)
	return username
}
