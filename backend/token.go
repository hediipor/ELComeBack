package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"strconv"
	"strings"
	"time"
)

// sign returns "payload.mac". purpose is mixed into the MAC so a card token
// can never be used as a session, or the other way round.
func sign(key []byte, purpose, payload string) string {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(purpose + ":" + payload))
	return payload + "." + base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

func verify(key []byte, purpose, token string) (string, bool) {
	i := strings.LastIndexByte(token, '.')
	if i < 0 {
		return "", false
	}
	payload := token[:i]
	if !hmac.Equal([]byte(sign(key, purpose, payload)), []byte(token)) {
		return "", false
	}
	return payload, true
}

func cardToken(key []byte, clientID int64) string {
	return sign(key, "card", strconv.FormatInt(clientID, 10))
}

func parseCardToken(key []byte, token string) (int64, bool) {
	p, ok := verify(key, "card", token)
	if !ok {
		return 0, false
	}
	id, err := strconv.ParseInt(p, 10, 64)
	return id, err == nil
}

func sessionToken(key []byte, shopID int64, expires time.Time) string {
	return sign(key, "session", strconv.FormatInt(shopID, 10)+"."+strconv.FormatInt(expires.Unix(), 10))
}

func parseSessionToken(key []byte, token string, now time.Time) (int64, bool) {
	p, ok := verify(key, "session", token)
	if !ok {
		return 0, false
	}
	idStr, expStr, _ := strings.Cut(p, ".")
	id, err1 := strconv.ParseInt(idStr, 10, 64)
	exp, err2 := strconv.ParseInt(expStr, 10, 64)
	return id, err1 == nil && err2 == nil && now.Unix() < exp
}
