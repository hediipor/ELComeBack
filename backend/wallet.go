package main

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"golang.org/x/oauth2/google"
	"google.golang.org/api/googleapi"
	"google.golang.org/api/option"
	"google.golang.org/api/walletobjects/v1"
)

// A stamp never waits longer than this for Google.
const walletTimeout = 5 * time.Second

// wallet talks to Google Wallet: one loyalty class per shop, one object per client.
type wallet struct {
	api     *walletobjects.Service
	issuer  string
	email   string // service account, signs the save links
	key     *rsa.PrivateKey
	logoURL string
}

// walletFromEnv returns nil when Google Wallet is not configured.
func walletFromEnv(ctx context.Context) (*wallet, error) {
	issuer, keyFile, logo := os.Getenv("GOOGLE_WALLET_ISSUER_ID"), os.Getenv("GOOGLE_WALLET_KEY_FILE"), os.Getenv("GOOGLE_WALLET_LOGO_URL")
	if issuer == "" && keyFile == "" && logo == "" {
		return nil, nil
	}
	if issuer == "" || keyFile == "" || logo == "" {
		return nil, errors.New("set all of GOOGLE_WALLET_ISSUER_ID, GOOGLE_WALLET_KEY_FILE, GOOGLE_WALLET_LOGO_URL, or none")
	}
	data, err := os.ReadFile(keyFile)
	if err != nil {
		return nil, err
	}
	cfg, err := google.JWTConfigFromJSON(data, walletobjects.WalletObjectIssuerScope)
	if err != nil {
		return nil, fmt.Errorf("service account key: %w", err)
	}
	key, err := parseRSAKey(cfg.PrivateKey)
	if err != nil {
		return nil, fmt.Errorf("service account key: %w", err)
	}
	api, err := walletobjects.NewService(ctx, option.WithHTTPClient(cfg.Client(ctx)))
	if err != nil {
		return nil, err
	}
	return &wallet{api: api, issuer: issuer, email: cfg.Email, key: key, logoURL: logo}, nil
}

func parseRSAKey(pemBytes []byte) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode(pemBytes)
	if block == nil {
		return nil, errors.New("no PEM block")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	key, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("not an RSA key")
	}
	return key, nil
}

// pass is everything a client's card shows.
type pass struct {
	shopID, clientID  int64
	shopName          string
	lat, lng          *float64
	client            string
	stamps, threshold int
}

func (w *wallet) classID(shop int64) string    { return fmt.Sprintf("%s.shop_%d", w.issuer, shop) }
func (w *wallet) objectID(client int64) string { return fmt.Sprintf("%s.client_%d", w.issuer, client) }

func locations(p pass) []*walletobjects.MerchantLocation {
	if p.lat == nil || p.lng == nil {
		return nil
	}
	return []*walletobjects.MerchantLocation{{Latitude: *p.lat, Longitude: *p.lng}}
}

func (w *wallet) class(p pass) *walletobjects.LoyaltyClass {
	return &walletobjects.LoyaltyClass{
		Id:           w.classID(p.shopID),
		IssuerName:   p.shopName,
		ProgramName:  text.Title,
		ReviewStatus: "UNDER_REVIEW", // Google approves it automatically
		ProgramLogo: &walletobjects.Image{
			SourceUri: &walletobjects.ImageUri{Uri: w.logoURL},
			ContentDescription: &walletobjects.LocalizedString{
				DefaultValue: &walletobjects.TranslatedString{Language: "ar", Value: p.shopName},
			},
		},
		HexBackgroundColor: "#0e3944",
		MerchantLocations:  locations(p),
	}
}

func (w *wallet) object(p pass, cardToken string) *walletobjects.LoyaltyObject {
	return &walletobjects.LoyaltyObject{
		Id:          w.objectID(p.clientID),
		ClassId:     w.classID(p.shopID),
		State:       "ACTIVE",
		AccountName: p.client,
		Barcode:     &walletobjects.Barcode{Type: "QR_CODE", Value: cardToken},
		LoyaltyPoints: &walletobjects.LoyaltyPoints{
			Label:   text.Stamps,
			Balance: &walletobjects.LoyaltyPointsBalance{String: fmt.Sprintf("%d/%d", min(p.stamps, p.threshold), p.threshold)},
		},
		TextModulesData: []*walletobjects.TextModuleData{
			{Id: "status", Header: text.StatusHeader, Body: remaining(p.threshold - p.stamps)},
		},
		MerchantLocations: locations(p),
	}
}

func isStatus(err error, code int) bool {
	var e *googleapi.Error
	return errors.As(err, &e) && e.Code == code
}

