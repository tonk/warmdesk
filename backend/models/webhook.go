package models

import (
	"time"

	"gorm.io/gorm"
)

// ProjectWebhook is an incoming webhook URL for posting messages to a project's chat.
// Type is either "generic" (plain JSON body) or "gitea" (Gitea/Forgejo event payloads).
type ProjectWebhook struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	CreatedAt   time.Time `json:"created_at"`
	ProjectID   uint      `gorm:"not null;index" json:"project_id"`
	Name        string    `gorm:"size:100" json:"name"`
	Token       string    `gorm:"column:token;size:64" json:"-"`                  // legacy plaintext column — kept for migration; new code writes TokenHash
	TokenHash   string    `gorm:"column:token_hash;uniqueIndex;size:64" json:"-"` // SHA-256(token); used for authentication
	TokenHint   string    `gorm:"size:8" json:"token_hint"`
	Type        string    `gorm:"size:20;not null;default:'generic'" json:"type"`
	CreatedByID uint      `gorm:"not null" json:"created_by_id"`
	// Secret is the HMAC key (Gitea/GitHub) or X-Gitlab-Token value of a git
	// webhook, separate from the URL token so that knowing the URL is not
	// enough to forge events. It must be stored in plaintext to verify
	// signatures. Empty for generic hooks and for git hooks created before
	// v0.57.0, which keep accepting unsigned requests until regenerated.
	Secret string `gorm:"size:64" json:"-"`
	// SignatureRequired is computed: the hook has a Secret.
	SignatureRequired bool `gorm:"-" json:"signature_required"`
}

// AfterFind fills SignatureRequired.
func (w *ProjectWebhook) AfterFind(*gorm.DB) error {
	w.SignatureRequired = w.Secret != ""
	return nil
}
