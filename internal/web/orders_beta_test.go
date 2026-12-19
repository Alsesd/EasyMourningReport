package web

import (
	"strconv"
	"strings"
	"testing"
)

// Goods vs services: a product has a kind (goods by default); it is chosen when a product is created, changed
// with the product and named in the audit line.
func TestProductKindDefaultsToGoodsAndCanBeChanged(t *testing.T) {
	v := newV2(t)
	goods := v.call(v.boss, "POST", "/api/v1/admin/products", map[string]any{"name": "Вінок", "price": "500"}, 201)
	if goods["kind"] != "goods" {
		t.Fatalf("default kind: %v", goods["kind"])
	}
	svc := v.call(v.boss, "POST", "/api/v1/admin/products", map[string]any{"name": "Бальзамування", "price": "2000", "kind": "service"}, 201)
	if svc["kind"] != "service" {
		t.Fatalf("service kind: %v", svc["kind"])
	}
	if w := v.post(v.boss, "POST", "/api/v1/admin/products", map[string]any{"name": "Щось", "price": "1", "kind": "other"}); w.Code != 422 {
		t.Fatalf("unknown kind: %d %s", w.Code, w.Body)
	}
	id := int64(svc["id"].(float64))
	path := "/api/v1/admin/products/" + strconv.FormatInt(id, 10)
	// Leaving kind out keeps it.
	same := v.call(v.boss, "PUT", path, map[string]any{"name": "Бальзамування", "price": "2000", "active": true}, 200)
	if same["kind"] != "service" {
		t.Fatalf("kind kept when absent: %v", same["kind"])
	}
	back := v.call(v.boss, "PUT", path, map[string]any{"name": "Бальзамування", "price": "2000", "active": true, "kind": "goods"}, 200)
	if back["kind"] != "goods" {
		t.Fatalf("kind changed: %v", back["kind"])
	}
	found := false
	for _, a := range v.e.audit() {
		found = found || strings.Contains(a.detail, "тип: послуга → товар")
	}
	if !found {
		t.Fatalf("audit names the kind change: %+v", v.e.audit())
	}
}

// The orders module is a beta: outside the development mode (DEV=1) its routes do not exist; with it, its catalogue splits the
// products into goods and services and says that bookings are available (transport provides them from phase 2).
func TestOrdersBetaCatalogueSplitsGoodsAndServicesOnlyWhenSwitchedOn(t *testing.T) {
	off := newV2(t)
	if w := off.e.do("GET", "/api/v1/orders/catalog", "", nil, off.boss); w.Code != 404 {
		t.Fatalf("beta off: %d %s", w.Code, w.Body)
	}

	t.Setenv("DEV", "1")
	v := newV2(t)
	if w := v.e.do("GET", "/api/v1/orders/catalog", "", nil); w.Code != 401 {
		t.Fatalf("anonymous: %d", w.Code)
	}
	if w := v.e.do("GET", "/api/v1/orders/catalog", "", nil, v.a); w.Code != 403 {
		t.Fatalf("a desk without an orders code: %d", w.Code)
	}
	if _, err := v.e.st.W.Exec("UPDATE products SET kind = 'service' WHERE id = ?", v.cross); err != nil {
		t.Fatal(err)
	}
	v.e.addUser("order_desk", "Ірина", "Order-desk-pass1", &v.orgA, "organisation", "orders.create")
	desk := sessionCookie(v.e.login("order_desk", "Order-desk-pass1"))
	cat := v.call(desk, "GET", "/api/v1/orders/catalog", nil, 200)
	names := func(key string) string {
		var out []string
		for _, it := range cat[key].([]any) {
			out = append(out, it.(map[string]any)["name"].(string))
		}
		return strings.Join(out, "|")
	}
	if names("goods") != "Кошик квітів|Труна дубова" || names("services") != "Хрест" {
		t.Fatalf("split: goods %q services %q", names("goods"), names("services"))
	}
	if cat["bookings"] != false {
		t.Fatalf("no module provides bookings yet: %v", cat["bookings"])
	}
}
