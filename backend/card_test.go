package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestCardPage(t *testing.T) {
	a := newTestApp(t)
	slug, email := newShop(t, a, 6)
	h := a.router()
	token := join(t, h, slug, "<b>Sami</b>", "20123456")

	w := do(h, "GET", "/c/"+token, "", nil)
	expect(t, w, 200, "&lt;b&gt;Sami&lt;/b&gt;")
	expect(t, w, 200, `src="data:image/png;base64,`)
	if n := strings.Count(w.Body.String(), `class="dot"`); n != 6 {
		t.Errorf("%d empty dots, want 6", n)
	}
	if strings.Contains(w.Body.String(), "/wallet") {
		t.Error("wallet button shown while Wallet is off")
	}
	session := login(t, h, email)
	expect(t, do(h, "POST", "/api/stamp", `{"token":"`+token+`"}`, session), 200, "")
	expect(t, do(h, "GET", "/c/"+token, "", nil), 200, `class="dot on"`)

	for _, bad := range []string{"1", "1.forged", token + "A"} {
		expect(t, do(h, "GET", "/c/"+bad, "", nil), 404, text.NoCard)
		expect(t, do(h, "GET", "/c/"+bad+"/wallet", "", nil), 404, text.NoCard)
	}
	expect(t, do(h, "GET", "/c/"+cardToken(a.key, 1<<60), "", nil), 404, text.NoCard) // deleted client

	// The barber's list reopens a lost card.
	var list []card
	json.Unmarshal(do(h, "GET", "/api/clients", "", session).Body.Bytes(), &list)
	if len(list) != 1 || list[0].Token != token || list[0].PhoneEnd != "456" {
		t.Fatalf("clients: %+v", list)
	}
}

func TestShopCommand(t *testing.T) {
	a := newTestApp(t)
	ctx := context.Background()
	h := a.router()
	const slug, email = "test-shop-command", "test-shop-command@raj3a.test"
	remove := func() { a.db.Exec(ctx, `DELETE FROM shops WHERE slug = $1`, slug) }
	remove()
	t.Cleanup(remove)

	for _, bad := range [][]string{
		{"add-shop", "-slug", slug, "-name", "X"},
		{"add-shop", "-slug", "Bad Slug", "-name", "X", "-email", email},
		{"add-shop", "-slug", slug, "-name", "X", "-email", email, "-at", "tunis"},
		{"add-shop", "-slug", slug, "-name", "X", "-email", email, "-at", "360, 10"},
		{"reset-password", "-email", email},
		{"drop-shop", "-email", email},
	} {
		if _, err := shopCommand(ctx, a.db, bad); err == nil {
			t.Errorf("accepted %v", bad)
		}
	}
	password := func(args ...string) string {
		t.Helper()
		out, err := shopCommand(ctx, a.db, args)
		if err != nil {
			t.Fatal(err)
		}
		return regexp.MustCompile(`password: +(\S+)`).FindStringSubmatch(out)[1]
	}
	try := func(pass string) int {
		return do(h, "POST", "/api/login", `{"email":"`+email+`","password":"`+pass+`"}`, nil).Code
	}

	first := password("add-shop", "-slug", slug, "-name", "صالون", "-email", email, "-stamps", "8", "-at", "36.8008, 10.1800")
	expect(t, do(h, "GET", "/j/"+slug, "", nil), 200, "بعد 8 حجامات")
	var lat, lng float64
	if err := a.db.QueryRow(ctx, `SELECT latitude, longitude FROM shops WHERE slug = $1`, slug).Scan(&lat, &lng); err != nil || lat != 36.8008 || lng != 10.18 {
		t.Fatalf("position: %v %v %v", lat, lng, err)
	}
	w := do(h, "POST", "/api/login", `{"email":"`+email+`","password":"`+first+`"}`, nil)
	expect(t, w, 200, "صالون")
	session := w.Result().Cookies()[0]
	expect(t, do(h, "GET", "/api/clients", "", session), 200, "[]")

	second := password("reset-password", "-email", email)
	expect(t, do(h, "GET", "/api/clients", "", session), 401, "unauthorized")
	if try(first) != 401 || try(second) != 200 {
		t.Error("reset did not swap the password")
	}
}

func TestLogoutAndAppFiles(t *testing.T) {
	a := newTestApp(t)
	a.appDir = t.TempDir()
	os.WriteFile(filepath.Join(a.appDir, "index.html"), []byte("barber app"), 0o600)
	h := a.router()
	if c := do(h, "POST", "/api/logout", "", nil).Result().Cookies(); len(c) != 1 || c[0].MaxAge >= 0 {
		t.Errorf("logout cookie: %+v", c)
	}
	expect(t, do(h, "GET", "/", "", nil), 200, "barber app")
	expect(t, do(h, "GET", "/healthz", "", nil), 200, "ok")
	expect(t, do(h, "GET", "/api/clients", "", nil), 401, "unauthorized")
	expect(t, do(h, "GET", "/nope", "", nil), 404, "")
}
