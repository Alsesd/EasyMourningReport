package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Transport v3: places, the ritual, one car booking from pickup to the final point, the weekly time sheet and the
// manual override.

type v3 struct {
	*desks
	fixer *http.Cookie // holds only transport.orders.override
	mgr   *http.Cookie // holds only transport.orders.manage
}

func newV3(t *testing.T) *v3 { return newV3With(t, nil) }

func newV3With(t *testing.T, mut func(*Deps)) *v3 {
	d := newDesksWith(t, mut)
	d.e.addUser("fixer", "Коригувальник", "Fixer-pass1", nil, "platform", "transport.orders.override")
	d.e.addUser("mgr", "Диспетчер", "Mgr-pass1", nil, "platform", "transport.orders.manage")
	return &v3{desks: d, fixer: sessionCookie(d.e.login("fixer", "Fixer-pass1")), mgr: sessionCookie(d.e.login("mgr", "Mgr-pass1"))}
}

func (v *v3) call(c *http.Cookie, method, path string, body any, want int) map[string]any {
	v.e.t.Helper()
	var w *httptest.ResponseRecorder
	if body != nil {
		w = v.post(c, method, path, body)
	} else {
		w = v.e.do(method, path, "", nil, c)
	}
	if w.Code != want {
		v.e.t.Fatalf("%s %s: %d (want %d) %s", method, path, w.Code, want, w.Body)
	}
	var out map[string]any
	json.Unmarshal(w.Body.Bytes(), &out)
	return out
}

// ritualOrder is an order with a delivery at deliver, a ritual in place at ritualAt and the carrying-out by the same
// car to the test cemetery.
func ritualOrder(name, car, deliver string, place int, ritualAt string) map[string]any {
	o := order(day, name, "d"+deliver, "c00:00")
	withCar(o, car)
	delete(o["delivery"].(map[string]any), "destination")
	c := o["carriers"].(map[string]any)
	delete(c, "time")
	delete(c, "departure")
	o["ritual"] = map[string]any{"place_id": place, "time": ritualAt}
	return o
}

func errorLocs(t *testing.T, body string) []string {
	t.Helper()
	var e struct {
		Errors []struct {
			Loc []any  `json:"loc"`
			Msg string `json:"msg"`
		} `json:"errors"`
	}
	json.Unmarshal([]byte(body), &e)
	var out []string
	for _, x := range e.Errors {
		var parts []string
		for _, p := range x.Loc {
			if s, ok := p.(string); ok {
				parts = append(parts, s)
			}
		}
		out = append(out, strings.Join(parts, ".")+": "+x.Msg)
	}
	return out
}

func TestPlacesAreKeptByTheDispatcherAndReadByEveryone(t *testing.T) {
	v := newV3(t)
	hall := v.call(v.mgr, "POST", "/api/v1/transport/places", map[string]any{"kind": "mourning_house", "name": "  Зал   «Світлиця» ", "address": "вул. Квітуча, 12"}, 200)
	if hall["name"] != "Зал «Світлиця»" || hall["kind"] != "mourning_house" || hall["address"] != "вул. Квітуча, 12" || hall["active"] != true || hall["note"] != "" {
		t.Fatalf("%v", hall)
	}
	v.call(v.mgr, "POST", "/api/v1/transport/places", map[string]any{"kind": "mourning_house", "name": "зал «світлиця»"}, 409)
	v.call(v.mgr, "POST", "/api/v1/transport/places", map[string]any{"kind": "morgue", "name": "Зал «Світлиця»"}, 200) // another kind
	v.call(v.mgr, "POST", "/api/v1/transport/places", map[string]any{"kind": "church", "name": "Церква"}, 422)
	v.call(v.mgr, "POST", "/api/v1/transport/places", map[string]any{"kind": "cemetery", "name": " Я "}, 422)
	v.call(v.mgr, "POST", "/api/v1/transport/places", map[string]any{"kind": "cemetery", "name": strings.Repeat("я", 201)}, 422)
	for _, c := range []*http.Cookie{v.a, v.view, v.fixer} {
		v.call(c, "POST", "/api/v1/transport/places", map[string]any{"kind": "cemetery", "name": "Лісове"}, 403)
	}
	pid := itoa(int(num(hall["id"])))
	v.call(v.a, "PATCH", "/api/v1/transport/places/"+pid, map[string]any{"active": false}, 403)
	v.call(v.mgr, "PATCH", "/api/v1/transport/places/"+pid, map[string]any{"name": "Морг №1"}, 200) // the test morgue is another kind
	v.call(v.mgr, "PATCH", "/api/v1/transport/places/"+pid, map[string]any{"name": "зал №1"}, 409)
	off := v.call(v.mgr, "PATCH", "/api/v1/transport/places/"+pid, map[string]any{"active": false, "note": "ремонт", "kind": "cemetery"}, 200)
	if off["active"] != false || off["note"] != "ремонт" || off["kind"] != "mourning_house" || off["name"] != "Морг №1" {
		t.Fatalf("kind cannot change: %v", off)
	}
	v.call(v.mgr, "PATCH", "/api/v1/transport/places/999", map[string]any{"active": false}, 404)
	// Everyone with a transport permission reads the list (inactive included), grouped by kind, then by name.
	for _, c := range []*http.Cookie{v.a, v.view, v.fixer, v.mgr} {
		items := v.call(c, "GET", "/api/v1/transport/places", nil, 200)["items"].([]any)
		var got []string
		for _, it := range items {
			m := it.(map[string]any)
			got = append(got, m["kind"].(string)+":"+m["name"].(string))
		}
		if strings.Join(got, "|") != "mourning_house:Зал №1|mourning_house:Морг №1|morgue:Зал «Світлиця»|morgue:Морг №1|cemetery:Байкове кладовище" {
			t.Fatalf("places: %v", got)
		}
	}
	if n := count(v.e, "SELECT COUNT(*) FROM audit_log WHERE action IN ('додано місце', 'змінено місце')"); n != 4 {
		t.Fatalf("audit rows: %d", n)
	}
}

