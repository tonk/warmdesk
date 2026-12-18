// Package secrets encrypts sensitive system settings (SMTP/IMAP passwords and
// OAuth tokens) at rest with a key from the server configuration
// (secrets_key), so a database dump or backup alone does not reveal them.
//
// Values are stored as "enc:v1:" + base64(nonce || AES-256-GCM ciphertext).
// The AES key is the SHA-256 of secrets_key. Without a configured key values
// are stored as plain text, as before.
package secrets

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"sync"
)

// Prefix marks an encrypted value.
const Prefix = "enc:v1:"

// MinKeyLength is the shortest accepted secrets_key.
const MinKeyLength = 32

var (
	mu   sync.RWMutex
	aead cipher.AEAD
)

// ErrNoKey is returned when an encrypted value is read without a key.
var ErrNoKey = errors.New("secrets: value is encrypted but no secrets_key is configured")

// Configure sets the key; an empty key turns encryption off.
func Configure(key string) error {
	mu.Lock()
	defer mu.Unlock()
	if key == "" {
		aead = nil
		return nil
	}
	if len(key) < MinKeyLength {
		return fmt.Errorf("secrets_key must be at least %d characters", MinKeyLength)
	}
	sum := sha256.Sum256([]byte(key))
	block, err := aes.NewCipher(sum[:])
	if err != nil {
		return err
	}
	g, err := cipher.NewGCM(block)
	if err != nil {
		return err
	}
	aead = g
	return nil
}

// Enabled reports whether a key is configured.
func Enabled() bool {
	mu.RLock()
	defer mu.RUnlock()
	return aead != nil
}

// IsEncrypted reports whether s is an encrypted value.
func IsEncrypted(s string) bool { return strings.HasPrefix(s, Prefix) }

// Encrypt returns the stored form of plain: encrypted when a key is
// configured, plain otherwise. Empty values stay empty.
func Encrypt(plain string) (string, error) {
	mu.RLock()
	g := aead
	mu.RUnlock()
	if g == nil || plain == "" || IsEncrypted(plain) {
		return plain, nil
	}
	nonce := make([]byte, g.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	out := g.Seal(nonce, nonce, []byte(plain), nil)
	return Prefix + base64.StdEncoding.EncodeToString(out), nil
}

// Decrypt returns the plain value of a stored setting. A value without the
// prefix is returned unchanged (stored before encryption was enabled).
func Decrypt(stored string) (string, error) {
	if !IsEncrypted(stored) {
		return stored, nil
	}
	mu.RLock()
	g := aead
	mu.RUnlock()
	if g == nil {
		return "", ErrNoKey
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(stored, Prefix))
	if err != nil || len(raw) < g.NonceSize() {
		return "", errors.New("secrets: malformed encrypted value")
	}
	plain, err := g.Open(nil, raw[:g.NonceSize()], raw[g.NonceSize():], nil)
	if err != nil {
		return "", errors.New("secrets: cannot decrypt value (wrong secrets_key?)")
	}
	return string(plain), nil
}
