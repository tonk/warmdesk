package models

import "time"

// CallGuestLink lets someone without a WarmDesk account join the LiveKit call
// of one conversation. Only the SHA-256 of the token is stored; the plaintext
// is shown once, in the link returned at creation. A guest gets a throwaway
// LiveKit identity and no access to anything else in WarmDesk.
type CallGuestLink struct {
	ID             uint       `gorm:"primaryKey" json:"id"`
	CreatedAt      time.Time  `json:"created_at"`
	ConversationID uint       `gorm:"not null;index" json:"conversation_id"`
	CreatedByID    uint       `gorm:"not null" json:"created_by_id"`
	TokenHash      string     `gorm:"size:64;not null;uniqueIndex" json:"-"`
	ExpiresAt      time.Time  `gorm:"not null" json:"expires_at"`
	RevokedAt      *time.Time `json:"revoked_at"`
	// AllowChat lets the guest use the in-call text chat (LiveKit data channel).
	// Off by default; enforced by LiveKit itself through the token's canPublishData.
	AllowChat bool `gorm:"default:false" json:"allow_chat"`
}
