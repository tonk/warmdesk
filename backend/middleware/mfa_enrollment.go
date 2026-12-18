package middleware

import (
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/tonk/warmdesk/database"
	"github.com/tonk/warmdesk/models"
	"gorm.io/gorm"
)

// MFARequiredFn reports whether the admin requires MFA for every user (the
// mfa_required system setting). The handlers package wires it up; nil means
// "not required".
var MFARequiredFn func() bool

// mfaRequiredTTL is how long the setting is cached: it is consulted on every
// authenticated request. Saving the setting through the admin API clears the
// cache at once; other instances pick the change up within the TTL.
const mfaRequiredTTL = 15 * time.Second

var mfaRequiredCache struct {
	sync.Mutex
	val bool
	at  time.Time
}

func mfaRequired() bool {
	if MFARequiredFn == nil {
		return false
	}
	mfaRequiredCache.Lock()
	defer mfaRequiredCache.Unlock()
	if mfaRequiredCache.at.IsZero() || time.Since(mfaRequiredCache.at) > mfaRequiredTTL {
		mfaRequiredCache.val = MFARequiredFn()
		mfaRequiredCache.at = time.Now()
	}
	return mfaRequiredCache.val
}

// InvalidateMFARequiredCache makes the next request read mfa_required again.
func InvalidateMFARequiredCache() {
	mfaRequiredCache.Lock()
	mfaRequiredCache.at = time.Time{}
	mfaRequiredCache.Unlock()
}

// MFAEnrollmentMissing reports whether MFA is required and the user has not
// set up an authenticator app (TOTP) yet. A database error other than "not
// found" counts as missing, so a failing lookup never lets a session through.
func MFAEnrollmentMissing(userID uint) bool {
	if !mfaRequired() {
		return false
	}
	var u models.User
	err := database.DB.Select("id", "totp_enabled").First(&u, userID).Error
	if err != nil {
		return !errors.Is(err, gorm.ErrRecordNotFound)
	}
	return !u.TOTPEnabled
}

// mfaSetupRoutes are what a session without the required MFA may still call:
// read its own user, change its password, and set up TOTP.
var mfaSetupRoutes = map[string]bool{
	"GET /api/v1/auth/me":          true,
	"PUT /api/v1/auth/me/password": true,
	"GET /api/v1/auth/mfa/setup":   true,
	"POST /api/v1/auth/mfa/enable": true,
}

// mfaGate stops a password/passkey session (cookie or Bearer token) of a user
// who still has to set up the required MFA: such a session can only reach the
// setup routes. Answers 403 with code "mfa_setup_required" and returns false
// when it blocked the request. API keys are not affected.
func mfaGate(c *gin.Context, userID uint) bool {
	if mfaSetupRoutes[c.Request.Method+" "+c.FullPath()] || !MFAEnrollmentMissing(userID) {
		return true
	}
	c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
		"error": "set up two-factor authentication first",
		"code":  "mfa_setup_required",
	})
	return false
}
