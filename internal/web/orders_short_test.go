package web

import (
	"context"
	"strings"
	"testing"
	"time"
)

// Minimal contracts, slots booked ahead, contract numbers, private providers and the one rituals schedule.

func (f *ordersFixture) schedule(c string, t *testing.T) []map[string]any {
	t.Helper()
	cookie := f.desk
	if c == "other" {
		cookie = f.other
	}
	var out []map[string]any
	for _, x := range f.call(cookie, "GET", "/api/v1/orders/rituals?from="+day+"&days=1", nil, 200)["items"].([]any) {
		out = append(out, x.(map[string]any))
	}
	return out
}

func problemFields(d map[string]any) string {
	var out []string
	for _, p := range d["problems"].([]any) {
		out = append(out, p.(map[string]any)["field"].(string))
	}
	return strings.Join(out, ",")
}

// minimal is the owner's example of a contract that is valid to sign: no hall, no cars, no grave plot, no payment.
func (f *ordersFixture) minimal(rev any) map[string]any {
	return map[string]any{"revision": rev, "service_date": day, "deceased": "Петренко Олена Іванівна",
		"details": map[string]any{"customer": "Коваль Марина", "certificate": "1-СР №000000", "cemetery_id": testCemetery, "burial_time": "15:00",
			"service_address": "МОРГ СМЕ", "signer": "Т.П.Люлько"},
		"items": []map[string]any{{"product_id": f.coffin, "quantity": 1}}}
}

func with(body map[string]any, key string, v any) map[string]any {
	body[key] = v
	return body
}

func TestMinimalContractIsPlacedAndTransportFollows(t *testing.T) {
	f := newOrdersFixture(t)
	d := f.call(f.desk, "POST", "/api/v1/orders/drafts", map[string]any{"service_date": day}, 201)
	path := orderPath(d)
	// Each of the example's fields is needed.
	for _, field := range []string{"customer", "certificate", "cemetery_id", "burial_time", "service_address", "signer"} {
		body := f.minimal(d["revision"])
		delete(body["details"].(map[string]any), field)
		d = f.call(f.desk, "PUT", path+"/draft", body, 200)
		if w := f.post(f.desk, "POST", path+"/complete", map[string]any{"revision": d["revision"]}); w.Code != 422 || !strings.Contains(w.Body.String(), `"`+field+`"`) {
			t.Fatalf("without %s: %d %s", field, w.Code, w.Body)
		}
	}
	d = f.call(f.desk, "PUT", path+"/draft", f.minimal(d["revision"]), 200)
	if problemFields(d) != "" {
		t.Fatalf("minimal: %s", problemFields(d))
	}
	d = f.call(f.desk, "POST", path+"/complete", map[string]any{"revision": d["revision"]}, 200)
	if d["status"] != "placed" || d["short"] != true || problemFields(d) != "booking" {
		t.Fatalf("placed: %v %s", d["short"], problemFields(d))
	}
	action := f.call(f.desk, "GET", "/api/v1/orders?status=action", nil, 200)["items"].([]any)
	if f.e.now.Format("2006-01-02") <= day && len(action) != 1 {
		t.Fatalf("not listed as unfinished: %v", action)
	}
	// It stands in the schedule at its hour, for its own division only.
	if s := f.schedule("desk", t); len(s) != 1 || s[0]["kind"] != "order" || s[0]["start"] != "15:00" || num(s[0]["place_id"]) != 0 {
		t.Fatalf("schedule: %v", s)
	}
	if s := f.schedule("other", t); len(s) != 0 {
		t.Fatalf("other division: %v", s)
	}

	// Adding the hall needs no reason. A half-made choice keeps the hall but books no transport.
	hall := map[string]any{"ritual": map[string]any{"place_id": testHall, "start": "12:00"}}
	fill := with(with(f.minimal(d["revision"]), "items", keepItems(d)), "booking", hall)
	d = f.call(f.desk, "POST", path+"/correction", fill, 200)
	if d["short"] != true || problemFields(d) != "booking" || d["transport"] != nil || d["reservation"].(map[string]any)["start"] != "12:00" {
		t.Fatalf("half-filled: %v %v", problemFields(d), d["reservation"])
	}
	if s := f.schedule("other", t); len(s) != 1 || s[0]["kind"] != "busy" || s[0]["start"] != "12:00" {
		t.Fatalf("the hall is taken for others: %v", s)
	}
	// What is written in the contract changes only with a reason, and cannot be lost even with one.
	lost := with(with(f.minimal(d["revision"]), "items", keepItems(d)), "deceased", "")
	for _, reason := range []string{"", "помилка в імені"} {
		if w := f.post(f.desk, "POST", path+"/correction", with(lost, "reason", reason)); w.Code != 422 {
			t.Fatalf("losing the name (%q): %d %s", reason, w.Code, w.Body)
		}
	}
	full := map[string]any{"ritual": hall["ritual"], "carriers": map[string]any{"count": 4, "final_kind": "cemetery", "place_id": testCemetery, "car_id": f.car}}
	fill = with(with(f.minimal(d["revision"]), "items", keepItems(d)), "booking", full)
	d = f.call(f.desk, "POST", path+"/correction", fill, 200)
	if d["short"] != false || d["reserved"] != false || d["transport"].(map[string]any)["status"] != "submitted" {
		t.Fatalf("complete: %v", d)
	}
	hist := d["history"].([]any)
	if last := hist[len(hist)-1].(map[string]any); last["kind"] != "filled" {
		t.Fatalf("history: %v", last)
	}
	// From now on it is an ordinary order: a change needs a reason.
	fill["revision"], fill["notes"] = d["revision"], "інше"
	if w := f.post(f.desk, "POST", path+"/correction", fill); w.Code != 422 || !strings.Contains(w.Body.String(), "reason") {
		t.Fatalf("correction without a reason: %d %s", w.Code, w.Body)
	}
}

