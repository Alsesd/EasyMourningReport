package web

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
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

func TestDispatcherChangesOfAClientOrderReadInUkrainian(t *testing.T) {
	f := newBookingsFixture(t)
	f.confirm(f.req("orders:7", "10:00"))
	id := itoa(int(f.transportID("orders:7")))
	f.call(f.boss, "PATCH", "/api/v1/transport/orders/"+id+"/assignment", map[string]any{"carriers": map[string]any{"car_id": f.car, "stops": []string{"Церква"}}}, 200)
	f.call(f.boss, "PUT", "/api/v1/transport/orders/"+id+"/bearers", map[string]any{"names": []string{"Іван", "Петро"}}, 200)
	st, err := f.b.State(context.Background(), f.e.st.R, []core.BookingRef{"orders:7"}, f.e.now)
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(st["orders:7"].Changes, "|")
	if !strings.Contains(got, ": змінено призначення") || !strings.Contains(got, ": змінено носіїв — Іван, Петро") ||
		strings.Contains(got, "assignment") || strings.Contains(got, "bearers") {
		t.Fatalf("changes: %s", got)
	}
}

func TestCanEditIsWhatAnEditAllows(t *testing.T) {
	f := newBookingsFixture(t)
	// A dispatcher who also belongs to a desk sees every division's orders but edits only their own.
	f.e.addUser("both", "", "Both-pass12", &f.orgB, "platform", "transport.orders.create", "transport.orders.view_all")
	both := sessionCookie(f.e.login("both", "Both-pass12"))
	own := f.call(f.desks.a, "POST", "/api/v1/transport/orders", ritualOrder("Свій", "АА 1001 АА", "08:00", testHall, "09:00"), 200)
	f.confirm(f.req("orders:7", "12:00"))
	ownID, clientID := itoa(int(num(own["id"]))), itoa(int(f.transportID("orders:7")))
	for _, c := range []struct {
		name, id string
		who      *http.Cookie
		want     bool
	}{
		{"own division", ownID, f.desks.a, true},
		{"another division", ownID, both, false},
		{"booked from a client order", clientID, f.desks.a, false},
	} {
		if got := f.call(c.who, "GET", "/api/v1/transport/orders/"+c.id, nil, 200)["can_edit"]; got != c.want {
			t.Errorf("%s: can_edit %v, want %v", c.name, got, c.want)
		}
	}
}

func TestCorrectingABumpedClientOrderTellsTheDispatchers(t *testing.T) {
	f := newBookingsFixture(t)
	f.confirm(f.req("orders:7", "10:00"))
	f.e.exec("UPDATE transport_orders SET status = 'bumped' WHERE source_ref = 'orders:7'")
	if err := f.write(func(tx *sql.Tx) error {
		_, err := f.b.Amend(context.Background(), tx, f.req("orders:7", "12:00"), "інший час", f.e.now)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	var status string
	f.e.st.R.QueryRow("SELECT status FROM transport_orders WHERE source_ref = 'orders:7'").Scan(&status)
	if status != "submitted" {
		t.Fatalf("status %q", status)
	}
	if n := count(f.e, "SELECT COUNT(*) FROM notifications n JOIN users u ON u.id = n.user_id WHERE u.login = 'boss' AND n.title = 'Замовлення надіслано знову'"); n != 1 {
		t.Fatalf("notifications to the dispatcher: %d", n)
	}
}

func (f *bookingsFixture) transportID(ref string) int64 {
	f.e.t.Helper()
	var id int64
	if err := f.e.st.R.QueryRow("SELECT id FROM transport_orders WHERE source_ref = ?", ref).Scan(&id); err != nil {
		f.e.t.Fatal(err)
	}
	return id
}
