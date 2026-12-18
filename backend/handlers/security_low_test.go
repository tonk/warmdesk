package handlers

import (
	"crypto/sha256"
	"encoding/hex"
	"github.com/tonk/warmdesk/secrets"
	"net/http"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/pquerna/otp/totp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tonk/warmdesk/database"
	"github.com/tonk/warmdesk/middleware"
	"github.com/tonk/warmdesk/models"
	"github.com/tonk/warmdesk/services"
)

// A TOTP code is accepted once: the same code (also within its 30-second
// window) is refused the second time.
func TestTOTPCodeCannotBeReplayed(t *testing.T) {
	useTestDB(t)
	svc := services.NewAuthService(testJWTSecret)
	secret, _, err := svc.GenerateTOTPSecret("alice", "WarmDesk")
	require.NoError(t, err)
	u := models.User{Username: "alice", Email: "alice@example.com", PasswordHash: "x", TOTPSecret: secret, TOTPEnabled: true}
	require.NoError(t, database.DB.Create(&u).Error)

	code, err := totp.GenerateCode(secret, time.Now())
	require.NoError(t, err)
	assert.True(t, svc.ConsumeTOTP(u.ID, secret, code))
	assert.False(t, svc.ConsumeTOTP(u.ID, secret, code), "replayed code")

	prev, err := totp.GenerateCode(secret, time.Now().Add(-30*time.Second))
	require.NoError(t, err)
	if prev != code {
		assert.False(t, svc.ConsumeTOTP(u.ID, secret, prev), "an older code after a newer one")
	}
	assert.False(t, svc.ConsumeTOTP(u.ID, secret, "000000x"))
}

// Login does not reveal whether an account exists or is deactivated to
// someone without the password.
func TestLoginDoesNotRevealAccounts(t *testing.T) {
	gin.SetMode(gin.TestMode)
	useTestDB(t)
	svc := services.NewAuthService(testJWTSecret)
	h := NewAuthHandler(svc)
	hash, err := svc.HashPassword("Correct-horse-1")
	require.NoError(t, err)
	off := models.User{Username: "gone", Email: "gone@example.com", PasswordHash: hash, IsActive: true}
	require.NoError(t, database.DB.Create(&off).Error)
	require.NoError(t, database.DB.Model(&off).Update("is_active", false).Error)

	login := func(name, pw string) int {
		c, w := ginTestContext(t, http.MethodPost, "/auth/login", `{"login":"`+name+`","password":"`+pw+`"}`)
		h.Login(c)
		return w.Code
	}
	assert.Equal(t, http.StatusUnauthorized, login("nobody", "whatever"))
	assert.Equal(t, http.StatusUnauthorized, login("gone", "wrong"), "deactivated, wrong password: same as unknown")
	assert.Equal(t, http.StatusForbidden, login("gone", "Correct-horse-1"))
}

// Changing the e-mail address needs the current password; other profile
// changes (and re-sending the same address) do not.
func TestEmailChangeNeedsPassword(t *testing.T) {
	gin.SetMode(gin.TestMode)
	useTestDB(t)
	svc := services.NewAuthService(testJWTSecret)
	h := NewAuthHandler(svc)
	hash, err := svc.HashPassword("Correct-horse-1")
	require.NoError(t, err)
	u := models.User{Username: "bob", Email: "bob@example.com", PasswordHash: hash, IsActive: true}
	require.NoError(t, database.DB.Create(&u).Error)

	update := func(body string) int {
		c, w := ginTestContext(t, http.MethodPut, "/auth/me", body)
		c.Set(middleware.ContextUserID, u.ID)
		h.UpdateMe(c)
		return w.Code
	}
	assert.Equal(t, http.StatusOK, update(`{"email":"BOB@example.com","display_name":"Bob"}`))
	assert.Equal(t, http.StatusForbidden, update(`{"email":"evil@example.com"}`))
	assert.Equal(t, http.StatusForbidden, update(`{"email":"evil@example.com","current_password":"nope"}`))
	var got models.User
	database.DB.First(&got, u.ID)
	assert.Equal(t, "bob@example.com", got.Email)

	assert.Equal(t, http.StatusOK, update(`{"email":"new@example.com","current_password":"Correct-horse-1"}`))
	database.DB.First(&got, u.ID)
	assert.Equal(t, "new@example.com", got.Email)
}

// Only the first account of an empty database becomes admin.
func TestFirstUserBecomesAdminOnce(t *testing.T) {
	gin.SetMode(gin.TestMode)
	useTestDB(t)
	h := NewAuthHandler(services.NewAuthService(testJWTSecret))
	register := func(name string) {
		c, w := ginTestContext(t, http.MethodPost, "/auth/register",
			`{"username":"`+name+`","email":"`+name+`@example.com","password":"Correct-horse-1"}`)
		h.Register(c)
		require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	}
	register("first")
	register("second")
	var roles []string
	database.DB.Model(&models.User{}).Order("id").Pluck("global_role", &roles)
	assert.Equal(t, []string{"admin", "user"}, roles)
}

