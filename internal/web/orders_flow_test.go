package web

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

type ordersFixture struct {
	*v2
	desk, other, cook *http.Cookie
	car               int64
}

func newOrdersFixture(t *testing.T) *ordersFixture {
	v := newV2(t)
	if _, err := v.e.st.W.Exec("UPDATE products SET kind = 'service' WHERE id = ?", v.cross); err != nil {
		t.Fatal(err)
	}
	if _, err := v.e.st.W.Exec("INSERT INTO order_numbering (organisation_id, auto, prefix, next) VALUES (?, 1, 'Т-', 1), (?, 1, 'Т-', 1)", v.orgA, v.orgB); err != nil {
		t.Fatal(err)
	}
	v.e.addUser("od_a", "Ірина Коваль", "Order-desk-a1", &v.orgA, "organisation", "orders.create", "orders.view")
	v.e.addUser("od_b", "Богдан", "Order-desk-b1", &v.orgB, "organisation", "orders.create", "orders.view")
	v.e.addUser("cook_a", "Склад А", "Store-keeper-a1", &v.orgA, "organisation", "orders.prepare", "orders.view")
	return &ordersFixture{v2: v, car: v.car("АА 7001 АА"),
		desk:  sessionCookie(v.e.login("od_a", "Order-desk-a1")),
		other: sessionCookie(v.e.login("od_b", "Order-desk-b1")),
		cook:  sessionCookie(v.e.login("cook_a", "Store-keeper-a1"))}
}

func (f *ordersFixture) draftBody(rev any, at string) map[string]any {
	return map[string]any{"revision": rev, "service_date": day, "deceased": "Петренко Петро", "notes": "",
		"details": map[string]any{"customer": "Петренко Олена", "certificate": "1-СР №000000", "cemetery_id": testCemetery, "burial_time": "15:00", "signer": "Т.П.Люлько", "row": "3", "ribbons": []string{"Від дружини", " "}},
		"booking": map[string]any{
			"ritual":   map[string]any{"place_id": testHall, "start": at},
			"carriers": map[string]any{"count": 4, "final_kind": "cemetery", "place_id": testCemetery, "car_id": f.car},
		},
		"items": []map[string]any{{"product_id": f.coffin, "quantity": 1}, {"product_id": f.cross, "quantity": 1}}}
}

