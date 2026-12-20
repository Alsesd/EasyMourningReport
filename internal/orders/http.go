package orders

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"legkyi/internal/core"
)

type api struct{ core.Services }

// --- DTOs (field order is the JSON order) ------------------------------------------------------------------------

type itemDTO struct {
	Item
	SumCents          int64  `json:"sum_cents"`
	CatalogPriceCents *int64 `json:"catalog_price_cents"` // the catalogue's price now (nil: not in the catalogue any more)
	Due               string `json:"due"`                 // the effective ready-by time: its own, else the order's first booked time
	Overdue           bool   `json:"overdue"`
}

type placeDTO struct {
	PlaceID int64  `json:"place_id"`
	Name    string `json:"name"`
	Start   string `json:"start"`
	End     string `json:"end"`
}

type tripDTO struct {
	From     string `json:"from"`
	To       string `json:"to"`
	Start    string `json:"start"`
	End      string `json:"end"`
	CarID    int64  `json:"car_id"`
	Plate    string `json:"plate"`
	CarLabel string `json:"car_label"`
}

type transportDTO struct {
	Status      string    `json:"status"`
	StatusLabel string    `json:"status_label"`
	Ritual      *placeDTO `json:"ritual"`
	Delivery    *tripDTO  `json:"delivery"`
	Carriers    *tripDTO  `json:"carriers"`
	Changes     []string  `json:"changes"`
}

type orderDTO struct {
	ID               int64         `json:"id"`
	Status           string        `json:"status"`
	OrganisationID   int64         `json:"organisation_id"`
	OrganisationName string        `json:"organisation_name"`
	ServiceDate      string        `json:"service_date"`
	Deceased         string        `json:"deceased"`
	Notes            string        `json:"notes"`
	Military         bool          `json:"military"`
	Booking          Booking       `json:"booking"`
	Details          Details       `json:"details"`
	Items            []itemDTO     `json:"items"`
	GoodsSumCents    int64         `json:"goods_sum_cents"`
	ServicesSumCents int64         `json:"services_sum_cents"`
	SumCents         int64         `json:"sum_cents"`
	GoodsCount       int           `json:"goods_count"`
	PreparedCount    int           `json:"prepared_count"`
	FirstTime        string        `json:"first_time"` // the order's first booked time (pickup, else ritual, else carrying)
	Revision         int64         `json:"revision"`
	CreatedBy        string        `json:"created_by"`
	UpdatedBy        string        `json:"updated_by"`
	UpdatedAt        int64         `json:"updated_at"`
	PlacedAt         int64         `json:"placed_at"`
	HoldUntil        *int64        `json:"hold_until"`
	Stale            bool          `json:"stale"`
	Problems         []Problem     `json:"problems"`
	Transport        *transportDTO `json:"transport"`
	History          []Event       `json:"history,omitempty"`
	HoldDropped      bool          `json:"hold_dropped,omitempty"`
	Mine             bool          `json:"mine"`
}

// --- helpers -----------------------------------------------------------------------------------------------------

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

// firstTime is the order's first booked time: transport's live booking when there is one, else the desk's choice.
func firstTime(o Order, st *core.BookingState) string {
	if st != nil && st.Status != "hold" {
		switch {
		case st.Delivery != nil && st.Delivery.Start != "":
			return st.Delivery.Start
		case st.Ritual != nil:
			return st.Ritual.Start
		case st.Carriers != nil:
			return st.Carriers.Start
		}
	}
	b := o.Booking
	switch {
	case b.Delivery != nil && b.Delivery.Time != "":
		return b.Delivery.Time
	case b.Ritual != nil && b.Ritual.Start != "":
		return b.Ritual.Start
	case b.Carriers != nil:
		return b.Carriers.Time
	}
	return ""
}

