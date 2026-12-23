package web

import (
	"database/sql"
	"net/http"
	"sort"
	"strconv"
	"sync"

	"legkyi/internal/platform"
)

// currentPeriod is the calendar month in the business zone (APP_TIMEZONE; the machine's local time when Zone is nil),
// YYYY-MM (tests pin it via Deps.Now).
func (a *App) currentPeriod() string { return a.now().In(a.zone()).Format("2006-01") }

type organisationRef struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// sessionDTO is the signed-in session as GET /session returns it (field order is part of the contract fixtures).
type sessionDTO struct {
	UserID       int64            `json:"user_id"`
	Login        string           `json:"login"`
	FullName     string           `json:"full_name"`
	Organisation *organisationRef `json:"organisation"`
	Roles        []string         `json:"roles"`
	Permissions  []string         `json:"permissions"`
	Modules      []string         `json:"modules"`
	Period       string           `json:"period"`
	TimeZone     string           `json:"time_zone,omitempty"`
	// HomePages: the start pages of the user's roles, earliest-created role first; left out when none is set.
	HomePages []string `json:"home_pages,omitempty"`
}

type messageDTO struct {
	Message string `json:"message"`
}

func (a *App) sessionDTO(p *platform.Principal) sessionDTO {
	u := p.User
	d := sessionDTO{
		UserID: u.ID, Login: u.Login, FullName: u.FullName,
		Roles: []string{}, Permissions: []string{}, Modules: a.Registry.Names(), Period: a.currentPeriod(),
	}
	if a.Zone != nil {
		d.TimeZone = a.Zone.String()
	}
	if u.Org != nil {
		d.Organisation = &organisationRef{u.Org.ID, u.Org.Name}
	}
	for _, r := range u.Roles {
		d.Roles = append(d.Roles, r.Name)
	}
	sort.Strings(d.Roles)
	for c := range p.Permissions {
		d.Permissions = append(d.Permissions, c)
	}
	sort.Strings(d.Permissions)
	d.HomePages = homePages(u.Roles)
	return d
}

func (a *App) mountPlatform(rt *Router) {
	rt.Handle("GET", "/session", a.authed(nil, func(w http.ResponseWriter, r *http.Request, p *platform.Principal) error {
		writeJSON(w, http.StatusOK, a.sessionDTO(p))
		return nil
	}))
	rt.Handle("POST", "/auth/login", a.handle(a.login))
	rt.Handle("POST", "/auth/logout", a.handle(a.logout))
	if a.TestMode {
		a.testRoutes(rt)
	}
	rt.Handle("PUT", "/me/password", a.authed(nil, a.changeOwnPassword))
}

// dummyPasswordHash is a valid hash nobody knows the password of, computed once.
var dummyPasswordHash = sync.OnceValue(func() string {
	h, _ := platform.HashPassword("no-such-user-placeholder", []byte("legkyi-timing-pad"))
	return h
})

func (a *App) login(w http.ResponseWriter, r *http.Request) error {
	body, err := ReadBody(r)
	if err != nil {
		return err
	}
	loginRaw := body.String("login", 1, 100)
	password := body.String("password", 1, 256) // sign-in accepts any existing password
	if err := body.Err(); err != nil {
		return err
	}
	ctx := r.Context()
	key, ip := platform.NormLogin(loginRaw), a.Trusted.ClientIP(r)
	attempt, wait := a.Limiter.Reserve(ctx, ip, key)
	if wait > 0 {
		return tooManyAttempts(wait)
	}
	defer attempt.Release()
	user, err := platform.LoadUserByLogin(ctx, a.Store.R, key)
	if err != nil {
		return err
	}
	if user == nil {
		// Spend the same time as a real check so the response time does not reveal which logins exist.
		platform.CheckPassword(password, dummyPasswordHash())
	}
	if user == nil || !platform.CheckPassword(password, user.PasswordHash) {
		attempt.Fail()
		name := key
		if name == "" {
			name = "?"
		}
		if err := a.audit(r, ip, name, "", "невдалий вхід", ""); err != nil {
			return err
		}
		return HTTPError{Status: 401, Detail: "Неправильний логін або пароль"}
	}
	if !user.CanSignIn() {
		attempt.Fail()
		return a.refuseSignIn(r, ip, user)
	}
	// Perform expensive password work before taking the single writer connection.
	var upgraded string
	if platform.NeedsRehash(user.PasswordHash) {
		upgraded, err = platform.HashPassword(password, nil)
		if err != nil {
			return err
		}
	}
	err = a.finishLogin(w, r, user, "", func(tx *sql.Tx) error {
		if upgraded == "" {
			return nil
		}
		_, err := tx.Exec("UPDATE users SET password_hash = ? WHERE id = ?", upgraded, user.ID)
		return err
	})
	if err == nil {
		attempt.Succeed()
	}
	return err
}