func TestOrderDeskFlow(t *testing.T) {
	f := newOrdersFixture(t)
	d := f.call(f.desk, "POST", "/api/v1/orders/drafts", map[string]any{"service_date": day}, 201)
	id := strconv.Itoa(int(num(d["id"])))
	if d["status"] != "draft" || len(d["problems"].([]any)) == 0 {
		t.Fatalf("new draft: %v", d)
	}
	// Autosave: anything well-formed; snapshots come from the catalogue.
	d = f.call(f.desk, "PUT", "/api/v1/orders/"+id+"/draft", f.draftBody(d["revision"], "10:00"), 200)
	items := d["items"].([]any)
	if len(items) != 2 || num(items[0].(map[string]any)["unit_price_cents"]) != 150000 || items[1].(map[string]any)["kind"] != "service" ||
		num(d["sum_cents"]) != 180000 || num(d["goods_count"]) != 1 {
		t.Fatalf("lines: %v", d)
	}
	// An old revision is refused and names who saved.
	if w := f.post(f.desk, "PUT", "/api/v1/orders/"+id+"/draft", f.draftBody(0, "10:00")); w.Code != 409 || !strings.Contains(w.Body.String(), "Ірина Коваль") {
		t.Fatalf("stale save: %d %s", w.Code, w.Body)
	}
	// Hold, then another division's draft cannot take the hall.
	d = f.call(f.desk, "POST", "/api/v1/orders/"+id+"/hold", nil, 200)
	if d["hold_until"] == nil {
		t.Fatalf("hold: %v", d)
	}
	o2 := f.call(f.other, "POST", "/api/v1/orders/drafts", map[string]any{"service_date": day}, 201)
	id2 := strconv.Itoa(int(num(o2["id"])))
	o2 = f.call(f.other, "PUT", "/api/v1/orders/"+id2+"/draft", f.draftBody(o2["revision"], "10:30"), 200)
	if w := f.post(f.other, "POST", "/api/v1/orders/"+id2+"/hold", nil); w.Code != 409 || !strings.Contains(w.Body.String(), "busy_ritual") {
		t.Fatalf("hall held by another desk: %d %s", w.Code, w.Body)
	}
	av := f.call(f.other, "GET", "/api/v1/orders/availability?date="+day+"&order="+id2, nil, 200)
	for _, p := range av["places"].([]any) {
		pm := p.(map[string]any)
		if num(pm["id"]) == testHall && strings.Contains(strings.Join(toStrings(pm["free_starts"]), ","), "10:00") {
			t.Fatal("held start offered")
		}
	}
	// Changing the held choice drops the hold.
	d = f.call(f.desk, "PUT", "/api/v1/orders/"+id+"/draft", f.draftBody(d["revision"], "11:00"), 200)
	if d["hold_dropped"] != true || d["hold_until"] != nil {
		t.Fatalf("hold kept after a change: %v", d)
	}
	// Other desks cannot see or touch the draft.
	if w := f.e.do("GET", "/api/v1/orders/"+id, "", nil, f.other); w.Code != 404 {
		t.Fatalf("other desk reads a draft: %d", w.Code)
	}
	// Готово books transport.
	d = f.call(f.desk, "POST", "/api/v1/orders/"+id+"/complete", map[string]any{"revision": d["revision"]}, 200)
	tr, _ := d["transport"].(map[string]any)
	if d["status"] != "placed" || tr == nil || tr["status"] != "submitted" || tr["ritual"].(map[string]any)["start"] != "11:00" {
		t.Fatalf("complete: %v", d)
	}
	if w := f.post(f.desk, "PUT", "/api/v1/orders/"+id+"/draft", f.draftBody(d["revision"], "11:00")); w.Code != 409 {
		t.Fatalf("draft save of a placed order: %d", w.Code)
	}
	f.e.now = time.Date(2026, 11, 6, 6, 0, 0, 0, time.UTC) // 08:00 in Kyiv: before the ritual
	// Preparation: the coffin is due at the ritual; the store ticks it.
	prep := f.call(f.cook, "GET", "/api/v1/orders/preparation?from="+day+"&days=1", nil, 200)["items"].([]any)
	if len(prep) != 1 {
		t.Fatalf("preparation: %v", prep)
	}
	coffin := prep[0].(map[string]any)["items"].([]any)[0].(map[string]any)
	if coffin["due"] != "11:00" || coffin["overdue"] != false {
		t.Fatalf("due: %v", coffin)
	}
	iid := strconv.Itoa(int(num(coffin["id"])))
	d = f.call(f.cook, "PUT", "/api/v1/orders/"+id+"/items/"+iid+"/prepared", map[string]any{"prepared": true}, 200)
	if num(d["prepared_count"]) != 1 {
		t.Fatalf("tick: %v", d)
	}
	if w := f.post(f.desk, "PUT", "/api/v1/orders/"+id+"/items/"+iid+"/prepared", map[string]any{"prepared": false}); w.Code != 403 {
		t.Fatalf("tick without orders.prepare: %d", w.Code)
	}
	// Correction: reason required; the ticked line keeps its tick when untouched; transport amended.
	body := f.draftBody(d["revision"], "13:00")
	body["items"] = []map[string]any{{"id": num(coffin["id"]), "product_id": f.coffin, "quantity": 1},
		{"id": num(d["items"].([]any)[1].(map[string]any)["id"]), "product_id": f.cross, "quantity": 2}}
	if w := f.post(f.desk, "POST", "/api/v1/orders/"+id+"/correction", body); w.Code != 422 {
		t.Fatalf("correction without a reason: %d %s", w.Code, w.Body)
	}
	body["details"] = map[string]any{"customer": "Петренко Олена", "certificate": "1-СР №000000", "cemetery_id": testCemetery, "burial_time": "15:00", "signer": "Т.П.Люлько", "row": "4", "ribbons": []string{"Від дружини", "Від дітей"}}
	bad := f.draftBody(d["revision"], "13:00")
	bad["details"] = map[string]any{"customer": "Петренко Олена", "cemetery_id": testHall}
	bad["reason"] = "перевірка кладовища"
	if w := f.post(f.desk, "POST", "/api/v1/orders/"+id+"/correction", bad); w.Code != 422 || !strings.Contains(w.Body.String(), "cemetery_id") {
		t.Fatalf("a hall as the cemetery: %d %s", w.Code, w.Body)
	}
	body["reason"] = "родина попросила пізніше"
	d = f.call(f.desk, "POST", "/api/v1/orders/"+id+"/correction", body, 200)
	hist := d["history"].([]any)
	last := hist[len(hist)-1].(map[string]any)
	lines := strings.Join(toStrings(last["lines"]), "|")
	if last["kind"] != "correction" || last["note"] != "родина попросила пізніше" || !strings.Contains(lines, "Хрест: ×1 → ×2") ||
		!strings.Contains(lines, "11:00 → Зал №1, 13:00") || !strings.Contains(lines, "Ряд: 3 → 4") || !strings.Contains(lines, "Написи на стрічках: Від дружини → Від дружини | Від дітей") ||
		len(d["details"].(map[string]any)["ribbons"].([]any)) != 2 || d["details"].(map[string]any)["cemetery"] == "" || num(d["prepared_count"]) != 1 {
		t.Fatalf("correction: %v", last)
	}
	// Rituals: own with names and sum; the other division sees the hall busy without a name.
	rit := f.call(f.desk, "GET", "/api/v1/orders/rituals?from="+day+"&days=1", nil, 200)["items"].([]any)
	if len(rit) != 1 || rit[0].(map[string]any)["deceased"] != "Петренко Петро" || num(rit[0].(map[string]any)["sum_cents"]) != 210000 ||
		rit[0].(map[string]any)["prepared"] != "1/1" {
		t.Fatalf("rituals: %v", rit)
	}
	ritB := f.call(f.other, "GET", "/api/v1/orders/rituals?from="+day+"&days=1", nil, 200)["items"].([]any)
	if len(ritB) != 1 || ritB[0].(map[string]any)["hidden"] != true || ritB[0].(map[string]any)["deceased"] != "" {
		t.Fatalf("other division's view: %v", ritB)
	}
	// Cancel releases transport.
	d = f.call(f.desk, "POST", "/api/v1/orders/"+id+"/cancel", map[string]any{"reason": "родина відмовилась"}, 200)
	if d["status"] != "cancelled" || d["transport"] != nil {
		t.Fatalf("cancel: %v", d)
	}
	// A draft is deleted; a placed one is not.
	f.call(f.other, "DELETE", "/api/v1/orders/"+id2, nil, 200)
	if w := f.e.do("GET", "/api/v1/orders/"+id2, "", nil, f.other); w.Code != 404 {
		t.Fatalf("deleted draft: %d", w.Code)
	}
	if w := f.post(f.desk, "DELETE", "/api/v1/orders/"+id, nil); w.Code != 409 {
		t.Fatalf("delete placed: %d", w.Code)
	}
}

