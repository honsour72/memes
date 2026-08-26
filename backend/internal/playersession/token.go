package playersession

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
)

const tokenBytes = 32

var ErrInvalidToken = errors.New("invalid player session token")

func New() (string, []byte, error) {
	token := make([]byte, tokenBytes)
	if _, err := rand.Read(token); err != nil {
		return "", nil, err
	}

	raw := base64.RawURLEncoding.EncodeToString(token)
	hash := sha256.Sum256(token)
	return raw, hash[:], nil
}

func Hash(raw string) ([]byte, error) {
	token, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil || len(token) != tokenBytes {
		return nil, ErrInvalidToken
	}

	hash := sha256.Sum256(token)
	return hash[:], nil
}
