package main

import (
	"errors"
	"testing"
	"time"
)

func TestApply(t *testing.T) {
	now := time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC)
	ago := func(d time.Duration) *time.Time { x := now.Add(-d); return &x }
	tests := []struct {
		name   string
		in     card
		kind   string
		err    error
		stamps int
	}{
		{"first stamp", card{Threshold: 6}, "stamp", nil, 1},
		{"double scan", card{Stamps: 1, Threshold: 6, LastVisit: ago(time.Second)}, "stamp", errTooSoon, 1},
		{"just under 6h", card{Stamps: 1, Threshold: 6, LastVisit: ago(6*time.Hour - time.Second)}, "stamp", errTooSoon, 1},
		{"exactly 6h", card{Stamps: 1, Threshold: 6, LastVisit: ago(6 * time.Hour)}, "stamp", nil, 2},
		{"last stamp", card{Stamps: 5, Threshold: 6}, "stamp", nil, 6},
		{"full card", card{Stamps: 6, Threshold: 6}, "stamp", errCardFull, 6},
		{"redeem too early", card{Stamps: 5, Threshold: 6}, "redeem", errNotEnough, 5},
		{"redeem", card{Stamps: 6, Threshold: 6}, "redeem", nil, 0},
		{"redeem ignores cooldown", card{Stamps: 6, Threshold: 6, LastVisit: ago(time.Minute)}, "redeem", nil, 0},
		{"threshold lowered", card{Stamps: 5, Threshold: 3}, "redeem", nil, 0},
	}
	for _, tt := range tests {
		got, err := apply(tt.in, tt.kind, now)
		if !errors.Is(err, tt.err) || got.Stamps != tt.stamps {
			t.Errorf("%s: got stamps=%d err=%v, want stamps=%d err=%v", tt.name, got.Stamps, err, tt.stamps, tt.err)
		}
	}
}

func TestNormalizePhone(t *testing.T) {
	for _, in := range []string{"20123456", "20 123 456", "+216 20 123 456", "0021620123456", "21620123456"} {
		if got, ok := normalizePhone(in); !ok || got != "+21620123456" {
			t.Errorf("%q: got %q %v", in, got, ok)
		}
	}
	// 21612345 is eight digits that merely start like the country code.
	if got, ok := normalizePhone("21612345"); !ok || got != "+21621612345" {
		t.Errorf("21612345: got %q %v", got, ok)
	}
	for _, in := range []string{"", "1234567", "201234567", "00000000", "+33612345678", "2012345a"} {
		if _, ok := normalizePhone(in); ok {
			t.Errorf("%q accepted", in)
		}
	}
}