// A private provider with its own car: the order takes only the hall, goods and services, and stays correctable.
func TestSettledOrderKeepsItsHallWithoutTransport(t *testing.T) {
	f := newOrdersFixture(t)
	hall := map[string]any{"ritual": map[string]any{"place_id": testHall, "start": "12:00"}}
	d := f.call(f.desk, "POST", "/api/v1/orders/drafts", with(f.minimal(nil), "booking",
		map[string]any{"ritual": hall["ritual"], "delivery": map[string]any{"time": "10:00"}}), 201)
	path := orderPath(d)
	d = f.call(f.desk, "POST", path+"/complete", map[string]any{"revision": d["revision"]}, 200)
	if w := f.post(f.desk, "POST", path+"/settle", nil); w.Code != 409 {
		t.Fatalf("a chosen delivery that nobody booked: %d", w.Code)
	}
	if w := f.post(f.other, "POST", path+"/settle", nil); w.Code != 404 {
		t.Fatalf("another division: %d", w.Code)
	}
	d = f.call(f.desk, "POST", path+"/correction", with(with(f.minimal(d["revision"]), "booking", hall), "items", keepItems(d)), 200)
	d = f.call(f.desk, "POST", path+"/settle", nil, 200)
	if d["short"] != false || d["reservation"] == nil || len(d["problems"].([]any)) != 0 {
		t.Fatalf("settled: %v", d)
	}
	change := with(with(f.minimal(d["revision"]), "booking", hall), "reason", "ще один вінок")
	change["items"] = []map[string]any{{"product_id": f.coffin, "quantity": 2}}
	d = f.call(f.desk, "POST", path+"/correction", change, 200)
	if d["short"] != false || d["transport"] != nil || d["reservation"].(map[string]any)["start"] != "12:00" {
		t.Fatalf("corrected: %v", d)
	}
	if s := f.schedule("other", t); len(s) != 1 || s[0]["kind"] != "busy" {
		t.Fatalf("the hall is still taken: %v", s)
	}
}

