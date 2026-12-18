package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tonk/warmdesk/config"
	"github.com/tonk/warmdesk/database"
	"github.com/tonk/warmdesk/models"
	"github.com/tonk/warmdesk/testutil"
)

func setupGuestDB(t *testing.T) {
	db, cleanup := testutil.SetupTestDB()
	prev := database.DB
	database.DB = db
	t.Cleanup(func() { database.DB = prev; cleanup() })
}

func guestTestRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/guest/call/:token", GetCallGuestInfo)
	r.POST("/guest/call/:token/join", JoinCallAsGuest)
	return r
}

func seedGuestLink(t *testing.T, token string, expires time.Time, revoked bool, allowChat ...bool) {
	link := models.CallGuestLink{ConversationID: 7, CreatedByID: 1, TokenHash: hashGuestToken(token), ExpiresAt: expires, AllowChat: len(allowChat) > 0 && allowChat[0]}
	if revoked {
		now := time.Now()
		link.RevokedAt = &now
	}
	require.NoError(t, database.DB.Create(&link).Error)
}

func TestSanitizeGuestName(t *testing.T) {
	assert.Equal(t, "Jan de Vries", sanitizeGuestName("  Jan \n de\tVries "))
	assert.Equal(t, "", sanitizeGuestName("\x00\x07"))
	assert.Len(t, []rune(sanitizeGuestName(strings.Repeat("é", 100))), guestNameMaxRunes)
}

func TestJoinCallAsGuest(t *testing.T) {
	setupGuestDB(t)
	livekitCfg = &config.Config{LiveKitURL: "wss://lk.example", LiveKitAPIKey: "key", LiveKitAPISecret: "secret", LiveKitRoomPrefix: "wd"}
	r := guestTestRouter()
	good := strings.Repeat("a", 64)
	expired := strings.Repeat("b", 64)
	revoked := strings.Repeat("c", 64)
	seedGuestLink(t, good, time.Now().Add(time.Hour), false)
	seedGuestLink(t, expired, time.Now().Add(-time.Hour), false)
	seedGuestLink(t, revoked, time.Now().Add(time.Hour), true)

	post := func(token, body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/guest/call/"+token+"/join", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)
		return w
	}

	assert.Equal(t, http.StatusNotFound, post(expired, `{"name":"x"}`).Code)
	assert.Equal(t, http.StatusNotFound, post(revoked, `{"name":"x"}`).Code)
	assert.Equal(t, http.StatusNotFound, post("short", `{"name":"x"}`).Code)
	assert.Equal(t, http.StatusBadRequest, post(good, `{"name":"  "}`).Code)

	w := post(good, `{"name":"Guest Gwen"}`)
	require.Equal(t, http.StatusOK, w.Code)
	body := w.Body.String()
	assert.Contains(t, body, `"room":"wd-conv-7"`)
	assert.Contains(t, body, `"identity":"guest-`)

	// The signed token carries the room, the guest name and no data-publish right.
	var resp struct{ Token string }
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	claims := &livekitClaims{}
	_, err := jwt.ParseWithClaims(resp.Token, claims, func(*jwt.Token) (interface{}, error) { return []byte("secret"), nil })
	require.NoError(t, err)
	assert.Equal(t, "Guest Gwen", claims.Name)
	assert.Equal(t, "wd-conv-7", claims.Video.Room)
	assert.False(t, claims.Video.CanPublishData)
	assert.True(t, claims.Video.CanPublish)
}

func TestJoinCallAsGuestChatPermission(t *testing.T) {
	setupGuestDB(t)
	livekitCfg = &config.Config{LiveKitURL: "wss://lk.example", LiveKitAPIKey: "key", LiveKitAPISecret: "secret"}
	r := guestTestRouter()
	off := strings.Repeat("d", 64)
	on := strings.Repeat("e", 64)
	seedGuestLink(t, off, time.Now().Add(time.Hour), false)
	seedGuestLink(t, on, time.Now().Add(time.Hour), false, true)

	canPublishData := func(token string) (bool, string) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/guest/call/"+token+"/join", strings.NewReader(`{"name":"G"}`))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)
		require.Equal(t, http.StatusOK, w.Code)
		var resp struct {
			Token     string
			AllowChat bool `json:"allow_chat"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		claims := &livekitClaims{}
		_, err := jwt.ParseWithClaims(resp.Token, claims, func(*jwt.Token) (interface{}, error) { return []byte("secret"), nil })
		require.NoError(t, err)
		assert.Equal(t, claims.Video.CanPublishData, resp.AllowChat)
		return claims.Video.CanPublishData, resp.Token
	}
	got, _ := canPublishData(off)
	assert.False(t, got)
	got, _ = canPublishData(on)
	assert.True(t, got)
}

func TestGetCallGuestInfoInvalid(t *testing.T) {
	setupGuestDB(t)
	r := guestTestRouter()
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/guest/call/"+strings.Repeat("z", 64), nil))
	assert.Equal(t, http.StatusNotFound, w.Code)
}
