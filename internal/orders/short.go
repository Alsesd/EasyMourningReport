package orders

import (
	"context"
	"database/sql"
	"net/http"
	"strconv"
	"strings"
	"time"

	"legkyi/internal/core"
)

// The short order: only the date, the cemetery and the goods and services are needed to place it. Everything else is
// listed as missing on the order, in «Потрібна дія» and in the daily digest until the desk fills it in or says that
// nothing more is needed (settle). Its transport is booked as soon as the choice is complete; until then only a chosen
// hall is kept.

// shortProblems is what refuses even a short order.
func shortProblems(o Order) []Problem {
	var out []Problem
	b := o.Booking
	burial := o.Details.CemeteryID != 0 || (b.Carriers != nil && b.Carriers.FinalKind != "" && b.Carriers.PlaceID != 0)
	if !burial && (b.Carriers == nil || b.Carriers.FinalKind != "cremation") {
		out = append(out, Problem{Field: "details.cemetery_id", Message: "Оберіть кладовище"})
	}
	if len(o.Items) == 0 {
		out = append(out, Problem{Field: "items", Message: "Додайте товари або послуги"})
	}
	for _, p := range problems(o) {
		if !p.Later {
			out = append(out, p)
		}
	}
	return out
}

// missing is what a short order still lacks.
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

// incomplete reports whether a placed order lacks something, be it still asked for (short) or waved off (settle).
func incomplete(o Order) bool {
	for _, p := range problems(o) {
		if p.Later {
			return true
		}
	}
	return o.Short
}

// correctionProblems is what refuses a change of a placed order. An incomplete order may stay so, but may not lose what
// it had, nor break a booking that transport already holds.
func correctionProblems(o, n Order, booked bool) []Problem {
	if !incomplete(o) {
		return problems(n)
	}
	out := shortProblems(n)
	for _, p := range problems(n) {
		switch {
		case !p.Later:
		case p.Field == "deceased" && !booked && o.Deceased == "":
		case p.Field == "details.customer" && o.Details.Customer == "":
		case p.Field != "deceased" && p.Field != "details.customer" && !booked:
		default:
			out = append(out, p)
		}
	}
	return out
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
			parts = append(parts, "доповнити замовлень: "+strconv.Itoa(t.short))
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
