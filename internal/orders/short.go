package orders

import (
	"context"
	"database/sql"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"time"

	"legkyi/internal/core"
)

// An order is placed once its contract can be signed (problems without Later). The hall and the cars may follow: until they
// are chosen, or the desk says that nothing more is needed (settle), the order is "short": what it lacks is listed on it, in
// «Потрібна дія» and in the daily digest. Its transport is booked as soon as the choice is complete; until then only a
// chosen hall is kept.

// blocking is what keeps an order from being placed.
func blocking(o Order) []Problem {
	var out []Problem
	for _, p := range problems(o) {
		if !p.Later {
			out = append(out, p)
		}
	}
	return out
}

// needNumber refuses a contract without a number, where the division's numbers are not given automatically.
func needNumber(ctx context.Context, tx *sql.Tx, o Order) ([]Problem, error) {
	if o.Details.ContractNo != "" {
		return nil, nil
	}
	_, _, auto, err := numbering(ctx, tx, o.OrgID)
	if err != nil || auto {
		return nil, err
	}
	return []Problem{{Field: "details.contract_no", Message: "Вкажіть № договору"}}, nil
}

// missing is what a placed order still lacks: its hall and cars.
func missing(o Order) []Problem {
	out := []Problem{}
	for _, p := range problems(o) {
		if p.Later {
			out = append(out, p)
		}
	}
	if o.Booking.Empty() {
		out = append(out, Problem{"booking", "Прощання й транспорт не обрано", true})
	}
	return out
}

// bookable reports whether transport can be asked for the order's hall and cars.
func bookable(o Order) bool {
	return !o.Booking.Empty() && o.Deceased != "" && len(bookingProblems(o.Booking)) == 0
}

// bookOrKeep books the transport of an order whose choice is complete; for a short one it keeps the chosen hall instead.
func (a *api) bookOrKeep(ctx context.Context, tx *sql.Tx, o Order, c *core.Caller, ip string, now time.Time) error {
	if bookable(o) {
		if err := a.Bookings.Confirm(ctx, tx, request(o, c, ip), now); err != nil {
			return bookingErr(err)
		}
		return setReserved(ctx, tx, o.ID, false, 0)
	}
	past := o.ServiceDate < now.In(a.zone()).Format("2006-01-02")
	if r := o.Booking.Ritual; r != nil && r.Start != "" && !past {
		return bookingErr(a.keepSlot(ctx, tx, o, c, ip, now))
	}
	if err := a.Bookings.Release(ctx, tx, o.Ref()); err != nil {
		return err
	}
	return setReserved(ctx, tx, o.ID, false, 0)
}

// booked reports whether transport holds a real booking of the order (a rejected one included), not only a hold.
func (a *api) booked(ctx context.Context, tx *sql.Tx, o Order) (bool, error) {
	if a.Bookings == nil {
		return false, nil
	}
	sts, err := a.Bookings.State(ctx, tx, []core.BookingRef{o.Ref()}, a.Now())
	st, ok := sts[o.Ref()]
	return ok && st.Status != "hold", err
}

// correctionProblems is what refuses a change of a placed order. What it lacked before (an order placed under older rules,
// a hall or car not chosen yet) may stay so, but it may not lose what it had, nor break a booking that transport holds.
func correctionProblems(o, n Order, booked bool) []Problem {
	lacked := map[string]bool{}
	for _, p := range problems(o) {
		lacked[p.Field] = true
	}
	var out []Problem
	for _, p := range problems(n) {
		switch {
		case strings.HasPrefix(p.Field, "items."): // a line without a price
		case p.Later && !booked:
			continue
		case !p.Later && lacked[p.Field]:
			continue
		}
		out = append(out, p)
	}
	return out
}

// onlyFills reports whether a change adds to the contract without touching anything already written in it: that is no
// correction and needs no reason. The hall, the cars and the desk's own notes are not part of what was signed.
func onlyFills(o, n Order) bool {
	if o.ServiceDate != n.ServiceDate || (o.Deceased != "" && o.Deceased != n.Deceased) || len(o.Items) != len(n.Items) {
		return false
	}
	for i, it := range o.Items {
		if x := n.Items[i]; x.ProductID != it.ProductID || x.Quantity != it.Quantity || x.UnitPriceCents != it.UnitPriceCents {
			return false
		}
	}
	was, now := reflect.ValueOf(o.Details), reflect.ValueOf(n.Details)
	for i := range was.NumField() {
		f := was.Field(i)
		empty := f.IsZero() || (f.Kind() == reflect.Slice && f.Len() == 0)
		if !empty && !reflect.DeepEqual(f.Interface(), now.Field(i).Interface()) {
			return false
		}
	}
	return true
}

