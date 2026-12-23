package web

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"

	"legkyi/internal/platform"
)

func TestAccessAreasGateAndShape(t *testing.T) {
	e := newEnv(t, nil)
	if w := e.do("GET", "/api/v1/access-areas", "", nil); w.Code != 401 {
		t.Fatalf("signed out: %d", w.Code)
	}
	// The same people as GET /permissions, and nobody else.
	for i, tc := range []struct {
		code string
		want int
	}{
		{platform.RolesManage, 200}, {platform.UsersManage, 200}, {platform.OrgUsersManage, 200},
		{platform.OrganisationsManage, 403}, {platform.AuditView, 403}, {"reports.review", 403},
	} {
		login := fmt.Sprintf("gate%d", i)
		e.addUser(login, "", "Gate-pass-1234", nil, "platform", tc.code)
		s := e.as(login, "Gate-pass-1234")
		for _, path := range []string{"/api/v1/access-areas", "/api/v1/permissions"} {
			if w := s.do("GET", path, ""); w.Code != tc.want {
				t.Errorf("%s with %s: %d, want %d", path, tc.code, w.Code, tc.want)
			}
		}
	}

	w := e.as("boss", "Boss-pass1").do("GET", "/api/v1/access-areas", "")
	var areas []map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &areas); err != nil {
		t.Fatal(err)
	}
	var orders map[string]any
	for _, a := range areas {
		for _, k := range []string{"key", "label", "description", "module", "module_title"} {
			if s, _ := a[k].(string); s == "" {
				t.Errorf("area %v: empty %s", a["key"], k)
			}
		}
		for _, l := range a["levels"].([]any) {
			for _, k := range []string{"codes", "covers"} { // always lists, never null
				if _, ok := l.(map[string]any)[k].([]any); !ok {
					t.Errorf("area %v: %s is not a list", a["key"], k)
				}
			}
		}
		if a["key"] == "orders.own" {
			orders = a
		}
	}
	if len(orders["levels"].([]any)) != 5 || orders["module"] != "orders" {
		t.Fatalf("orders.own: %v", orders)
	}
	create := orders["levels"].([]any)[3].(map[string]any)
	if create["label"] != "Оформлення" || fmt.Sprint(create["codes"], create["covers"]) != "[orders.create] [orders.view orders.payment]" {
		t.Fatalf("create level: %v", create)
	}
}

// Levels are presentation only: saving a role as it was read leaves its rows alone, redundant ("covered") codes,
// partial sets and exceptions included.
func TestSavingAnUnchangedRoleKeepsItsPermissionRows(t *testing.T) {
	e := newEnv(t, nil)
	boss := e.as("boss", "Boss-pass1")
	role := boss.json("POST", "/api/v1/roles", `{"name":"Змішана","permissions":["orders.create","orders.view",
		"platform.users.manage","org.users.manage","reports.settings.manage","transport.orders.override"]}`, 201)
	rid := num(role["id"])
	rows := func() []string {
		t.Helper()
		res, err := e.st.R.Query("SELECT rowid, permission FROM role_permissions WHERE role_id = ? ORDER BY rowid", rid)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Close()
		var out []string
		for res.Next() {
			var id int64
			var code string
			if err := res.Scan(&id, &code); err != nil {
				t.Fatal(err)
			}
			out = append(out, fmt.Sprint(id, " ", code))
		}
		return out
	}
	before := rows()
	if len(before) != 6 {
		t.Fatalf("stored: %v", before)
	}
	var read map[string]any
	for _, r := range bossList(t, boss, "/api/v1/roles") {
		if num(r["id"]) == rid {
			read = r
		}
	}
	codes, _ := json.Marshal(read["permissions"])
	for _, name := range []string{"Змішана", "Перейменована"} {
		boss.json("PUT", "/api/v1/roles/"+itoa(int(rid)), `{"name":"`+name+`","permissions":`+string(codes)+`}`, 200)
		if after := rows(); !slices.Equal(before, after) {
			t.Fatalf("saved as %q: %v, before %v", name, after, before)
		}
	}
}
