package main

import (
	"context"
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"net/mail"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

var slugRe = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// shopCommand runs `backend add-shop ...` and `backend reset-password ...`: how the operator
// opens a shop. It returns what to print.
func shopCommand(ctx context.Context, db *pgxpool.Pool, args []string) (string, error) {
	fs := flag.NewFlagSet(args[0], flag.ContinueOnError)
	email := fs.String("email", "", "login email of the shop")
	slug := fs.String("slug", "", "join link name, e.g. salon-el-houma")
	name := fs.String("name", "", "shop name shown to clients")
	stamps := fs.Int("stamps", 6, "stamps before the free haircut")
	at := fs.String("at", "", "shop position copied from Google Maps, e.g. \"36.8008, 10.1800\"")
	if err := fs.Parse(args[1:]); err != nil {
		return "", err
	}
	*email = strings.ToLower(strings.TrimSpace(*email))
	if addr, err := mail.ParseAddress(*email); err != nil || addr.Address != *email {
		return "", errors.New("-email is missing or not an email address")
	}
	password := strings.ToLower(rand.Text()[:12])
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}

	switch args[0] {
	case "add-shop":
		if !slugRe.MatchString(*slug) || !validName(*name) || *stamps < 1 || *stamps > 20 {
			return "", errors.New("need -slug (a-z, 0-9, dashes), -name (up to 60 letters) and -stamps from 1 to 20")
		}
		var lat, lng *float64
		if *at != "" {
			lat, lng = new(float64), new(float64)
			if _, err := fmt.Sscanf(strings.ReplaceAll(*at, ",", " "), "%g %g", lat, lng); err != nil {
				return "", errors.New(`-at must look like "36.8008, 10.1800"`)
			}
		}
		_, err = db.Exec(ctx, `INSERT INTO shops (slug, name, email, password_hash, reward_threshold, latitude, longitude)
			VALUES ($1, $2, $3, $4, $5, $6, $7)`, *slug, *name, *email, string(hash), *stamps, lat, lng)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("shop created\njoin link: /j/%s\nemail:     %s\npassword:  %s\n", *slug, *email, password), nil
	case "reset-password":
		tag, err := db.Exec(ctx, `UPDATE shops SET password_hash = $2 WHERE email = $1`, *email, string(hash))
		if err != nil {
			return "", err
		}
		if tag.RowsAffected() == 0 {
			return "", errors.New("no shop with this email")
		}
		return fmt.Sprintf("password changed, every phone is logged out\npassword: %s\n", password), nil
	}
	return "", fmt.Errorf("unknown command %q: use add-shop or reset-password", args[0])
}
