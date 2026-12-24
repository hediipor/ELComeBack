package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

// newTestApp connects to the real database; shops it creates are deleted afterwards.
func newTestApp(t *testing.T) *app {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Fatal("DATABASE_URL not set: run `make db-up` then `make test`")
	}
	db, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	return &app{db: db, key: []byte("0123456789abcdef0123456789abcdef"), now: time.Now}
}

func newShop(t *testing.T, a *app, threshold int) (slug, email string) {
	slug = fmt.Sprintf("test-%d", time.Now().UnixNano())
	email = slug + "@raj3a.test"
	hash, _ := bcrypt.GenerateFromPassword([]byte("secret-pass"), bcrypt.MinCost)
	_, err := a.db.Exec(context.Background(),
		`INSERT INTO shops (slug, name, email, password_hash, reward_threshold) VALUES ($1, 'Test', $2, $3, $4)`,
		slug, email, string(hash), threshold)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.db.Exec(context.Background(), `DELETE FROM shops WHERE slug = $1`, slug) })
	return slug, email
}

func do(h http.Handler, method, path, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if strings.HasPrefix(path, "/j/") {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if cookie != nil {
		r.AddCookie(cookie)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func login(t *testing.T, h http.Handler, email string) *http.Cookie {
	w := do(h, "POST", "/api/login", `{"email":"`+email+`","password":"secret-pass"}`, nil)
	if w.Code != 200 {
		t.Fatalf("login: %d %s", w.Code, w.Body)
	}
	c := w.Result().Cookies()[0]
	if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteStrictMode {
		t.Fatalf("weak cookie: %+v", c)
	}
	return c
}

func join(t *testing.T, h http.Handler, slug, name, phone string) string {
	w := do(h, "POST", "/j/"+slug, url.Values{"name": {name}, "phone": {phone}}.Encode(), nil)
	token, ok := strings.CutPrefix(w.Header().Get("Location"), "/c/")
	if w.Code != 303 || !ok {
		t.Fatalf("join: %d %s", w.Code, w.Body)
	}
	return token
}

func expect(t *testing.T, w *httptest.ResponseRecorder, status int, contains string) {
	t.Helper()
	if w.Code != status || !strings.Contains(w.Body.String(), contains) {
		t.Fatalf("got %d %s, want %d containing %q", w.Code, w.Body, status, contains)
	}
}

func TestStampAndRedeemFlow(t *testing.T) {
	a := newTestApp(t)
	clock := time.Now()
	a.now = func() time.Time { return clock }
	slug, email := newShop(t, a, 2)
	h := a.router()
	session := login(t, h, email)
	body := `{"token":"` + join(t, h, slug, "Sami", "20 123 456") + `"}`
	stamp := func() *httptest.ResponseRecorder { return do(h, "POST", "/api/stamp", body, session) }
	redeem := func() *httptest.ResponseRecorder { return do(h, "POST", "/api/redeem", body, session) }

	lookup := func() *httptest.ResponseRecorder { return do(h, "POST", "/api/card", body, session) }

	expect(t, lookup(), 200, `"stamps":0`)
	expect(t, stamp(), 200, `"stamps":1`)
	expect(t, lookup(), 200, `"stamps":1`) // looking never stamps
	expect(t, stamp(), 409, "too_soon")
	expect(t, redeem(), 409, "not_enough_stamps")
	clock = clock.Add(7 * time.Hour)
	expect(t, stamp(), 200, `"stamps":2`)
	clock = clock.Add(7 * time.Hour)
	expect(t, stamp(), 409, "card_full")
	expect(t, redeem(), 200, `"stamps":0`)
	expect(t, redeem(), 409, "not_enough_stamps")
	expect(t, stamp(), 409, "too_soon") // the free haircut earns nothing
	clock = clock.Add(7 * time.Hour)
	expect(t, stamp(), 200, `"stamps":1`)

	w := do(h, "GET", "/api/clients", "", session)
	var list []card
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil || len(list) != 1 {
		t.Fatalf("clients: %d %s", w.Code, w.Body)
	}
	if c := list[0]; c.Name != "Sami" || c.Stamps != 1 || c.Visits != 4 || c.LastVisit == nil {
		t.Fatalf("client: %+v", c)
	}
}

func TestSimultaneousScansStampOnce(t *testing.T) {
	a := newTestApp(t)
	slug, email := newShop(t, a, 6)
	h := a.router()
	session := login(t, h, email)
	body := `{"token":"` + join(t, h, slug, "Sami", "20123456") + `"}`

	codes := make(chan int, 8)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() { codes <- do(h, "POST", "/api/stamp", body, session).Code })
	}
	wg.Wait()
	close(codes)
	ok := 0
	for c := range codes {
		if c == 200 {
			ok++
		}
	}
	if ok != 1 {
		t.Fatalf("%d stamps accepted, want 1", ok)
	}
}

func TestAccessControl(t *testing.T) {
	a := newTestApp(t)
	slugA, emailA := newShop(t, a, 6)
	_, emailB := newShop(t, a, 6)
	h := a.router()
	sessionA, sessionB := login(t, h, emailA), login(t, h, emailB)
	body := `{"token":"` + join(t, h, slugA, "Sami", "20123456") + `"}`

	for _, path := range []string{"/api/card", "/api/stamp", "/api/redeem"} {
		expect(t, do(h, "POST", path, body, nil), 401, "unauthorized")
		expect(t, do(h, "POST", path, body, sessionB), 404, "unknown_card")
		expect(t, do(h, "POST", path, `{"token":"1.forged"}`, sessionA), 404, "unknown_card")
	}
	expect(t, do(h, "GET", "/api/clients", "", nil), 401, "unauthorized")
	expect(t, do(h, "GET", "/api/clients", "", sessionB), 200, "[]")
	expect(t, do(h, "POST", "/api/login", `{"email":"`+emailA+`","password":"wrong"}`, nil), 401, "bad_credentials")
}

func TestJoinPage(t *testing.T) {
	a := newTestApp(t)
	slug, _ := newShop(t, a, 6)
	h := a.router()

	expect(t, do(h, "GET", "/j/"+slug, "", nil), 200, text.Submit)
	expect(t, do(h, "GET", "/j/no-such-shop", "", nil), 404, text.NoShop)
	expect(t, do(h, "POST", "/j/"+slug, "name=&phone=20123456", nil), 400, text.BadName)
	expect(t, do(h, "POST", "/j/"+slug, "name=Sami&phone=123", nil), 400, text.BadPhone)
	join(t, h, slug, "Sami", "20123456")
	do(h, "POST", "/j/"+slug, "name=Ali&phone=20999999&reminders=1", nil)
	var agreed string
	a.db.QueryRow(context.Background(), `SELECT string_agg(c.name, ',') FROM clients c JOIN shops s ON s.id = c.shop_id
		WHERE s.slug = $1 AND c.reminders_ok`, slug).Scan(&agreed)
	if agreed != "Ali" {
		t.Errorf("reminders on for %q, want only Ali", agreed)
	}
	w := do(h, "POST", "/j/"+slug, "name=Intruder&phone=%2B21620123456", nil)
	expect(t, w, 409, text.Taken)
	if strings.Contains(w.Body.String(), "data-card") || w.Header().Get("Location") != "" {
		t.Fatal("existing card leaked")
	}
}

func TestRateLimits(t *testing.T) {
	a := newTestApp(t)
	slug, _ := newShop(t, a, 6)
	h := a.router()
	for range 5 {
		do(h, "POST", "/api/login", `{}`, nil)
	}
	expect(t, do(h, "POST", "/api/login", `{}`, nil), 429, "rate_limited")
	for range 10 {
		do(h, "POST", "/j/"+slug, "", nil)
	}
	expect(t, do(h, "POST", "/j/"+slug, "", nil), 429, text.RateLimited)
}

// A double tap or a resend on a slow phone must end on the card, not on "already registered".
func TestJoinSentTwiceStillGivesTheCard(t *testing.T) {
	a := newTestApp(t)
	slug, _ := newShop(t, a, 6)
	h := a.router()

	first := join(t, h, slug, "Sami", "20123456")
	if second := join(t, h, slug, "Sami", "20 123 456"); second != first {
		t.Fatalf("resend gave another card: %s, %s", first, second)
	}
	// Later, knowing the name and number is not enough to get the card.
	if _, err := a.db.Exec(context.Background(),
		`UPDATE clients SET created_at = now() - interval '3 minutes' WHERE shop_id = (SELECT id FROM shops WHERE slug = $1)`, slug); err != nil {
		t.Fatal(err)
	}
	expect(t, do(h, "POST", "/j/"+slug, "name=Sami&phone=20123456", nil), 409, text.Taken)
}