func TestSlotBookedAhead(t *testing.T) {
	f := newOrdersFixture(t)
	slot := func(at string, place int, details map[string]any) map[string]any {
		return map[string]any{"service_date": day, "reserve": true, "details": details, "client_key": "slot-" + strings.ReplaceAll(at, ":", ""),
			"booking": map[string]any{"ritual": map[string]any{"place_id": place, "start": at}}}
	}
	if w := f.post(f.desk, "POST", "/api/v1/orders/drafts", slot("10:00", testHall, nil)); w.Code != 422 || !strings.Contains(w.Body.String(), "для кого") {
		t.Fatalf("nobody to ask about it: %d %s", w.Code, w.Body)
	}
	if n := len(f.call(f.desk, "GET", "/api/v1/orders/drafts", nil, 200)["items"].([]any)); n != 0 {
		t.Fatalf("a refused booking left %d drafts", n)
	}
	body := slot("10:00", testHall, map[string]any{"contact": "067 111 22 33"})
	d := f.call(f.desk, "POST", "/api/v1/orders/drafts", body, 201)
	if d["reserved"] != true || d["reservation"].(map[string]any)["start"] != "10:00" {
		t.Fatalf("reserved: %v", d)
	}
	if again := f.call(f.desk, "POST", "/api/v1/orders/drafts", body, 200); again["id"] != d["id"] || again["reserved"] != true {
		t.Fatalf("a retried booking: %v", again)
	}
	d = f.call(f.desk, "GET", orderPath(d), nil, 200)
	// It outlives the 20 minutes, and nobody else gets the hall.
	f.e.now = f.e.now.Add(time.Hour)
	if w := f.post(f.other, "POST", "/api/v1/orders/drafts", slot("10:30", testHall, map[string]any{"contact": "Б"})); w.Code != 409 || !strings.Contains(w.Body.String(), "заздалегідь") {
		t.Fatalf("a taken hall: %d %s", w.Code, w.Body)
	}
	if w := f.post(f.desk, "POST", orderPath(d)+"/hold", nil); w.Code != 409 {
		t.Fatalf("a 20-minute hold must not replace it: %d", w.Code)
	}
	s := f.schedule("desk", t)
	if len(s) != 1 || s[0]["kind"] != "reservation" || s[0]["deceased"] != "067 111 22 33" || s[0]["order_id"] != d["id"] {
		t.Fatalf("schedule: %v", s)
	}
	// Moving to a taken time keeps the old slot and the typed text; moving to a free one moves it.
	f.call(f.other, "POST", "/api/v1/orders/drafts", slot("14:00", testHall, map[string]any{"contact": "Б"}), 201)
	mv := slot("14:30", testHall, map[string]any{"contact": "067 111 22 33", "customer": "Олена"})
	mv["revision"] = d["revision"]
	d = f.call(f.desk, "PUT", orderPath(d)+"/draft", mv, 200)
	if note, _ := d["reserve_note"].(string); note == "" || d["reservation"].(map[string]any)["start"] != "10:00" || d["details"].(map[string]any)["customer"] != "Олена" {
		t.Fatalf("a taken new time: %v", d)
	}
	mv = slot("16:00", testHall, map[string]any{"contact": "067 111 22 33"})
	mv["revision"] = d["revision"]
	d = f.call(f.desk, "PUT", orderPath(d)+"/draft", mv, 200)
	if d["reservation"].(map[string]any)["start"] != "16:00" {
		t.Fatalf("moved: %v", d["reservation"])
	}
	// A slot without a hall stands in the schedule too, for its own division only.
	f.call(f.desk, "POST", "/api/v1/orders/drafts", slot("08:00", 0, map[string]any{"contact": "В"}), 201)
	if s = f.schedule("desk", t); len(s) != 3 || s[0]["start"] != "08:00" || num(s[0]["place_id"]) != 0 || s[0]["end"] != "09:00" || s[1]["kind"] != "busy" {
		t.Fatalf("schedule: %v", s)
	}
	if s = f.schedule("other", t); len(s) != 2 {
		t.Fatalf("other division's schedule: %v", s)
	}
	// Released.
	d = f.call(f.desk, "DELETE", orderPath(d)+"/hold", nil, 200)
	if d["reserved"] != false || d["hold_until"] != nil {
		t.Fatalf("released: %v", d)
	}
	past := slot("10:00", testHall, map[string]any{"contact": "Г"})
	past["service_date"], past["client_key"] = "2020-01-01", "slot-past"
	if w := f.post(f.desk, "POST", "/api/v1/orders/drafts", past); w.Code < 400 || w.Code >= 500 {
		t.Fatalf("a past day: %d", w.Code)
	}
}

// A ritual ordered in the transport form is in the same schedule, without an order to open.
func TestScheduleShowsRitualsFromTheTransportForm(t *testing.T) {
	f := newOrdersFixture(t)
	f.call(f.desks.a, "POST", "/api/v1/transport/orders", ritualOrder("Сидоренко", "АА 1001 АА", "09:00", testHall, "10:00"), 200)
	s := f.schedule("desk", t)
	if len(s) != 1 || s[0]["kind"] != "transport" || s[0]["deceased"] != "Сидоренко" || num(s[0]["order_id"]) != 0 {
		t.Fatalf("schedule: %v", s)
	}
	if s = f.schedule("other", t); len(s) != 1 || s[0]["hidden"] != true || s[0]["deceased"] != "" {
		t.Fatalf("other division: %v", s)
	}
}

