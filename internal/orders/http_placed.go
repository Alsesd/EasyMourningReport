package orders

import (
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"legkyi/internal/core"
)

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

func (a *api) listPlaced(w http.ResponseWriter, r *http.Request, c *core.Caller) error {
	pm := core.Query(r)
	from, to, err := a.rangeOf(pm)
	if err != nil {
		return err
	}
	action := pm.String("status") == "action"
	if action { // whatever the week shown: a refused booking or an unfinished order next month needs the desk today
		today := a.Now().In(a.zone())
		from, to = today.Format("2006-01-02"), today.AddDate(1, 0, 0).Format("2006-01-02")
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
	if action {
		out = slices.DeleteFunc(out, func(d orderDTO) bool { return !d.Short && (d.Transport == nil || !d.Transport.NeedsAction) })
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
		if n := utf8.RuneCountInString(reason); reason != "" && (n < 3 || n > 500) {
			return core.ValidationError{Errs: []core.FieldError{{Loc: []any{"body", "reason"}, Msg: "Причина коригування — від 3 до 500 символів", Type: "value_error"}}}
		}
		booked, err := a.booked(r.Context(), tx, o)
		if err != nil {
			return err
		}
		n, err := apply(o, in, cat)
		if err != nil {
			return err
		}
		if err := a.checkChoices(r.Context(), tx, &n, o); err != nil {
			return err
		}
		if n.Details.ContractNo == "" { // a placed contract keeps its number
			n.Details.ContractNo = o.Details.ContractNo
		}
		filling := reason == ""
		if filling && !(o.Short && onlyFills(o, n)) {
			return core.ValidationError{Errs: []core.FieldError{{Loc: []any{"body", "reason"}, Msg: "Змінено те, що вже є в договорі: вкажіть причину через «Коригування»", Type: "value_error"}}}
		}
		if ps := correctionProblems(o, n, booked); len(ps) > 0 {
			return problemsError(ps)
		}
		if n.Details.ContractNo != o.Details.ContractNo {
			if err := checkNumber(r.Context(), tx, n); err != nil {
				return err
			}
		}
		now := a.Now()
		lines := diffLines(o, n)
		switch {
		case o.Booking.Empty() && n.Booking.Empty():
		case !booked && a.Bookings != nil:
			// Its transport was never booked: book it now that the choice is complete, else keep the hall.
			if err := a.bookOrKeep(r.Context(), tx, n, c, ip, now); err != nil {
				return err
			}
			if bookable(n) {
				lines = append(lines, "Заброньовано транспорт")
			} else if !sameBooking(o.Booking, n.Booking) {
				lines = append(lines, "Прощання й транспорт: вибір змінено, ще не заброньовано")
			}
		case !in.Rebook && !transportChanged(o, n):
			// Goods, services or contract fields only: transport is not asked, so a dispatcher's later changes
			// (another car, a moved time) stay as they are, and an order already on the road can still be corrected.
		case a.Bookings == nil:
			return errNoBook
		case n.Booking.Empty():
			if err := a.Bookings.Cancel(r.Context(), tx, o.Ref(), reason, c, ip, now); err != nil {
				return bookingErr(err)
			}
			lines = append(lines, "Транспорт скасовано")
		default:
			req, prev := request(n, c, ip), request(o, c, ip)
			req.Prev, req.Again = &prev, in.Rebook
			tl, err := a.Bookings.Amend(r.Context(), tx, req, reason, now)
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
		if n.Short && len(missing(n)) == 0 {
			if err := setShort(r.Context(), tx, id, false); err != nil {
				return err
			}
		}
		kind := "correction"
		if filling {
			kind = "filled"
		}
		if err := addEvent(r.Context(), tx, id, now, c, kind, reason, lines); err != nil {
			return err
		}
		return a.Audit(tx, ip, c, "скориговано замовлення", core.JoinNames("№"+strconv.FormatInt(id, 10), n.Deceased, orElse(reason, "доповнено")))
	})
	if err != nil {
		return err
	}
	return a.one(r.Context(), w, http.StatusOK, id, c, nil)
}

func orElse(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

// transportChanged reports whether a correction changes anything the transport booking carries (see request).
func transportChanged(old, n Order) bool {
	return !sameBooking(old.Booking, n.Booking) || old.ServiceDate != n.ServiceDate || old.Deceased != n.Deceased ||
		old.Notes != n.Notes || old.Military != n.Military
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
		if _, err := tx.ExecContext(r.Context(), "UPDATE orders SET status = ?, reserved = 0, short = 0, hold_until = 0, revision = revision + 1, updated_by_name = ?, updated_at = ? WHERE id = ?",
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
	if date != "" && !core.ValidDate(date) {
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