func TestOrderCompleteChecksCompletenessAndKeepsTheDraftOnABusySlot(t *testing.T) {
	f := newOrdersFixture(t)
	// The hall is taken by a desk's own transport order at 10:00.
	f.call(f.desks.a, "POST", "/api/v1/transport/orders", ritualOrder("Інший", "АА 1001 АА", "09:00", testHall, "10:00"), 200)
	d := f.call(f.desk, "POST", "/api/v1/orders/drafts", map[string]any{"service_date": day}, 201)
	id := strconv.Itoa(int(num(d["id"])))
	if w := f.post(f.desk, "POST", "/api/v1/orders/"+id+"/complete", map[string]any{"revision": d["revision"]}); w.Code != 422 ||
		!strings.Contains(w.Body.String(), "ПІБ") {
		t.Fatalf("incomplete: %d %s", w.Code, w.Body)
	}
	d = f.call(f.desk, "PUT", "/api/v1/orders/"+id+"/draft", f.draftBody(d["revision"], "10:30"), 200)
	if w := f.post(f.desk, "POST", "/api/v1/orders/"+id+"/complete", map[string]any{"revision": d["revision"]}); w.Code != 409 ||
		!strings.Contains(w.Body.String(), "зайнятий") {
		t.Fatalf("busy hall: %d %s", w.Code, w.Body)
	}
	if got := f.call(f.desk, "GET", "/api/v1/orders/"+id, nil, 200); got["status"] != "draft" {
		t.Fatalf("draft kept: %v", got["status"])
	}
}