func TestAnOrderWithARitualAndAFinalPoint(t *testing.T) {
	v := newV3(t)
	body := ritualOrder("Іваненко", "АА 1234 ВВ", "09:00", testHall, "10:00")
	body["carriers"].(map[string]any)["time"] = "08:00" // ignored: the carrying follows the ritual
	o := v.call(v.a, "POST", "/api/v1/transport/orders", body, 200)
	rt := o["ritual"].(map[string]any)
	if num(rt["place_id"]) != testHall || rt["place"] != "Зал №1" || rt["place_kind"] != "mourning_house" || rt["time"] != "10:00" || rt["end"] != "11:00" || num(rt["minutes"]) != 60 {
		t.Fatalf("ritual: %v", rt)
	}
	d, c := o["delivery"].(map[string]any), o["carriers"].(map[string]any)
	if d["destination"] != "Зал №1" || c["departure"] != "Зал №1" || c["time"] != "11:00" || c["time_from_ritual"] != true || c["cemetery_number"] != "" {
		t.Fatalf("defaults from the ritual: %v %v", d, c)
	}
	f := c["final"].(map[string]any)
	if f["kind"] != "cemetery" || num(f["place_id"]) != testCemetery || f["place"] != "Байкове кладовище" {
		t.Fatalf("final: %v", f)
	}
	cb := o["car_bookings"].([]any)
	if num(o["trip_minutes"]) != 120 || o["can_override"] != false || len(cb) != 1 {
		t.Fatalf("%v", o)
	}
	if b := cb[0].(map[string]any); b["part"] != "route" || b["start"] != day+"T09:00" || b["end"] != day+"T13:00" || b["car_number"] != "АА 1234 ВВ" {
		t.Fatalf("one car booking from pickup to the cemetery: %v", b)
	}
	if v.call(v.fixer, "GET", "/api/v1/transport/orders/"+itoa(int(num(o["id"]))), nil, 200)["can_override"] != true {
		t.Fatal("an override holder sees every order and may override it")
	}
	// A cremation ends at a morgue; carriers alone after a ritual leave from its place.
	crem := ritualOrder("Петренко", "ВВ 2222 ВВ", "09:00", testMorgue, "12:00")
	delete(crem, "delivery")
	crem["carriers"].(map[string]any)["final"] = map[string]any{"kind": "cremation", "place_id": testMorgue}
	co := v.call(v.b, "POST", "/api/v1/transport/orders", crem, 200)
	cc := co["carriers"].(map[string]any)
	if cc["time"] != "13:00" || cc["departure"] != "Морг №1" || cc["final"].(map[string]any)["kind"] != "cremation" || co["sort_time"] != "12:00" {
		t.Fatalf("cremation: %v", co)
	}
	// Old rows keep cemetery_number and get final null.
	v.e.st.W.Exec("UPDATE transport_orders SET final_kind = '', final_place_id = NULL, final_place = '', cemetery_number = '12' WHERE id = ?", num(co["id"]))
	old := v.call(v.b, "GET", "/api/v1/transport/orders/"+itoa(int(num(co["id"]))), nil, 200)["carriers"].(map[string]any)
	if old["final"] != nil || old["cemetery_number"] != "12" {
		t.Fatalf("old row: %v", old)
	}
	// A ritual alone is not an order for transport.
	alone := ritualOrder("Самотній", "КК 1111 КК", "09:00", testHall, "16:00")
	delete(alone, "delivery")
	delete(alone, "carriers")
	v.call(v.a, "POST", "/api/v1/transport/orders", alone, 422)
}

