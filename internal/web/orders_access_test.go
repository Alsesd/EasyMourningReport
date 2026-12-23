package web

import (
	"net/http"
	"strings"
	"testing"
)

// place makes a placed order of the desk with a ritual at the given time and returns its card.
func (f *ordersFixture) place(c *http.Cookie, at string) map[string]any {
	f.e.t.Helper()
	d := f.call(c, "POST", "/api/v1/orders/drafts", f.draftBody(nil, at), 201)
	return f.call(c, "POST", orderPath(d)+"/complete", map[string]any{"revision": d["revision"]}, 200)
}

func orderPath(d map[string]any) string { return "/api/v1/orders/" + itoa(int(num(d["id"]))) }

func (f *ordersFixture) names(c *http.Cookie, path string) string {
	f.e.t.Helper()
	var out []string
	for _, x := range f.call(c, "GET", path, nil, 200)["items"].([]any) {
		m := x.(map[string]any)
		name, _ := m["organisation_name"].(string)
		if o, ok := m["organisation"].(string); ok {
			name = o
		}
		if m["hidden"] == true {
			name = "(зайнято)"
		}
		out = append(out, name)
	}
	return strings.Join(out, ",")
}

func TestViewAllSeesEveryDivisionAndNarrowsToOne(t *testing.T) {
	f := newOrdersFixture(t)
	f.place(f.desk, "10:00")
	b := f.place(f.other, "14:00")
	draft := f.call(f.desk, "POST", "/api/v1/orders/drafts", map[string]any{"service_date": day}, 201)
	f.e.addUser("director", "", "Director-pass1", nil, "platform", "orders.view_all")
	director := sessionCookie(f.e.login("director", "Director-pass1"))
	onlyB := "&organisation_id=" + itoa(int(f.orgB))
	for _, list := range []string{"/api/v1/orders", "/api/v1/orders/preparation", "/api/v1/orders/rituals"} {
		path := list + "?from=" + day + "&days=1"
		if got := f.names(director, path); got != "Філія А,Філія Б" {
			t.Errorf("%s for view_all: %s", list, got)
		}
		// The rituals scheme still shows the other halls' times, without names.
		wantB, wantOwn := "Філія Б", "Філія А"
		if strings.HasSuffix(list, "rituals") {
			wantB, wantOwn = "(зайнято),Філія Б", "Філія А,(зайнято)"
		}
		if got := f.names(director, path+onlyB); got != wantB {
			t.Errorf("%s for view_all narrowed to one division: %s", list, got)
		}
		// A desk stays in its own division whatever it asks for.
		if got := f.names(f.desk, path+onlyB); got != wantOwn {
			t.Errorf("%s for a desk asking for another division: %s", list, got)
		}
	}
	// view_all reads another division's placed order, never its draft, and changes nothing.
	f.call(director, "GET", orderPath(b), nil, 200)
	f.call(director, "GET", orderPath(draft), nil, 404)
	f.call(director, "POST", orderPath(b)+"/cancel", map[string]any{"reason": "спроба"}, 403)
}

func TestOrderListsNeedADivisionOrViewAll(t *testing.T) {
	f := newOrdersFixture(t)
	d := f.place(f.desk, "10:00")
	f.e.addUser("nodiv", "", "Nodiv-pass12", nil, "platform", "orders.view")
	nodiv := sessionCookie(f.e.login("nodiv", "Nodiv-pass12"))
	for _, list := range []string{"/api/v1/orders", "/api/v1/orders/preparation", "/api/v1/orders/rituals"} {
		f.call(nodiv, "GET", list+"?from="+day+"&days=1", nil, 403)
	}
	f.call(nodiv, "GET", orderPath(d), nil, 404)
}

// line is a draft line as the desk sends it back.
func line(d map[string]any, i int, change map[string]any) map[string]any {
	it := d["items"].([]any)[i].(map[string]any)
	out := map[string]any{"id": it["id"], "product_id": it["product_id"], "quantity": it["quantity"], "ready_by": it["ready_by"]}
	for k, v := range change {
		out[k] = v
	}
	return out
}

func TestALineKeepsItsPriceUntilRefreshed(t *testing.T) {
	f := newOrdersFixture(t)
	d := f.call(f.desk, "POST", "/api/v1/orders/drafts", f.draftBody(nil, "10:00"), 201)
	f.e.exec("UPDATE product_prices SET price_cents = 170000 WHERE product_id = ? AND period = '2026-10'", f.coffin)
	save := func(change map[string]any) map[string]any {
		t.Helper()
		body := f.draftBody(d["revision"], "10:00")
		body["items"] = []map[string]any{line(d, 0, change), line(d, 1, nil)}
		d = f.call(f.desk, "PUT", orderPath(d)+"/draft", body, 200)
		return d["items"].([]any)[0].(map[string]any)
	}
	it := save(map[string]any{"quantity": 2})
	if num(it["unit_price_cents"]) != 150000 || num(it["sum_cents"]) != 300000 || num(it["catalog_price_cents"]) != 170000 {
		t.Fatalf("the price moved without a refresh: %v", it)
	}
	it = save(map[string]any{"refresh_price": true})
	if num(it["unit_price_cents"]) != 170000 || num(it["sum_cents"]) != 340000 {
		t.Fatalf("refresh_price: %v", it)
	}
}

func TestChangingAQuantityDropsThePreparationTick(t *testing.T) {
	f := newOrdersFixture(t)
	d := f.place(f.desk, "10:00")
	tick := func() {
		t.Helper()
		iid := itoa(int(num(d["items"].([]any)[0].(map[string]any)["id"])))
		d = f.call(f.cook, "PUT", orderPath(d)+"/items/"+iid+"/prepared", map[string]any{"prepared": true}, 200)
		if num(d["prepared_count"]) != 1 {
			t.Fatalf("tick: %v", d)
		}
	}
	correct := func(coffin, crew map[string]any) string {
		t.Helper()
		body := f.draftBody(d["revision"], "10:00")
		body["reason"] = "родина передумала"
		body["items"] = []map[string]any{line(d, 0, coffin), line(d, 1, crew)}
		d = f.call(f.desk, "POST", orderPath(d)+"/correction", body, 200)
		h := d["history"].([]any)
		return strings.Join(toStrings(h[len(h)-1].(map[string]any)["lines"]), "|")
	}
	tick()
	correct(nil, map[string]any{"quantity": 2})
	if num(d["prepared_count"]) != 1 {
		t.Fatalf("a change of another line dropped the tick: %v", d)
	}
	lines := correct(map[string]any{"quantity": 2}, nil)
	it := d["items"].([]any)[0].(map[string]any)
	if num(d["prepared_count"]) != 0 || num(it["prepared_at"]) != 0 || it["prepared_by"] != "" {
		t.Fatalf("the tick survived another quantity: %v", it)
	}
	if !strings.Contains(lines, "позначку «підготовлено» знято") {
		t.Fatalf("history: %s", lines)
	}
}