func toStrings(v any) []string {
	var out []string
	for _, x := range v.([]any) {
		out = append(out, x.(string))
	}
	return out
}

// A retried create (the first one reached the server, its reply was lost) returns the same draft instead of a
// second one, with the retry's content; another device's key makes its own draft.
func TestOrderDraftCreateIsIdempotentByClientKey(t *testing.T) {
	f := newOrdersFixture(t)
	first := f.call(f.desk, "POST", "/api/v1/orders/drafts", map[string]any{"service_date": day, "client_key": "device-key-0001"}, 201)
	again := f.call(f.desk, "POST", "/api/v1/orders/drafts", map[string]any{"service_date": day, "deceased": "Петренко Петро", "client_key": "device-key-0001"}, 200)
	if num(again["id"]) != num(first["id"]) || again["deceased"] != "Петренко Петро" {
		t.Fatalf("retried create: %v vs %v", first["id"], again)
	}
	drafts := f.call(f.desk, "GET", "/api/v1/orders/drafts", nil, 200)["items"].([]any)
	if len(drafts) != 1 {
		t.Fatalf("one draft expected, got %d", len(drafts))
	}
	// Once a colleague has saved it, a late retry changes nothing.
	id := strconv.Itoa(int(num(again["id"])))
	f.call(f.desk, "PUT", "/api/v1/orders/"+id+"/draft", map[string]any{"revision": again["revision"], "service_date": day, "deceased": "Інше"}, 200)
	late := f.call(f.desk, "POST", "/api/v1/orders/drafts", map[string]any{"service_date": day, "deceased": "Петренко Петро", "client_key": "device-key-0001"}, 200)
	if late["deceased"] != "Інше" {
		t.Fatalf("late retry overwrote a later save: %v", late["deceased"])
	}
	other := f.call(f.desk, "POST", "/api/v1/orders/drafts", map[string]any{"service_date": day, "client_key": "device-key-0002"}, 201)
	if num(other["id"]) == num(first["id"]) {
		t.Fatal("another key must make another draft")
	}
	// Another user's same key is theirs, not this draft.
	mine := f.call(f.other, "POST", "/api/v1/orders/drafts", map[string]any{"service_date": day, "client_key": "device-key-0001"}, 201)
	if num(mine["id"]) == num(first["id"]) {
		t.Fatal("a key is per user")
	}
	if w := f.post(f.desk, "POST", "/api/v1/orders/drafts", map[string]any{"service_date": day, "client_key": "bad key!"}); w.Code != 422 {
		t.Fatalf("malformed key: %d %s", w.Code, w.Body)
	}
}