// create makes (or refreshes) the shop's class and the client's object.
func (w *wallet) create(ctx context.Context, p pass, cardToken string) error {
	class := w.class(p)
	_, err := w.api.Loyaltyclass.Insert(class).Context(ctx).Do()
	if isStatus(err, http.StatusConflict) {
		_, err = w.api.Loyaltyclass.Patch(class.Id, class).Context(ctx).Do()
	}
	if err != nil {
		return fmt.Errorf("loyalty class: %w", err)
	}
	object := w.object(p, cardToken)
	_, err = w.api.Loyaltyobject.Insert(object).Context(ctx).Do()
	if isStatus(err, http.StatusConflict) {
		_, err = w.api.Loyaltyobject.Patch(object.Id, object).Context(ctx).Do()
	}
	if err != nil {
		return fmt.Errorf("loyalty object: %w", err)
	}
	return nil
}

// update pushes the new balance to a saved card.
func (w *wallet) update(ctx context.Context, p pass, cardToken string) error {
	object := w.object(p, cardToken)
	object.NotifyPreference = "NOTIFY_ON_UPDATE"
	_, err := w.api.Loyaltyobject.Patch(object.Id, object).Context(ctx).Do()
	if isStatus(err, http.StatusNotFound) {
		return nil // joined before Wallet was set up, nothing to update
	}
	return err
}

// saveURL is the "Add to Google Wallet" link: a JWT naming the object, signed by the service account.
func (w *wallet) saveURL(p pass, now time.Time) (string, error) {
	enc := func(v any) (string, error) {
		b, err := json.Marshal(v)
		return base64.RawURLEncoding.EncodeToString(b), err
	}
	header, err := enc(map[string]string{"alg": "RS256", "typ": "JWT"})
	if err != nil {
		return "", err
	}
	claims, err := enc(map[string]any{
		"iss": w.email,
		"aud": "google",
		"typ": "savetowallet",
		"iat": now.Unix(),
		"payload": map[string]any{
			"loyaltyObjects": []map[string]string{{"id": w.objectID(p.clientID), "classId": w.classID(p.shopID)}},
		},
	})
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256([]byte(header + "." + claims))
	sig, err := rsa.SignPKCS1v15(rand.Reader, w.key, crypto.SHA256, digest[:])
	if err != nil {
		return "", err
	}
	return "https://pay.google.com/gp/v/save/" + header + "." + claims + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}

func (a *app) loadPass(ctx context.Context, client int64) (pass, error) {
	p := pass{clientID: client}
	var visits int
	var last *time.Time
	var c card
	err := a.db.QueryRow(ctx, `SELECT `+cardColumns+`, s.id, s.name, s.latitude, s.longitude
		FROM clients c JOIN shops s ON s.id = c.shop_id LEFT JOIN visits v ON v.client_id = c.id
		WHERE c.id = $1 GROUP BY c.id, s.id`, client).
		Scan(&c.Name, &c.Threshold, &c.Stamps, &visits, &last, &p.shopID, &p.shopName, &p.lat, &p.lng)
	p.client, p.stamps, p.threshold = c.Name, c.Stamps, c.Threshold
	return p, err
}

// walletLink creates the client's card at Google and returns the save link,
// or "" if Wallet is off or failing: joining must work either way.
func (a *app) walletLink(ctx context.Context, client int64) string {
	if a.wallet == nil {
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, walletTimeout)
	defer cancel()
	p, err := a.loadPass(ctx, client)
	if err == nil {
		err = a.wallet.create(ctx, p, cardToken(a.key, client))
	}
	var link string
	if err == nil {
		link, err = a.wallet.saveURL(p, a.now())
	}
	if err != nil {
		log.Printf("google wallet: client %d: %v", client, err)
		return ""
	}
	return link
}

// walletUpdate runs before the response is sent because Cloud Run pauses the CPU after it.
// The stamp is already saved, so a failure is only logged.
// shortcut: no retry, the card catches up at the next stamp.
func (a *app) walletUpdate(ctx context.Context, client int64) {
	if a.wallet == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), walletTimeout)
	defer cancel()
	p, err := a.loadPass(ctx, client)
	if err == nil {
		err = a.wallet.update(ctx, p, cardToken(a.key, client))
	}
	if err != nil {
		log.Printf("google wallet: client %d: %v", client, err)
	}
}

// walletErase takes a deleted client's name and code off their card and retires it.
// Google has no way to delete a card.
// shortcut: no retry, the client is already gone here; the log names the card to fix by hand.
func (a *app) walletErase(ctx context.Context, client int64) {
	if a.wallet == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), walletTimeout)
	defer cancel()
	blank := &walletobjects.LoyaltyObject{State: "INACTIVE", NullFields: []string{"AccountName", "Barcode"}}
	_, err := a.wallet.api.Loyaltyobject.Patch(a.wallet.objectID(client), blank).Context(ctx).Do()
	if err != nil && !isStatus(err, http.StatusNotFound) {
		log.Printf("google wallet: erase client %d: %v", client, err)
	}
}
