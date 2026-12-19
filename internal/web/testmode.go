package web

import (
	"database/sql"
	"net/http"

	"legkyi/internal/platform"
)

// testRoutes are the dev test database's sign-in without a password (registered only in test mode, see
// Deps.TestMode): the list of users and a sign-in by login. A live database never gets them.
func (a *App) testRoutes(rt *Router) {
	rt.Handle("GET", "/auth/test-users", a.handle(func(w http.ResponseWriter, r *http.Request) error {
		users, err := testUsers(r, a.Store.R)
		if err != nil {
			return err
		}
		writeJSON(w, http.StatusOK, users)
		return nil
	}))
	rt.Handle("POST", "/auth/test-login", a.handle(a.testLogin))
}

func (a *App) testLogin(w http.ResponseWriter, r *http.Request) error {
	body, err := ReadBody(r)
	if err != nil {
		return err
	}
	login := body.String("login", 1, 100)
	if err := body.Err(); err != nil {
		return err
	}
	user, err := platform.LoadUserByLogin(r.Context(), a.Store.R, platform.NormLogin(login))
	if err != nil {
		return err
	}
	if user == nil || !user.CanSignIn() {
		return HTTPError{Status: 404, Detail: "Немає такого активного користувача"}
	}
	ip := a.Trusted.ClientIP(r)
	if err := a.audit(r, ip, user.Login, user.RoleLabel(), "вхід", "тестовий вхід без пароля"); err != nil {
		return err
	}
	var token, device string
	if err := a.write(r.Context(), func(tx *sql.Tx) error {
		var err error
		token, device, err = startSession(tx, user.ID, a.now(), a.metaOf(r))
		return err
	}); err != nil {
		return err
	}
	SessionFrom(r).Start(user.ID, token, device)
	writeJSON(w, http.StatusOK, a.sessionDTO(platform.PrincipalFor(user, a.Registry.Codes)))
	return nil
}

type testUserDTO struct {
	Login    string `json:"login"`
	FullName string `json:"full_name"`
	Division string `json:"division"`
	Roles    string `json:"roles"`
}

// testUsers lists the active users, test ones first, with their division and roles.
func testUsers(r *http.Request, db *sql.DB) ([]testUserDTO, error) {
	rows, err := db.QueryContext(r.Context(), `SELECT u.login, u.full_name, COALESCE(o.name, ''), COALESCE(GROUP_CONCAT(ro.name, ', '), '')
		FROM users u LEFT JOIN organisations o ON o.id = u.organisation_id
		LEFT JOIN user_roles ur ON ur.user_id = u.id LEFT JOIN roles ro ON ro.id = ur.role_id
		WHERE u.active = 1 GROUP BY u.id ORDER BY u.login NOT LIKE 'test%', u.login`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []testUserDTO{}
	for rows.Next() {
		var u testUserDTO
		if err := rows.Scan(&u.Login, &u.FullName, &u.Division, &u.Roles); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}
