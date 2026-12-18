package middleware

import (
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

type rateLimiter struct {
	mu      sync.Mutex
	entries map[string]*rlEntry
	limit   int
	window  time.Duration
}

type rlEntry struct {
	count   int
	resetAt time.Time
}

func newRateLimiter(limit int, window time.Duration) *rateLimiter {
	rl := &rateLimiter{
		entries: make(map[string]*rlEntry),
		limit:   limit,
		window:  window,
	}
	go rl.cleanup()
	return rl
}

func (rl *rateLimiter) allow(key string) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	now := time.Now()
	e, ok := rl.entries[key]
	if !ok || now.After(e.resetAt) {
		rl.entries[key] = &rlEntry{count: 1, resetAt: now.Add(rl.window)}
		return true
	}
	if e.count >= rl.limit {
		return false
	}
	e.count++
	return true
}

// reset clears any recorded attempts for key, so a successful authentication
// isn't penalized by — and doesn't leave the client stuck behind — earlier
// failed attempts within the current window.
func (rl *rateLimiter) reset(key string) {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	delete(rl.entries, key)
}

func (rl *rateLimiter) cleanup() {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	for range ticker.C {
		rl.mu.Lock()
		now := time.Now()
		for k, e := range rl.entries {
			if now.After(e.resetAt) {
				delete(rl.entries, k)
			}
		}
		rl.mu.Unlock()
	}
}

var (
	// 10 attempts per 15 minutes — covers login and MFA verify
	authLimiter = newRateLimiter(10, 15*time.Minute)
	// 5 registrations per hour per IP
	registerLimiter = newRateLimiter(5, time.Hour)
	// 5 password-reset requests per 30 minutes per IP
	resetLimiter = newRateLimiter(5, 30*time.Minute)
	// 200 proxy fetches per 10 minutes — generous for an initial page load with
	// many avatars, but prevents unauthenticated bandwidth abuse.
	mediaProxyLimiter = newRateLimiter(200, 10*time.Minute)
	// 30 guest-call info/join requests per 15 minutes per IP — a guest link is
	// unauthenticated, so token guessing and join spam are throttled.
	guestCallLimiter = newRateLimiter(30, 15*time.Minute)
	// 60 messages per minute per IP — prevents chat/conversation message flooding.
	messageLimiter = newRateLimiter(60, time.Minute)
)

func rateLimit(rl *rateLimiter) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !rl.allow(c.ClientIP()) {
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{"error": "too many requests, please try again later"})
			return
		}
		c.Next()
	}
}

func AuthRateLimit() gin.HandlerFunc { return rateLimit(authLimiter) }

// ClearAuthRateLimit resets the auth rate limit bucket for the requesting IP.
// Call this once a login fully succeeds (correct credentials and, if
// enabled, a correct MFA/passkey factor) so a legitimate user isn't left
// stuck behind their own earlier failed attempts, or blocked on their next
// login, for the rest of the 15-minute window. A brute-force attacker never
// reaches this call, since it only fires after successful authentication.
func ClearAuthRateLimit(c *gin.Context) {
	authLimiter.reset(c.ClientIP())
}

func RegisterRateLimit() gin.HandlerFunc   { return rateLimit(registerLimiter) }
func ResetRateLimit() gin.HandlerFunc      { return rateLimit(resetLimiter) }
func MediaProxyRateLimit() gin.HandlerFunc { return rateLimit(mediaProxyLimiter) }
func MessageRateLimit() gin.HandlerFunc    { return rateLimit(messageLimiter) }
func GuestCallRateLimit() gin.HandlerFunc { return rateLimit(guestCallLimiter) }