func TestOrderTimesFollowTheRoute(t *testing.T) {
	v := newV3(t)
	cases := map[string]struct {
		body map[string]any
		loc  string
	}{
		"ritual before the pickup": {ritualOrder("А", "АА 1000 АА", "10:00", testHall, "09:30"),
			"body.ritual.time: Прощання не може початися раніше, ніж авто забере померлого (10:00)"},
		"ritual past midnight": {ritualOrder("Б", "АА 1001 АА", "10:00", testHall, "23:30"),
			"body.ritual.time: Прощання має закінчитися до півночі"},
		"carrying before the delivery on the same car": {order(day, "В", "d10:00", "c09:00"),
			"body.carriers.time: Винос тим самим авто не може бути раніше доставки (10:00)"},
		"ritual at a cemetery": {ritualOrder("Г", "АА 1002 АА", "10:00", testCemetery, "11:00"),
			"body.ritual.place_id: Прощання проводять у залі прощання або в морзі"},
		"unknown ritual place": {ritualOrder("Д", "АА 1003 АА", "10:00", 999, "11:00"),
			"body.ritual.place_id: Місце не знайдено в списку місць"},
	}
	carryAtMidnight := ritualOrder("Ї", "АА 1006 АА", "22:00", testHall, "23:00")
	cases["carrying after a ritual that ends at midnight"] = struct {
		body map[string]any
		loc  string
	}{carryAtMidnight, "body.ritual.time: Винос починається після прощання і має бути до півночі: перенесіть прощання на раніше"}
	noTime := order(day, "Е", "c09:00")
	delete(noTime["carriers"].(map[string]any), "time")
	cases["carrying without a ritual needs a time"] = struct {
		body map[string]any
		loc  string
	}{noTime, "body.carriers.time: Field required"}
	for name, c := range cases {
		w := v.post(v.a, "POST", "/api/v1/transport/orders", c.body)
		if got := errorLocs(t, w.Body.String()); w.Code != 422 || len(got) != 1 || got[0] != c.loc {
			t.Errorf("%s: %d %v", name, w.Code, got)
		}
	}
	// Another car may carry before the delivery; the same car exactly at the delivery time is fine.
	early := order(day, "Ж", "d10:00", "c09:00")
	early["carriers"].(map[string]any)["car_number"] = "КК 7777 КК"
	v.call(v.a, "POST", "/api/v1/transport/orders", early, 200)
	v.call(v.a, "POST", "/api/v1/transport/orders", order(day, "З", "d10:00", "c10:00"), 200)
	// A ritual may end exactly at midnight when nobody carries after it.
	lateRitual := ritualOrder("Опівночі", "АА 1007 АА", "22:00", testHall, "23:00")
	delete(lateRitual, "carriers")
	if rt := v.call(v.a, "POST", "/api/v1/transport/orders", lateRitual, 200)["ritual"].(map[string]any); rt["end"] != "24:00" {
		t.Fatalf("a ritual ending at midnight: %v", rt)
	}
	// A deactivated place is refused for new orders, but an edit keeps the place the order already has.
	o := v.call(v.a, "POST", "/api/v1/transport/orders", ritualOrder("И", "АА 1004 АА", "08:00", testHall, "09:00"), 200)
	v.call(v.mgr, "PATCH", "/api/v1/transport/places/"+itoa(testHall), map[string]any{"active": false}, 200)
	w := v.post(v.b, "POST", "/api/v1/transport/orders", ritualOrder("Й", "АА 1005 АА", "15:00", testHall, "16:00"))
	if got := errorLocs(t, w.Body.String()); w.Code != 422 || len(got) != 1 || got[0] != "body.ritual.place_id: Місце «Зал №1» виведено з роботи" {
		t.Fatalf("inactive place: %d %v", w.Code, got)
	}
	v.call(v.a, "PUT", "/api/v1/transport/orders/"+itoa(int(num(o["id"]))), ritualOrder("И", "АА 1004 АА", "08:00", testHall, "09:30"), 200)
}

func TestOneCarBookingFromPickupToTheFinalPoint(t *testing.T) {
	v := newV3(t)
	// Delivery 09:00, ritual 10:00–11:00, carrying 11:00 by the same car: the car is busy 09:00–13:00.
	v.call(v.a, "POST", "/api/v1/transport/orders", ritualOrder("Перший", "АА 5555 АА", "09:00", testHall, "10:00"), 200)
	w := v.post(v.b, "POST", "/api/v1/transport/orders", sameCarOrder("Усередині", "АА 5555 АА", "d12:00"))
	if w.Code != 409 || !strings.Contains(w.Body.String(), "Авто АА 5555 АА уже зайняте: 09:00–13:00. Оберіть інший час або авто.") {
		t.Fatalf("inside the block: %d %s", w.Code, w.Body)
	}
	v.call(v.b, "POST", "/api/v1/transport/orders", sameCarOrder("Після", "АА 5555 АА", "d13:00"), 200)
	v.call(v.b, "POST", "/api/v1/transport/orders", sameCarOrder("До", "АА 5555 АА", "d07:00"), 200)
	// The same block is held when the parts were ordered without a ritual: delivery 14:00, carrying 15:30.
	v.call(v.a, "POST", "/api/v1/transport/orders", sameCarOrder("Другий", "АА 6666 АА", "d14:00", "c15:30"), 200)
	if w := v.post(v.b, "POST", "/api/v1/transport/orders", sameCarOrder("Між", "АА 6666 АА", "d16:30")); w.Code != 409 || !strings.Contains(w.Body.String(), "14:00–17:30") {
		t.Fatalf("between the parts: %d %s", w.Code, w.Body)
	}
}

