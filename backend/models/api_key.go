package models

import "time"

type APIKey struct {
	ID         uint       `gorm:"primaryKey" json:"id"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
	UserID     uint       `gorm:"not null;index" json:"user_id"`
	User       User       `json:"-"`
	ProjectID  *uint      `gorm:"index" json:"project_id"` // nil = personal key; set = scoped to that project
	Project    *Project   `json:"-"`
	Name       string     `gorm:"not null;size:100" json:"name"`
	KeyHash    string     `gorm:"not null;uniqueIndex;size:64" json:"-"`
	KeyPrefix  string     `gorm:"not null;size:12" json:"key_prefix"` // e.g. "cwk_abc123" first 12 chars shown in UI
	// ExpiresAt, when set, ends the key's validity (e.g. the temporary keys
	// the migration importer mints, so a failed revoke does not leave them
	// working forever). nil = no expiry.
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
}
