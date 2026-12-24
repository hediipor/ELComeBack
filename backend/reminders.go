package main

import (
	"context"
	"crypto/subtle"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"google.golang.org/api/walletobjects/v1"
)

const (
	reminderAfter = 30 * 24 * time.Hour
	maxReminders  = 2 // per absence: a visit starts the count again
	// shortcut: one run sends for at most this long and the rest wait for the next day;
	// send in parallel if a run ever stops early.
	reminderBudget = 2 * time.Minute
)

// dueClients returns clients who asked for reminders, whose last visit is over 30 days old, who got no reminder in the last
// 30 days and fewer than maxReminders since that visit.
func (a *app) dueClients(ctx context.Context, now time.Time) ([]int64, error) {
	cutoff := now.Add(-reminderAfter)
	rows, err := a.db.Query(ctx, `
		SELECT v.client_id FROM visits v JOIN clients c ON c.id = v.client_id
		WHERE c.reminders_ok AND NOT EXISTS (SELECT 1 FROM reminders_sent r WHERE r.client_id = v.client_id AND r.sent_at > $1)
		GROUP BY v.client_id
		HAVING max(v.created_at) < $1
			AND (SELECT count(*) FROM reminders_sent r WHERE r.client_id = v.client_id AND r.sent_at > max(v.created_at)) < $2
		ORDER BY max(v.created_at) DESC`, cutoff, maxReminders)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[int64])
}

// remind puts the message on the client's card and notifies the phone.
// Google keeps at most 10 messages on a card, so the previous reminder is cleared first.
func (w *wallet) remind(ctx context.Context, p pass, now time.Time) error {
	id := w.objectID(p.clientID)
	clear := &walletobjects.LoyaltyObject{Messages: []*walletobjects.Message{}, ForceSendFields: []string{"Messages"}}
	if _, err := w.api.Loyaltyobject.Patch(id, clear).Context(ctx).Do(); err != nil {
		return err
	}
	_, err := w.api.Loyaltyobject.Addmessage(id, &walletobjects.AddMessageRequest{Message: &walletobjects.Message{
		Id:          fmt.Sprintf("reminder_%d", now.Unix()),
		Header:      p.shopName,
		Body:        text.Reminder,
		MessageType: "TEXT_AND_NOTIFY", // Google allows 3 of these per 24h
	}}).Context(ctx).Do()
	return err
}

type reminderResult struct {
	Due    int `json:"due"`
	Sent   int `json:"sent"`
	NoCard int `json:"noCard"`
	Failed int `json:"failed"`
}

// runReminders is called once a day by the scheduler.
func (a *app) runReminders(w http.ResponseWriter, r *http.Request) {
	if a.reminderSecret == "" || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Reminder-Secret")), []byte(a.reminderSecret)) != 1 {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if a.wallet == nil {
		writeError(w, http.StatusServiceUnavailable, "wallet_disabled")
		return
	}
	// A run outlasts the server's normal write timeout.
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(reminderBudget + 30*time.Second))
	ctx, cancel := context.WithTimeout(r.Context(), reminderBudget)
	defer cancel()

	// Only one run at a time, so a scheduler retry can't message anyone twice.
	// The lock ends with this transaction.
	lock, err := a.db.Begin(ctx)
	if err != nil {
		serverError(w, err)
		return
	}
	defer lock.Rollback(context.WithoutCancel(ctx))
	var locked bool
	if err := lock.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock(hashtext('reminders'))`).Scan(&locked); err != nil {
		serverError(w, err)
		return
	}
	if !locked {
		writeError(w, http.StatusConflict, "already_running")
		return
	}

	now := a.now()
	due, err := a.dueClients(ctx, now)
	if err != nil {
		serverError(w, err)
		return
	}
	res := reminderResult{Due: len(due)}
	for _, client := range due {
		if ctx.Err() != nil {
			break
		}
		sendCtx, done := context.WithTimeout(ctx, walletTimeout)
		p, err := a.loadPass(sendCtx, client)
		if err == nil {
			err = a.wallet.remind(sendCtx, p, now)
		}
		done()
		switch {
		case isStatus(err, http.StatusNotFound):
			res.NoCard++
		case err != nil:
			log.Printf("reminder: client %d: %v", client, err)
			res.Failed++
		default:
			// Recorded even if the run is out of time: the message is already sent.
			_, err := a.db.Exec(context.WithoutCancel(ctx), `INSERT INTO reminders_sent (client_id, sent_at) VALUES ($1, $2)`, client, now)
			if err != nil {
				serverError(w, err)
				return
			}
			res.Sent++
		}
	}
	log.Printf("reminders: %+v", res)
	writeJSON(w, http.StatusOK, res)
}