func TestAHallIsBookedForTheRitualForEverybody(t *testing.T) {
	v := newV3(t)
	first := v.call(v.a, "POST", "/api/v1/transport/orders", ritualOrder("Перший", "АА 5555 АА", "09:00", testHall, "10:00"), 200)
	w := v.post(v.b, "POST", "/api/v1/transport/orders", ritualOrder("Другий", "ВВ 2222 ВВ", "09:30", testHall, "10:30"))
	if w.Code != 409 || !strings.Contains(w.Body.String(), "Зал №1 уже зайнятий: 10:00–11:00. Оберіть інший час або місце.") {
		t.Fatalf("hall: %d %s", w.Code, w.Body)
	}
	// A military order on the same car and the same hall is refused for the hall, and nothing is bumped.
	mil := ritualOrder("Військовий", "АА 5555 АА", "09:30", testHall, "10:30")
	mil["military"] = true
	if w := v.post(v.b, "POST", "/api/v1/transport/orders", mil); w.Code != 409 || !strings.Contains(w.Body.String(), "Зал №1 уже зайнятий") {
		t.Fatalf("military in a busy hall: %d %s", w.Code, w.Body)
	}
	if got := v.get(v.boss, int64(num(first["id"]))); got.Status != "submitted" {
		t.Fatalf("a refused military order bumped %s", got.Status)
	}
	// Right after the ritual the hall is free; a morgue is a place too («Місце …»).
	v.call(v.b, "POST", "/api/v1/transport/orders", ritualOrder("Третій", "ВВ 3333 ВВ", "10:00", testHall, "11:00"), 200)
	v.call(v.a, "POST", "/api/v1/transport/orders", ritualOrder("Морг 1", "ВВ 4444 ВВ", "10:00", testMorgue, "12:00"), 200)
	if w := v.post(v.b, "POST", "/api/v1/transport/orders", ritualOrder("Морг 2", "ВВ 5555 ВВ", "10:00", testMorgue, "12:30")); w.Code != 409 || !strings.Contains(w.Body.String(), "Місце «Морг №1» уже зайняте: 12:00–13:00") {
		t.Fatalf("morgue: %d %s", w.Code, w.Body)
	}
}

func TestABumpedOrderKeepsItsHall(t *testing.T) {
	v := newV3(t)
	civil := v.call(v.a, "POST", "/api/v1/transport/orders", ritualOrder("Цивільний", "АА 5555 АА", "09:00", testHall, "10:00"), 200)
	mil := sameCarOrder("Військовий", "АА 5555 АА", "d11:00")
	mil["military"] = true
	v.call(v.b, "POST", "/api/v1/transport/orders", mil, 200)
	if got := v.get(v.boss, int64(num(civil["id"]))); got.Status != "bumped" {
		t.Fatalf("the civil order must be bumped: %s", got.Status)
	}
	if w := v.post(v.b, "POST", "/api/v1/transport/orders", ritualOrder("Інший", "ВВ 2222 ВВ", "09:00", testHall, "10:30")); w.Code != 409 {
		t.Fatalf("the bumped order's hall: %d %s", w.Code, w.Body)
	}
	// The time sheet shows its hall but not its car.
	s := v.call(v.boss, "GET", "/api/v1/transport/schedule?from="+day+"&days=1", nil, 200)
	var parts []string
	for _, b := range s["bookings"].([]any) {
		m := b.(map[string]any)
		if num(m["id"]) == num(civil["id"]) {
			parts = append(parts, m["part"].(string)+":"+m["resource"].(string))
		}
	}
	if strings.Join(parts, ",") != "ritual:place:2" {
		t.Fatalf("bumped order in the time sheet: %v", parts)
	}
	// The dispatcher gives it another car; the hall stays its own.
	other := v.call(v.boss, "POST", "/api/v1/transport/cars", map[string]any{"plate": "КА 0101 КК"}, 200)
	as := v.call(v.boss, "PATCH", "/api/v1/transport/orders/"+itoa(int(num(civil["id"])))+"/assignment", map[string]any{
		"delivery": map[string]any{"car_id": num(other["id"])}, "carriers": map[string]any{"same_car": true}}, 200)
	if as["status"] != "submitted" || as["ritual"].(map[string]any)["place"] != "Зал №1" {
		t.Fatalf("%v", as)
	}
}

func TestAssignmentMovesTheRitualAndTheCarryingFollows(t *testing.T) {
	v := newV3(t)
	o := v.call(v.a, "POST", "/api/v1/transport/orders", ritualOrder("Іваненко", "АА 5555 АА", "09:00", testHall, "10:00"), 200)
	plain := v.call(v.a, "POST", "/api/v1/transport/orders", order(day, "Без прощання", "d09:00"), 200)
	path := "/api/v1/transport/orders/" + itoa(int(num(o["id"]))) + "/assignment"
	v.call(v.boss, "PATCH", "/api/v1/transport/orders/"+itoa(int(num(plain["id"])))+"/assignment", map[string]any{"ritual": map[string]any{"time": "10:00"}}, 409)
	w := v.post(v.boss, "PATCH", path, map[string]any{"carriers": map[string]any{"time": "12:00"}})
	if got := errorLocs(t, w.Body.String()); w.Code != 422 || len(got) != 1 || got[0] != "body.carriers.time: Час виносу визначає прощання: змініть час прощання" {
		t.Fatalf("carriers time with a ritual: %d %v", w.Code, got)
	}
	w = v.post(v.boss, "PATCH", path, map[string]any{"ritual": map[string]any{"time": "08:30"}})
	if got := errorLocs(t, w.Body.String()); w.Code != 422 || len(got) != 1 || !strings.HasPrefix(got[0], "body.ritual.time: Прощання не може") {
		t.Fatalf("ritual before the pickup: %d %v", w.Code, got)
	}
	v.call(v.boss, "PATCH", path, map[string]any{"ritual": map[string]any{"place_id": testCemetery}}, 422)
	as := v.call(v.boss, "PATCH", path, map[string]any{"ritual": map[string]any{"place_id": testMorgue, "time": "11:00"}}, 200)
	c := as["carriers"].(map[string]any)
	if as["ritual"].(map[string]any)["place"] != "Морг №1" || c["time"] != "12:00" || c["departure"] != "Морг №1" {
		t.Fatalf("assignment: %v", as)
	}
	if b := as["car_bookings"].([]any)[0].(map[string]any); b["end"] != day+"T14:00" {
		t.Fatalf("the car block follows: %v", b)
	}
	// The hall is free again and the morgue is taken.
	v.call(v.b, "POST", "/api/v1/transport/orders", ritualOrder("Інший", "ВВ 2222 ВВ", "09:00", testHall, "10:00"), 200)
	if w := v.post(v.b, "POST", "/api/v1/transport/orders", ritualOrder("Ще", "ВВ 3333 ВВ", "09:00", testMorgue, "11:30")); w.Code != 409 {
		t.Fatalf("morgue: %d %s", w.Code, w.Body)
	}
}

