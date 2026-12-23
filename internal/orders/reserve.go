package orders

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"time"

	"legkyi/internal/core"
)

// Advance booking: a draft whose slot is kept to the end of its service date instead of 20 minutes. It is the same
// draft the desk later fills in and places, so there is nothing to convert. With a hall the hall is held (never a car,
// see core.Bookings.Reserve); without one the slot only stands in the rituals schedule.

func setReserved(ctx context.Context, tx *sql.Tx, id int64, on bool, until int64) error {
	_, err := tx.ExecContext(ctx, "UPDATE orders SET reserved = ?, hold_until = ? WHERE id = ?", core.BoolInt(on), until, id)
	return err
}

// who names an order that may not have the deceased's name yet.
func who(o Order) string {
	for _, s := range []string{o.Deceased, o.Details.Customer, o.Details.Contact} {
		if s != "" {
			return s
		}
	}
	return ""
}

// slot is the chosen hall and start for the history.
func (a *api) slot(ctx context.Context, tx *sql.Tx, o Order) string {
	place := "без залу"
	if a.Bookings != nil {
		if sts, err := a.Bookings.State(ctx, tx, []core.BookingRef{o.Ref()}, a.Now()); err == nil && sts[o.Ref()].Ritual != nil {
			place = sts[o.Ref()].Ritual.Name
		}
	}
	return joinNonEmpty(o.ServiceDate, o.Booking.Ritual.Start, place)
}

// keepSlot holds the order's hall to the end of the service date (only the slot when no hall is chosen) and marks the
// order as booked ahead.
func (a *api) keepSlot(ctx context.Context, tx *sql.Tx, o Order, c *core.Caller, ip string, now time.Time) error {
	day, err := time.ParseInLocation("2006-01-02", o.ServiceDate, a.zone())
	if err != nil {
		return err
	}
	until := day.AddDate(0, 0, 1)
	if !until.After(now) {
		return core.FormError{Message: "Ця дата вже минула."}
	}
	if a.Bookings != nil {
		if o.Booking.Ritual.PlaceID != 0 {
			until, err = a.Bookings.Reserve(ctx, tx, request(o, c, ip), now)
		} else {
			err = a.Bookings.Release(ctx, tx, o.Ref())
		}
		if err != nil {
			return err
		}
	}
	return setReserved(ctx, tx, o.ID, true, until.Unix())
}

// reserve books a draft's slot ahead. It needs a time and someone to ask about it; everything else can wait.
func (a *api) reserve(ctx context.Context, tx *sql.Tx, o Order, c *core.Caller, ip string, now time.Time) error {
	var ps []Problem
	if o.Booking.Ritual == nil || o.Booking.Ritual.Start == "" {
		ps = append(ps, Problem{Field: "booking.ritual.start", Message: "Оберіть час"})
	}
	if who(o) == "" {
		ps = append(ps, Problem{Field: "deceased", Message: "Вкажіть, для кого бронь: ПІБ, замовника або контакт"})
	}
	if len(ps) > 0 {
		return problemsError(ps)
	}
	if err := a.keepSlot(ctx, tx, o, c, ip, now); err != nil {
		return bookingErr(err)
	}
	return addEvent(ctx, tx, o.ID, now, c, "reserved", a.slot(ctx, tx, o), nil)
}

func (a *api) reserveDraft(w http.ResponseWriter, r *http.Request, c *core.Caller) error {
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
			return errNotDraft
		}
		if err := a.reserve(r.Context(), tx, o, c, ip, a.Now()); err != nil {
			return err
		}
		return a.Audit(tx, ip, c, "заброньовано час наперед", core.JoinNames(who(o), o.ServiceDate, o.Booking.Ritual.Start))
	})
	if err != nil {
		return err
	}
	return a.one(r.Context(), w, http.StatusOK, id, c, nil)
}

// moveReservation follows a change of a draft that is booked ahead. The old slot is given up only for a new one that is
// free: a taken hall or a half-made choice keeps what was booked, and note tells the desk so. Removing the ritual
// releases the slot.
func (a *api) moveReservation(ctx context.Context, tx *sql.Tx, o, n Order, c *core.Caller, ip string, now time.Time) (note string, dropped bool, err error) {
	if n.Booking.Ritual == nil {
		if a.Bookings != nil {
			if err := a.Bookings.Release(ctx, tx, o.Ref()); err != nil {
				return "", false, err
			}
		}
		if err := setReserved(ctx, tx, o.ID, false, 0); err != nil {
			return "", false, err
		}
		return "", true, addEvent(ctx, tx, o.ID, now, c, "hold_released", "Прощання прибрано — бронь знято", nil)
	}
	same := o.Booking.Ritual != nil && *o.Booking.Ritual == *n.Booking.Ritual && o.ServiceDate == n.ServiceDate
	if same || n.Booking.Ritual.Start == "" {
		return "", false, nil
	}
	err = a.keepSlot(ctx, tx, n, c, ip, now)
	var busy *core.BookingConflict
	if errors.As(err, &busy) {
		return busy.Message + " Попередня бронь залишилась.", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return "", false, addEvent(ctx, tx, o.ID, now, c, "reserved", "перенесено: "+a.slot(ctx, tx, n), nil)
}
