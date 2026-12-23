package web

import (
	"strconv"
	"strings"
	"testing"
)

// A client order that lost its transport (rejected by the dispatcher, or its car taken by a military order) must reach
// the desk and be bookable again from the client order.

func (f *ordersFixture) transportOf(id string) (tid int64, status string) {
	f.e.t.Helper()
	if err := f.e.st.R.QueryRow("SELECT id, status FROM transport_orders WHERE source_ref = ? ORDER BY id DESC LIMIT 1", "orders:"+id).Scan(&tid, &status); err != nil {
		f.e.t.Fatal(err)
	}
	return
}

func (f *ordersFixture) lastNote(login, kind string) (title, body, link string) {
	f.e.t.Helper()
	if err := f.e.st.R.QueryRow(`SELECT n.title, n.body, n.link FROM notifications n JOIN users u ON u.id = n.user_id
		WHERE u.login = ? AND n.kind = ? ORDER BY n.id DESC LIMIT 1`, login, kind).Scan(&title, &body, &link); err != nil {
		f.e.t.Fatalf("no %s for %s: %v", kind, login, err)
	}
	return
}

func (f *ordersFixture) correction(d map[string]any, at string, extra map[string]any) map[string]any {
	b := f.draftBody(d["revision"], at)
	b["items"], b["reason"] = keepItems(d), "транспорт заново"
	for k, v := range extra {
		b[k] = v
	}
	return b
}

func TestRejectedClientOrderComesBackToTheDesk(t *testing.T) {
	f := newOrdersFixture(t)
	d := f.place(f.desk, "10:00")
	id := strconv.Itoa(int(num(d["id"])))
	if tr := d["transport"].(map[string]any); tr["needs_action"] != false {
		t.Fatalf("a fresh booking needs nothing: %v", tr)
	}
	first, _ := f.transportOf(id)
	f.call(f.boss, "POST", "/api/v1/transport/orders/"+itoa(int(first))+"/status", map[string]any{"status": "rejected", "note": "Авто на ремонті"}, 200)

	// The desk hears about it, and the link opens the client order (the transport order cannot be changed there).
	if _, body, link := f.lastNote("od_a", "transport.status"); link != "/admin/orders/"+id || !strings.Contains(body, "Авто на ремонті") {
		t.Fatalf("notification: %s %s", body, link)
	}
	d = f.call(f.desk, "GET", "/api/v1/orders/"+id, nil, 200)
	tr := d["transport"].(map[string]any)
	if tr["status"] != "rejected" || tr["needs_action"] != true || tr["note"] != "Авто на ремонті" || tr["ritual"] != nil {
		t.Fatalf("card: %v", tr)
	}
	// Listed whatever the days shown, for this division only.
	if got := f.names(f.desk, "/api/v1/orders?status=action"); got != "Філія А" {
		t.Fatalf("needs action: %q", got)
	}
	if got := f.names(f.other, "/api/v1/orders?status=action"); got != "" {
		t.Fatalf("another division: %q", got)
	}
	// Correcting only the goods does not book the car behind the desk's back.
	b := f.correction(d, "10:00", nil)
	b["items"].([]map[string]any)[0]["quantity"] = 2
	d = f.call(f.desk, "POST", "/api/v1/orders/"+id+"/correction", b, 200)
	if tid, _ := f.transportOf(id); tid != first {
		t.Fatal("a goods correction booked transport")
	}
	// Booking again makes a new transport order, even with nothing changed.
	d = f.call(f.desk, "POST", "/api/v1/orders/"+id+"/correction", f.correction(d, "10:00", map[string]any{"rebook": true}), 200)
	if tid, st := f.transportOf(id); tid == first || st != "submitted" {
		t.Fatalf("booked again: %d %s", tid, st)
	}
	if tr := d["transport"].(map[string]any); tr["needs_action"] != false || tr["status"] != "submitted" {
		t.Fatalf("after booking again: %v", tr)
	}
	if got := f.names(f.desk, "/api/v1/orders?status=action"); got != "" {
		t.Fatalf("still needs action: %q", got)
	}
}

func TestChangingARejectedClientOrdersTimeBooksItAgain(t *testing.T) {
	f := newOrdersFixture(t)
	d := f.place(f.desk, "10:00")
	id := strconv.Itoa(int(num(d["id"])))
	first, _ := f.transportOf(id)
	f.call(f.boss, "POST", "/api/v1/transport/orders/"+itoa(int(first))+"/status", map[string]any{"status": "rejected", "note": "Час зайнятий"}, 200)
	d = f.call(f.desk, "POST", "/api/v1/orders/"+id+"/correction", f.correction(d, "12:00", nil), 200)
	if tr := d["transport"].(map[string]any); tr["status"] != "submitted" || tr["ritual"].(map[string]any)["start"] != "12:00" {
		t.Fatalf("new time: %v", tr)
	}
}

func TestMilitaryOrderTakesAnAcceptedClientOrdersCar(t *testing.T) {
	f := newOrdersFixture(t)
	d := f.place(f.desk, "10:00")
	id := strconv.Itoa(int(num(d["id"])))
	tid, _ := f.transportOf(id)
	f.call(f.boss, "POST", "/api/v1/transport/orders/"+itoa(int(tid))+"/status", map[string]any{"status": "accepted"}, 200)
	mil := ritualOrder("Захисник", "АА 7001 АА", "09:00", testMorgue, "11:00")
	mil["military"] = true
	f.call(f.desks.b, "POST", "/api/v1/transport/orders", mil, 200)

	// The desk learns the day and the hours to avoid; the dispatcher that a planned order lost its car.
	_, body, link := f.lastNote("od_a", "transport.bumped")
	if link != "/admin/orders/"+id || !strings.Contains(body, day) || !strings.Contains(body, "(09:00–") {
		t.Fatalf("desk: %s %s", body, link)
	}
	if title, _, _ := f.lastNote("boss", "transport.bumped"); title != "Прийняте замовлення втратило авто" {
		t.Fatalf("dispatcher: %s", title)
	}
	d = f.call(f.desk, "GET", "/api/v1/orders/"+id, nil, 200)
	tr := d["transport"].(map[string]any)
	if tr["needs_action"] != true || !strings.Contains(tr["note"].(string), "військове") || tr["ritual"] == nil {
		t.Fatalf("card: %v", tr)
	}
	for _, c := range tr["changes"].([]any) {
		if strings.Contains(c.(string), "авто знято") && !strings.HasPrefix(c.(string), "авто знято") {
			t.Fatalf("names the other division's author: %s", c)
		}
	}
	// While the car is taken, the same choice is refused; once it is free, the order is sent again unchanged.
	if w := f.post(f.desk, "POST", "/api/v1/orders/"+id+"/correction", f.correction(d, "10:00", map[string]any{"rebook": true})); w.Code != 409 || !strings.Contains(w.Body.String(), "busy") {
		t.Fatalf("car still taken: %d %s", w.Code, w.Body)
	}
	f.e.exec("UPDATE transport_orders SET status = 'cancelled' WHERE deceased = 'Захисник'")
	d = f.call(f.desk, "POST", "/api/v1/orders/"+id+"/correction", f.correction(d, "10:00", map[string]any{"rebook": true}), 200)
	if tr := d["transport"].(map[string]any); tr["status"] != "submitted" || tr["needs_action"] != false {
		t.Fatalf("sent again: %v", tr)
	}
}
