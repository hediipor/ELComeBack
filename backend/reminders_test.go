package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

// Tests run "in 2000", so real clients in the dev database are never due.
var reminderNow = time.Date(2000, 6, 1, 9, 0, 0, 0, time.UTC)

// newClient adds a client with visits and reminders this many days before reminderNow.
func newClient(t *testing.T, a *app, slug, phone, kind string, visits, reminders []float64) int64 {
	t.Helper()
	ctx := context.Background()
	var id int64
	err := a.db.QueryRow(ctx, `INSERT INTO clients (shop_id, name, phone, reminders_ok) SELECT id, 'Sami', $2, true FROM shops WHERE slug = $1 RETURNING id`, slug, phone).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	at := func(days float64) time.Time { return reminderNow.Add(-time.Duration(days * 24 * float64(time.Hour))) }
	for _, d := range visits {
		if _, err := a.db.Exec(ctx, `INSERT INTO visits (client_id, kind, created_at) VALUES ($1, $2, $3)`, id, kind, at(d)); err != nil {
			t.Fatal(err)
		}
	}
	for _, d := range reminders {
		if _, err := a.db.Exec(ctx, `INSERT INTO reminders_sent (client_id, sent_at) VALUES ($1, $2)`, id, at(d)); err != nil {
			t.Fatal(err)
		}
	}
	return id
}

func TestDueClients(t *testing.T) {
	a := newTestApp(t)
	slug, _ := newShop(t, a, 6)
	cases := []struct {
		name              string
		kind              string
		visits, reminders []float64
		due               bool
	}{
		{"31 days away", "stamp", []float64{31}, nil, true},
		{"29 days away", "stamp", []float64{29}, nil, false},
		{"exactly 30 days", "stamp", []float64{30}, nil, false},
		{"never visited", "stamp", nil, nil, false},
		{"old visit but came back", "stamp", []float64{90, 2}, nil, false},
		{"last visit was a free haircut", "redeem", []float64{40}, nil, true},
		{"reminded 10 days ago", "stamp", []float64{60}, []float64{10}, false},
		{"reminded 31 days ago", "stamp", []float64{70}, []float64{31}, true},
		{"reminded twice already", "stamp", []float64{120}, []float64{85, 45}, false},
		{"came back since two reminders", "stamp", []float64{200, 31}, []float64{160, 120}, true},
		{"reminded twice, one recent", "stamp", []float64{90}, []float64{45, 5}, false},
	}
	ids := make([]int64, len(cases))
	for i, c := range cases {
		ids[i] = newClient(t, a, slug, fmt.Sprintf("+216200000%02d", i), c.kind, c.visits, c.reminders)
	}
	silent := newClient(t, a, slug, "+21629999999", "stamp", []float64{31}, nil)
	if _, err := a.db.Exec(context.Background(), `UPDATE clients SET reminders_ok = false WHERE id = $1`, silent); err != nil {
		t.Fatal(err)
	}
	due, err := a.dueClients(context.Background(), reminderNow)
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(due, silent) {
		t.Error("reminded a client who never asked for it")
	}
	for i, c := range cases {
		if got := slices.Contains(due, ids[i]); got != c.due {
			t.Errorf("%s: due = %v, want %v", c.name, got, c.due)
		}
	}
}

func remindApp(t *testing.T, status func(method, path string) int) (*app, func() []apiCall) {
	a := newTestApp(t)
	a.now = func() time.Time { return reminderNow }
	a.reminderSecret = "test-reminder-secret-0123456789abcdef"
	var calls func() []apiCall
	a.wallet, calls = fakeWallet(t, status)
	slug, _ := newShop(t, a, 6)
	newClient(t, a, slug, "+21620000000", "stamp", []float64{31}, nil)
	return a, calls
}

func run(a *app, secret string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", "/internal/reminders/run", nil)
	if secret != "" {
		r.Header.Set("X-Reminder-Secret", secret)
	}
	w := httptest.NewRecorder()
	a.router().ServeHTTP(w, r)
	return w
}

func TestReminderRun(t *testing.T) {
	a, calls := remindApp(t, func(string, string) int { return 200 })
	for _, secret := range []string{"", "wrong", a.reminderSecret[:10]} {
		expect(t, run(a, secret), 401, "unauthorized")
	}
	if got := calls(); len(got) != 0 {
		t.Fatalf("sent without the secret: %+v", got)
	}

	expect(t, run(a, a.reminderSecret), 200, `"due":1,"sent":1`)
	got := calls()
	if len(got) != 2 || got[0].method != "PATCH" || !strings.HasSuffix(got[1].path, "/addMessage") {
		t.Fatalf("calls: %+v", got)
	}
	if old, ok := got[0].body["messages"].([]any); !ok || len(old) != 0 {
		t.Errorf("old reminder not cleared: %v", got[0].body)
	}
	if field(got[1].body, "message", "body") != "توحشناك! وقتاش نرنجو راسك؟" || field(got[1].body, "message", "messageType") != "TEXT_AND_NOTIFY" {
		t.Errorf("message: %v", got[1].body)
	}

	expect(t, run(a, a.reminderSecret), 200, `"due":0,"sent":0`)
}

func TestReminderNotRecordedUnlessSent(t *testing.T) {
	for status, want := range map[int]string{http.StatusNotFound: `"noCard":1`, http.StatusTooManyRequests: `"failed":1`} {
		t.Run(http.StatusText(status), func(t *testing.T) { // own cleanup per case
			a, _ := remindApp(t, func(string, string) int { return status })
			expect(t, run(a, a.reminderSecret), 200, want)
			expect(t, run(a, a.reminderSecret), 200, `"due":1,"sent":0`) // still due
		})
	}
}

func TestReminderRunRefuses(t *testing.T) {
	a, _ := remindApp(t, func(string, string) int { return 200 })
	lock, err := a.db.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Rollback(context.Background())
	if _, err := lock.Exec(context.Background(), `SELECT pg_advisory_xact_lock(hashtext('reminders'))`); err != nil {
		t.Fatal(err)
	}
	expect(t, run(a, a.reminderSecret), 409, "already_running")

	a.wallet = nil
	expect(t, run(a, a.reminderSecret), 503, "wallet_disabled")
	a.reminderSecret = ""
	expect(t, run(a, ""), 401, "unauthorized") // unset secret locks the endpoint
}
