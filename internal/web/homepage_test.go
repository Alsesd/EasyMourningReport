package web

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"legkyi/internal/platform"
)

func TestCleanHomePage(t *testing.T) {
	good := map[string]string{
		"":                       "",
		"  ":                     "",
		"/admin/reports":         "/admin/reports",
		" /admin/manage/users ":  "/admin/manage/users",
		"/report":                "/report",
		"/admin/summary?tab=day": "/admin/summary?tab=day",
	}
	for in, want := range good {
		got, err := cleanHomePage(in)
		if err != nil || got != want {
			t.Errorf("cleanHomePage(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{
		"admin/reports", "//evil.example", "https://evil.example", "javascript:alert(1)", "/admin/../api",
		"/admin\\x", "/admin reports", "/admin#x", "/api/v1/session", "/static/app.js", "/login", "/a//b",
		"/admin?next=/x", "/" + strings.Repeat("a", homePageMax),
	} {
		if got, err := cleanHomePage(in); err == nil {
			t.Errorf("cleanHomePage(%q) = %q, want an error", in, got)
		}
	}
}

func TestHomePagesFollowRoleCreationOrder(t *testing.T) {
	roles := []platform.Role{{ID: 1}, {ID: 2, HomePage: "/admin/transport"}, {ID: 3, HomePage: "/admin/reports"}, {ID: 4, HomePage: "/admin/transport"}}
	if got := homePages(roles); !reflect.DeepEqual(got, []string{"/admin/transport", "/admin/reports"}) {
		t.Fatalf("homePages = %v", got)
	}
	if got := homePages([]platform.Role{{ID: 1}}); got != nil {
		t.Fatalf("no start pages = %v, want nil (left out of the session)", got)
	}
}

// A role's start page is saved, listed, kept by a client that does not send it, cleared with "", refused when it
// is not an app path, and reaches its users' session in role-creation order.
func TestRoleHomePageRoundTrip(t *testing.T) {
	e := newEnv(t, nil)
	boss := e.as("boss", "Boss-pass1")
	first := boss.json("POST", "/api/v1/roles", `{"name":"Перша","permissions":["transport.orders.manage"],"home_page":"/admin/transport"}`, 201)
	if first["home_page"] != "/admin/transport" {
		t.Fatalf("created role: %v", first)
	}
	second := boss.json("POST", "/api/v1/roles", `{"name":"Друга","permissions":["transport.orders.manage"]}`, 201)
	if _, ok := second["home_page"]; ok {
		t.Fatalf("automatic start page should be left out: %v", second)
	}
	fid, sid := itoa(int(num(first["id"]))), itoa(int(num(second["id"])))

	// An old client (no home_page in the body) keeps the stored page.
	kept := boss.json("PUT", "/api/v1/roles/"+fid, `{"name":"Перша","permissions":["transport.orders.manage"]}`, 200)
	if kept["home_page"] != "/admin/transport" {
		t.Fatalf("start page lost on an update without it: %v", kept)
	}
	boss.json("PUT", "/api/v1/roles/"+sid, `{"name":"Друга","permissions":["transport.orders.manage"],"home_page":"/admin/manage/users"}`, 200)

	for _, bad := range []string{`"https://evil.example"`, `"//evil.example"`, `"/api/v1/session"`} {
		w := boss.do("PUT", "/api/v1/roles/"+fid, `{"name":"Перша","permissions":["transport.orders.manage"],"home_page":`+bad+`}`)
		if w.Code != 422 {
			t.Fatalf("home_page %s: %d %s", bad, w.Code, w.Body)
		}
	}
	if n := count(e, "SELECT COUNT(*) FROM roles WHERE id = ? AND home_page = '/admin/transport'", num(first["id"])); n != 1 {
		t.Fatal("a refused start page was stored")
	}

	boss.json("POST", "/api/v1/users", `{"login":"twohats","password":"Two-hats-1234","role_ids":[`+sid+`,`+fid+`]}`, 201)
	user := e.as("twohats", "Two-hats-1234")
	got := user.json("GET", "/api/v1/session", "", 200)
	pages, _ := json.Marshal(got["home_pages"])
	if string(pages) != `["/admin/transport","/admin/manage/users"]` {
		t.Fatalf("session home_pages = %s (want the earlier-created role first)", pages)
	}

	cleared := boss.json("PUT", "/api/v1/roles/"+fid, `{"name":"Перша","permissions":["transport.orders.manage"],"home_page":""}`, 200)
	if _, ok := cleared["home_page"]; ok {
		t.Fatalf("cleared start page still listed: %v", cleared)
	}
	if n := count(e, "SELECT COUNT(*) FROM audit_log WHERE detail LIKE '%стартова сторінка: /admin/transport → автоматично%'"); n != 1 {
		t.Fatalf("audit entries for the cleared start page: %d", n)
	}
}

// A built-in role takes a start page too; its permissions stay as they were.
func TestBuiltInRoleTakesAStartPage(t *testing.T) {
	e := newEnv(t, nil)
	boss := e.as("boss", "Boss-pass1")
	w := boss.do("GET", "/api/v1/roles", "")
	var roles []map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &roles); err != nil {
		t.Fatal(err)
	}
	var admin map[string]any
	for _, r := range roles {
		if r["built_in"] == true && r["all_permissions"] == true {
			admin = r
		}
	}
	if admin == nil {
		t.Fatalf("no built-in all-permissions role in %s", w.Body)
	}
	before, _ := json.Marshal(admin["permissions"])
	id := itoa(int(num(admin["id"])))
	got := boss.json("PUT", "/api/v1/roles/"+id, `{"name":`+mustJSON(admin["name"])+`,"permissions":[],"home_page":"/admin/manage/users"}`, 200)
	after, _ := json.Marshal(got["permissions"])
	if got["home_page"] != "/admin/manage/users" || string(before) != string(after) {
		t.Fatalf("built-in role after update: %v (permissions before %s)", got, before)
	}
}