// «Коригування» of goods only does not touch transport: it works when the car is already on the road, and a
// dispatcher's later change stays. A transport change on the road is still refused.
func TestGoodsOnlyCorrectionLeavesTransportAlone(t *testing.T) {
	f := newOrdersFixture(t)
	d := f.call(f.desk, "POST", "/api/v1/orders/drafts", map[string]any{"service_date": day}, 201)
	id := strconv.Itoa(int(num(d["id"])))
	d = f.call(f.desk, "PUT", "/api/v1/orders/"+id+"/draft", f.draftBody(d["revision"], "10:00"), 200)
	d = f.call(f.desk, "POST", "/api/v1/orders/"+id+"/complete", map[string]any{"revision": d["revision"]}, 200)
	// The dispatcher moved the ritual and sent the car on its way.
	if _, err := f.e.st.W.Exec("UPDATE transport_orders SET ritual_time = '10:30', status = 'in_progress' WHERE source_ref = ?", "orders:"+id); err != nil {
		t.Fatal(err)
	}
	var events int
	f.e.st.R.QueryRow("SELECT COUNT(*) FROM transport_order_events e JOIN transport_orders o ON o.id = e.order_id WHERE o.source_ref = ?", "orders:"+id).Scan(&events)
	items := d["items"].([]any)
	body := f.draftBody(d["revision"], "10:00")
	body["items"] = []map[string]any{{"id": num(items[0].(map[string]any)["id"]), "product_id": f.coffin, "quantity": 2},
		{"id": num(items[1].(map[string]any)["id"]), "product_id": f.cross, "quantity": 1}}
	body["reason"] = "ще одна труна"
	d = f.call(f.desk, "POST", "/api/v1/orders/"+id+"/correction", body, 200)
	hist := d["history"].([]any)
	lines := strings.Join(toStrings(hist[len(hist)-1].(map[string]any)["lines"]), "|")
	if !strings.Contains(lines, "×1 → ×2") || strings.Contains(lines, "Транспорт") || strings.Contains(lines, "10:00") {
		t.Fatalf("goods-only correction lines: %s", lines)
	}
	var ritual, status string
	var after int
	f.e.st.R.QueryRow("SELECT ritual_time, status FROM transport_orders WHERE source_ref = ?", "orders:"+id).Scan(&ritual, &status)
	f.e.st.R.QueryRow("SELECT COUNT(*) FROM transport_order_events e JOIN transport_orders o ON o.id = e.order_id WHERE o.source_ref = ?", "orders:"+id).Scan(&after)
	if ritual != "10:30" || status != "in_progress" || after != events {
		t.Fatalf("transport touched: ritual %s status %s events %d→%d", ritual, status, events, after)
	}
	moved := f.draftBody(d["revision"], "12:00")
	moved["items"] = body["items"]
	moved["reason"] = "інший час"
	if w := f.post(f.desk, "POST", "/api/v1/orders/"+id+"/correction", moved); w.Code != 409 || !strings.Contains(w.Body.String(), "в дорозі") {
		t.Fatalf("transport change on the road: %d %s", w.Code, w.Body)
	}
}

// Two staff of one division on one draft: after a colleague's save, «Готово» or a save from the older revision is
// refused with the colleague's name, and nothing is booked.
func TestOrderDeskTwoStaffOneDraft(t *testing.T) {
	f := newOrdersFixture(t)
	f.e.addUser("od_a2", "Марія", "Order-desk-a2", &f.orgA, "organisation", "orders.create", "orders.view")
	colleague := sessionCookie(f.e.login("od_a2", "Order-desk-a2"))
	d := f.call(f.desk, "POST", "/api/v1/orders/drafts", map[string]any{"service_date": day}, 201)
	id := strconv.Itoa(int(num(d["id"])))
	d = f.call(f.desk, "PUT", "/api/v1/orders/"+id+"/draft", f.draftBody(d["revision"], "10:00"), 200)
	mine := d["revision"]
	f.call(colleague, "PUT", "/api/v1/orders/"+id+"/draft", f.draftBody(mine, "11:00"), 200)
	for _, w := range []*httptest.ResponseRecorder{
		f.post(f.desk, "POST", "/api/v1/orders/"+id+"/complete", map[string]any{"revision": mine}),
		f.post(f.desk, "PUT", "/api/v1/orders/"+id+"/draft", f.draftBody(mine, "10:00")),
	} {
		if w.Code != 409 || !strings.Contains(w.Body.String(), "revision_conflict") || !strings.Contains(w.Body.String(), "Марія") {
			t.Fatalf("stale write: %d %s", w.Code, w.Body)
		}
	}
	var booked int
	f.e.st.R.QueryRow("SELECT COUNT(*) FROM transport_orders WHERE source_ref = ?", "orders:"+id).Scan(&booked)
	if got := f.call(f.desk, "GET", "/api/v1/orders/"+id, nil, 200); got["status"] != "draft" || booked != 0 {
		t.Fatalf("placed from a stale revision: %v, %d bookings", got["status"], booked)
	}
}

