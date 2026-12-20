package transport

import (
	"context"
	"testing"
	"time"
)

// Compile-time use of the helpers that the booking provider (next step) calls.
var _ = []any{writeHolds, purgeHolds}

func TestHoldLayoutRoundTrips(t *testing.T) {
	b, ok := runBooking("2026-12-21", "АА 1234 ВВ", 0, "09:00")
	if !ok {
		t.Fatal("booking")
	}
	s, err := time.Parse(holdLayout, b.Start.Format(holdLayout))
	if err != nil || !s.Equal(b.Start) {
		t.Fatalf("%v %v", s, err)
	}
	_ = context.Background()
}
