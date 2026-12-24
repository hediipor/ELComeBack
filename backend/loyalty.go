package main

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
)

const stampCooldown = 6 * time.Hour

var (
	errUnknownCard = errors.New("unknown_card")
	errTooSoon     = errors.New("too_soon")
	errCardFull    = errors.New("card_full")
	errNotEnough   = errors.New("not_enough_stamps")
)

// card is a client's state. Stamps counts those since the last redeem.
type card struct {
	Name      string     `json:"name"`
	Stamps    int        `json:"stamps"`
	Visits    int        `json:"visits"`
	LastVisit *time.Time `json:"lastVisit"`
	Threshold int        `json:"threshold"`
	// Only in the client list, to reopen a lost card. The digits tell two clients with one name apart.
	Token    string `json:"token,omitempty"`
	PhoneEnd string `json:"phoneEnd,omitempty"`
}

// apply decides whether a stamp or redeem is allowed and returns the new state.
func apply(c card, kind string, now time.Time) (card, error) {
	switch kind {
	case "stamp":
		// Any recent visit blocks: this also stops stamping the free haircut.
		if c.LastVisit != nil && now.Sub(*c.LastVisit) < stampCooldown {
			return c, errTooSoon
		}
		if c.Stamps >= c.Threshold {
			return c, errCardFull
		}
		c.Stamps++
	case "redeem":
		if c.Stamps < c.Threshold {
			return c, errNotEnough
		}
		c.Stamps = 0
	}
	c.Visits++
	c.LastVisit = &now
	return c, nil
}

const cardColumns = `c.name, s.reward_threshold,
	count(v.id) FILTER (WHERE v.kind = 'stamp' AND v.id > coalesce(
		(SELECT max(id) FROM visits WHERE client_id = c.id AND kind = 'redeem'), 0)),
	count(v.id), max(v.created_at)`

// record writes one visit for a client of this shop, if the rules allow it.
func (a *app) record(ctx context.Context, shop, client int64, kind string) (card, error) {
	var c card
	tx, err := a.db.Begin(ctx)
	if err != nil {
		return c, err
	}
	defer tx.Rollback(ctx)

	// The row lock makes two simultaneous scans take turns.
	err = tx.QueryRow(ctx, `SELECT id FROM clients WHERE id = $1 AND shop_id = $2 FOR UPDATE`, client, shop).Scan(&client)
	if errors.Is(err, pgx.ErrNoRows) {
		return c, errUnknownCard
	}
	if err != nil {
		return c, err
	}
	err = tx.QueryRow(ctx, `SELECT `+cardColumns+`
		FROM clients c JOIN shops s ON s.id = c.shop_id LEFT JOIN visits v ON v.client_id = c.id
		WHERE c.id = $1 GROUP BY c.id, s.id`, client).
		Scan(&c.Name, &c.Threshold, &c.Stamps, &c.Visits, &c.LastVisit)
	if err != nil {
		return c, err
	}
	now := a.now()
	c, err = apply(c, kind, now)
	if err != nil {
		return c, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO visits (client_id, kind, created_at) VALUES ($1, $2, $3)`, client, kind, now); err != nil {
		return c, err
	}
	return c, tx.Commit(ctx)
}

func (a *app) stamp(w http.ResponseWriter, r *http.Request)  { a.scan(w, r, "stamp") }
func (a *app) redeem(w http.ResponseWriter, r *http.Request) { a.scan(w, r, "redeem") }

// readCard reads {"token": ...} and returns the client it was signed for.
// It writes the error response itself when it returns false.
func (a *app) readCard(w http.ResponseWriter, r *http.Request) (int64, bool) {
	var in struct {
		Token string `json:"token"`
	}
	if !readJSON(w, r, &in) {
		return 0, false
	}
	client, ok := parseCardToken(a.key, in.Token)
	if !ok {
		writeError(w, http.StatusNotFound, errUnknownCard.Error())
	}
	return client, ok
}

// lookup shows a scanned card without changing it.
func (a *app) lookup(w http.ResponseWriter, r *http.Request) {
	client, ok := a.readCard(w, r)
	if !ok {
		return
	}
	var c card
	err := a.db.QueryRow(r.Context(), `SELECT `+cardColumns+`
		FROM clients c JOIN shops s ON s.id = c.shop_id LEFT JOIN visits v ON v.client_id = c.id
		WHERE c.id = $1 AND s.id = $2 GROUP BY c.id, s.id`, client, shopID(r)).
		Scan(&c.Name, &c.Threshold, &c.Stamps, &c.Visits, &c.LastVisit)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		writeError(w, http.StatusNotFound, errUnknownCard.Error())
	case err != nil:
		serverError(w, err)
	default:
		writeJSON(w, http.StatusOK, c)
	}
}

func (a *app) scan(w http.ResponseWriter, r *http.Request, kind string) {
	client, ok := a.readCard(w, r)
	if !ok {
		return
	}
	c, err := a.record(r.Context(), shopID(r), client, kind)
	switch {
	case errors.Is(err, errUnknownCard):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, errTooSoon), errors.Is(err, errCardFull), errors.Is(err, errNotEnough):
		writeError(w, http.StatusConflict, err.Error())
	case err != nil:
		serverError(w, err)
	default:
		a.walletUpdate(r.Context(), client)
		writeJSON(w, http.StatusOK, c)
	}
}

// clients lists the shop's clients, most recent visit first.
func (a *app) clients(w http.ResponseWriter, r *http.Request) {
	rows, err := a.db.Query(r.Context(), `SELECT `+cardColumns+`, c.id, right(c.phone, 3)
		FROM clients c JOIN shops s ON s.id = c.shop_id LEFT JOIN visits v ON v.client_id = c.id
		WHERE s.id = $1 GROUP BY c.id, s.id
		ORDER BY max(v.created_at) DESC NULLS LAST, c.id DESC`, shopID(r))
	if err != nil {
		serverError(w, err)
		return
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (c card, err error) {
		var id int64
		err = row.Scan(&c.Name, &c.Threshold, &c.Stamps, &c.Visits, &c.LastVisit, &id, &c.PhoneEnd)
		c.Token = cardToken(a.key, id)
		return c, err
	})
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// deleteClient erases a client, their visits and reminders (by cascade), and their name at Google.
func (a *app) deleteClient(w http.ResponseWriter, r *http.Request) {
	client, ok := a.readCard(w, r)
	if !ok {
		return
	}
	tag, err := a.db.Exec(r.Context(), `DELETE FROM clients WHERE id = $1 AND shop_id = $2`, client, shopID(r))
	switch {
	case err != nil:
		serverError(w, err)
	case tag.RowsAffected() == 0:
		writeError(w, http.StatusNotFound, errUnknownCard.Error())
	default:
		a.walletErase(r.Context(), client)
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}
}

// shop is what the barber app prints on the sign clients scan to join.
func (a *app) shop(w http.ResponseWriter, r *http.Request) {
	var s struct {
		Name      string `json:"name"`
		Slug      string `json:"slug"`
		Threshold int    `json:"threshold"`
	}
	err := a.db.QueryRow(r.Context(), `SELECT name, slug, reward_threshold FROM shops WHERE id = $1`, shopID(r)).Scan(&s.Name, &s.Slug, &s.Threshold)
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s)
}
