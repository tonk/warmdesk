package handlers

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/tonk/warmdesk/config"
	"github.com/tonk/warmdesk/database"
	"github.com/tonk/warmdesk/middleware"
	"github.com/tonk/warmdesk/models"
)

var livekitCfg *config.Config

func InitLiveKit(cfg *config.Config) {
	livekitCfg = cfg
}

// livekitVideoClaims mirrors the LiveKit "video" JWT grant.
type livekitVideoClaims struct {
	Room           string `json:"room"`
	RoomJoin       bool   `json:"roomJoin"`
	CanPublish     bool   `json:"canPublish"`
	CanSubscribe   bool   `json:"canSubscribe"`
	CanPublishData bool   `json:"canPublishData"`
}

type livekitClaims struct {
	Name  string              `json:"name,omitempty"`
	Video *livekitVideoClaims `json:"video,omitempty"`
	jwt.RegisteredClaims
}

// GetLiveKitToken returns a short-lived LiveKit access token for the caller.
// The room name is derived from the conversation ID so all members join the
// same room automatically.
//
// GET /api/v1/conversations/:id/livekit-token
func GetLiveKitToken(c *gin.Context) {
	if livekitCfg.LiveKitAPIKey == "" || livekitCfg.LiveKitAPISecret == "" {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "livekit not configured"})
		return
	}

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

	roomName := livekitRoomName(uint(convID))
	// The display name lets guests (who have no profile lookup) label this participant.
	var u models.User
	name := middleware.GetUsername(c)
	if database.DB.Select("id", "username", "display_name").First(&u, userID).Error == nil {
		if u.DisplayName != "" {
			name = u.DisplayName
		} else if u.Username != "" {
			name = u.Username
		}
	}
	signed, err := signLiveKitToken(fmt.Sprintf("%d", userID), name, roomName, true, 6*time.Hour)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "token generation failed"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"token":    signed,
		"url":      livekitCfg.LiveKitURL,
		"room":     roomName,
		"identity": fmt.Sprintf("%d", userID),
	})
}

// livekitRoomName is the LiveKit room shared by all participants of a conversation.
func livekitRoomName(convID uint) string {
	roomName := fmt.Sprintf("conv-%d", convID)
	if livekitCfg.LiveKitRoomPrefix != "" {
		roomName = livekitCfg.LiveKitRoomPrefix + "-" + roomName
	}
	return roomName
}

// signLiveKitToken signs a LiveKit access token. Guests (canPublishData=false)
// may speak, show video and listen, but cannot push data-channel messages.
func signLiveKitToken(identity, name, room string, canPublishData bool, ttl time.Duration) (string, error) {
	now := time.Now()
	claims := livekitClaims{
		Name: name,
		Video: &livekitVideoClaims{
			Room:           room,
			RoomJoin:       true,
			CanPublish:     true,
			CanSubscribe:   true,
			CanPublishData: canPublishData,
		},
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    livekitCfg.LiveKitAPIKey,
			Subject:   identity,
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(livekitCfg.LiveKitAPISecret))
}
