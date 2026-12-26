package web

import (
	"bytes"
	"strconv"
	"testing"

	"github.com/xuri/excelize/v2"
)

// The contract as an Excel file: its own desk gets it with the new paper fields, another division does not, and the
// store sees it once the order is placed (as the order itself).
func TestOrderContractXLSX(t *testing.T) {
	f := newOrdersFixture(t)
	d := f.call(f.desk, "POST", "/api/v1/orders/drafts", map[string]any{"service_date": day}, 201)
	id := strconv.Itoa(int(num(d["id"])))
	body := f.draftBody(d["revision"], "10:00")
	det := body["details"].(map[string]any)
	det["contract_no"], det["grave_size"], det["signer"] = " 1335 ", "дитячий", "Т.П.Люлько"
	d = f.call(f.desk, "PUT", "/api/v1/orders/"+id+"/draft", body, 200)
	got := d["details"].(map[string]any)
	if got["contract_no"] != "1335" || got["grave_size"] != "дитячий" || got["burial_kind"] != "" || got["signer"] != "" {
		t.Fatalf("details: %v", got)
	}
	path := "/api/v1/orders/" + id + "/contract.xlsx"
	w := f.e.do("GET", path, "", nil, f.desk)
	if w.Code != 200 || w.Header().Get("Content-Type") != "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" ||
		w.Header().Get("Content-Disposition") != `attachment; filename="dogovir-1335.xlsx"` {
		t.Fatalf("desk: %d %v", w.Code, w.Header())
	}
	x, err := excelize.OpenReader(bytes.NewReader(w.Body.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	defer x.Close()
	for cell, want := range map[string]string{"J2": "1335", "D6": "Петренко Олена", "A9": "Петренко Петро", "A1": "ЧЕРНЕТКА — не оформлено", "E82": ""} {
		if v, _ := x.GetCellValue("Договір", cell); v != want {
			t.Errorf("%s: %q, want %q", cell, v, want)
		}
	}
	if w := f.e.do("GET", path, "", nil, f.other); w.Code != 404 {
		t.Fatalf("another division: %d", w.Code)
	}
	if w := f.e.do("GET", path, "", nil, f.cook); w.Code != 404 {
		t.Fatalf("store sees a draft: %d", w.Code)
	}
	f.call(f.desk, "POST", "/api/v1/orders/"+id+"/complete", map[string]any{"revision": d["revision"]}, 200)
	if w := f.e.do("GET", path, "", nil, f.cook); w.Code != 200 {
		t.Fatalf("store, placed order: %d", w.Code)
	}
}

// Who signs for the executor is the employee who placed the order, by their account's name, and it stays theirs: a
// typed name is ignored and a colleague's correction does not change it.
func TestOrderSignerIsWhoPlacedIt(t *testing.T) {
	f := newOrdersFixture(t)
	f.e.addUser("od_a2", "Тарас Люлько", "Order-desk-a2", &f.orgA, "organisation", "orders.create", "orders.view")
	colleague := sessionCookie(f.e.login("od_a2", "Order-desk-a2"))
	d := f.call(f.desk, "POST", "/api/v1/orders/drafts", map[string]any{"service_date": day}, 201)
	id := strconv.Itoa(int(num(d["id"])))
	body := f.draftBody(d["revision"], "10:00")
	body["details"].(map[string]any)["signer"] = "Хтось інший"
	d = f.call(f.desk, "PUT", "/api/v1/orders/"+id+"/draft", body, 200)
	if s := d["details"].(map[string]any)["signer"]; s != "" {
		t.Fatalf("typed signer kept: %v", s)
	}
	d = f.call(colleague, "POST", "/api/v1/orders/"+id+"/complete", map[string]any{"revision": d["revision"]}, 200)
	if s := d["details"].(map[string]any)["signer"]; s != "Т.Люлько" {
		t.Fatalf("signer after «Готово»: %v", s)
	}
	body = f.draftBody(d["revision"], "10:00")
	body["details"].(map[string]any)["signer"] = "Ірина Коваль"
	body["details"].(map[string]any)["row"] = "5"
	body["reason"] = "інший ряд"
	d = f.call(f.desk, "POST", "/api/v1/orders/"+id+"/correction", body, 200)
	if s := d["details"].(map[string]any)["signer"]; s != "Т.Люлько" || d["details"].(map[string]any)["row"] != "5" {
		t.Fatalf("after a colleague's correction: %v", d["details"])
	}

	w := f.e.do("GET", "/api/v1/orders/"+id+"/contract.xlsx", "", nil, f.desk)
	book, err := excelize.OpenReader(bytes.NewReader(w.Body.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()
	if value, err := book.GetCellValue("Договір", "E82"); err != nil || value != "Т.Люлько" {
		t.Fatalf("wrong executor on corrected contract %q %v", value, err)
	}
}