func TestContractNumbersAndProviders(t *testing.T) {
	f := newOrdersFixture(t)
	if w := f.e.do("GET", "/api/v1/order-settings", "", nil, f.desk); w.Code != 403 {
		t.Fatalf("a desk opens the settings: %d", w.Code)
	}
	set := f.call(f.boss, "POST", "/api/v1/order-settings/providers", map[string]any{"name": "  Служба   «Спокій» "}, 200)
	p := set["providers"].([]any)[0].(map[string]any)
	if p["name"] != "Служба «Спокій»" {
		t.Fatalf("provider: %v", p)
	}
	if w := f.post(f.boss, "POST", "/api/v1/order-settings/providers", map[string]any{"name": "СЛУЖБА «спокій»"}); w.Code != 409 {
		t.Fatalf("same name twice: %d", w.Code)
	}
	f.call(f.boss, "PUT", "/api/v1/order-settings/numbering/"+itoa(int(f.orgA)), map[string]any{"auto": true, "prefix": "А-", "next": 118}, 200)
	if w := f.post(f.boss, "PUT", "/api/v1/order-settings/numbering/"+itoa(int(f.orgA)), map[string]any{"auto": true, "next": 0}); w.Code != 422 {
		t.Fatalf("next 0: %d", w.Code)
	}
	cat := f.call(f.desk, "GET", "/api/v1/orders/catalog", nil, 200)
	if cat["next_number"] != "А-118" || len(cat["providers"].([]any)) != 1 {
		t.Fatalf("catalogue: %v", cat)
	}
	// Where numbers are typed by hand, a contract without one is not placed.
	f.call(f.boss, "PUT", "/api/v1/order-settings/numbering/"+itoa(int(f.orgB)), map[string]any{"auto": false, "prefix": "", "next": 1}, 200)
	theirs := f.call(f.other, "POST", "/api/v1/orders/drafts", f.minimal(nil), 201)
	if w := f.post(f.other, "POST", orderPath(theirs)+"/complete", map[string]any{"revision": theirs["revision"]}); w.Code != 422 || !strings.Contains(w.Body.String(), "contract_no") {
		t.Fatalf("no number: %d %s", w.Code, w.Body)
	}
	if c := f.call(f.other, "GET", "/api/v1/orders/catalog", nil, 200); c["next_number"] != "" {
		t.Fatalf("another division's numbers: %v", c["next_number"])
	}
	place := func(no string, provider any) map[string]any {
		body := f.minimal(nil)
		det := with(body["details"].(map[string]any), "contract_no", no)
		if provider != nil {
			det["provider_id"] = provider
		}
		return f.call(f.desk, "POST", "/api/v1/orders/drafts", body, 201)
	}
	number := func(d map[string]any) string { return d["details"].(map[string]any)["contract_no"].(string) }
	finish := func(d map[string]any) map[string]any {
		return f.call(f.desk, "POST", orderPath(d)+"/complete", map[string]any{"revision": d["revision"]}, 200)
	}
	// A typed number wins and is skipped by the counter; an empty one is given.
	one := finish(place("А-118", p["id"]))
	if number(one) != "А-118" || one["details"].(map[string]any)["provider"] != "Служба «Спокій»" {
		t.Fatalf("typed: %v", one["details"])
	}
	if two := finish(place("", nil)); number(two) != "А-119" {
		t.Fatalf("given: %s", number(two))
	}
	dup := place("А-119", nil)
	if w := f.post(f.desk, "POST", orderPath(dup)+"/complete", map[string]any{"revision": dup["revision"]}); w.Code != 422 || !strings.Contains(w.Body.String(), "contract_no") {
		t.Fatalf("a number twice: %d %s", w.Code, w.Body)
	}
	// Archived: no longer offered, but the order keeps its tag.
	f.call(f.boss, "PUT", "/api/v1/order-settings/providers/"+itoa(int(num(p["id"]))), map[string]any{"name": "Інша назва", "archived": true}, 200)
	if got := f.call(f.desk, "GET", orderPath(one), nil, 200); got["details"].(map[string]any)["provider"] != "Служба «Спокій»" {
		t.Fatalf("tag after archiving: %v", got["details"])
	}
	bad := map[string]any{"service_date": day, "details": map[string]any{"provider_id": p["id"]}}
	if w := f.post(f.desk, "POST", "/api/v1/orders/drafts", bad); w.Code != 422 {
		t.Fatalf("an archived provider: %d", w.Code)
	}
}

func TestUnfinishedOrdersAreRemindedOnceADayWithoutNames(t *testing.T) {
	f := newOrdersFixture(t)
	d := f.call(f.desk, "POST", "/api/v1/orders/drafts", with(f.minimal(nil), "deceased", "Таємний"), 201)
	f.call(f.desk, "POST", orderPath(d)+"/complete", map[string]any{"revision": d["revision"]}, 200)
	at, _ := time.Parse("2006-01-02 15:04", day+" 14:00")
	count := func() (n int) {
		if err := f.e.st.R.QueryRow("SELECT COUNT(*) FROM notifications WHERE kind = 'orders.unfinished'").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	run := func(now time.Time) {
		if err := (&App{Deps: f.e.deps}).runDailyReminders(context.Background(), now); err != nil {
			t.Fatal(err)
		}
	}
	run(at.AddDate(0, 0, -20))
	if count() != 0 {
		t.Fatal("reminded three weeks ahead")
	}
	run(at.AddDate(0, 0, -3))
	run(at.AddDate(0, 0, -3))
	if count() != 1 {
		t.Fatalf("reminders: %d", count())
	}
	if _, body, link := f.lastNote("od_a", "orders.unfinished"); strings.Contains(body, "Таємний") || !strings.Contains(body, "1") || link == "" {
		t.Fatalf("reminder: %q %q", body, link)
	}
}
