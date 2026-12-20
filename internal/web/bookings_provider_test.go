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

// The transport module's booking provider (core.Bookings), as the orders module will call it: through the shell's
// services, inside the shell's write transaction.

type bookingsFixture struct {
	*v2
	b    core.Bookings
	desk *core.Caller
	hall int64
	car  int64
}

func newBookingsFixture(t *testing.T) *bookingsFixture {
	v := newV2(t)
	app := &App{Deps: v.e.deps}
	s := app.services()
	if s.Bookings == nil {
		t.Fatal("transport provides the bookings")
	}
	return &bookingsFixture{v2: v, b: s.Bookings, hall: testHall, car: v.car("АА 7001 АА"),
		desk: &core.Caller{ID: v.e.userID("desk_a"), Login: "desk_a", FullName: "Оксана Мельник", Org: &core.Org{ID: v.orgA, Name: "Філія А"},
			Can: func(...string) bool { return true }}}
}

func (f *bookingsFixture) write(fn func(tx *sql.Tx) error) error {
	app := &App{Deps: f.e.deps}
	return app.write(context.Background(), fn)
}

func (f *bookingsFixture) req(ref string, at string) core.BookingRequest {
	return core.BookingRequest{Ref: core.BookingRef(ref), By: f.desk, IP: "127.0.0.1", ServiceDate: day, Deceased: "Петренко П. П.",
		Ritual:   &core.RitualSlot{PlaceID: f.hall, Start: at},
		Carriers: &core.TripSlot{Count: 4, FinalKind: "cemetery", PlaceID: testCemetery, CarID: f.car}}
}

func (f *bookingsFixture) hold(ref, at string) (time.Time, error) {
	var until time.Time
	err := f.write(func(tx *sql.Tx) error {
		var err error
		until, err = f.b.Hold(context.Background(), tx, f.req(ref, at), f.e.now)
		return err
	})
	return until, err
}

func TestBookingHoldReservesForTwentyMinutesAndBlocksOthers(t *testing.T) {
	f := newBookingsFixture(t)
	until, err := f.hold("orders:1", "10:00")
	if err != nil {
		t.Fatal(err)
	}
	if !until.Equal(f.e.now.Add(20 * time.Minute)) {
		t.Fatalf("until %v", until)
	}
	// Pressing again extends it; its own hold never blocks it.
	f.e.now = f.e.now.Add(5 * time.Minute)
	if _, err := f.hold("orders:1", "10:00"); err != nil {
		t.Fatalf("own hold blocks: %v", err)
	}
	// Another draft: refused with a conflict naming the reservation.
	_, err = f.hold("orders:2", "10:30")
	var bc *core.BookingConflict
	if !errors.As(err, &bc) || bc.Field != "ritual" || !strings.Contains(bc.Message, "зарезервоване іншим замовленням") {
		t.Fatalf("second hold: %v", err)
	}
	// A desk's own transport order is refused too.
	w := f.post(f.desks.b, "POST", "/api/v1/transport/orders", ritualOrder("Інший", "АА 1001 АА", "08:00", testHall, "10:00"))
	if w.Code != 409 || !strings.Contains(w.Body.String(), "зарезервоване") {
		t.Fatalf("desk order over a hold: %d %s", w.Code, w.Body)
	}
	// The time sheet shows the reservation.
	sch := f.call(f.boss, "GET", "/api/v1/transport/schedule?from="+day+"&days=1", nil, 200)
	found := false
	for _, b := range sch["bookings"].([]any) {
		found = found || b.(map[string]any)["source"] == "hold"
	}
	if !found {
		t.Fatal("hold missing from the time sheet")
	}
	// After 20 minutes without a press it lapses.
	f.e.now = f.e.now.Add(21 * time.Minute)
	if _, err := f.hold("orders:2", "10:30"); err != nil {
		t.Fatalf("expired hold still blocks: %v", err)
	}
}

func TestBookingAvailabilityOffersOnlyFreeStarts(t *testing.T) {
	f := newBookingsFixture(t)
	if _, err := f.hold("orders:1", "10:00"); err != nil {
		t.Fatal(err)
	}
	av, err := f.b.Availability(context.Background(), f.e.st.R, day, "orders:2", f.orgA, f.e.now)
	if err != nil {
		t.Fatal(err)
	}
	var hall *core.PlaceSlots
	for i := range av.Places {
		if av.Places[i].ID == f.hall {
			hall = &av.Places[i]
		}
	}
	if hall == nil || len(hall.Busy) != 1 || !hall.Busy[0].Hold || hall.Busy[0].Mine {
		t.Fatalf("hall: %+v", hall)
	}
	starts := strings.Join(hall.FreeStarts, ",")
	if strings.Contains(starts, "09:30") || strings.Contains(starts, "10:00") || strings.Contains(starts, "10:30") ||
		!strings.Contains(starts, "09:00") || !strings.Contains(starts, "11:00") || !strings.HasSuffix(starts, "23:00") {
		t.Fatalf("free starts: %s", starts)
	}
	// The order that holds it sees its own hold as Mine and the slot as free for itself.
	own, _ := f.b.Availability(context.Background(), f.e.st.R, day, "orders:1", f.orgA, f.e.now)
	for _, p := range own.Places {
		if p.ID == f.hall && (!p.Busy[0].Mine || !strings.Contains(strings.Join(p.FreeStarts, ","), "10:00")) {
			t.Fatalf("own view: %+v", p)
		}
	}
}

