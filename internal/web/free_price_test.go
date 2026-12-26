package web

import (
	"strconv"
	"strings"
	"testing"
)

// «Доплата»: a product without a fixed price. The desk types its amount on the order; nobody can type any other price.
func TestFreePriceProduct(t *testing.T) {
	f := newOrdersFixture(t)
	f.e.addUser("cat", "Каталог", "Catalogue-1x", nil, "platform", "reports.catalog.manage", "reports.review")
	admin := sessionCookie(f.e.login("cat", "Catalogue-1x"))
	p := f.call(admin, "POST", "/api/v1/admin/products", map[string]any{"name": "Доплата", "kind": "service", "free_price": true}, 201)
	pid := int64(num(p["id"]))
	path := "/api/v1/admin/products/" + strconv.Itoa(int(pid))
	if p["free_price"] != true || num(p["price_cents"]) != 100 {
		t.Fatalf("created: %v", p)
	}
	if w := f.post(admin, "PUT", path+"/price", map[string]any{"price": "5"}); w.Code != 409 {
		t.Fatalf("a free price has nothing to change: %d %s", w.Code, w.Body)
	}
	// An older client saves without the flag: nothing changes.
	if p = f.call(admin, "PUT", path, map[string]any{"name": "Доплата", "price": "7", "active": true}, 200); p["free_price"] != true || num(p["price_cents"]) != 100 {
		t.Fatalf("kept: %v", p)
	}

	d := f.call(f.desk, "POST", "/api/v1/orders/drafts", map[string]any{"service_date": day}, 201)
	url := "/api/v1/orders/" + strconv.Itoa(int(num(d["id"])))
	body := f.draftBody(d["revision"], "10:00")
	body["items"] = []map[string]any{{"product_id": pid, "quantity": 1}, {"product_id": f.coffin, "quantity": 1, "unit_price_cents": 1}}
	d = f.call(f.desk, "PUT", url+"/draft", body, 200)
	items := d["items"].([]any)
	free, coffin := items[0].(map[string]any), items[1].(map[string]any)
	if free["free_price"] != true || num(free["unit_price_cents"]) != 0 || num(coffin["unit_price_cents"]) != 150000 {
		t.Fatalf("lines: %v", items)
	}
	if w := f.post(f.desk, "POST", url+"/complete", map[string]any{"revision": d["revision"]}); w.Code < 400 || !strings.Contains(w.Body.String(), "Доплата") {
		t.Fatalf("an amount is needed: %d %s", w.Code, w.Body)
	}
	// A catalogue change must not lock an amount already typed on this order.
	f.call(admin, "PUT", path, map[string]any{"name": "Доплата", "price": "2", "active": true, "free_price": false}, 200)
	line := map[string]any{"id": num(free["id"]), "product_id": pid, "quantity": 1, "unit_price_cents": 125050}
	body["items"], body["revision"] = []map[string]any{line}, d["revision"]
	if d = f.call(f.desk, "PUT", url+"/draft", body, 200); num(d["sum_cents"]) != 125050 {
		t.Fatalf("sum: %v", d["sum_cents"])
	}
	// Left out, the typed amount stays; a negative one is refused.
	delete(line, "unit_price_cents")
	body["revision"] = d["revision"]
	if d = f.call(f.desk, "PUT", url+"/draft", body, 200); num(d["sum_cents"]) != 125050 {
		t.Fatalf("kept sum: %v", d["sum_cents"])
	}
	line["unit_price_cents"], body["revision"] = -1, d["revision"]
	if w := f.post(f.desk, "PUT", url+"/draft", body); w.Code != 422 {
		t.Fatalf("negative: %d %s", w.Code, w.Body)
	}
	f.call(f.desk, "POST", url+"/complete", map[string]any{"revision": d["revision"]}, 200)
}

// In the daily report the quantity of such a product is the amount in hryvnias: the money counts, the pieces do not.
func TestFreePriceInTheReports(t *testing.T) {
	f := newOrdersFixture(t)
	f.e.addUser("cat", "Каталог", "Catalogue-1x", nil, "platform", "reports.catalog.manage", "reports.review")
	f.e.addUser("rep", "Звіт", "Reporter-a1", &f.orgA, "organisation", "reports.submit")
	admin, rep := sessionCookie(f.e.login("cat", "Catalogue-1x")), sessionCookie(f.e.login("rep", "Reporter-a1"))
	p := f.call(admin, "POST", "/api/v1/admin/products", map[string]any{"name": "Доплата", "free_price": true}, 201)
	today, _ := f.call(rep, "GET", "/api/v1/store/reports/"+f.e.now.Format("2006-01")+"/days", nil, 200)["today"].(string)
	f.call(rep, "PUT", "/api/v1/store/reports/"+today[:7]+"/days/"+today, map[string]any{"action": "submit",
		"quantities": []map[string]any{{"product_id": num(p["id"]), "price_cents": 100, "quantity": 1250}}}, 200)
	s := f.call(admin, "GET", "/api/v1/admin/summary?period="+today[:7], nil, 200)
	found := false
	for _, r := range s["rows"].([]any) {
		if r := r.(map[string]any); r["name"] == "Доплата" {
			found = r["free_price"] == true && num(r["sum_cents"]) == 125000
		}
	}
	if !found || num(s["grand_total_cents"]) != 125000 {
		t.Fatalf("summary: %v", s)
	}
}