func setShort(ctx context.Context, tx *sql.Tx, id int64, on bool) error {
	_, err := tx.ExecContext(ctx, "UPDATE orders SET short = ? WHERE id = ?", core.BoolInt(on), id)
	return err
}

// settle ends the reminders of a short order: the desk says that nothing more is needed. A chosen hall stays kept to the
// end of its day without transport of ours (a private provider comes with its own car); a chosen car must be booked or
// removed.
func (a *api) settle(w http.ResponseWriter, r *http.Request, c *core.Caller) error {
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
		if o.Status != Placed || !o.Short {
			return core.HTTPError{Status: 409, Detail: "У цьому замовленні вже нема про що нагадувати."}
		}
		booked, err := a.booked(r.Context(), tx, o)
		if err != nil {
			return err
		}
		if (o.Booking.Delivery != nil || o.Booking.Carriers != nil) && !booked {
			return core.HTTPError{Status: 409, Detail: "Доставку чи винос обрано, але не заброньовано: доповніть вибір або приберіть його."}
		}
		if err := setShort(r.Context(), tx, id, false); err != nil {
			return err
		}
		if err := addEvent(r.Context(), tx, id, a.Now(), c, "settled", "Більше нічого не потрібно", nil); err != nil {
			return err
		}
		return a.Audit(tx, ip, c, "знято нагадування замовлення", core.JoinNames("№"+strconv.FormatInt(id, 10), who(o)))
	})
	if err != nil {
		return err
	}
	return a.one(r.Context(), w, http.StatusOK, id, c, nil)
}

// How far ahead the daily digest looks: an unfinished order a week before the funeral, a slot booked ahead that nobody
// has turned into an order two days before it.
const (
	remindShortDays    = 7
	remindReservedDays = 2
)

// remindUnfinished is the module's daily reminder: one message a day per person of a division whose orders still lack
// something. It carries counts and the nearest date only, no names: it may show on a locked phone.
func remindUnfinished(ctx context.Context, tx *sql.Tx, now time.Time, n core.Notifier) error {
	day := func(d int) string { return now.AddDate(0, 0, d).Format("2006-01-02") }
	list, err := listOrders(ctx, tx, `WHERE o.service_date >= ? AND ((o.status = ? AND o.short = 1 AND o.service_date <= ?) OR
		(o.status = ? AND o.reserved = 1 AND o.hold_until > ? AND o.service_date <= ?)) ORDER BY o.service_date, o.id`,
		day(0), Placed, day(remindShortDays), Draft, now.Unix(), day(remindReservedDays))
	if err != nil {
		return err
	}
	type tally struct {
		short, reserved int
		first           string
	}
	byOrg, order := map[int64]*tally{}, []int64{}
	for _, o := range list {
		t := byOrg[o.OrgID]
		if t == nil {
			t = &tally{first: o.ServiceDate}
			byOrg[o.OrgID], order = t, append(order, o.OrgID)
		}
		if o.Status == Placed {
			t.short++
		} else {
			t.reserved++
		}
	}
	for _, org := range order {
		t := byOrg[org]
		ids, err := n.Recipients(org, Create)
		if err != nil {
			return err
		}
		first, _ := time.Parse("2006-01-02", t.first)
		var parts []string
		if t.short > 0 {
			parts = append(parts, "призначити зал чи транспорт у замовленнях: "+strconv.Itoa(t.short))
		}
		if t.reserved > 0 {
			parts = append(parts, "оформити попередніх броней: "+strconv.Itoa(t.reserved))
		}
		body := "Треба " + strings.Join(parts, ", ") + ". Найближчий обряд — " + first.Format("02.01.2006") + "."
		if err := n.Notify(ids, "orders.unfinished", "Є незавершені замовлення", body, "/admin/orders?tab=orders", "orders-unfinished:"+day(0)); err != nil {
			return err
		}
	}
	return nil
}