type scheduleJSON struct {
	From          string `json:"from"`
	To            string `json:"to"`
	TripMinutes   int    `json:"trip_minutes"`
	RitualMinutes int    `json:"ritual_minutes"`
	Resources     []struct {
		Key    string `json:"key"`
		Kind   string `json:"kind"`
		ID     *int64 `json:"id"`
		Label  string `json:"label"`
		Note   string `json:"note"`
		Active bool   `json:"active"`
	} `json:"resources"`
	Bookings []struct {
		Resource     string `json:"resource"`
		Start        string `json:"start"`
		End          string `json:"end"`
		Part         string `json:"part"`
		Source       string `json:"source"`
		ID           int64  `json:"id"`
		Status       string `json:"status"`
		Military     bool   `json:"military"`
		Mine         bool   `json:"mine"`
		Organisation string `json:"organisation"`
		Title        string `json:"title"`
		Holds        bool   `json:"holds"`
	} `json:"bookings"`
}

func (v *v3) schedule(c *http.Cookie, query string) scheduleJSON {
	v.e.t.Helper()
	w := v.e.do("GET", "/api/v1/transport/schedule?"+query, "", nil, c)
	if w.Code != 200 {
		v.e.t.Fatalf("schedule: %d %s", w.Code, w.Body)
	}
	var s scheduleJSON
	json.Unmarshal(w.Body.Bytes(), &s)
	return s
}