// Adding a file needs more than seeing the owner: a project viewer cannot
// attach to a card, and only a message's author can attach to it.
func TestAttachmentWriteAccess(t *testing.T) {
	useTestDB(t)
	db := database.DB
	owner := models.User{Username: "own", Email: "own@example.com", PasswordHash: "x"}
	viewer := models.User{Username: "view", Email: "view@example.com", PasswordHash: "x"}
	require.NoError(t, db.Create(&owner).Error)
	require.NoError(t, db.Create(&viewer).Error)
	proj := models.Project{Name: "P", Slug: "p", KeyPrefix: "P", CreatedByID: owner.ID}
	require.NoError(t, db.Create(&proj).Error)
	require.NoError(t, db.Create(&models.ProjectMember{ProjectID: proj.ID, UserID: owner.ID, Role: "owner"}).Error)
	require.NoError(t, db.Create(&models.ProjectMember{ProjectID: proj.ID, UserID: viewer.ID, Role: "viewer"}).Error)
	col := models.Column{ProjectID: proj.ID, Name: "Todo"}
	require.NoError(t, db.Create(&col).Error)
	card := models.Card{ProjectID: proj.ID, ColumnID: col.ID, Title: "c", CreatedByID: owner.ID}
	require.NoError(t, db.Create(&card).Error)
	msg := models.ChatMessage{ProjectID: proj.ID, UserID: owner.ID, Body: "hi"}
	require.NoError(t, db.Create(&msg).Error)

	cardAtt := models.Attachment{OwnerType: "card", OwnerID: card.ID}
	msgAtt := models.Attachment{OwnerType: "chat_message", OwnerID: msg.ID}
	assert.NoError(t, checkAttachmentAccess(cardAtt, viewer.ID, "user"), "a viewer can read")
	assert.Error(t, checkAttachmentWrite(cardAtt, viewer.ID, "user"), "but not attach")
	assert.NoError(t, checkAttachmentWrite(cardAtt, owner.ID, "user"))
	assert.NoError(t, checkAttachmentWrite(msgAtt, owner.ID, "user"))
	assert.Error(t, checkAttachmentWrite(msgAtt, viewer.ID, "user"), "someone else's message")
}

// An API key with an expiry stops working once it has passed.
func TestAPIKeyExpiry(t *testing.T) {
	gin.SetMode(gin.TestMode)
	useTestDB(t)
	u := models.User{Username: "k", Email: "k@example.com", PasswordHash: "x", IsActive: true}
	require.NoError(t, database.DB.Create(&u).Error)
	mk := func(raw string, exp *time.Time) {
		sum := sha256.Sum256([]byte(raw))
		require.NoError(t, database.DB.Create(&models.APIKey{UserID: u.ID, Name: raw, KeyHash: hex.EncodeToString(sum[:]), KeyPrefix: raw[:8], ExpiresAt: exp}).Error)
	}
	past, future := time.Now().Add(-time.Minute), time.Now().Add(time.Hour)
	mk("cwk_expired_key", &past)
	mk("cwk_valid_key_1", &future)
	mk("cwk_forever_key", nil)

	auth := func(raw string) bool {
		c, _ := ginTestContext(t, http.MethodGet, "/x", "")
		return middleware.AuthenticateAPIKey(c, raw)
	}
	assert.False(t, auth("cwk_expired_key"))
	assert.True(t, auth("cwk_valid_key_1"))
	assert.True(t, auth("cwk_forever_key"))
}

func TestTruncateRunesKeepsUTF8(t *testing.T) {
	s := truncateRunes("ééééé", 3)
	assert.Equal(t, "ééé", s)
	assert.True(t, utf8.ValidString(s))
}

// With secrets_key set, secret settings are encrypted in the database, read
// back in plain text, and plain values stored earlier are encrypted at start.
func TestSecretSettingsEncrypted(t *testing.T) {
	useTestDB(t)
	t.Cleanup(func() { _ = secrets.Configure("") })
	database.DB.Create(&models.SystemSetting{Key: settingIMAPPassword, Value: "old-plain"})
	require.NoError(t, secrets.Configure(strings.Repeat("s", 32)))

	saveSetting(settingSMTPPassword, "smtp-pw")
	saveSetting(settingDefaultTimezone, "Europe/Amsterdam")
	EncryptStoredSecrets()

	raw := func(key string) string {
		var row models.SystemSetting
		database.DB.Where(map[string]any{"key": key}).First(&row)
		return row.Value
	}
	assert.True(t, secrets.IsEncrypted(raw(settingSMTPPassword)))
	assert.True(t, secrets.IsEncrypted(raw(settingIMAPPassword)))
	assert.Equal(t, "Europe/Amsterdam", raw(settingDefaultTimezone), "other settings stay plain")

	all := loadAllSettings()
	assert.Equal(t, "smtp-pw", all[settingSMTPPassword])
	assert.Equal(t, "old-plain", all[settingIMAPPassword])

	require.NoError(t, secrets.Configure(""))
	assert.Equal(t, "", loadAllSettings()[settingSMTPPassword], "without the key the value reads as empty")
}
