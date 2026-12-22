package web

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	"legkyi/internal/core"
)

// Transport orders booked for a client order (core.Bookings), seen from the desks and the dispatcher.

// newKyivBookings is the bookings fixture of a server that runs in UTC for a business in Kyiv.
func newKyivBookings(t *testing.T) *bookingsFixture {
	kyiv, err := time.LoadLocation("Europe/Kyiv")
	if err != nil {
		t.Skip("no zone data")
	}
	local := time.Local
	time.Local = time.UTC
	t.Cleanup(func() { time.Local = local })
	v := newV2With(t, func(d *Deps) { d.Zone = kyiv })
	app := &App{Deps: v.e.deps}
	return &bookingsFixture{v2: v, b: app.services().Bookings, hall: testHall, car: v.car("АА 7001 АА"),
		desk: &core.Caller{ID: v.e.userID("desk_a"), Login: "desk_a", FullName: "Оксана Мельник", Org: &core.Org{ID: v.orgA, Name: "Філія А"},
			Can: func(...string) bool { return true }}}
}

func (f *bookingsFixture) confirm(req core.BookingRequest) {
	f.e.t.Helper()
	if err := f.write(func(tx *sql.Tx) error { return f.b.Confirm(context.Background(), tx, req, f.e.now) }); err != nil {
		f.e.t.Fatal(err)
	}
}

func TestReservedUntilIsShownInTheBusinessZone(t *testing.T) {
	f := newKyivBookings(t)
	f.e.now = time.Date(2026, 11, 6, 7, 0, 0, 0, time.UTC) // 09:00 in Kyiv: the hold ends at 09:20
	req := f.req("orders:1", "14:00")
	req.Delivery = &core.TripSlot{Departure: "Лікарня", Time: "12:00", CarID: f.car}
	if err := f.write(func(tx *sql.Tx) error {
		_, err := f.b.Hold(context.Background(), tx, req, f.e.now)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	const want = "до 09:20"
	// Another draft's hold of the hall, and of the car alone.
	_, err := f.hold("orders:2", "14:00")
	var bc *core.BookingConflict
	if !errors.As(err, &bc) || bc.Field != "ritual" || !strings.Contains(bc.Message, want) {
		t.Errorf("hold of the hall: %v", err)
	}
	carOnly := core.BookingRequest{Ref: "orders:3", By: f.desk, ServiceDate: day, Delivery: req.Delivery}
	err = f.write(func(tx *sql.Tx) error {
		_, err := f.b.Hold(context.Background(), tx, carOnly, f.e.now)
		return err
	})
	if !errors.As(err, &bc) || bc.Field != "delivery" || !strings.Contains(bc.Message, want) {
		t.Errorf("hold of the car: %v", err)
	}
	// A desk's transport order: the hall, then the car (an ordinary and a military order).
	if w := f.post(f.desks.b, "POST", "/api/v1/transport/orders", ritualOrder("Інший", "АА 1001 АА", "08:00", testHall, "14:00")); w.Code != 409 || !strings.Contains(w.Body.String(), want) {
		t.Errorf("desk order over a held hall: %d %s", w.Code, w.Body)
	}
	for _, military := range []bool{false, true} {
		o := ritualOrder("Інший", "АА 7001 АА", "12:00", testMorgue, "13:00")
		o["military"] = military
		if w := f.post(f.desks.b, "POST", "/api/v1/transport/orders", o); w.Code != 409 || !strings.Contains(w.Body.String(), want) {
			t.Errorf("desk order over a held car (military %v): %d %s", military, w.Code, w.Body)
		}
	}
	// A goods run with the held car.
	run := map[string]any{"service_date": day, "car_id": f.car, "time": "12:30", "stops": []map[string]any{{"organisation_id": f.orgA, "lines": []any{}}}}
	if w := f.post(f.boss, "POST", "/api/v1/transport/runs", run); w.Code != 409 || !strings.Contains(w.Body.String(), want) {
		t.Errorf("goods run over a held car: %d %s", w.Code, w.Body)
	}
}
