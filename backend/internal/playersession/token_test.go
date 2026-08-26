package playersession

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"testing"
)

func TestNewCreatesValidDistinctTokens(t *testing.T) {
	first, firstHash, err := New()
	if err != nil {
		t.Fatalf("New first token: %v", err)
	}
	second, _, err := New()
	if err != nil {
		t.Fatalf("New second token: %v", err)
	}

	decoded, err := base64.RawURLEncoding.DecodeString(first)
	if err != nil {
		t.Fatalf("decode first token: %v", err)
	}
	if len(decoded) != 32 {
		t.Fatalf("decoded token length: got %d, want 32", len(decoded))
	}
	if first == second {
		t.Fatal("New returned the same token twice")
	}

	wantHash := sha256.Sum256(decoded)
	if !bytes.Equal(firstHash, wantHash[:]) {
		t.Fatalf("token hash: got %x, want %x", firstHash, wantHash)
	}
}

func TestHashReturnsDigestForValidToken(t *testing.T) {
	rawBytes := make([]byte, 32)
	for i := range rawBytes {
		rawBytes[i] = byte(i)
	}
	raw := base64.RawURLEncoding.EncodeToString(rawBytes)
	want := sha256.Sum256(rawBytes)

	got, err := Hash(raw)
	if err != nil {
		t.Fatalf("Hash valid token: %v", err)
	}
	if !bytes.Equal(got, want[:]) {
		t.Fatalf("Hash valid token: got %x, want %x", got, want)
	}
}

func TestHashRejectsMalformedOrWrongLengthTokens(t *testing.T) {
	tests := []struct {
		name string
		raw  string
	}{
		{name: "empty", raw: ""},
		{name: "malformed base64url", raw: "not-base64!"},
		{name: "too short", raw: base64.RawURLEncoding.EncodeToString(make([]byte, 31))},
		{name: "too long", raw: base64.RawURLEncoding.EncodeToString(make([]byte, 33))},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := Hash(tt.raw); !errors.Is(err, ErrInvalidToken) {
				t.Fatalf("Hash(%q): got %v, want ErrInvalidToken", tt.raw, err)
			}
		})
	}
}
