package secrets

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRoundTrip(t *testing.T) {
	t.Cleanup(func() { _ = Configure("") })
	require.NoError(t, Configure(strings.Repeat("k", 32)))

	enc, err := Encrypt("hunter2")
	require.NoError(t, err)
	assert.True(t, IsEncrypted(enc))
	assert.NotContains(t, enc, "hunter2")
	enc2, _ := Encrypt("hunter2")
	assert.NotEqual(t, enc, enc2, "a fresh nonce per value")

	plain, err := Decrypt(enc)
	require.NoError(t, err)
	assert.Equal(t, "hunter2", plain)

	again, _ := Encrypt(enc)
	assert.Equal(t, enc, again, "an encrypted value is not encrypted twice")

	legacy, err := Decrypt("plain-old")
	require.NoError(t, err)
	assert.Equal(t, "plain-old", legacy)

	empty, _ := Encrypt("")
	assert.Equal(t, "", empty)

	require.NoError(t, Configure(strings.Repeat("x", 32)))
	_, err = Decrypt(enc)
	assert.Error(t, err, "wrong key")

	require.NoError(t, Configure(""))
	_, err = Decrypt(enc)
	assert.ErrorIs(t, err, ErrNoKey)
	stored, _ := Encrypt("x")
	assert.Equal(t, "x", stored, "no key: stored as plain text")

	assert.Error(t, Configure("short"))
}