func (a *api) dto(o Order, st *core.BookingState, catalog map[int64]core.CatalogProduct, c *core.Caller) orderDTO {
	now := a.Now()
	goods, services, total := o.Sums()
	d := orderDTO{ID: o.ID, Status: o.Status, OrganisationID: o.OrgID, OrganisationName: o.OrgName, ServiceDate: o.ServiceDate,
		Deceased: o.Deceased, Notes: o.Notes, Military: o.Military, Booking: o.Booking, Details: o.Details, Items: []itemDTO{},
		GoodsSumCents: goods, ServicesSumCents: services, SumCents: total, Revision: o.Revision, CreatedBy: o.CreatedByName,
		UpdatedBy: o.UpdatedByName, UpdatedAt: o.UpdatedAt, PlacedAt: o.PlacedAt, Problems: []Problem{},
		Mine: c != nil && c.Org != nil && c.Org.ID == o.OrgID}
	d.FirstTime = firstTime(o, st)
	if o.Status == Draft {
		d.Problems = problems(o)
		d.Stale = now.Sub(time.Unix(o.UpdatedAt, 0)) > 7*24*time.Hour
		if o.HoldUntil > now.Unix() {
			u := o.HoldUntil
			d.HoldUntil = &u
		}
	}
	for _, it := range o.Items {
		x := itemDTO{Item: it, SumCents: it.Sum(), Due: it.ReadyBy}
		if p, ok := catalog[it.ProductID]; ok {
			x.CatalogPriceCents = p.PriceCents
		}
		if it.Kind != core.ProductService {
			d.GoodsCount++
			if it.PreparedAt != 0 {
				d.PreparedCount++
			}
			if x.Due == "" {
				x.Due = d.FirstTime
			}
			if o.Status == Placed && it.PreparedAt == 0 && x.Due != "" {
				if at, err := time.ParseInLocation("2006-01-02 15:04", o.ServiceDate+" "+x.Due, a.zone()); err == nil && now.After(at) {
					x.Overdue = true
				}
			}
		} else {
			x.Due = ""
		}
		d.Items = append(d.Items, x)
	}
	if st != nil && st.Status != "hold" {
		t := &transportDTO{Status: st.Status, StatusLabel: st.StatusLabel, Changes: st.Changes}
		if t.Changes == nil {
			t.Changes = []string{}
		}
		if r := st.Ritual; r != nil {
			t.Ritual = &placeDTO{r.PlaceID, r.Name, r.Start, r.End}
		}
		trip := func(x *core.StateTrip) *tripDTO {
			if x == nil {
				return nil
			}
			return &tripDTO{x.From, x.To, x.Start, x.End, x.CarID, x.Plate, x.CarLabel}
		}
		t.Delivery, t.Carriers = trip(st.Delivery), trip(st.Carriers)
		d.Transport = t
	}
	return d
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
	for _, k := range []string{"revision", "service_date", "deceased", "notes", "military", "booking", "details", "items", "reason", "client_key"} {
		if body.Has(k) {
			raw[k] = body.Raw(k)
		}
	}
	b, _ := jsonMarshal(raw)
	if err := jsonUnmarshal(b, &in); err != nil {
		return in, core.FormError{Message: "Неправильний формат замовлення: " + err.Error()}
	}
	return in, nil
}

func (a *api) hhmm(unix int64) string { return time.Unix(unix, 0).In(a.zone()).Format("15:04") }

// --- drafts ------------------------------------------------------------------------------------------------------

func (a *api) listDrafts(w http.ResponseWriter, r *http.Request, c *core.Caller) error {
	list, err := listOrders(r.Context(), a.Read, "WHERE o.organisation_id = ? AND o.status = ? ORDER BY o.updated_at DESC", c.Org.ID, Draft)
	if err != nil {
		return err
	}
	cat, err := a.catalog(r.Context())
	if err != nil {
		return err
	}
	out := make([]orderDTO, 0, len(list))
	for _, o := range list {
		out = append(out, a.dto(o, nil, cat, c))
	}
	core.WriteJSON(w, http.StatusOK, map[string]any{"items": out})
	return nil
}

var clientKeyRE = regexp.MustCompile(`^[A-Za-z0-9_-]{8,64}$`)

