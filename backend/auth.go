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
		Value:    sessionToken(a.key, id, hash, expires),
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
			id, ok, err := a.checkSession(r.Context(), c.Value)
			if err != nil {
				serverError(w, err)
				return
			}
			if ok {
				next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), shopKey{}, id)))
				return
			}
		}
		writeError(w, http.StatusUnauthorized, "unauthorized")
	})
}

// checkSession needs the shop's current password hash, so changing the password ends every session.
func (a *app) checkSession(ctx context.Context, token string) (int64, bool, error) {
	id, ok := sessionShop(token)
	if !ok {
		return 0, false, nil
	}
	var hash []byte
	err := a.db.QueryRow(ctx, `SELECT password_hash FROM shops WHERE id = $1`, id).Scan(&hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	return id, err == nil && validSession(a.key, token, hash, a.now()), err
}

func (a *app) logout(w http.ResponseWriter, _ *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Path: "/", MaxAge: -1, HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func shopID(r *http.Request) int64 { return r.Context().Value(shopKey{}).(int64) }
