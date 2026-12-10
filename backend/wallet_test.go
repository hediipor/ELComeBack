package main

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"html"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"testing"

	"google.golang.org/api/option"
	"google.golang.org/api/walletobjects/v1"
)

type apiCall struct {
	method, path string
	body         map[string]any
}

// fakeWallet is a stand-in for Google's API; status decides each response code.
func fakeWallet(t *testing.T, status func(method, path string) int) (*wallet, func() []apiCall) {
	var mu sync.Mutex
	var calls []apiCall
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c := apiCall{method: r.Method, path: r.URL.Path}
		b, _ := io.ReadAll(r.Body)
		json.Unmarshal(b, &c.body)
		mu.Lock()
		calls = append(calls, c)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status(r.Method, r.URL.Path))
		w.Write([]byte(`{}`))
	}))
	t.Cleanup(srv.Close)
	api, err := walletobjects.NewService(context.Background(), option.WithEndpoint(srv.URL+"/"), option.WithoutAuthentication())
	if err != nil {
		t.Fatal(err)
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return &wallet{api: api, issuer: "123", email: "sa@test.iam.gserviceaccount.com", key: key, logoURL: "https://example.com/l.png"},
		func() []apiCall { mu.Lock(); defer mu.Unlock(); out := calls; calls = nil; return out }
}

// field walks nested JSON: field(body, "barcode", "value").
func field(v any, path ...string) any {
	for _, p := range path {
		m, _ := v.(map[string]any)
		v = m[p]
	}
	return v
}

func TestWalletJoinAndStamp(t *testing.T) {
	a := newTestApp(t)
	slug, email := newShop(t, a, 6)
	if _, err := a.db.Exec(context.Background(), `UPDATE shops SET latitude = 36.8, longitude = 10.18 WHERE slug = $1`, slug); err != nil {
		t.Fatal(err)
	}
	wallet, calls := fakeWallet(t, func(string, string) int { return 200 })
	a.wallet = wallet
	h := a.router()

	w := do(h, "POST", "/j/"+slug, url.Values{"name": {"Sami"}, "phone": {"20123456"}}.Encode(), nil)
	token := regexp.MustCompile(`data-card="([^"]+)"`).FindStringSubmatch(w.Body.String())
	link := regexp.MustCompile(`href="(https://pay\.google\.com/gp/v/save/[^"]+)"`).FindStringSubmatch(w.Body.String())
	if w.Code != 201 || token == nil || link == nil {
		t.Fatalf("join: %d %s", w.Code, w.Body)
	}

	got := calls()
	if len(got) != 2 || got[0].path != "/walletobjects/v1/loyaltyClass" || got[1].path != "/walletobjects/v1/loyaltyObject" {
		t.Fatalf("calls: %+v", got)
	}
	class, object := got[0].body, got[1].body
	if field(class, "reviewStatus") != "UNDER_REVIEW" || field(class, "issuerName") != "Test" || field(class, "programLogo") == nil {
		t.Errorf("class: %v", class)
	}
	if field(object, "barcode", "value") != token[1] || field(object, "loyaltyPoints", "balance", "string") != "0/6" {
		t.Errorf("object: %v", object)
	}
	loc, _ := field(object, "merchantLocations").([]any)
	if len(loc) != 1 || field(loc[0], "latitude") != 36.8 {
		t.Errorf("location: %v", loc)
	}

	// The save link is a JWT signed with our key that names this object.
	jwt := strings.Split(strings.TrimPrefix(html.UnescapeString(link[1]), "https://pay.google.com/gp/v/save/"), ".")
	if len(jwt) != 3 || len(strings.Join(jwt, ".")) > 1800 {
		t.Fatalf("bad jwt: %v", jwt)
	}
	digest := sha256.Sum256([]byte(jwt[0] + "." + jwt[1]))
	sig, _ := base64.RawURLEncoding.DecodeString(jwt[2])
	if err := rsa.VerifyPKCS1v15(&wallet.key.PublicKey, crypto.SHA256, digest[:], sig); err != nil {
		t.Fatal("signature:", err)
	}
	var claims map[string]any
	raw, _ := base64.RawURLEncoding.DecodeString(jwt[1])
	json.Unmarshal(raw, &claims)
	objects, _ := field(claims, "payload", "loyaltyObjects").([]any)
	if claims["aud"] != "google" || claims["typ"] != "savetowallet" || claims["iss"] != wallet.email ||
		len(objects) != 1 || field(objects[0], "id") != object["id"] {
		t.Errorf("claims: %s", raw)
	}

	session := login(t, h, email)
	expect(t, do(h, "POST", "/api/stamp", `{"token":"`+token[1]+`"}`, session), 200, `"stamps":1`)
	got = calls()
	if len(got) != 1 || got[0].method != "PATCH" || !strings.HasSuffix(got[0].path, object["id"].(string)) {
		t.Fatalf("update calls: %+v", got)
	}
	if field(got[0].body, "loyaltyPoints", "balance", "string") != "1/6" || field(got[0].body, "notifyPreference") != "NOTIFY_ON_UPDATE" {
		t.Errorf("update: %v", got[0].body)
	}

	// A rejected stamp changes nothing at Google.
	expect(t, do(h, "POST", "/api/stamp", `{"token":"`+token[1]+`"}`, session), 409, "too_soon")
	if got = calls(); len(got) != 0 {
		t.Errorf("rejected stamp called Google: %+v", got)
	}
}

func TestWalletExistingClassIsPatched(t *testing.T) {
	a := newTestApp(t)
	slug, _ := newShop(t, a, 6)
	var calls func() []apiCall
	a.wallet, calls = fakeWallet(t, func(method, path string) int {
		if method == "POST" && strings.HasSuffix(path, "loyaltyClass") {
			return 409
		}
		return 200
	})
	w := do(a.router(), "POST", "/j/"+slug, "name=Sami&phone=20123456", nil)
	expect(t, w, 201, "pay.google.com")
	if got := calls(); len(got) != 3 || got[1].method != "PATCH" {
		t.Fatalf("calls: %+v", got)
	}
}

func TestWalletDownNeverBlocksTheShop(t *testing.T) {
	a := newTestApp(t)
	slug, email := newShop(t, a, 6)
	a.wallet, _ = fakeWallet(t, func(string, string) int { return 403 })
	h := a.router()

	token := join(t, h, slug, "Sami", "20123456") // still 201 with a card
	expect(t, do(h, "POST", "/api/stamp", `{"token":"`+token+`"}`, login(t, h, email)), 200, `"stamps":1`)
	w := do(h, "POST", "/j/"+slug, "name=Ali&phone=20999999", nil)
	if w.Code != 201 || strings.Contains(w.Body.String(), "pay.google.com") {
		t.Fatalf("broken wallet should hide the button: %d %s", w.Code, w.Body)
	}
}

func TestRemaining(t *testing.T) {
	for n, want := range map[int]string{-1: text.RewardReady, 0: text.RewardReady, 1: text.OneLeft, 2: text.TwoLeft, 5: "باقيلك 5 حجامات وتربح حجامة بلاش"} {
		if got := remaining(n); got != want {
			t.Errorf("remaining(%d) = %q", n, got)
		}
	}
}
