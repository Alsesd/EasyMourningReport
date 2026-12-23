package orders

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"legkyi/internal/core"
)

// The order desk's settings, kept by an administrator (orders.settings.manage): the private ritual providers whose name
// tags an order, and each division's contract numbers.

type providerDTO struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Archived bool   `json:"archived"`
}

type numberingDTO struct {
	OrganisationID   int64  `json:"organisation_id"`
	OrganisationName string `json:"organisation_name"`
	Auto             bool   `json:"auto"`
	Prefix           string `json:"prefix"`
	Next             int64  `json:"next"`
}

func listProviders(ctx context.Context, q core.Querier, all bool) ([]providerDTO, error) {
	where := " WHERE archived = 0"
	if all {
		where = ""
	}
	rows, err := q.QueryContext(ctx, "SELECT id, name, archived FROM order_providers"+where+" ORDER BY archived, id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []providerDTO{}
	for rows.Next() {
		var p providerDTO
		if err := rows.Scan(&p.ID, &p.Name, &p.Archived); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// checkProvider keeps the chosen provider's name on the order. An unchanged choice keeps its name, so an order stays
// valid when the provider is later renamed or archived.
func checkProvider(ctx context.Context, tx *sql.Tx, d *Details, old Details) error {
	if d.ProviderID == 0 {
		d.Provider = ""
		return nil
	}
	if d.ProviderID == old.ProviderID && old.Provider != "" {
		d.Provider = old.Provider
		return nil
	}
	err := tx.QueryRowContext(ctx, "SELECT name FROM order_providers WHERE id = ? AND archived = 0", d.ProviderID).Scan(&d.Provider)
	if errors.Is(err, sql.ErrNoRows) {
		return problemsError([]Problem{{Field: "details.provider_id", Message: "Оберіть службу зі списку"}})
	}
	return err
}

// numbering reads a division's numbers; ok is false while they are typed by hand.
func numbering(ctx context.Context, q core.Querier, org int64) (prefix string, next int64, ok bool, err error) {
	err = q.QueryRowContext(ctx, "SELECT prefix, next, auto FROM order_numbering WHERE organisation_id = ?", org).Scan(&prefix, &next, &ok)
	if errors.Is(err, sql.ErrNoRows) {
		return "", 0, false, nil
	}
	return prefix, next, ok, err
}

// numberTaken finds an order of the division that has the contract number (cancelled ones too when all is set).
func numberTaken(ctx context.Context, q core.Querier, org, except int64, no string, all bool) (int64, error) {
	var id int64
	err := q.QueryRowContext(ctx, `SELECT id FROM orders WHERE organisation_id = ? AND id <> ? AND (status = ? OR (? AND status = ?))
		AND json_extract(details, '$.contract_no') = ? LIMIT 1`, org, except, Placed, all, Cancelled, no).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return id, err
}

// free is the first number from next on that no order of the division has.
func free(ctx context.Context, q core.Querier, org int64, prefix string, next int64) (string, int64, error) {
	for {
		no := prefix + strconv.FormatInt(next, 10)
		id, err := numberTaken(ctx, q, org, 0, no, true)
		if err != nil || id == 0 {
			return no, next, err
		}
		next++
	}
}

func nextNumber(ctx context.Context, q core.Querier, org int64) (string, error) {
	prefix, next, ok, err := numbering(ctx, q, org)
	if err != nil || !ok {
		return "", err
	}
	no, _, err := free(ctx, q, org, prefix, next)
	return no, err
}

func checkNumber(ctx context.Context, tx *sql.Tx, o Order) error {
	if o.Details.ContractNo == "" {
		return nil
	}
	id, err := numberTaken(ctx, tx, o.OrgID, o.ID, o.Details.ContractNo, false)
	if err != nil || id == 0 {
		return err
	}
	return problemsError([]Problem{{Field: "details.contract_no", Message: "Договір № " + o.Details.ContractNo + " уже є: замовлення №" + strconv.FormatInt(id, 10)}})
}

// giveNumber numbers an order that is being placed: a typed number is checked, an empty one is taken from the division's
// numbers when they are on.
func giveNumber(ctx context.Context, tx *sql.Tx, o *Order) error {
	if o.Details.ContractNo != "" {
		return checkNumber(ctx, tx, *o)
	}
	prefix, next, ok, err := numbering(ctx, tx, o.OrgID)
	if err != nil || !ok {
		return err
	}
	no, n, err := free(ctx, tx, o.OrgID, prefix, next)
	if err != nil {
		return err
	}
	o.Details.ContractNo = no
	_, err = tx.ExecContext(ctx, "UPDATE order_numbering SET next = ? WHERE organisation_id = ?", n+1, o.OrgID)
	return err
}

// contractMark names the contract number in the audit log.
func contractMark(o Order) string {
	if o.Details.ContractNo == "" {
		return ""
	}
	return "договір " + o.Details.ContractNo
}

func (a *api) getSettings(w http.ResponseWriter, r *http.Request, _ *core.Caller) error {
	providers, err := listProviders(r.Context(), a.Read, true)
	if err != nil {
		return err
	}
	rows, err := a.Read.QueryContext(r.Context(), `SELECT o.id, o.name, COALESCE(n.auto, 0), COALESCE(n.prefix, ''), COALESCE(n.next, 1)
		FROM organisations o LEFT JOIN order_numbering n ON n.organisation_id = o.id WHERE o.archived = 0 ORDER BY o.name`)
	if err != nil {
		return err
	}
	defer rows.Close()
	numbers := []numberingDTO{}
	for rows.Next() {
		var n numberingDTO
		if err := rows.Scan(&n.OrganisationID, &n.OrganisationName, &n.Auto, &n.Prefix, &n.Next); err != nil {
			return err
		}
		numbers = append(numbers, n)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	core.WriteJSON(w, http.StatusOK, map[string]any{"providers": providers, "numbering": numbers})
	return nil
}

func (a *api) putNumbering(w http.ResponseWriter, r *http.Request, c *core.Caller) error {
	pm := core.Query(r)
	org := pm.PathInt("org")
	if err := pm.Err(); err != nil {
		return err
	}
	body, err := core.ReadBody(r)
	if err != nil {
		return err
	}
	auto := body.OptBool("auto", false)
	prefix := strings.TrimSpace(body.OptString("prefix", "", 10))
	next := body.Int("next", 1, false)
	if next > 99_999_999 {
		body.Fail("next", "Не більше 99 999 999", "value_error")
	}
	if err := body.Err(); err != nil {
		return err
	}
	ip := a.ClientIP(r)
	err = a.Write(r.Context(), func(tx *sql.Tx) error {
		var name string
		err := tx.QueryRowContext(r.Context(), "SELECT name FROM organisations WHERE id = ? AND archived = 0", org).Scan(&name)
		if errors.Is(err, sql.ErrNoRows) {
			return core.HTTPError{Status: 404, Detail: "Підрозділ не знайдено."}
		}
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(r.Context(), `INSERT INTO order_numbering (organisation_id, auto, prefix, next) VALUES (?, ?, ?, ?)
			ON CONFLICT (organisation_id) DO UPDATE SET auto = excluded.auto, prefix = excluded.prefix, next = excluded.next`,
			org, core.BoolInt(auto), prefix, next); err != nil {
			return err
		}
		how := "вручну"
		if auto {
			how = "далі " + prefix + strconv.FormatInt(next, 10)
		}
		return a.Audit(tx, ip, c, "змінено нумерацію договорів", core.JoinNames(name, how))
	})
	if err != nil {
		return err
	}
	return a.getSettings(w, r, c)
}

// providerName reads and checks a provider's name: 2–60 characters, unique among the active ones whatever the case.
func providerName(body *core.Body) (string, error) {
	name := strings.Join(strings.Fields(body.OptString("name", "", 200)), " ")
	if err := body.Err(); err != nil {
		return "", err
	}
	if n := utf8.RuneCountInString(name); n < 2 || n > 60 {
		return "", problemsError([]Problem{{Field: "name", Message: "Назва служби — від 2 до 60 символів"}})
	}
	return name, nil
}

func uniqueProvider(ctx context.Context, tx *sql.Tx, id int64, name string) error {
	list, err := listProviders(ctx, tx, true)
	if err != nil {
		return err
	}
	for _, p := range list {
		if p.ID != id && strings.EqualFold(p.Name, name) {
			return core.HTTPError{Status: 409, Detail: "Служба «" + p.Name + "» уже є в списку."}
		}
	}
	return nil
}

func (a *api) addProvider(w http.ResponseWriter, r *http.Request, c *core.Caller) error {
	body, err := core.ReadBody(r)
	if err != nil {
		return err
	}
	name, err := providerName(body)
	if err != nil {
		return err
	}
	ip := a.ClientIP(r)
	err = a.Write(r.Context(), func(tx *sql.Tx) error {
		if err := uniqueProvider(r.Context(), tx, 0, name); err != nil {
			return err
		}
		if _, err := tx.ExecContext(r.Context(), "INSERT INTO order_providers (name) VALUES (?)", name); err != nil {
			return err
		}
		return a.Audit(tx, ip, c, "змінено приватні служби", "додано: "+name)
	})
	if err != nil {
		return err
	}
	return a.getSettings(w, r, c)
}

func (a *api) putProvider(w http.ResponseWriter, r *http.Request, c *core.Caller) error {
	pm := core.Query(r)
	id := pm.PathInt("pid")
	if err := pm.Err(); err != nil {
		return err
	}
	body, err := core.ReadBody(r)
	if err != nil {
		return err
	}
	name, err := providerName(body)
	if err != nil {
		return err
	}
	archived := body.OptBool("archived", false)
	if err := body.Err(); err != nil {
		return err
	}
	ip := a.ClientIP(r)
	err = a.Write(r.Context(), func(tx *sql.Tx) error {
		if err := uniqueProvider(r.Context(), tx, id, name); err != nil {
			return err
		}
		res, err := tx.ExecContext(r.Context(), "UPDATE order_providers SET name = ?, archived = ? WHERE id = ?", name, core.BoolInt(archived), id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return core.HTTPError{Status: 404, Detail: "Службу не знайдено."}
		}
		return a.Audit(tx, ip, c, "змінено приватні служби", name+map[bool]string{true: " · в архіві", false: ""}[archived])
	})
	if err != nil {
		return err
	}
	return a.getSettings(w, r, c)
}
