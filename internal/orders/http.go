package orders

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"legkyi/internal/core"
)

type api struct{ core.Services }

func (a *api) zone() *time.Location { return core.ZoneOf(a.Services) }

func (a *api) catalog(ctx context.Context) (map[int64]core.CatalogProduct, error) {
	out := map[int64]core.CatalogProduct{}
	if a.Catalog == nil {
		return out, nil
	}
	list, err := a.Catalog(ctx, a.Read)
	if err != nil {
		return nil, err
	}
	for _, p := range list {
		out[p.ID] = p
	}
	return out, nil
}

func (a *api) states(ctx context.Context, list []Order) (map[core.BookingRef]core.BookingState, error) {
	if a.Bookings == nil {
		return map[core.BookingRef]core.BookingState{}, nil
	}
	refs := make([]core.BookingRef, 0, len(list))
	for _, o := range list {
		if !o.Booking.Empty() || o.Status == Draft {
			refs = append(refs, o.Ref())
		}
	}
	return a.Bookings.State(ctx, a.Read, refs, a.Now())
}

// one answers with an order as its card shows it (with history).
func (a *api) one(ctx context.Context, w http.ResponseWriter, status int, id int64, c *core.Caller, extra func(*orderDTO)) error {
	o, err := loadOrder(ctx, a.Read, id)
	if err != nil {
		return err
	}
	cat, err := a.catalog(ctx)
	if err != nil {
		return err
	}
	sts, err := a.states(ctx, []Order{o})
	if err != nil {
		return err
	}
	var st *core.BookingState
	if s, ok := sts[o.Ref()]; ok {
		st = &s
	}
	d := a.dto(o, st, cat, c)
	if d.History, err = loadEvents(ctx, a.Read, id); err != nil {
		return err
	}
	if extra != nil {
		extra(&d)
	}
	core.WriteJSON(w, status, d)
	return nil
}

var (
	err404      = core.HTTPError{Status: 404, Detail: "Замовлення не знайдено."}
	errNotDraft = core.HTTPError{Status: 409, Detail: "Замовлення вже оформлене: змініть його через «Коригування»."}
	errNoBook   = core.HTTPError{Status: 409, Detail: "Модуль транспорту не встановлено: бронювати місця й авто нема де."}
)

func canSee(c *core.Caller, o Order) bool {
	if c.Can(ViewAll) {
		return o.Status != Draft || (c.Org != nil && c.Org.ID == o.OrgID)
	}
	if c.Org == nil || c.Org.ID != o.OrgID {
		return false
	}
	return o.Status != Draft || c.Can(Create)
}

func ownDesk(c *core.Caller, o Order) bool {
	return c.Org != nil && c.Org.ID == o.OrgID && c.Can(Create)
}

// writable loads the order in the transaction for a change by its own desk.
func writable(ctx context.Context, tx *sql.Tx, c *core.Caller, id int64) (Order, error) {
	o, err := loadOrder(ctx, tx, id)
	if errors.Is(err, errNotFound) || (err == nil && !ownDesk(c, o)) {
		return o, err404
	}
	return o, err
}

func checkRevision(o Order, sent *int64, zone *time.Location) error {
	if sent == nil {
		return core.ValidationError{Errs: []core.FieldError{{Loc: []any{"body", "revision"}, Msg: "Поле обов’язкове", Type: "missing"}}}
	}
	if *sent != o.Revision {
		who := o.UpdatedByName
		if who == "" {
			who = "колега"
		}
		return core.HTTPError{Status: 409, Code: "revision_conflict",
			Detail: "Замовлення змінив(ла) " + who + " о " + time.Unix(o.UpdatedAt, 0).In(zone).Format("15:04") + ". Показано їхню версію."}
	}
	return nil
}

func bookingErr(err error) error {
	var bc *core.BookingConflict
	if errors.As(err, &bc) {
		code := "busy"
		if bc.Field != "" {
			code += "_" + bc.Field
		}
		return core.HTTPError{Status: 409, Code: code, Detail: bc.Message}
	}
	return err
}

func readInput(r *http.Request) (Input, error) {
	var in Input
	body, err := core.ReadBody(r)
	if err != nil {
		return in, err
	}
	raw := map[string]any{}
	for _, k := range []string{"revision", "service_date", "deceased", "notes", "military", "booking", "details", "items", "reason", "rebook", "client_key", "reserve", "partial"} {
		if body.Has(k) {
			raw[k] = body.Raw(k)
		}
	}
	b, _ := json.Marshal(raw)
	if err := json.Unmarshal(b, &in); err != nil {
		return in, core.FormError{Message: "Неправильний формат замовлення: " + err.Error()}
	}
	return in, nil
}

// rangeOf reads from (default today in the business zone) and days (1–31, default 7).
func (a *api) rangeOf(pm *core.Params) (string, string, error) {
	from := pm.String("from")
	days := pm.Int("days", 7, 1, 31)
	if err := pm.Err(); err != nil {
		return "", "", err
	}
	if from == "" {
		from = a.Now().In(a.zone()).Format("2006-01-02")
	}
	if !core.ValidDate(from) {
		return "", "", core.HTTPError{Status: 400, Detail: "Дата має мати вигляд 2026-10-31"}
	}
	start, _ := time.Parse("2006-01-02", from)
	return from, start.AddDate(0, 0, int(days)-1).Format("2006-01-02"), nil
}

// divisionOf is the division whose orders the caller may see, nil for every one (view_all: all divisions, or
// ?organisation_id=; anyone else only their own, 403 without one).
func divisionOf(r *http.Request, c *core.Caller) (*int64, error) {
	pm := core.Query(r)
	org := pm.OptInt("organisation_id")
	if err := pm.Err(); err != nil {
		return nil, err
	}
	if c.Can(ViewAll) {
		return org, nil
	}
	if c.Org == nil {
		return nil, core.HTTPError{Status: 403, Detail: "Недостатньо прав для цієї дії."}
	}
	return &c.Org.ID, nil
}

// scoped lists the orders the caller may see in [from, to] (see divisionOf).
func (a *api) scoped(r *http.Request, c *core.Caller, from, to string, statuses ...string) ([]Order, error) {
	org, err := divisionOf(r, c)
	if err != nil {
		return nil, err
	}
	where := "WHERE o.service_date >= ? AND o.service_date <= ? AND o.status IN (" + core.Placeholders(len(statuses)) + ")"
	args := []any{from, to}
	for _, s := range statuses {
		args = append(args, s)
	}
	if org != nil {
		where += " AND o.organisation_id = ?"
		args = append(args, *org)
	}
	return listOrders(r.Context(), a.Read, where+" ORDER BY o.service_date, o.id", args...)
}