func TestTheWeeklyTimeSheet(t *testing.T) {
	kyiv, err := time.LoadLocation("Europe/Kyiv")
	if err != nil {
		t.Skip(err)
	}
	v := newV3With(t, func(d *Deps) { d.Zone = kyiv })
	car := v.call(v.boss, "POST", "/api/v1/transport/cars", map[string]any{"plate": "АА 5555 АА", "label": "Катафалк"}, 200)
	v.call(v.boss, "POST", "/api/v1/transport/cars", map[string]any{"plate": "КА 0101 КК"}, 200)
	off := v.call(v.boss, "POST", "/api/v1/transport/cars", map[string]any{"plate": "ВВ 9999 ВВ"}, 200)
	carKey := "car:" + itoa(int(num(car["id"])))
	v.call(v.a, "POST", "/api/v1/transport/orders", ritualOrder("Іваненко", "АА 5555 АА", "09:00", testHall, "10:00"), 200)
	b := v.call(v.b, "POST", "/api/v1/transport/orders", withCar(order(day, "Петренко", "d15:00"), "ВВ 9999 ВВ"), 200)
	v.call(v.boss, "PATCH", "/api/v1/transport/cars/"+itoa(int(num(off["id"]))), map[string]any{"active": false}, 200)
	free := v.call(v.b, "POST", "/api/v1/transport/orders", withCar(order(day, "Вільний текст", "d18:00"), "АА 7777 АА"), 200)
	late := order("2026-11-05", "Пізній", "d23:00")
	withCar(late, "КА 0101 КК")
	v.call(v.a, "POST", "/api/v1/transport/orders", late, 200)
	done := v.call(v.a, "POST", "/api/v1/transport/orders", withCar(order(day, "Виконаний", "d20:00"), "КА 0101 КК"), 200)
	v.call(v.boss, "POST", "/api/v1/transport/orders/"+itoa(int(num(done["id"])))+"/status", map[string]any{"status": "accepted"}, 200)
	v.call(v.boss, "POST", "/api/v1/transport/orders/"+itoa(int(num(done["id"])))+"/status", map[string]any{"status": "done"}, 200)
	cancelled := v.call(v.a, "POST", "/api/v1/transport/orders", withCar(order(day, "Скасований", "d06:00"), "КА 0101 КК"), 200)
	v.call(v.a, "POST", "/api/v1/transport/orders/"+itoa(int(num(cancelled["id"])))+"/cancel", map[string]any{}, 200)
	v.call(v.boss, "POST", "/api/v1/transport/runs", map[string]any{"service_date": day, "car_id": num(car["id"]), "time": "14:00",
		"stops": []map[string]any{{"organisation_id": v.orgB}}}, 200)

	s := v.schedule(v.boss, "from="+day+"&days=1")
	if s.From != day || s.To != day || s.TripMinutes != 120 || s.RitualMinutes != 60 {
		t.Fatalf("%+v", s)
	}
	var res []string
	for _, r := range s.Resources {
		res = append(res, r.Kind+":"+r.Label+":"+map[bool]string{true: "on", false: "off"}[r.Active])
	}
	// Active cars, then the inactive car with a booking, then old free text; mourning houses, morgues (no cemeteries).
	if strings.Join(res, "|") != "car:АА 5555 АА:on|car:КА 0101 КК:on|car:ВВ 9999 ВВ:off|car:АА 7777 АА:off|mourning_house:Зал №1:on|morgue:Морг №1:on" {
		t.Fatalf("resources: %v", res)
	}
	if s.Resources[0].Key != carKey || s.Resources[0].Note != "Катафалк" || s.Resources[3].Key != "plate:АА7777АА" || s.Resources[3].ID != nil {
		t.Fatalf("resource keys: %+v", s.Resources)
	}
	var got []string
	for _, x := range s.Bookings {
		got = append(got, x.Resource+"|"+x.Part+"|"+x.Start+"|"+x.End+"|"+x.Source+"|"+x.Title+"|"+x.Organisation+"|"+map[bool]string{true: "holds", false: "free"}[x.Holds])
	}
	want := []string{
		carKey + "|route|2026-11-06T09:00|2026-11-06T13:00|order|Іваненко|Філія А|holds",
		carKey + "|run|2026-11-06T14:00|2026-11-06T16:00|run|Рейс продукції||holds",
		"car:2|delivery|2026-11-05T23:00|2026-11-06T01:00|order|Пізній|Філія А|holds", // from the day before
		"car:2|delivery|2026-11-06T20:00|2026-11-06T22:00|order|Виконаний|Філія А|free",
		"car:3|delivery|2026-11-06T15:00|2026-11-06T17:00|order|Петренко|Філія Б|holds",
		"plate:АА7777АА|delivery|2026-11-06T18:00|2026-11-06T20:00|order|Вільний текст|Філія Б|holds",
		"place:2|ritual|2026-11-06T10:00|2026-11-06T11:00|order|Іваненко|Філія А|holds",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("bookings:\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	// A desk sees other divisions' bookings as «busy» only; its own and the runs with its stop in full.
	desk := v.schedule(v.b, "from="+day+"&days=1")
	for _, x := range desk.Bookings {
		own := x.ID == int64(num(b["id"])) || x.ID == int64(num(free["id"]))
		switch {
		case x.Source == "run":
			if x.Title != "Рейс продукції" || !x.Mine {
				t.Errorf("a run with the desk's stop: %+v", x)
			}
		case own:
			if !x.Mine || x.Organisation != "Філія Б" || x.Title == "" {
				t.Errorf("own booking: %+v", x)
			}
		default:
			if x.Mine || x.Organisation != "" || x.Title != "" {
				t.Errorf("another division's booking must be anonymous: %+v", x)
			}
		}
	}
	if len(desk.Bookings) != len(s.Bookings) {
		t.Fatalf("a desk sees every booking (anonymised): %d vs %d", len(desk.Bookings), len(s.Bookings))
	}
	for _, x := range v.schedule(v.a, "from="+day+"&days=1").Bookings {
		if x.Source == "run" && (x.Title != "" || x.Mine) {
			t.Errorf("a run without the desk's stop: %+v", x)
		}
	}
	// The default week starts on Monday in the business zone (Sunday 23:30 UTC is Monday in Kyiv).
	v.e.now = time.Date(2026, 11, 8, 23, 30, 0, 0, time.UTC)
	if w := v.schedule(v.fixer, ""); w.From != "2026-11-09" || w.To != "2026-11-15" {
		t.Fatalf("default week: %s..%s", w.From, w.To)
	}
	v.e.now = time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC)
	if w := v.schedule(v.view, "days=14"); w.From != "2026-11-02" || w.To != "2026-11-15" {
		t.Fatalf("two weeks: %s..%s", w.From, w.To)
	}
	for _, q := range []string{"days=15", "days=0", "from=2026-13-01"} {
		if w := v.e.do("GET", "/api/v1/transport/schedule?"+q, "", nil, v.boss); w.Code != 422 && w.Code != 400 {
			t.Errorf("%s: %d", q, w.Code)
		}
	}
}

func TestTheOverviewCountsTodayInTheBusinessZone(t *testing.T) {
	kyiv, err := time.LoadLocation("Europe/Kyiv")
	if err != nil {
		t.Skip(err)
	}
	v := newV3With(t, func(d *Deps) { d.Zone = kyiv })
	v.create(v.a, order("2026-11-07", "Завтрашній за UTC", "d09:00"))
	v.e.now = time.Date(2026, 11, 6, 23, 30, 0, 0, time.UTC) // already 7 November in Kyiv
	w := v.e.do("GET", "/api/v1/admin/overview", "", nil, v.boss)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "на сьогодні: 1") {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}

func TestManualOverride(t *testing.T) {
	v := newV3(t)
	o := v.call(v.a, "POST", "/api/v1/transport/orders", ritualOrder("Іваненко", "АА 5555 АА", "09:00", testHall, "10:00"), 200)
	other := v.call(v.b, "POST", "/api/v1/transport/orders", sameCarOrder("Інший", "ВВ 2222 ВВ", "d15:00"), 200)
	id := itoa(int(num(o["id"])))
	path := "/api/v1/transport/orders/" + id + "/override"
	body := ritualOrder("Іваненко", "ВВ 2222 ВВ", "14:00", testHall, "13:30") // the ritual before the pickup, a busy car
	body["status"] = "accepted"
	body["reason"] = "Родина перенесла"
	body["trip_minutes"] = 150
	body["bearers"] = []string{"Петренко О.", "Коваль І."}
	for _, c := range []*http.Cookie{v.mgr, v.a, v.view} {
		v.call(c, "PUT", path, body, 403)
	}
	bad := map[string]any{}
	for k, x := range body {
		bad[k] = x
	}
	bad["reason"] = " a "
	v.call(v.fixer, "PUT", path, bad, 422)
	bad["reason"], bad["status"] = "ok ok", "lost"
	v.call(v.fixer, "PUT", path, bad, 422)
	bad["status"], bad["trip_minutes"] = "accepted", 5
	v.call(v.fixer, "PUT", path, bad, 422)

	res := v.call(v.fixer, "PUT", path, body, 200)
	ord := res["order"].(map[string]any)
	warnings := res["warnings"].([]any)
	if ord["status"] != "accepted" || num(ord["trip_minutes"]) != 150 || ord["ritual"].(map[string]any)["time"] != "13:30" {
		t.Fatalf("override: %v", ord)
	}
	c := ord["carriers"].(map[string]any)
	if c["time"] != "14:30" || len(c["bearers"].([]any)) != 2 || ord["delivery"].(map[string]any)["car_number"] != "ВВ 2222 ВВ" {
		t.Fatalf("carriers: %v", c)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0].(string), "Авто ВВ 2222 ВВ уже зайняте: 15:00–17:00") {
		t.Fatalf("warnings: %v", warnings)
	}
	evs := ord["events"].([]any)
	last := evs[len(evs)-1].(map[string]any)
	note := last["note"].(string)
	for _, line := range []string{"Родина перенесла\n", "Статус: Надіслано → Прийнято", "Авто доставки: АА 5555 АА → ВВ 2222 ВВ", "Час доставки: 09:00 → 14:00",
		"Прощання: Зал №1, 10:00 → Зал №1, 13:30", "Час виносу: 11:00 → 14:30", "Носії: — → Петренко О., Коваль І.", "Тривалість поїздки: 120 хв → 150 хв"} {
		if !strings.Contains(note, line) {
			t.Errorf("history note lacks %q:\n%s", line, note)
		}
	}
	if last["kind"] != "override" || last["status"] != "accepted" || last["user_name"] != "Коригувальник" {
		t.Fatalf("event: %v", last)
	}
	if n := count(v.e, "SELECT COUNT(*) FROM audit_log WHERE action = 'змінено замовлення транспорту вручну' AND detail LIKE '%Родина перенесла'"); n != 1 {
		t.Fatalf("audit: %d", n)
	}
	if n := count(v.e, "SELECT COUNT(*) FROM notifications n JOIN users u ON u.id = n.user_id WHERE u.login = 'desk_a' AND n.kind = 'transport.override' AND n.title = 'Замовлення змінено вручну'"); n != 1 {
		t.Fatalf("notification: %d", n)
	}
	// Nothing bumped, nothing refused; the same content again is «Нічого не змінено».
	if got := v.get(v.boss, int64(num(other["id"]))); got.Status != "submitted" {
		t.Fatalf("an override bumps nobody: %s", got.Status)
	}
	if w := v.post(v.fixer, "PUT", path, body); w.Code != 422 || !strings.Contains(w.Body.String(), "Нічого не змінено") {
		t.Fatalf("no change: %d %s", w.Code, w.Body)
	}
	// Any status, a closed order too, and the lengths change the bookings; a done order warns about nothing.
	body["status"], body["ritual_minutes"], body["reason"] = "done", 90, "Закрито вручну"
	res = v.call(v.fixer, "PUT", path, body, 200)
	if ord := res["order"].(map[string]any); ord["status"] != "done" || ord["ritual"].(map[string]any)["end"] != "15:00" || len(res["warnings"].([]any)) != 0 {
		t.Fatalf("done: %v", res)
	}
	body["status"], body["reason"] = "submitted", "Відкрито знову"
	delete(body, "bearers") // absent: the men stay
	res = v.call(v.fixer, "PUT", path, body, 200)
	if ord := res["order"].(map[string]any); ord["status"] != "submitted" || len(ord["carriers"].(map[string]any)["bearers"].([]any)) != 2 {
		t.Fatalf("reopened: %v", res)
	}
	v.call(v.fixer, "PUT", "/api/v1/transport/orders/999/override", body, 404)
}

