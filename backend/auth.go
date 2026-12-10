package main

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"
)

const (
	sessionCookie = "raj3a_session"
	sessionTTL    = 30 * 24 * time.Hour
)

// Compared against when the email is unknown, so both failures take as long.
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("dummy"), bcrypt.DefaultCost)

type shopKey struct{}

func (a *app) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	email := strings.ToLower(strings.TrimSpace(in.Email))
	if email == "" || len(email) > 254 || in.Password == "" || len(in.Password) > 72 {
		writeError(w, http.StatusBadRequest, "bad_request")
		return
	}
	var id int64
	var name string
	hash := dummyHash
	err := a.db.QueryRow(r.Context(), `SELECT id, name, password_hash FROM shops WHERE email = $1`, email).Scan(&id, &name, &hash)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		serverError(w, err)
		return
	}
	if bcrypt.CompareHashAndPassword(hash, []byte(in.Password)) != nil || err != nil {
		writeError(w, http.StatusUnauthorized, "bad_credentials")
		return
	}
	expires := a.now().Add(sessionTTL)
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    sessionToken(a.key, id, expires),
		Path:     "/",
		Expires:  expires,
		HttpOnly: true,
		Secure:   true, // browsers still accept it on http://localhost
		SameSite: http.SameSiteStrictMode,
	})
	writeJSON(w, http.StatusOK, map[string]string{"shop": name})
}

func (a *app) requireShop(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie(sessionCookie); err == nil {
			if id, ok := parseSessionToken(a.key, c.Value, a.now()); ok {
				next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), shopKey{}, id)))
				return
			}
		}
		writeError(w, http.StatusUnauthorized, "unauthorized")
	})
}

func shopID(r *http.Request) int64 { return r.Context().Value(shopKey{}).(int64) }