// finishLogin rechecks the account under the writer lock. A password reset or account change
// during verification must take effect before the credential update, audit and session commit.
func (a *App) finishLogin(w http.ResponseWriter, r *http.Request, checked *platform.User, detail string, update func(*sql.Tx) error) error {
	ctx := r.Context()
	meta := a.metaOf(r)
	var token, device string
	var user *platform.User
	if err := a.write(ctx, func(tx *sql.Tx) error {
		var err error
		user, err = platform.LoadUserByID(ctx, tx, checked.ID)
		if err != nil {
			return err
		}
		if user == nil || !user.CanSignIn() || user.Login != checked.Login || user.PasswordHash != checked.PasswordHash {
			return HTTPError{Status: 401, Detail: "Дані облікового запису змінилися. Увійдіть ще раз."}
		}
		if update != nil {
			if err := update(tx); err != nil {
				return err
			}
		}
		if err := platform.Audit(tx, a.now(), meta.IP, user.Login, user.RoleLabel(), "вхід", detail); err != nil {
			return err
		}
		token, device, err = startSession(tx, user.ID, a.now(), meta)
		return err
	}); err != nil {
		return err
	}
	SessionFrom(r).Start(user.ID, token, device)
	writeJSON(w, http.StatusOK, a.sessionDTO(platform.PrincipalFor(user, a.Registry.Codes)))
	return nil
}

func (a *App) logout(w http.ResponseWriter, r *http.Request) error {
	s := SessionFrom(r)
	if s.UID != 0 {
		if user, err := platform.LoadUserByID(r.Context(), a.Store.R, s.UID); err != nil {
			return err
		} else if user != nil {
			if err := a.audit(r, a.Trusted.ClientIP(r), user.Login, user.RoleLabel(), "вихід", ""); err != nil {
				return err
			}
		}
	}
	if s.Token != "" {
		if err := a.write(r.Context(), func(tx *sql.Tx) error { return endSession(tx, s.Token) }); err != nil {
			return err
		}
	}
	s.Clear()
	writeJSON(w, http.StatusOK, messageDTO{"Ви вийшли із системи."})
	return nil
}