func TestOverrideLogsTheFieldsOfAnAddedOrRemovedPart(t *testing.T) {
	v := newV3(t)
	o := v.call(v.a, "POST", "/api/v1/transport/orders", withCar(order(day, "Доставка", "d09:00"), "АА 5555 АА"), 200)
	path := "/api/v1/transport/orders/" + itoa(int(num(o["id"]))) + "/override"
	body := withCar(order(day, "Доставка", "d09:00"), "АА 5555 АА")
	body["ritual"] = map[string]any{"place_id": testHall, "time": "10:00"}
	body["ritual_minutes"] = 90
	body["carriers"] = map[string]any{"car_number": "АА 5555 АА", "departure": "Морг", "count": 6, "time": "11:30",
		"final": map[string]any{"kind": "cemetery", "place_id": testCemetery}, "stops": []string{"Церква"}}
	body["bearers"] = []string{"А", "Б"}
	body["status"], body["reason"] = "submitted", "Додано прощання"
	lastNote := func(res map[string]any) string {
		evs := res["order"].(map[string]any)["events"].([]any)
		return evs[len(evs)-1].(map[string]any)["note"].(string)
	}
	note := lastNote(v.call(v.fixer, "PUT", path, body, 200))
	for _, line := range []string{"Прощання: — → Зал №1, 10:00", "Тривалість прощання: — → 90 хв",
		"Винос: — → 11:30 · АА 5555 АА · 6 носіїв · Кладовище: Байкове кладовище",
		"Звідки винос: — → Морг", "Зупинки виносу: — → Церква", "Носії: — → А, Б"} {
		if !strings.Contains(note, line) {
			t.Errorf("history note lacks %q:\n%s", line, note)
		}
	}
	// Removing the carriers names the men who were assigned.
	delete(body, "carriers")
	delete(body, "bearers")
	body["reason"] = "Без виносу"
	note = lastNote(v.call(v.fixer, "PUT", path, body, 200))
	for _, line := range []string{"Носії: А, Б → —", "Зупинки виносу: Церква → —", "Звідки винос: Морг → —"} {
		if !strings.Contains(note, line) {
			t.Errorf("history note lacks %q:\n%s", line, note)
		}
	}
}

