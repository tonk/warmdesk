package handlers

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/gin-gonic/gin"
	"github.com/tonk/warmdesk/database"
	"github.com/tonk/warmdesk/middleware"
	"github.com/tonk/warmdesk/models"
)

const (
	guestLinkDefaultHours = 24
	guestLinkMaxHours     = 168
	guestNameMaxRunes     = 40
	guestTokenMaxTTL      = 6 * time.Hour
)

func hashGuestToken(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

// sanitizeGuestName trims, turns control characters into spaces and caps the length.
func sanitizeGuestName(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > guestNameMaxRunes {
		s = string(r[:guestNameMaxRunes])
	}
	return s
}

// activeGuestLink resolves a plaintext token to a link that is neither revoked
// nor expired.
func activeGuestLink(token string) (*models.CallGuestLink, bool) {
	if len(token) != 64 {
		return nil, false
	}
	var link models.CallGuestLink
	if err := database.DB.Where("token_hash = ? AND revoked_at IS NULL AND expires_at > ?",
		hashGuestToken(token), time.Now()).First(&link).Error; err != nil {
		return nil, false
	}
	return &link, true
}

// CreateCallGuestLink POST /conversations/:id/guest-links
// Body: {"expires_in_hours": 24, "allow_chat": false}. The plaintext link is returned only here.
func CreateCallGuestLink(c *gin.Context) {
	convID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || convID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid conversation id"})
		return
	}
	userID := middleware.GetUserID(c)
	if !isMember(uint(convID), userID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "not a conversation member"})
		return
	}
	var req struct {
		ExpiresInHours int  `json:"expires_in_hours"`
		AllowChat      bool `json:"allow_chat"`
	}
	_ = c.ShouldBindJSON(&req)
	if req.ExpiresInHours <= 0 {
		req.ExpiresInHours = guestLinkDefaultHours
	}
	if req.ExpiresInHours > guestLinkMaxHours {
		req.ExpiresInHours = guestLinkMaxHours
	}
	base, ok := trustedBaseURL(c)
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "base_url_not_configured"})
		return
	}

	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "token generation failed"})
		return
	}
	token := hex.EncodeToString(b)
	link := models.CallGuestLink{
		ConversationID: uint(convID),
		CreatedByID:    userID,
		TokenHash:      hashGuestToken(token),
		ExpiresAt:      time.Now().Add(time.Duration(req.ExpiresInHours) * time.Hour),
		AllowChat:      req.AllowChat,
	}
	if err := database.DB.Create(&link).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not create link"})
		return
	}
	authLog(c, "call_guest_link_created", userID, middleware.GetUsername(c),
		fmt.Sprintf("conversation=%d link=%d", convID, link.ID))
	c.JSON(http.StatusCreated, gin.H{
		"id":         link.ID,
		"url":        base + "/guest-call/" + token,
		"expires_at": link.ExpiresAt,
		"allow_chat": link.AllowChat,
	})
}

// ListCallGuestLinks GET /conversations/:id/guest-links — active links only, never the tokens.
func ListCallGuestLinks(c *gin.Context) {
	convID, _ := strconv.ParseUint(c.Param("id"), 10, 64)
	if convID == 0 || !isMember(uint(convID), middleware.GetUserID(c)) {
		c.JSON(http.StatusForbidden, gin.H{"error": "not a conversation member"})
		return
	}
	links := []models.CallGuestLink{}
	database.DB.Where("conversation_id = ? AND revoked_at IS NULL AND expires_at > ?", convID, time.Now()).
		Order("created_at DESC").Find(&links)
	c.JSON(http.StatusOK, links)
}

// RevokeCallGuestLink DELETE /conversations/:id/guest-links/:linkId
func RevokeCallGuestLink(c *gin.Context) {
	convID, _ := strconv.ParseUint(c.Param("id"), 10, 64)
	linkID, _ := strconv.ParseUint(c.Param("linkId"), 10, 64)
	userID := middleware.GetUserID(c)
	if convID == 0 || !isMember(uint(convID), userID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "not a conversation member"})
		return
	}
	now := time.Now()
	res := database.DB.Model(&models.CallGuestLink{}).
		Where("id = ? AND conversation_id = ? AND revoked_at IS NULL", linkID, convID).
		Update("revoked_at", now)
	if res.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "link not found"})
		return
	}
	authLog(c, "call_guest_link_revoked", userID, middleware.GetUsername(c),
		fmt.Sprintf("conversation=%d link=%d", convID, linkID))
	c.Status(http.StatusNoContent)
}

// GetCallGuestInfo GET /guest/call/:token (public) — lets the join page show
// what the guest is about to enter, without revealing any members.
func GetCallGuestInfo(c *gin.Context) {
	link, ok := activeGuestLink(c.Param("token"))
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "link invalid or expired"})
		return
	}
	var conv struct{ Name string }
	database.DB.Table("conversations").Select("name").Where("id = ?", link.ConversationID).Scan(&conv)
	c.JSON(http.StatusOK, gin.H{
		"conversation_name": conv.Name,
		"expires_at":        link.ExpiresAt,
		"allow_chat":        link.AllowChat,
	})
}

// JoinCallAsGuest POST /guest/call/:token/join (public)
// Body: {"name": "Display name"}. Returns a LiveKit token for a throwaway
// identity; nothing else in WarmDesk is reachable with it.
func JoinCallAsGuest(c *gin.Context) {
	if livekitCfg.LiveKitAPIKey == "" || livekitCfg.LiveKitAPISecret == "" {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "livekit not configured"})
		return
	}
	link, ok := activeGuestLink(c.Param("token"))
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "link invalid or expired"})
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request"})
		return
	}
	name := sanitizeGuestName(req.Name)
	if name == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "name_required"})
		return
	}

	idb := make([]byte, 6)
	if _, err := rand.Read(idb); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "token generation failed"})
		return
	}
	identity := "guest-" + hex.EncodeToString(idb)

	ttl := time.Until(link.ExpiresAt)
	if ttl > guestTokenMaxTTL {
		ttl = guestTokenMaxTTL
	}
	room := livekitRoomName(link.ConversationID)
	signed, err := signLiveKitToken(identity, name, room, link.AllowChat, ttl)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "token generation failed"})
		return
	}
	authLogRaw(c.ClientIP(), clientStr(c), "call_guest_joined", 0, "",
		fmt.Sprintf("conversation=%d link=%d identity=%s chat=%t", link.ConversationID, link.ID, identity, link.AllowChat))
	c.JSON(http.StatusOK, gin.H{
		"token":      signed,
		"url":        livekitCfg.LiveKitURL,
		"room":       room,
		"identity":   identity,
		"name":       name,
		"allow_chat": link.AllowChat,
	})
}
