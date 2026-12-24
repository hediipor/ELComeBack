package main

import (
	"cmp"
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type app struct {
	db             *pgxpool.Pool
	key            []byte // HMAC key for card tokens and sessions
	now            func() time.Time
	wallet         *wallet // nil when Google Wallet is not configured
	reminderSecret string
	appDir         string // built barber app, "" in local dev where Vite serves it
}

func (a *app) router() http.Handler {
	r := chi.NewRouter()
	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte("ok\n"))
	})

	r.Post("/internal/reminders/run", a.runReminders)

	joinLimit := rateLimit(10, time.Minute, joinRateLimited)
	r.Get("/j/{shopSlug}", a.joinPage)
	r.With(joinLimit).Post("/j/{shopSlug}", a.join)
	r.Get("/c/{token}", a.cardPage)
	r.With(rateLimit(10, time.Minute, joinRateLimited)).Get("/c/{token}/wallet", a.cardWallet)

	loginLimit := rateLimit(5, time.Minute, func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusTooManyRequests, "rate_limited")
	})
	r.With(loginLimit).Post("/api/login", a.login)
	r.Post("/api/logout", a.logout)
	r.Group(func(r chi.Router) {
		r.Use(a.requireShop)
		r.Post("/api/card", a.lookup)
		r.Post("/api/stamp", a.stamp)
		r.Post("/api/redeem", a.redeem)
		r.Get("/api/clients", a.clients)
		r.Post("/api/clients/delete", a.deleteClient)
		r.Get("/api/shop", a.shop)
	})
	// The barber app is served from here in production, so its session cookie is same-site.
	if a.appDir != "" {
		files := http.FileServer(http.Dir(a.appDir))
		r.Get("/*", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-cache") // a new version shows up at the next open
			files.ServeHTTP(w, r)
		})
	}
	return r
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

// API errors are codes; the barber app owns the Derja wording.
func writeError(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, map[string]string{"error": code})
}

func serverError(w http.ResponseWriter, err error) {
	log.Printf("error: %v", err)
	writeError(w, http.StatusInternalServerError, "server_error")
}

func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request")
		return false
	}
	return true
}

func main() {
	if len(os.Args) > 1 {
		db, err := pgxpool.New(context.Background(), os.Getenv("DATABASE_URL"))
		if err != nil {
			log.Fatal(err)
		}
		out, err := shopCommand(context.Background(), db, os.Args[1:])
		if err != nil {
			log.Fatal(err)
		}
		os.Stdout.WriteString(out)
		return
	}
	key := os.Getenv("HMAC_KEY")
	if len(key) < 32 {
		log.Fatal("HMAC_KEY must be at least 32 characters (openssl rand -hex 32)")
	}
	reminderSecret := os.Getenv("REMINDER_SECRET")
	if reminderSecret != "" && len(reminderSecret) < 32 {
		log.Fatal("REMINDER_SECRET must be at least 32 characters, or empty to turn reminders off")
	}
	db, err := pgxpool.New(context.Background(), os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	w, err := walletFromEnv(context.Background())
	if err != nil {
		log.Fatalf("google wallet: %v", err)
	}
	log.Printf("google wallet: %s", map[bool]string{true: "enabled", false: "disabled"}[w != nil])
	a := &app{db: db, key: []byte(key), now: time.Now, wallet: w, reminderSecret: reminderSecret, appDir: os.Getenv("BARBER_APP_DIR")}
	srv := &http.Server{
		Addr:              ":" + cmp.Or(os.Getenv("PORT"), "8080"),
		Handler:           a.router(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
	}
	log.Printf("listening on %s", srv.Addr)
	log.Fatal(srv.ListenAndServe())
}