func TestOverrideMovesTheRitualToASameNamedPlaceOfAnotherKind(t *testing.T) {
	v := newV3(t)
	// A mourning house named like the test morgue (names are unique per kind only).
	hall := int(num(v.call(v.mgr, "POST", "/api/v1/transport/places", map[string]any{"kind": "mourning_house", "name": "Морг №1"}, 200)["id"]))
	o := v.call(v.a, "POST", "/api/v1/transport/orders", ritualOrder("Іваненко", "АА 5555 АА", "09:00", hall, "10:00"), 200)
	path := "/api/v1/transport/orders/" + itoa(int(num(o["id"]))) + "/override"
	body := ritualOrder("Іваненко", "АА 5555 АА", "09:00", testMorgue, "10:00")
	body["status"], body["reason"] = "submitted", "Інше приміщення"
	res := v.call(v.fixer, "PUT", path, body, 200)
	ord := res["order"].(map[string]any)
	if rt := ord["ritual"].(map[string]any); num(rt["place_id"]) != testMorgue || rt["place_kind"] != "morgue" {
		t.Fatalf("ritual: %v", rt)
	}
	evs := ord["events"].([]any)
	if note := evs[len(evs)-1].(map[string]any)["note"].(string); !strings.Contains(note, "Місце прощання: Морг №1 (зал прощання) → Морг №1 (морг)") {
		t.Fatalf("note: %s", note)
	}
}

func TestCarBookingsOnlyWhileTheOrderHoldsOrUsedTheCar(t *testing.T) {
	v := newV3(t)
	bookings := func(c *http.Cookie, id any) (string, []any, map[string]any) {
		o := v.call(c, "GET", "/api/v1/transport/orders/"+itoa(int(num(id))), nil, 200)
		rt, _ := o["ritual"].(map[string]any)
		return o["status"].(string), o["car_bookings"].([]any), rt
	}
	// Bumped by a military order: the card must not say the car is busy for the order that lost it.
	civil := v.call(v.a, "POST", "/api/v1/transport/orders", ritualOrder("Цивільний", "АА 5555 АА", "09:00", testHall, "10:00"), 200)
	mil := withCar(order(day, "Військовий", "d10:30"), "АА 5555 АА")
	mil["military"] = true
	v.call(v.b, "POST", "/api/v1/transport/orders", mil, 200)
	if st, cb, rt := bookings(v.a, civil["id"]); st != "bumped" || len(cb) != 0 || rt == nil || rt["place"] != "Зал №1" {
		t.Fatalf("bumped: %s %v %v", st, cb, rt)
	}
	// Cancelled: no car either.
	gone := v.call(v.a, "POST", "/api/v1/transport/orders", withCar(order(day, "Скасоване", "d15:00"), "ВВ 2222 ВВ"), 200)
	v.call(v.a, "POST", "/api/v1/transport/orders/"+itoa(int(num(gone["id"])))+"/cancel", map[string]any{}, 200)
	if st, cb, _ := bookings(v.a, gone["id"]); st != "cancelled" || len(cb) != 0 {
		t.Fatalf("cancelled: %s %v", st, cb)
	}
	// Done: the car was used, its block stays.
	done := v.call(v.a, "POST", "/api/v1/transport/orders", withCar(order(day, "Виконане", "d18:00"), "КА 0101 КК"), 200)
	did := itoa(int(num(done["id"])))
	for _, st := range []string{"accepted", "in_progress", "done"} {
		v.call(v.boss, "POST", "/api/v1/transport/orders/"+did+"/status", map[string]any{"status": st}, 200)
	}
	if st, cb, _ := bookings(v.a, done["id"]); st != "done" || len(cb) != 1 {
		t.Fatalf("done: %s %v", st, cb)
	}
}
