package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
)

// SessionTokenBytes is the entropy in a session token. 32 bytes is well beyond
// guessing range and keeps the cookie short.
const SessionTokenBytes = 32

// NewSessionToken returns the token to put in the cookie and the SHA-256 to store.
// The raw token is never persisted, so a database leak does not yield live sessions.
func NewSessionToken() (token string, hash []byte, err error) {
	raw := make([]byte, SessionTokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", nil, fmt.Errorf("generate session token: %w", err)
	}
	token = base64.RawURLEncoding.EncodeToString(raw)
	return token, HashSessionToken(token), nil
}

// HashSessionToken maps a cookie value to its stored form.
func HashSessionToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}