// A correction carries over only what the desk changed: the ritual the dispatcher moved, the car they gave and the
// manual trip length stay when the desk fixes a name, and stay in the parts it left alone when it changes another.
func TestCorrectionKeepsTheDispatchersChanges(t *testing.T) {
	f := newOrdersFixture(t)
	other := f.v2.car("АА 7002 АА")
	d := f.call(f.desk, "POST", "/api/v1/orders/drafts", map[string]any{"service_date": day}, 201)
	id := strconv.Itoa(int(num(d["id"])))
	d = f.call(f.desk, "PUT", "/api/v1/orders/"+id+"/draft", f.draftBody(d["revision"], "10:00"), 200)
	d = f.call(f.desk, "POST", "/api/v1/orders/"+id+"/complete", map[string]any{"revision": d["revision"]}, 200)
	if _, err := f.e.st.W.Exec(`UPDATE transport_orders SET ritual_time = '13:00', carriers_time = '14:00', trip_minutes = 150,
		carriers_car_id = ?, carriers_car = 'АА 7002 АА' WHERE source_ref = ?`, other, "orders:"+id); err != nil {
		t.Fatal(err)
	}
	correct := func(change func(map[string]any)) (ritual, name string, carID int64, count, trip int) {
		t.Helper()
		body := f.draftBody(d["revision"], "10:00")
		body["items"] = keepItems(d)
		body["reason"] = "уточнення родини"
		change(body)
		d = f.call(f.desk, "POST", "/api/v1/orders/"+id+"/correction", body, 200)
		if err := f.e.st.R.QueryRow("SELECT ritual_time, deceased, carriers_car_id, carriers_count, trip_minutes FROM transport_orders WHERE source_ref = ?",
			"orders:"+id).Scan(&ritual, &name, &carID, &count, &trip); err != nil {
			t.Fatal(err)
		}
		return
	}
	ritual, name, car, count, trip := correct(func(b map[string]any) { b["deceased"] = "Петренко Павло" })
	if ritual != "13:00" || name != "Петренко Павло" || car != other || count != 4 || trip != 150 {
		t.Fatalf("name only: ritual %s name %s car %d count %d trip %d", ritual, name, car, count, trip)
	}
	ritual, _, car, count, trip = correct(func(b map[string]any) {
		b["deceased"] = "Петренко Павло"
		b["booking"].(map[string]any)["carriers"].(map[string]any)["count"] = 6
	})
	if ritual != "13:00" || car != other || count != 6 || trip != 150 {
		t.Fatalf("crew only: ritual %s car %d count %d trip %d", ritual, car, count, trip)
	}
	ritual, _, car, _, _ = correct(func(b map[string]any) {
		b["deceased"] = "Петренко Павло"
		b["booking"].(map[string]any)["ritual"].(map[string]any)["start"] = "11:00"
		b["booking"].(map[string]any)["carriers"].(map[string]any)["count"] = 6
	})
	if ritual != "11:00" || car != other {
		t.Fatalf("the desk's own new time wins: ritual %s car %d", ritual, car)
	}
}

func keepItems(d map[string]any) []map[string]any {
	var out []map[string]any
	for _, x := range d["items"].([]any) {
		it := x.(map[string]any)
		out = append(out, map[string]any{"id": it["id"], "product_id": it["product_id"], "quantity": it["quantity"]})
	}
	return out
}

