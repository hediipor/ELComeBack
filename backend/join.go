package main

import (
	_ "embed"
	"errors"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
)

//go:embed join.html
var joinHTML string

var joinTmpl = template.Must(template.New("join").Parse(joinHTML))

type joinData struct {
	Shop, Offer, Name, Phone, Error string
	Reminders                       bool
	// Set on the card page only
	Welcome, Card, Left, WalletURL string
	QR                             template.URL
	Dots                           []bool
	T                              any
}

func render(w http.ResponseWriter, status int, d joinData) {
	d.T = text
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := joinTmpl.Execute(w, d); err != nil {
		log.Printf("render join: %v", err)
	}
}

func joinRateLimited(w http.ResponseWriter, _ *http.Request) {
	render(w, http.StatusTooManyRequests, joinData{Error: text.RateLimited})
}

var phoneRe = regexp.MustCompile(`^(?:\+216|00216|216)?([2-9][0-9]{7})$`)

// normalizePhone accepts the usual ways of typing a Tunisian number and returns +216XXXXXXXX.
func normalizePhone(s string) (string, bool) {
	m := phoneRe.FindStringSubmatch(strings.NewReplacer(" ", "", "-", "", ".", "").Replace(strings.TrimSpace(s)))
	if m == nil {
		return "", false
	}
	return "+216" + m[1], true
}

func validName(s string) bool {
	return s != "" && utf8.ValidString(s) && utf8.RuneCountInString(s) <= 60 &&
		strings.IndexFunc(s, unicode.IsControl) < 0
}

// shopBySlug renders the error page itself when it returns false.
func (a *app) shopBySlug(w http.ResponseWriter, r *http.Request) (int64, joinData, bool) {
	var id int64
	var d joinData
	var threshold int
	err := a.db.QueryRow(r.Context(), `SELECT id, name, reward_threshold FROM shops WHERE slug = $1`,
		chi.URLParam(r, "shopSlug")).Scan(&id, &d.Shop, &threshold)
	if errors.Is(err, pgx.ErrNoRows) {
		render(w, http.StatusNotFound, joinData{Error: text.NoShop})
		return 0, d, false
	}
	if err != nil {
		log.Printf("error: %v", err)
		render(w, http.StatusInternalServerError, joinData{Error: text.ServerProblem})
		return 0, d, false
	}
	d.Offer = fmt.Sprintf(text.Offer, threshold)
	return id, d, true
}

func (a *app) joinPage(w http.ResponseWriter, r *http.Request) {
	if _, d, ok := a.shopBySlug(w, r); ok {
		render(w, http.StatusOK, d)
	}
}

func (a *app) join(w http.ResponseWriter, r *http.Request) {
	shop, d, ok := a.shopBySlug(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	d.Name = strings.TrimSpace(r.PostFormValue("name"))
	d.Phone = strings.TrimSpace(r.PostFormValue("phone"))
	d.Reminders = r.PostFormValue("reminders") != ""
	phone, phoneOK := normalizePhone(d.Phone)
	switch {
	case !validName(d.Name):
		d.Error = text.BadName
	case !phoneOK:
		d.Error = text.BadPhone
	}
	if d.Error != "" {
		render(w, http.StatusBadRequest, d)
		return
	}

	var id int64
	// The update changes nothing; it returns the id when the same form arrives twice
	// (double tap, resend on a slow network) so the client still gets the card.
	err := a.db.QueryRow(r.Context(),
		`INSERT INTO clients (shop_id, name, phone, reminders_ok) VALUES ($1, $2, $3, $4)
		 ON CONFLICT (shop_id, phone) DO UPDATE SET name = clients.name
		 WHERE clients.name = excluded.name AND clients.created_at > now() - interval '2 minutes'
		 RETURNING id`, shop, d.Name, phone, d.Reminders).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		// Otherwise never hand out an existing card to whoever knows its phone number.
		d.Error = text.Taken
		render(w, http.StatusConflict, d)
		return
	}
	if err != nil {
		log.Printf("error: %v", err)
		d.Error = text.ServerProblem
		render(w, http.StatusInternalServerError, d)
		return
	}
	http.Redirect(w, r, cardPath(cardToken(a.key, id)), http.StatusSeeOther)
}
