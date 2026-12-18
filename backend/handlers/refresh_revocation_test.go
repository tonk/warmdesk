package handlers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tonk/warmdesk/database"
	"github.com/tonk/warmdesk/middleware"
	"github.com/tonk/warmdesk/models"
	"github.com/tonk/warmdesk/services"
	"github.com/tonk/warmdesk/testutil"
)

// A refresh token must stop working once the password is changed or reset,
// or the account is deactivated — otherwise a stolen token slides forward
// forever, since every refresh hands out a new 7-day token.
func TestRefreshTokenRevocation(t *testing.T) {
	db, cleanup := testutil.SetupTestDB()
	prev := database.DB
	database.DB = db
	t.Cleanup(func() { database.DB = prev; cleanup() })

	authSvc := services.NewAuthService(testJWTSecret)
	h := NewAuthHandler(authSvc)

	hash, err := authSvc.HashPassword("OldPassw0rd!x")
	require.NoError(t, err)
	user := models.User{Username: "alice", Email: "alice@example.com", PasswordHash: hash, GlobalRole: "user"}
	require.NoError(t, db.Create(&user).Error)

	issue := func() string {
		var u models.User
		require.NoError(t, db.First(&u, user.ID).Error)
		tokens, err := h.issueTokens(u)
		require.NoError(t, err)
		return tokens.RefreshToken
	}
	refresh := func(token string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/auth/refresh", nil)
		req.AddCookie(&http.Cookie{Name: "refresh_token", Value: token})
		c, rec := newAuthTestContext(req)
		h.Refresh(c)
		return rec
	}

	t.Run("valid token refreshes", func(t *testing.T) {
		assert.Equal(t, http.StatusOK, refresh(issue()).Code)
	})

	t.Run("legacy token without version still works", func(t *testing.T) {
		legacy, err := authSvc.IssueRefreshToken(user.ID, user.Username, user.GlobalRole)
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, refresh(legacy).Code)
	})

	t.Run("password change revokes other sessions but not this one", func(t *testing.T) {
		other := issue()
		body, _ := json.Marshal(map[string]string{"current_password": "OldPassw0rd!x", "new_password": "NewPassw0rd!y"})
		req := httptest.NewRequest(http.MethodPut, "/auth/me/password", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		c, rec := newAuthTestContext(req)
		c.Set(middleware.ContextUserID, user.ID)
		h.ChangePassword(c)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

		var resp map[string]string
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		require.NotEmpty(t, resp["refresh_token"])

		assert.Equal(t, http.StatusUnauthorized, refresh(other).Code, "old session revoked")
		assert.Equal(t, http.StatusOK, refresh(resp["refresh_token"]).Code, "this session continues")
	})

	t.Run("deactivation revokes", func(t *testing.T) {
		token := issue()
		require.NoError(t, db.Model(&models.User{}).Where("id = ?", user.ID).Update("is_active", false).Error)
		assert.Equal(t, http.StatusUnauthorized, refresh(token).Code)
		require.NoError(t, db.Model(&models.User{}).Where("id = ?", user.ID).Update("is_active", true).Error)
	})

	t.Run("version bump revokes", func(t *testing.T) {
		token := issue()
		require.NoError(t, db.Model(&models.User{}).Where("id = ?", user.ID).Update("token_version", 99).Error)
		assert.Equal(t, http.StatusUnauthorized, refresh(token).Code)
	})
}