// A product that is only in client orders is archived, not deleted for good.
func TestProductInAnOrderIsArchived(t *testing.T) {
	f := newOrdersFixture(t)
	f.e.addUser("cat", "Каталог", "Catalog-pass1", nil, "platform", "reports.catalog.manage")
	cat := sessionCookie(f.e.login("cat", "Catalog-pass1"))
	d := f.call(f.desk, "POST", "/api/v1/orders/drafts", map[string]any{"service_date": day}, 201)
	f.call(f.desk, "PUT", "/api/v1/orders/"+strconv.Itoa(int(num(d["id"])))+"/draft", f.draftBody(d["revision"], "10:00"), 200)
	if out := f.call(cat, "DELETE", "/api/v1/admin/products/"+strconv.FormatInt(int64(f.coffin), 10), nil, 200); out["archived"] != true {
		t.Fatalf("deleted for good: %v", out)
	}
}

// The desk records the payment of a placed order with the car already on the road, and nothing but the payment changes.
// Someone who only sees or prepares orders cannot, and another division's desk cannot reach the order.
func TestTheDeskRecordsThePayment(t *testing.T) {
	f := newOrdersFixture(t)
	f.e.addUser("store_a", "Склад А", "Storage-a-1x", &f.orgA, "organisation", "orders.view", "orders.prepare")
	f.e.addUser("desk_two", "Стіл Б", "Desktwo-b-1x", &f.orgB, "organisation", "orders.create")
	store, deskB := sessionCookie(f.e.login("store_a", "Storage-a-1x")), sessionCookie(f.e.login("desk_two", "Desktwo-b-1x"))
	d := f.call(f.desk, "POST", "/api/v1/orders/drafts", map[string]any{"service_date": day}, 201)
	id := strconv.Itoa(int(num(d["id"])))
	d = f.call(f.desk, "PUT", "/api/v1/orders/"+id+"/draft", f.draftBody(d["revision"], "10:00"), 200)
	f.call(f.desk, "POST", "/api/v1/orders/"+id+"/complete", map[string]any{"revision": d["revision"]}, 200)
	if _, err := f.e.st.W.Exec("UPDATE transport_orders SET status = 'in_progress' WHERE source_ref = ?", "orders:"+id); err != nil {
		t.Fatal(err)
	}
	if w := f.post(store, "POST", "/api/v1/orders/"+id+"/payment", map[string]any{"payment": "cash"}); w.Code != 403 {
		t.Fatalf("payment without the right to take orders: %d", w.Code)
	}
	if w := f.post(deskB, "POST", "/api/v1/orders/"+id+"/payment", map[string]any{"payment": "cash"}); w.Code != 404 {
		t.Fatalf("other division: %d", w.Code)
	}
	d = f.call(f.desk, "POST", "/api/v1/orders/"+id+"/payment", map[string]any{"payment": "cash", "receipt_no": "000901", "receipt_date": day}, 200)
	det := d["details"].(map[string]any)
	if det["payment"] != "cash" || det["receipt_no"] != "000901" || det["customer"] != "Петренко Олена" {
		t.Fatalf("details after payment: %v", det)
	}
	hist := d["history"].([]any)
	last := hist[len(hist)-1].(map[string]any)
	if last["kind"] != "payment" {
		t.Fatalf("history: %v", last)
	}
	var status string
	f.e.st.R.QueryRow("SELECT status FROM transport_orders WHERE source_ref = ?", "orders:"+id).Scan(&status)
	if status != "in_progress" {
		t.Fatalf("transport status %s", status)
	}
	if w := f.post(f.desk, "POST", "/api/v1/orders/"+id+"/payment", map[string]any{"payment": "cash", "receipt_no": "000901", "receipt_date": day}); w.Code != 422 && w.Code != 400 {
		t.Fatalf("no-change payment: %d", w.Code)
	}
}
