package main

import (
	"encoding/base64"
	"errors"
	"fmt"
	"html/template"
	"log"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"rsc.io/qr"
)

// The card page is the client's card in the browser: the way in for iPhones, and for anyone
// without Google Wallet. The signed token in the URL is the only key to it.
func cardPath(token string) string { return "/c/" + token }

// cardClient reads the token in the URL. It renders the error page itself when it returns false.
func (a *app) cardClient(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, ok := parseCardToken(a.key, chi.URLParam(r, "token"))
	if !ok {
		render(w, http.StatusNotFound, joinData{Error: text.NoCard})
	}
	return id, ok
}

func (a *app) cardPage(w http.ResponseWriter, r *http.Request) {
	if id, ok := a.cardClient(w, r); ok {
		a.renderCard(w, r, id, http.StatusOK, "")
	}
}

func (a *app) renderCard(w http.ResponseWriter, r *http.Request, id int64, status int, problem string) {
	p, err := a.loadPass(r.Context(), id)
	if errors.Is(err, pgx.ErrNoRows) {
		render(w, http.StatusNotFound, joinData{Error: text.NoCard})
		return
	}
	token := cardToken(a.key, id)
	var code *qr.Code
	if err == nil {
		code, err = qr.Encode(token, qr.M)
	}
	if err != nil {
		log.Printf("card page: client %d: %v", id, err)
		render(w, http.StatusInternalServerError, joinData{Error: text.ServerProblem})
		return
	}
	d := joinData{
		Shop:    p.shopName,
		Offer:   fmt.Sprintf(text.Offer, p.threshold),
		Error:   problem,
		Welcome: fmt.Sprintf(text.Welcome, p.client),
		Card:    token,
		QR:      template.URL("data:image/png;base64," + base64.StdEncoding.EncodeToString(code.PNG())),
		Dots:    make([]bool, p.threshold),
		Left:    remaining(p.threshold - p.stamps),
	}
	for i := range min(p.stamps, p.threshold) {
		d.Dots[i] = true
	}
	if a.wallet != nil {
		d.WalletURL = cardPath(token) + "/wallet"
	}
	render(w, status, d)
}

// cardWallet creates the card at Google, then sends the phone there to save it.
func (a *app) cardWallet(w http.ResponseWriter, r *http.Request) {
	id, ok := a.cardClient(w, r)
	if !ok {
		return
	}
	link := a.walletLink(r.Context(), id)
	if link == "" {
		a.renderCard(w, r, id, http.StatusBadGateway, text.WalletProblem)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, link, http.StatusFound)
}
