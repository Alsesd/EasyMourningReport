package orders

import (
	"database/sql"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"legkyi/internal/core"
)

func (a *api) hhmm(unix int64) string { return time.Unix(unix, 0).In(a.zone()).Format("15:04") }

func (a *api) listDrafts(w http.ResponseWriter, r *http.Request, c *core.Caller) error {
	list, err := listOrders(r.Context(), a.Read, "WHERE o.organisation_id = ? AND o.status = ? ORDER BY o.updated_at DESC", c.Org.ID, Draft)
	if err != nil {
		return err
	}
	out, err := a.dtos(r.Context(), list, c)
	if err != nil {
		return err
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
				if err := a.checkChoices(r.Context(), tx, &n, o); err != nil {
					return err
				}
				if err := saveOrder(r.Context(), tx, &n, c.DisplayName(), now); err != nil || !in.Reserve {
					return err
				}
				return a.reserve(r.Context(), tx, n, c, ip, now)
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
		if err := a.checkChoices(r.Context(), tx, &n, o); err != nil {
			return err
		}
		if err := saveOrder(r.Context(), tx, &n, c.DisplayName(), now); err != nil {
			return err
		}
		if err := addEvent(r.Context(), tx, id, now, c, "created", "", nil); err != nil {
			return err
		}
		if in.Reserve {
			if err := a.reserve(r.Context(), tx, n, c, ip, now); err != nil {
				return err
			}
			return a.Audit(tx, ip, c, "заброньовано час наперед", core.JoinNames("№"+strconv.FormatInt(id, 10), who(n), n.ServiceDate, n.Booking.Ritual.Start))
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
	ip := a.ClientIP(r)
	dropped, note := false, ""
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
		if err := a.checkChoices(r.Context(), tx, &n, o); err != nil {
			return err
		}
		now := a.Now()
		bookingChanged := !sameBooking(o.Booking, n.Booking) || o.ServiceDate != n.ServiceDate
		if bookingChanged && o.Reserved && o.HoldUntil > now.Unix() {
			if note, dropped, err = a.moveReservation(r.Context(), tx, o, n, c, ip, now); err != nil {
				return err
			}
		} else if bookingChanged && o.HoldUntil > now.Unix() && a.Bookings != nil {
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
	return a.one(r.Context(), w, http.StatusOK, id, c, func(d *orderDTO) { d.HoldDropped, d.ReserveNote = dropped, note })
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
		if o.Reserved && o.HoldUntil > now.Unix() {
			return core.HTTPError{Status: 409, Detail: "Час уже заброньовано до дня обряду."}
		}
		until, err := a.Bookings.Hold(r.Context(), tx, request(o, c, ip), now)
		if err != nil {
			return bookingErr(err)
		}
		if _, err := tx.ExecContext(r.Context(), "UPDATE orders SET hold_until = ?, reserved = 0 WHERE id = ?", until.Unix(), id); err != nil {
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
		if err := setReserved(r.Context(), tx, id, false, 0); err != nil {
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
		no, err := needNumber(r.Context(), tx, o)
		if err != nil {
			return err
		}
		if ps := append(no, blocking(o)...); len(ps) > 0 {
			return problemsError(ps)
		}
		now := a.Now()
		if err := giveNumber(r.Context(), tx, &o); err != nil {
			return err
		}
		// The employee who signs it: their account name as initials («Т.П.Люлько»), fixed from now on (apply never changes it).
		o.Details.Signer = signerInitials(c.DisplayName())
		o.Short = len(missing(o)) > 0
		if !o.Booking.Empty() {
			if a.Bookings == nil {
				return errNoBook
			}
			if err := a.bookOrKeep(r.Context(), tx, o, c, ip, now); err != nil {
				return err
			}
		} else if err := setReserved(r.Context(), tx, id, false, 0); err != nil {
			return err
		}
		if _, err := tx.ExecContext(r.Context(), `UPDATE orders SET status = ?, placed_at = ?, short = ?, details = json_set(details, '$.contract_no', ?, '$.signer', ?),
			revision = revision + 1, updated_by_name = ?, updated_at = ? WHERE id = ?`, Placed, now.Unix(), core.BoolInt(o.Short), o.Details.ContractNo,
			o.Details.Signer, c.DisplayName(), now.Unix(), id); err != nil {
			return err
		}
		_, _, total := o.Sums()
		if err := addEvent(r.Context(), tx, id, now, c, "placed", Money(total), nil); err != nil {
			return err
		}
		return a.Audit(tx, ip, c, "оформлено замовлення", core.JoinNames("№"+strconv.FormatInt(id, 10), contractMark(o), o.Deceased, o.ServiceDate, Money(total)))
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