func (a *api) createDraft(w http.ResponseWriter, r *http.Request, c *core.Caller) error {
	in, err := readInput(r)
	if err != nil {
		return err
	}
	key := strings.TrimSpace(in.ClientKey)
	if key != "" && !clientKeyRE.MatchString(key) {
		return core.ValidationError{Errs: []core.FieldError{{Loc: []any{"body", "client_key"}, Msg: "Неправильний ключ чернетки", Type: "value_error"}}}
	}
	if strings.TrimSpace(in.ServiceDate) == "" {
		in.ServiceDate = a.Now().In(a.zone()).Format("2006-01-02")
	}
	cat, err := a.catalog(r.Context())
	if err != nil {
		return err
	}
	ip := a.ClientIP(r)
	var id int64
	status := http.StatusCreated
	err = a.Write(r.Context(), func(tx *sql.Tx) error {
		now := a.Now()
		if key != "" {
			// A retried create: the draft this device already made answers it. While nobody has saved the draft since it
			// was made (revision 1), the retry's content is saved over it, so the server holds what the device sent last.
			err := tx.QueryRowContext(r.Context(), "SELECT id FROM orders WHERE organisation_id = ? AND created_by_id = ? AND client_key = ?",
				c.Org.ID, c.ID, key).Scan(&id)
			if err == nil {
				status = http.StatusOK
				o, err := loadOrder(r.Context(), tx, id)
				if err != nil || o.Status != Draft || o.Revision != 1 {
					return err
				}
				n, err := apply(o, in, cat)
				if err != nil {
					return err
				}
				if err := a.checkCemetery(r.Context(), tx, &n, o); err != nil {
					return err
				}
				return saveOrder(r.Context(), tx, &n, c.DisplayName(), now)
			} else if !errors.Is(err, sql.ErrNoRows) {
				return err
			}
		}
		res, err := tx.ExecContext(r.Context(), `INSERT INTO orders (organisation_id, status, service_date, created_by_id, created_by_name,
			updated_by_name, created_at, updated_at, client_key) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, c.Org.ID, Draft, in.ServiceDate, c.ID, c.DisplayName(),
			c.DisplayName(), now.Unix(), now.Unix(), key)
		if err != nil {
			return err
		}
		id, _ = res.LastInsertId()
		o := Order{ID: id, OrgID: c.Org.ID, Status: Draft}
		n, err := apply(o, in, cat)
		if err != nil {
			return err
		}
		if err := a.checkCemetery(r.Context(), tx, &n, o); err != nil {
			return err
		}
		if err := saveOrder(r.Context(), tx, &n, c.DisplayName(), now); err != nil {
			return err
		}
		if err := addEvent(r.Context(), tx, id, now, c, "created", "", nil); err != nil {
			return err
		}
		return a.Audit(tx, ip, c, "створено чернетку замовлення", "№"+strconv.FormatInt(id, 10))
	})
	if err != nil {
		return err
	}
	return a.one(r.Context(), w, status, id, c, nil)
}

func (a *api) saveDraft(w http.ResponseWriter, r *http.Request, c *core.Caller) error {
	pm := core.Query(r)
	id := pm.PathInt("oid")
	if err := pm.Err(); err != nil {
		return err
	}
	in, err := readInput(r)
	if err != nil {
		return err
	}
	cat, err := a.catalog(r.Context())
	if err != nil {
		return err
	}
	dropped := false
	err = a.Write(r.Context(), func(tx *sql.Tx) error {
		o, err := writable(r.Context(), tx, c, id)
		if err != nil {
			return err
		}
		if o.Status != Draft {
			return errNotDraft
		}
		if err := checkRevision(o, in.Revision, a.zone()); err != nil {
			return err
		}
		n, err := apply(o, in, cat)
		if err != nil {
			return err
		}
		if err := a.checkCemetery(r.Context(), tx, &n, o); err != nil {
			return err
		}
		now := a.Now()
		bookingChanged := !sameBooking(o.Booking, n.Booking) || o.ServiceDate != n.ServiceDate
		if bookingChanged && o.HoldUntil > now.Unix() && a.Bookings != nil {
			if err := a.Bookings.Release(r.Context(), tx, o.Ref()); err != nil {
				return err
			}
			if _, err := tx.ExecContext(r.Context(), "UPDATE orders SET hold_until = 0 WHERE id = ?", id); err != nil {
				return err
			}
			if err := addEvent(r.Context(), tx, id, now, c, "hold_released", "Вибір змінено — бронь знято", nil); err != nil {
				return err
			}
			dropped = true
		}
		return saveOrder(r.Context(), tx, &n, c.DisplayName(), now)
	})
	if err != nil {
		return err
	}
	return a.one(r.Context(), w, http.StatusOK, id, c, func(d *orderDTO) { d.HoldDropped = dropped })
}

func (a *api) hold(w http.ResponseWriter, r *http.Request, c *core.Caller) error {
	pm := core.Query(r)
	id := pm.PathInt("oid")
	if err := pm.Err(); err != nil {
		return err
	}
	if a.Bookings == nil {
		return errNoBook
	}
	ip := a.ClientIP(r)
	err := a.Write(r.Context(), func(tx *sql.Tx) error {
		o, err := writable(r.Context(), tx, c, id)
		if err != nil {
			return err
		}
		if o.Status != Draft {
			return errNotDraft
		}
		now := a.Now()
		until, err := a.Bookings.Hold(r.Context(), tx, request(o, c, ip), now)
		if err != nil {
			return bookingErr(err)
		}
		if _, err := tx.ExecContext(r.Context(), "UPDATE orders SET hold_until = ? WHERE id = ?", until.Unix(), id); err != nil {
			return err
		}
		note := "до " + a.hhmm(until.Unix())
		if o.HoldUntil > now.Unix() {
			note = "продовжено " + note
		}
		return addEvent(r.Context(), tx, id, now, c, "hold", note, nil)
	})
	if err != nil {
		return err
	}
	return a.one(r.Context(), w, http.StatusOK, id, c, nil)
}

func (a *api) release(w http.ResponseWriter, r *http.Request, c *core.Caller) error {
	pm := core.Query(r)
	id := pm.PathInt("oid")
	if err := pm.Err(); err != nil {
		return err
	}
	err := a.Write(r.Context(), func(tx *sql.Tx) error {
		o, err := writable(r.Context(), tx, c, id)
		if err != nil {
			return err
		}
		if o.Status != Draft {
			return errNotDraft
		}
		if a.Bookings != nil {
			if err := a.Bookings.Release(r.Context(), tx, o.Ref()); err != nil {
				return err
			}
		}
		if o.HoldUntil == 0 {
			return nil
		}
		if _, err := tx.ExecContext(r.Context(), "UPDATE orders SET hold_until = 0 WHERE id = ?", id); err != nil {
			return err
		}
		return addEvent(r.Context(), tx, id, a.Now(), c, "hold_released", "Бронь знято", nil)
	})
	if err != nil {
		return err
	}
	return a.one(r.Context(), w, http.StatusOK, id, c, nil)
}

func problemsError(ps []Problem) error {
	errs := make([]core.FieldError, 0, len(ps))
	for _, p := range ps {
		loc := []any{"body"}
		for _, part := range strings.Split(p.Field, ".") {
			if n, err := strconv.Atoi(part); err == nil {
				loc = append(loc, n)
			} else {
				loc = append(loc, part)
			}
		}
		errs = append(errs, core.FieldError{Loc: loc, Msg: p.Message, Type: "value_error"})
	}
	return core.ValidationError{Errs: errs}
}

func (a *api) complete(w http.ResponseWriter, r *http.Request, c *core.Caller) error {
	pm := core.Query(r)
	id := pm.PathInt("oid")
	if err := pm.Err(); err != nil {
		return err
	}
	in, err := readInput(r)
	if err != nil {
		return err
	}
	ip := a.ClientIP(r)
	err = a.Write(r.Context(), func(tx *sql.Tx) error {
		o, err := writable(r.Context(), tx, c, id)
		if err != nil {
			return err
		}
		if o.Status != Draft {
			return errNotDraft
		}
		if err := checkRevision(o, in.Revision, a.zone()); err != nil {
			return err
		}
		if ps := problems(o); len(ps) > 0 {
			return problemsError(ps)
		}
		now := a.Now()
		if !o.Booking.Empty() {
			if a.Bookings == nil {
				return errNoBook
			}
			if err := a.Bookings.Confirm(r.Context(), tx, request(o, c, ip), now); err != nil {
				return bookingErr(err)
			}
		}
		if _, err := tx.ExecContext(r.Context(), `UPDATE orders SET status = ?, placed_at = ?, hold_until = 0, revision = revision + 1,
			updated_by_name = ?, updated_at = ? WHERE id = ?`, Placed, now.Unix(), c.DisplayName(), now.Unix(), id); err != nil {
			return err
		}
		_, _, total := o.Sums()
		if err := addEvent(r.Context(), tx, id, now, c, "placed", Money(total), nil); err != nil {
			return err
		}
		return a.Audit(tx, ip, c, "оформлено замовлення", core.JoinNames("№"+strconv.FormatInt(id, 10), o.Deceased, o.ServiceDate, Money(total)))
	})
	if err != nil {
		return err
	}
	return a.one(r.Context(), w, http.StatusOK, id, c, nil)
}

func (a *api) deleteDraft(w http.ResponseWriter, r *http.Request, c *core.Caller) error {
	pm := core.Query(r)
	id := pm.PathInt("oid")
	if err := pm.Err(); err != nil {
		return err
	}
	ip := a.ClientIP(r)
	err := a.Write(r.Context(), func(tx *sql.Tx) error {
		o, err := writable(r.Context(), tx, c, id)
		if err != nil {
			return err
		}
		if o.Status != Draft {
			return core.HTTPError{Status: 409, Detail: "Оформлене замовлення не видаляють: його можна скасувати через «Коригування»."}
		}
		if a.Bookings != nil {
			if err := a.Bookings.Release(r.Context(), tx, o.Ref()); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(r.Context(), "DELETE FROM orders WHERE id = ?", id); err != nil {
			return err
		}
		return a.Audit(tx, ip, c, "видалено чернетку замовлення", core.JoinNames("№"+strconv.FormatInt(id, 10), o.Deceased))
	})
	if err != nil {
		return err
	}
	core.WriteJSON(w, http.StatusOK, map[string]string{"message": "Чернетку видалено."})
	return nil
}

// --- placed orders -----------------------------------------------------------------------------------------------

func (a *api) getOrder(w http.ResponseWriter, r *http.Request, c *core.Caller) error {
	pm := core.Query(r)
	id := pm.PathInt("oid")
	if err := pm.Err(); err != nil {
		return err
	}
	o, err := loadOrder(r.Context(), a.Read, id)
	if errors.Is(err, errNotFound) || (err == nil && !canSee(c, o)) {
		return err404
	}
	if err != nil {
		return err
	}
	return a.one(r.Context(), w, http.StatusOK, id, c, nil)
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
	if !validDate(from) {
		return "", "", core.HTTPError{Status: 400, Detail: "Дата має мати вигляд 2026-10-31"}
	}
	start, _ := time.Parse("2006-01-02", from)
	return from, start.AddDate(0, 0, int(days)-1).Format("2006-01-02"), nil
}

// scoped lists the placed orders the caller may see in [from, to] (view_all: all divisions, or ?organisation_id=).
func (a *api) scoped(r *http.Request, c *core.Caller, from, to string, statuses ...string) ([]Order, error) {
	where := "WHERE o.service_date >= ? AND o.service_date <= ? AND o.status IN (" + strings.TrimSuffix(strings.Repeat("?, ", len(statuses)), ", ") + ")"
	args := []any{from, to}
	for _, s := range statuses {
		args = append(args, s)
	}
	pm := core.Query(r)
	org := pm.OptInt("organisation_id")
	if err := pm.Err(); err != nil {
		return nil, err
	}
	switch {
	case !c.Can(ViewAll):
		if c.Org == nil {
			return nil, core.HTTPError{Status: 403, Detail: "Недостатньо прав для цієї дії."}
		}
		where += " AND o.organisation_id = ?"
		args = append(args, c.Org.ID)
	case org != nil:
		where += " AND o.organisation_id = ?"
		args = append(args, *org)
	}
	return listOrders(r.Context(), a.Read, where+" ORDER BY o.service_date, o.id", args...)
}

func (a *api) listPlaced(w http.ResponseWriter, r *http.Request, c *core.Caller) error {
	pm := core.Query(r)
	from, to, err := a.rangeOf(pm)
	if err != nil {
		return err
	}
	statuses := []string{Placed}
	if pm.String("status") == "all" {
		statuses = append(statuses, Cancelled)
	}
	list, err := a.scoped(r, c, from, to, statuses...)
	if err != nil {
		return err
	}
	out, err := a.dtos(r.Context(), list, c)
	if err != nil {
		return err
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].ServiceDate != out[j].ServiceDate {
			return out[i].ServiceDate < out[j].ServiceDate
		}
		return out[i].FirstTime < out[j].FirstTime
	})
	core.WriteJSON(w, http.StatusOK, map[string]any{"from": from, "to": to, "items": out})
	return nil
}

func (a *api) dtos(ctx context.Context, list []Order, c *core.Caller) ([]orderDTO, error) {
	cat, err := a.catalog(ctx)
	if err != nil {
		return nil, err
	}
	sts, err := a.states(ctx, list)
	if err != nil {
		return nil, err
	}
	out := make([]orderDTO, 0, len(list))
	for _, o := range list {
		var st *core.BookingState
		if s, ok := sts[o.Ref()]; ok {
			st = &s
		}
		out = append(out, a.dto(o, st, cat, c))
	}
	return out, nil
}

// correction («Коригування»): a placed order changes in one step with a reason; the transport booking is amended
// with the normal checks (confirmed when the order had none, cancelled when every part is removed).
func (a *api) correct(w http.ResponseWriter, r *http.Request, c *core.Caller) error {
	pm := core.Query(r)
	id := pm.PathInt("oid")
	if err := pm.Err(); err != nil {
		return err
	}
	in, err := readInput(r)
	if err != nil {
		return err
	}
	reason := strings.TrimSpace(in.Reason)
	if n := utf8.RuneCountInString(reason); n < 3 || n > 500 {
		return core.ValidationError{Errs: []core.FieldError{{Loc: []any{"body", "reason"}, Msg: "Причина коригування — від 3 до 500 символів", Type: "value_error"}}}
	}
	cat, err := a.catalog(r.Context())
	if err != nil {
		return err
	}
	ip := a.ClientIP(r)
	err = a.Write(r.Context(), func(tx *sql.Tx) error {
		o, err := writable(r.Context(), tx, c, id)
		if err != nil {
			return err
		}
		if o.Status != Placed {
			return core.HTTPError{Status: 409, Detail: "Коригувати можна лише оформлене замовлення."}
		}
		if err := checkRevision(o, in.Revision, a.zone()); err != nil {
			return err
		}
		n, err := apply(o, in, cat)
		if err != nil {
			return err
		}
		if err := a.checkCemetery(r.Context(), tx, &n, o); err != nil {
			return err
		}
		if ps := problems(n); len(ps) > 0 {
			return problemsError(ps)
		}
		now := a.Now()
		lines := diffLines(o, n)
		switch {
		case o.Booking.Empty() && n.Booking.Empty():
		case !transportChanged(o, n):
			// Goods, services or contract fields only: transport is not asked, so a dispatcher's later changes
			// (another car, a moved time) stay as they are, and an order already on the road can still be corrected.
		case a.Bookings == nil:
			return errNoBook
		case o.Booking.Empty():
			if err := a.Bookings.Confirm(r.Context(), tx, request(n, c, ip), now); err != nil {
				return bookingErr(err)
			}
			lines = append(lines, "Заброньовано транспорт")
		case n.Booking.Empty():
			if err := a.Bookings.Cancel(r.Context(), tx, o.Ref(), reason, c, ip, now); err != nil {
				return bookingErr(err)
			}
			lines = append(lines, "Транспорт скасовано")
		default:
			tl, err := a.Bookings.Amend(r.Context(), tx, request(n, c, ip), reason, now)
			if err != nil {
				return bookingErr(err)
			}
			lines = append(lines, tl...)
		}
		if len(lines) == 0 {
			return core.FormError{Message: "Нічого не змінено"}
		}
		if err := saveOrder(r.Context(), tx, &n, c.DisplayName(), now); err != nil {
			return err
		}
		if err := addEvent(r.Context(), tx, id, now, c, "correction", reason, lines); err != nil {
			return err
		}
		return a.Audit(tx, ip, c, "скориговано замовлення", core.JoinNames("№"+strconv.FormatInt(id, 10), n.Deceased, reason))
	})
	if err != nil {
		return err
	}
	return a.one(r.Context(), w, http.StatusOK, id, c, nil)
}

// transportChanged reports whether a correction changes anything the transport booking carries (see request).
func transportChanged(old, n Order) bool {
	return !sameBooking(old.Booking, n.Booking) || old.ServiceDate != n.ServiceDate || old.Deceased != n.Deceased ||
		old.Notes != n.Notes || old.Military != n.Military
}

// payment records the payment of a placed order (the «Оплата» fields only: how it was paid, the cheque number and
// date). It is for the cashier (orders.payment) and for the desk, in any status of the transport booking: it touches
// neither the booking, nor the goods, nor the other contract fields, and it is written to the history and the audit log.
func (a *api) payment(w http.ResponseWriter, r *http.Request, c *core.Caller) error {
	pm := core.Query(r)
	id := pm.PathInt("oid")
	if err := pm.Err(); err != nil {
		return err
	}
	body, err := core.ReadBody(r)
	if err != nil {
		return err
	}
	pay := body.OptString("payment", "", 20)
	no := strings.TrimSpace(body.OptString("receipt_no", "", 50))
	date := strings.TrimSpace(body.OptString("receipt_date", "", 10))
	if err := body.Err(); err != nil {
		return err
	}
	var errs fieldErrs
	if pay != "" && pay != "cash" && pay != "cashless" {
		errs.add("Готівкою або безготівково", "payment")
	}
	if date != "" && !validDate(date) {
		errs.add("Дата має мати вигляд 2026-10-31", "receipt_date")
	}
	if len(errs) > 0 {
		return core.ValidationError{Errs: errs}
	}
	ip := a.ClientIP(r)
	err = a.Write(r.Context(), func(tx *sql.Tx) error {
		o, err := loadOrder(r.Context(), tx, id)
		if errors.Is(err, errNotFound) || (err == nil && (c.Org == nil || c.Org.ID != o.OrgID)) {
			return err404
		}
		if err != nil {
			return err
		}
		if o.Status != Placed {
			return core.HTTPError{Status: 409, Detail: "Оплату можна внести лише в оформлене замовлення."}
		}
		n := o
		n.Details.Payment, n.Details.ReceiptNo, n.Details.ReceiptDate = pay, no, date
		var lines []string
		for _, l := range detailDiff(o.Details, n.Details) {
			if strings.HasPrefix(l, "Оплата") {
				lines = append(lines, l)
			}
		}
		if len(lines) == 0 {
			return core.FormError{Message: "Нічого не змінено"}
		}
		now := a.Now()
		if err := saveOrder(r.Context(), tx, &n, c.DisplayName(), now); err != nil {
			return err
		}
		if err := addEvent(r.Context(), tx, id, now, c, "payment", "", lines); err != nil {
			return err
		}
		return a.Audit(tx, ip, c, "внесено оплату замовлення", core.JoinNames("№"+strconv.FormatInt(id, 10), o.Deceased, joinNonEmpty(payLabel(pay), no)))
	})
	if err != nil {
		return err
	}
	return a.one(r.Context(), w, http.StatusOK, id, c, nil)
}

func (a *api) cancel(w http.ResponseWriter, r *http.Request, c *core.Caller) error {
	pm := core.Query(r)
	id := pm.PathInt("oid")
	if err := pm.Err(); err != nil {
		return err
	}
	in, err := readInput(r)
	if err != nil {
		return err
	}
	reason := strings.TrimSpace(in.Reason)
	if n := utf8.RuneCountInString(reason); n < 3 || n > 500 {
		return core.ValidationError{Errs: []core.FieldError{{Loc: []any{"body", "reason"}, Msg: "Причина скасування — від 3 до 500 символів", Type: "value_error"}}}
	}
	ip := a.ClientIP(r)
	err = a.Write(r.Context(), func(tx *sql.Tx) error {
		o, err := writable(r.Context(), tx, c, id)
		if err != nil {
			return err
		}
		if o.Status != Placed {
			return core.HTTPError{Status: 409, Detail: "Скасувати можна лише оформлене замовлення."}
		}
		now := a.Now()
		if !o.Booking.Empty() && a.Bookings != nil {
			if err := a.Bookings.Cancel(r.Context(), tx, o.Ref(), reason, c, ip, now); err != nil {
				return bookingErr(err)
			}
		}
		if _, err := tx.ExecContext(r.Context(), "UPDATE orders SET status = ?, revision = revision + 1, updated_by_name = ?, updated_at = ? WHERE id = ?",
			Cancelled, c.DisplayName(), now.Unix(), id); err != nil {
			return err
		}
		if err := addEvent(r.Context(), tx, id, now, c, "cancelled", reason, nil); err != nil {
			return err
		}
		return a.Audit(tx, ip, c, "скасовано замовлення", core.JoinNames("№"+strconv.FormatInt(id, 10), o.Deceased, reason))
	})
	if err != nil {
		return err
	}
	return a.one(r.Context(), w, http.StatusOK, id, c, nil)
}

// --- preparation -------------------------------------------------------------------------------------------------

func (a *api) setPrepared(w http.ResponseWriter, r *http.Request, c *core.Caller) error {
	pm := core.Query(r)
	id, itemID := pm.PathInt("oid"), pm.PathInt("iid")
	if err := pm.Err(); err != nil {
		return err
	}
	body, err := core.ReadBody(r)
	if err != nil {
		return err
	}
	prepared := body.Bool("prepared")
	if err := body.Err(); err != nil {
		return err
	}
	err = a.Write(r.Context(), func(tx *sql.Tx) error {
		o, err := loadOrder(r.Context(), tx, id)
		if errors.Is(err, errNotFound) || (err == nil && (c.Org == nil || c.Org.ID != o.OrgID)) {
			return err404
		}
		if err != nil {
			return err
		}
		if o.Status != Placed {
			return core.HTTPError{Status: 409, Detail: "Готувати можна лише оформлене замовлення."}
		}
		var it *Item
		for i := range o.Items {
			if o.Items[i].ID == itemID {
				it = &o.Items[i]
			}
		}
		if it == nil || it.Kind == core.ProductService {
			return core.HTTPError{Status: 404, Detail: "Такого товару в замовленні немає."}
		}
		if (it.PreparedAt != 0) == prepared {
			return nil
		}
		now := a.Now()
		at, by, kind, line := now.Unix(), c.DisplayName(), "prepared", "Підготовлено: "
		if !prepared {
			at, by, kind, line = 0, "", "unprepared", "Знято позначку: "
		}
		if _, err := tx.ExecContext(r.Context(), "UPDATE order_items SET prepared_at = ?, prepared_by_name = ? WHERE id = ?", at, by, itemID); err != nil {
			return err
		}
		return addEvent(r.Context(), tx, id, now, c, kind, "", []string{line + it.Name + " ×" + strconv.FormatInt(it.Quantity, 10)})
	})
	if err != nil {
		return err
	}
	return a.one(r.Context(), w, http.StatusOK, id, c, nil)
}

func (a *api) preparation(w http.ResponseWriter, r *http.Request, c *core.Caller) error {
	pm := core.Query(r)
	from, to, err := a.rangeOf(pm)
	if err != nil {
		return err
	}
	onlyUnready := pm.String("unready") == "1"
	list, err := a.scoped(r, c, from, to, Placed)
	if err != nil {
		return err
	}
	all, err := a.dtos(r.Context(), list, c)
	if err != nil {
		return err
	}
	out := []orderDTO{}
	for _, d := range all {
		if d.GoodsCount == 0 || (onlyUnready && d.PreparedCount == d.GoodsCount) {
			continue
		}
		out = append(out, d)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].ServiceDate != out[j].ServiceDate {
			return out[i].ServiceDate < out[j].ServiceDate
		}
		return out[i].FirstTime < out[j].FirstTime
	})
	core.WriteJSON(w, http.StatusOK, map[string]any{"from": from, "to": to, "items": out})
	return nil
}

// --- rituals scheme ----------------------------------------------------------------------------------------------

type ritualDTO struct {
	OrderID      int64    `json:"order_id"`
	Date         string   `json:"date"`
	Start        string   `json:"start"`
	End          string   `json:"end"`
	PlaceID      int64    `json:"place_id"`
	Place        string   `json:"place"`
	Deceased     string   `json:"deceased"`
	Organisation string   `json:"organisation"`
	Status       string   `json:"status"`
	StatusLabel  string   `json:"status_label"`
	Route        []string `json:"route"`
	Cars         []string `json:"cars"`
	SumCents     int64    `json:"sum_cents"`
	ItemsCount   int      `json:"items_count"`
	Prepared     string   `json:"prepared"`
	Mine         bool     `json:"mine"`
	Hidden       bool     `json:"hidden"` // another division's ritual in a shared hall: time and place only
}

func (a *api) rituals(w http.ResponseWriter, r *http.Request, c *core.Caller) error {
	pm := core.Query(r)
	from, to, err := a.rangeOf(pm)
	if err != nil {
		return err
	}
	mine, err := a.scoped(r, c, from, to, Placed)
	if err != nil {
		return err
	}
	all, err := listOrders(r.Context(), a.Read, "WHERE o.service_date >= ? AND o.service_date <= ? AND o.status = ? ORDER BY o.id", from, to, Placed)
	if err != nil {
		return err
	}
	visible := map[int64]bool{}
	for _, o := range mine {
		visible[o.ID] = true
	}
	sts, err := a.states(r.Context(), all)
	if err != nil {
		return err
	}
	out := []ritualDTO{}
	for _, o := range all {
		st, ok := sts[o.Ref()]
		if !ok || st.Ritual == nil {
			continue
		}
		d := ritualDTO{OrderID: o.ID, Date: o.ServiceDate, Start: st.Ritual.Start, End: st.Ritual.End, PlaceID: st.Ritual.PlaceID, Place: st.Ritual.Name,
			Status: st.Status, StatusLabel: st.StatusLabel, Route: []string{}, Cars: []string{}, Mine: c.Org != nil && c.Org.ID == o.OrgID}
		if !visible[o.ID] {
			d.OrderID, d.Hidden, d.Status, d.StatusLabel = 0, true, "", ""
			out = append(out, d)
			continue
		}
		d.Deceased, d.Organisation = o.Deceased, o.OrgName
		if st.Delivery != nil && st.Delivery.From != "" {
			d.Route = append(d.Route, st.Delivery.From)
		}
		d.Route = append(d.Route, st.Ritual.Name)
		if st.Carriers != nil && st.Carriers.To != "" {
			d.Route = append(d.Route, st.Carriers.To)
		}
		for _, t := range []*core.StateTrip{st.Delivery, st.Carriers} {
			if t == nil || t.Plate == "" {
				continue
			}
			s := t.Plate + " " + t.Start + "–" + t.End
			if len(d.Cars) == 0 || d.Cars[len(d.Cars)-1] != s {
				d.Cars = append(d.Cars, s)
			}
		}
		_, _, d.SumCents = o.Sums()
		d.ItemsCount = len(o.Items)
		goods, ready := 0, 0
		for _, it := range o.Items {
			if it.Kind != core.ProductService {
				goods++
				if it.PreparedAt != 0 {
					ready++
				}
			}
		}
		if goods > 0 {
			d.Prepared = strconv.Itoa(ready) + "/" + strconv.Itoa(goods)
		}
		out = append(out, d)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Date != out[j].Date {
			return out[i].Date < out[j].Date
		}
		return out[i].Start < out[j].Start
	})
	core.WriteJSON(w, http.StatusOK, map[string]any{"from": from, "to": to, "items": out})
	return nil
}

// --- availability ------------------------------------------------------------------------------------------------

type busyDTO struct {
	Start string `json:"start"`
	End   string `json:"end"`
	Hold  bool   `json:"hold"`
	Mine  bool   `json:"mine"`
	Label string `json:"label"`
}

type placeSlotsDTO struct {
	ID         int64     `json:"id"`
	Kind       string    `json:"kind"`
	Name       string    `json:"name"`
	Address    string    `json:"address"`
	Busy       []busyDTO `json:"busy"`
	FreeStarts []string  `json:"free_starts"`
}

type carSlotsDTO struct {
	ID    int64     `json:"id"`
	Plate string    `json:"plate"`
	Label string    `json:"label"`
	Busy  []busyDTO `json:"busy"`
}

func busyList(in []core.BusySpan) []busyDTO {
	out := make([]busyDTO, 0, len(in))
	for _, b := range in {
		out = append(out, busyDTO{b.Start, b.End, b.Hold, b.Mine, b.Label})
	}
	return out
}

func (a *api) availability(w http.ResponseWriter, r *http.Request, c *core.Caller) error {
	if a.Bookings == nil {
		return errNoBook
	}
	pm := core.Query(r)
	date := pm.String("date")
	order := pm.OptInt("order")
	if err := pm.Err(); err != nil {
		return err
	}
	if !validDate(date) {
		return core.HTTPError{Status: 400, Detail: "Дата має мати вигляд 2026-10-31"}
	}
	var ref core.BookingRef
	if order != nil {
		ref = Order{ID: *order}.Ref()
	}
	av, err := a.Bookings.Availability(r.Context(), a.Read, date, ref, c.Org.ID, a.Now())
	if err != nil {
		return err
	}
	places := make([]placeSlotsDTO, 0, len(av.Places))
	for _, p := range av.Places {
		places = append(places, placeSlotsDTO{p.ID, p.Kind, p.Name, p.Address, busyList(p.Busy), p.FreeStarts})
	}
	cars := make([]carSlotsDTO, 0, len(av.Cars))
	for _, cs := range av.Cars {
		cars = append(cars, carSlotsDTO{cs.ID, cs.Plate, cs.Label, busyList(cs.Busy)})
	}
	core.WriteJSON(w, http.StatusOK, map[string]any{"date": av.Date, "step_minutes": av.StepMinutes, "ritual_minutes": av.RitualMinutes,
		"trip_minutes": av.TripMinutes, "places": places, "cars": cars})
	return nil
}
