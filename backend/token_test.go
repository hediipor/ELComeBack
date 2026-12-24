package main

import (
	"strings"
	"testing"
	"time"
)

func TestCardToken(t *testing.T) {
	key := []byte("0123456789abcdef0123456789abcdef")
	tok := cardToken(key, 42)
	if id, ok := parseCardToken(key, tok); !ok || id != 42 {
		t.Fatalf("valid token: got %d %v", id, ok)
	}
	_, mac, _ := strings.Cut(tok, ".")
	for name, bad := range map[string]string{
		"empty":         "",
		"bare id":       "42",
		"other id":      "43." + mac,
		"truncated":     tok[:len(tok)-1],
		"extended":      tok + "A",
		"other key":     cardToken([]byte("another-key-another-key-another!"), 42),
		"session token": sessionToken(key, 42, []byte("hash"), time.Now().Add(time.Hour)),
	} {
		if _, ok := parseCardToken(key, bad); ok {
			t.Errorf("%s accepted: %q", name, bad)
		}
	}
}

func TestSessionToken(t *testing.T) {
	key := []byte("0123456789abcdef0123456789abcdef")
	now := time.Now()
	hash := []byte("$2a$10$hash")
	tok := sessionToken(key, 7, hash, now.Add(time.Hour))
	if id, ok := sessionShop(tok); !ok || id != 7 || !validSession(key, tok, hash, now) {
		t.Fatalf("valid session: got %d %v", id, ok)
	}
	if validSession(key, tok, hash, now.Add(2*time.Hour)) {
		t.Error("expired session accepted")
	}
	if validSession(key, tok, []byte("$2a$10$other"), now) {
		t.Error("session survived a password change")
	}
	if validSession(key, "8"+tok[1:], hash, now) {
		t.Error("session accepted for another shop")
	}
	if validSession(key, cardToken(key, 7), hash, now) {
		t.Error("card token accepted as session")
	}
}