func (a *App) changeOwnPassword(w http.ResponseWriter, r *http.Request, p *platform.Principal) error {
	body, err := ReadBody(r)
	if err != nil {
		return err
	}
	current := body.String("current_password", 1, 256)
	pw := body.String("password", platform.MinPasswordLength, 256)
	if err := body.Err(); err != nil {
		return err
	}
	// Whoever sits at a signed-in browser must not be able to take the account over: the current password first.
	if err := a.confirmPassword(r, p, current, "зміна власного пароля"); err != nil {
		return err
	}
	if problem := platform.PasswordProblem(pw); problem != "" {
		return FormError{Message: problem}
	}
	hash, err := platform.HashPassword(pw, nil)
	if err != nil {
		return err
	}
	ip := a.Trusted.ClientIP(r)
	var token, device string
	var removedKeys int64
	err = a.write(r.Context(), func(tx *sql.Tx) error {
		if err := a.requireCurrentSession(tx, r); err != nil {
			return err
		}
		if _, err := tx.Exec("UPDATE users SET password_hash = ? WHERE id = ?", hash, p.User.ID); err != nil {
			return err
		}
		// Like a reset: a passkey registered from a hijacked session must not survive the new password.
		res, err := tx.Exec("DELETE FROM passkeys WHERE user_id = ?", p.User.ID)
		if err != nil {
			return err
		}
		removedKeys, _ = res.RowsAffected()
		// Every device is signed out; this one gets a fresh session.
		if err := endUserSessions(tx, p.User.ID); err != nil {
			return err
		}
		if token, device, err = startSession(tx, p.User.ID, a.now(), a.metaOf(r)); err != nil {
			return err
		}
		detail := ""
		if removedKeys > 0 {
			detail = "ключі доступу видалено: " + strconv.FormatInt(removedKeys, 10)
		}
		return a.auditTx(tx, ip, p, "змінено власний пароль", detail)
	})
	if err != nil {
		return err
	}
	SessionFrom(r).Start(p.User.ID, token, device)
	msg := "Ваш пароль змінено."
	if removedKeys > 0 {
		msg = "Ваш пароль змінено. Ключі доступу видалено, додайте їх знову."
	}
	writeJSON(w, http.StatusOK, messageDTO{msg})
	return nil
}

// confirmPassword checks the caller's current password, rate-limited and audited like a sign-in: the step-up for
// changes that would let whoever sits at a signed-in browser keep the account (a new password, a new passkey).
func (a *App) confirmPassword(r *http.Request, p *platform.Principal, current, action string) error {
	ip, key := a.Trusted.ClientIP(r), platform.NormLogin(p.User.Login)
	attempt, wait := a.Limiter.Reserve(r.Context(), ip, key)
	if wait > 0 {
		return tooManyAttempts(wait)
	}
	defer attempt.Release()
	if !platform.CheckPassword(current, p.User.PasswordHash) {
		attempt.Fail()
		if err := a.audit(r, ip, p.User.Login, p.User.RoleLabel(), "невдале підтвердження пароля", action); err != nil {
			return err
		}
		return FormError{Message: "Поточний пароль неправильний."}
	}
	attempt.Succeed()
	return nil
}

// audit writes one audit row in its own committed transaction (used by sign-in/out, where
// failed logins must be recorded even though the request itself fails).
func (a *App) audit(r *http.Request, ip, login, role, action, detail string) error {
	return a.write(r.Context(), func(tx *sql.Tx) error {
		return platform.Audit(tx, a.now(), ip, login, role, action, detail)
	})
}

// auditBy writes one audit row of the signed-in caller's action in its own committed transaction.
func (a *App) auditBy(r *http.Request, p *platform.Principal, action, detail string) error {
	return a.audit(r, a.Trusted.ClientIP(r), p.User.Login, p.User.RoleLabel(), action, detail)
}

// auditTx writes one audit row of the signed-in caller's action inside tx (the transaction of the change).
func (a *App) auditTx(tx *sql.Tx, ip string, p *platform.Principal, action, detail string) error {
	return platform.Audit(tx, a.now(), ip, p.User.Login, p.User.RoleLabel(), action, detail)
}

// tooManyAttempts is the answer of a throttled sign-in or password check.
func tooManyAttempts(wait int) error {
	return HTTPError{Status: 429, Detail: "Забагато невдалих спроб. Спробуйте пізніше.",
		Headers: map[string]string{"Retry-After": strconv.Itoa(wait), "Cache-Control": "no-store"}}
}

// refuseSignIn audits a sign-in refused for a disabled account or an archived division and answers 403.
func (a *App) refuseSignIn(r *http.Request, ip string, user *platform.User) error {
	reason := "обліковий запис вимкнено"
	if user.Active {
		reason = "підрозділ в архіві"
	}
	if err := a.audit(r, ip, user.Login, user.RoleLabel(), "невдалий вхід", reason); err != nil {
		return err
	}
	return HTTPError{Status: 403, Detail: "Цей обліковий запис вимкнено. Зверніться до адміністратора."}
}
