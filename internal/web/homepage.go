package web

import (
	"strings"

	"legkyi/internal/platform"
)

// homePageMax bounds a role's start page.
const homePageMax = 200

// cleanHomePage accepts "" (the automatic choice) or an internal app path such as "/admin/reports" or
// "/admin/manage/users": it starts with one "/", has no scheme, host, "..", back slash, space or fragment, and is not
// an API or static path. The browser only ever navigates inside the app with it, but the server refuses anything
// that could point elsewhere so a stored value can never become a way out of the app.
func cleanHomePage(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", nil
	}
	bad := platform.RuleError{Msg: "Стартова сторінка має бути сторінкою застосунку, наприклад /admin/reports."}
	if len(s) > homePageMax || !strings.HasPrefix(s, "/") || strings.HasPrefix(s, "//") {
		return "", bad
	}
	path, query, _ := strings.Cut(s, "?")
	for _, c := range s {
		ok := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.ContainsRune("/-_.~?=&%", c)
		if !ok {
			return "", bad
		}
	}
	if strings.Contains(query, "/") || strings.Contains(query, "?") {
		return "", bad
	}
	for _, seg := range strings.Split(path, "/") {
		if seg == "." || seg == ".." {
			return "", bad
		}
	}
	if strings.Contains(path, "//") {
		return "", bad
	}
	for _, reserved := range []string{"/api", "/static", "/auth", "/login"} {
		if path == reserved || strings.HasPrefix(path, reserved+"/") {
			return "", bad
		}
	}
	return s, nil
}

// homePageLabel is the audit log's word for a start page.
func homePageLabel(p string) string {
	if p == "" {
		return "автоматично"
	}
	return p
}

// homePages lists the start pages of the user's roles, the earliest-created role (lowest id) first. Roles with
// the automatic choice are left out; the browser takes the first page the user can open there.
func homePages(roles []platform.Role) []string {
	var out []string
	seen := map[string]bool{}
	for _, r := range roles { // LoadRoles orders by id
		if r.HomePage != "" && !seen[r.HomePage] {
			seen[r.HomePage] = true
			out = append(out, r.HomePage)
		}
	}
	return out
}