func TestBookingConfirmAmendCancel(t *testing.T) {
	f := newBookingsFixture(t)
	if _, err := f.hold("orders:7", "10:00"); err != nil {
		t.Fatal(err)
	}
	// Completeness is checked on confirm only.
	bad := f.req("orders:7", "10:00")
	bad.Deceased = ""
	if err := f.write(func(tx *sql.Tx) error { return f.b.Confirm(context.Background(), tx, bad, f.e.now) }); err == nil {
		t.Fatal("confirm without a name")
	}
	if err := f.write(func(tx *sql.Tx) error {
		return f.b.Confirm(context.Background(), tx, f.req("orders:7", "10:00"), f.e.now)
	}); err != nil {
		t.Fatalf("confirm over its own hold: %v", err)
	}
	var id int64
	var status string
	if err := f.e.st.R.QueryRow("SELECT id, status FROM transport_orders WHERE source_ref = 'orders:7'").Scan(&id, &status); err != nil || status != "submitted" {
		t.Fatalf("transport order: %v %q", err, status)
	}
	var holds int
	f.e.st.R.QueryRow("SELECT COUNT(*) FROM transport_holds").Scan(&holds)
	if holds != 0 {
		t.Fatalf("hold left after confirm: %d", holds)
	}
	// Twice is refused; the desk's transport form cannot change it.
	if err := f.write(func(tx *sql.Tx) error {
		return f.b.Confirm(context.Background(), tx, f.req("orders:7", "10:00"), f.e.now)
	}); err == nil {
		t.Fatal("confirmed twice")
	}
	if w := f.post(f.a, "PUT", "/api/v1/transport/orders/"+itoa(int(id)), ritualOrder("Петренко", "АА 1001 АА", "08:00", testHall, "12:00")); w.Code != 409 ||
		!strings.Contains(w.Body.String(), "столі замовлень") {
		t.Fatalf("desk edit of a client order: %d %s", w.Code, w.Body)
	}
	st, err := f.b.State(context.Background(), f.e.st.R, []core.BookingRef{"orders:7", "orders:404"}, f.e.now)
	if err != nil {
		t.Fatal(err)
	}
	if s := st["orders:7"]; s.Status != "submitted" || s.Ritual == nil || s.Ritual.Name != "Зал №1" || s.Ritual.End != "11:00" || s.Carriers == nil || s.Carriers.Start != "11:00" {
		t.Fatalf("state: %+v", s)
	}
	if _, ok := st["orders:404"]; ok {
		t.Fatal("unknown ref has a state")
	}
	// Amend: normal checks, change lines, the reason in the history.
	var lines []string
	if err := f.write(func(tx *sql.Tx) error {
		var err error
		lines, err = f.b.Amend(context.Background(), tx, f.req("orders:7", "12:00"), "родина попросила пізніше", f.e.now)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(lines, "|"), "Зал №1, 10:00 → Зал №1, 12:00") {
		t.Fatalf("lines: %v", lines)
	}
	var note string
	f.e.st.R.QueryRow("SELECT note FROM transport_order_events WHERE order_id = ? AND kind = 'correction'", id).Scan(&note)
	if !strings.HasPrefix(note, "родина попросила пізніше") {
		t.Fatalf("history: %q", note)
	}
	// On the road: no change, no cancel.
	f.e.exec("UPDATE transport_orders SET status = 'in_progress' WHERE id = ?", id)
	if err := f.write(func(tx *sql.Tx) error {
		_, err := f.b.Amend(context.Background(), tx, f.req("orders:7", "13:00"), "x", f.e.now)
		return err
	}); err == nil || !strings.Contains(err.Error(), "в дорозі") {
		t.Fatalf("amend on the road: %v", err)
	}
	f.e.exec("UPDATE transport_orders SET status = 'accepted' WHERE id = ?", id)
	if err := f.write(func(tx *sql.Tx) error {
		return f.b.Cancel(context.Background(), tx, "orders:7", "родина відмовилась", f.desk, "127.0.0.1", f.e.now)
	}); err != nil {
		t.Fatal(err)
	}
	f.e.st.R.QueryRow("SELECT status FROM transport_orders WHERE id = ?", id).Scan(&status)
	if status != "cancelled" {
		t.Fatalf("cancel: %q", status)
	}
}

// What the picker offers is exactly what a booking accepts: for every start of the day, offered ⇔ a hold succeeds.
func TestBookingAvailabilityEqualsWhatAHoldAccepts(t *testing.T) {
	f := newBookingsFixture(t)
	f.call(f.desks.b, "POST", "/api/v1/transport/orders", ritualOrder("Інший", "АА 1001 АА", "12:00", testHall, "13:00"), 200)
	if _, err := f.hold("orders:1", "09:00"); err != nil {
		t.Fatal(err)
	}
	av, err := f.b.Availability(context.Background(), f.e.st.R, day, "orders:2", f.orgA, f.e.now)
	if err != nil {
		t.Fatal(err)
	}
	offered := map[string]bool{}
	for _, p := range av.Places {
		if p.ID == f.hall {
			for _, s := range p.FreeStarts {
				offered[s] = true
			}
		}
	}
	for m := 6 * 60; m+60 <= 24*60; m += 30 {
		at := time.Date(2000, 1, 1, m/60, m%60, 0, 0, time.UTC).Format("15:04")
		req := f.req("orders:2", at)
		req.Carriers = nil // the hall alone: the car rule is checked elsewhere
		err := f.write(func(tx *sql.Tx) error {
			if _, err := f.b.Hold(context.Background(), tx, req, f.e.now); err != nil {
				return err
			}
			return f.b.Release(context.Background(), tx, "orders:2")
		})
		if (err == nil) != offered[at] {
			t.Errorf("%s: offered %v, hold error %v", at, offered[at], err)
		}
	}
}
