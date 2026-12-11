package transport

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"legkyi/internal/core"
)

// statusNames are the statuses as the users read them (the history of a manual override).
var statusNames = map[string]string{
	Submitted: "Надіслано", Accepted: "Прийнято", InProgress: "В дорозі", Done: "Виконано",
	Rejected: "Відхилено", Cancelled: "Скасовано", Bumped: "Авто знято",
}

type overrideResultDTO struct {
	Order    transportOrderDTO `json:"order"`
	Warnings []string          `json:"warnings"`
}

// boundedInt reads an optional integer within [min, max] (nil when absent).
func boundedInt(b *core.Body, name string, min, max int64) *int64 {
	v := b.OptInt(name)
	if v != nil && (*v < min || *v > max) {
		b.Fail(name, "Від "+strconv.FormatInt(min, 10)+" до "+strconv.FormatInt(max, 10)+" хв", "value_error")
	}
	return v
}

// overrideCars settles the cars of an override: any fleet car (active or not) or free text; none is allowed too.
func overrideCars(ctx context.Context, q core.Querier, in *Input) error {
	one := func(id int64, text string) (int64, string, error) {
		if id == 0 {
			return resolveCar(ctx, q, 0, text, nil)
		}
		c, err := GetCar(ctx, q, id)
		if errors.Is(err, ErrCarNotFound) {
			return 0, "", core.FormError{Message: "Авто не знайдено в автопарку."}
		}
		if err != nil {
			return 0, "", err
		}
		return c.ID, c.Display(), nil
	}
	var err error
	if d := in.Delivery; d != nil {
		if d.CarID, d.CarNumber, err = one(d.CarID, d.CarNumber); err != nil {
			return err
		}
	}
	if c := in.Carriers; c != nil {
		if in.SameCar && in.Delivery != nil {
			c.CarID, c.CarNumber = in.Delivery.CarID, in.Delivery.CarNumber
			return nil
		}
		if c.CarID, c.CarNumber, err = one(c.CarID, c.CarNumber); err != nil {
			return err
		}
	}
	return nil
}

// overrideTransportOrder: a holder of the override permission rewrites any order in any status. Only the shape is
// checked (dates, times, crew, cars and places exist); nothing is refused for occupancy, time order or status and
// nobody is bumped. The conflicts the new content has come back as warnings.
func (a *api) overrideTransportOrder(w http.ResponseWriter, r *http.Request, p *core.Caller) error {
	pm := core.Query(r)
	id := pm.PathInt("oid")
	if err := pm.Err(); err != nil {
		return err
	}
	body, err := core.ReadBody(r)
	if err != nil {
		return err
	}
	in := readOrder(body, true)
	status := body.Literal("status", Submitted, Accepted, InProgress, Done, Rejected, Cancelled, Bumped)
	ritualMin := boundedInt(body, "ritual_minutes", 15, 600)
	tripMin := boundedInt(body, "trip_minutes", 15, 720)
	var bearers []string
	hasBearers := body.Has("bearers")
	if hasBearers {
		for _, n := range body.StringList("bearers", 6) {
			n = strings.TrimSpace(n)
			if c := utf8.RuneCountInString(n); c < 1 || c > 100 {
				body.Fail("bearers", "Кожне прізвище — від 1 до 100 символів", "value_error")
				break
			}
			bearers = append(bearers, n)
		}
	}
	reason := strings.TrimSpace(body.String("reason", 1, 500))
	if body.Has("reason") && utf8.RuneCountInString(reason) < 3 {
		body.Fail("reason", "Причина зміни — від 3 до 500 символів", "value_error")
	}
	if err := body.Err(); err != nil {
		return err
	}
	if in.Delivery == nil && in.Carriers == nil {
		return errNoParts
	}
	ip, name := a.ClientIP(r), p.DisplayName()
	var warnings []string
	err = a.Write(r.Context(), func(tx *sql.Tx) error {
		o, err := a.loadOrder(r, tx, p, id)
		if err != nil {
			return err
		}
		in.TripMinutes = o.TripMinutes
		if tripMin != nil {
			in.TripMinutes = int(*tripMin)
		}
		if in.Ritual != nil {
			in.Ritual.Minutes = RitualMinutes
			if o.Ritual != nil && o.Ritual.Minutes > 0 {
				in.Ritual.Minutes = o.Ritual.Minutes
			}
			if ritualMin != nil {
				in.Ritual.Minutes = int(*ritualMin)
			}
		}
		// No final point given: the order keeps the one it has (an old order its cemetery number).
		if in.Carriers != nil && in.Carriers.Final == nil && o.Carriers != nil {
			if o.Carriers.Final != nil {
				f := *o.Carriers.Final
				in.Carriers.Final = &f
			}
			in.Carriers.CemeteryNumber = o.Carriers.CemeteryNumber
		}
		if err := resolvePlaces(r.Context(), tx, &in, nil, true); err != nil {
			return err
		}
		if err := overrideCars(r.Context(), tx, &in); err != nil {
			return err
		}
		if in.Carriers != nil {
			switch {
			case hasBearers:
				if len(bearers) > in.Carriers.Count {
					return core.FormError{Message: "Носіїв більше, ніж замовлено (" + strconv.Itoa(in.Carriers.Count) + ")."}
				}
			case o.Carriers != nil:
				bearers = append([]string{}, o.Carriers.Bearers...)
				if len(bearers) > in.Carriers.Count {
					bearers = bearers[:in.Carriers.Count]
				}
			}
			in.Carriers.Bearers = append([]string{}, bearers...)
		}
		next := in.order()
		next.Status = status
		lines := orderDiff(o, next)
		if len(lines) == 0 {
			return core.FormError{Message: "Нічого не змінено"}
		}
		if err := OverrideOrder(r.Context(), tx, id, in, status, a.Now()); err != nil {
			return err
		}
		note := reason + "\n" + strings.Join(lines, "\n")
		if err := addEvent(r.Context(), tx, id, a.Now(), p.ID, name, "override", status, note); err != nil {
			return err
		}
		if err := a.Audit(tx, ip, p, "змінено замовлення транспорту вручну", core.JoinNames(o.OrganisationName, in.Deceased, in.ServiceDate, reason)); err != nil {
			return err
		}
		if warnings, err = overrideWarnings(r.Context(), tx, in, id, status); err != nil {
			return err
		}
		if o.SubmittedByID == 0 || o.SubmittedByID == p.ID {
			return nil
		}
		return a.Notify(tx, []int64{o.SubmittedByID}, "transport.override", "Замовлення змінено вручну",
			core.JoinNames(in.Deceased, in.ServiceDate, reason), "/admin/transport")
	})
	if err != nil {
		return err
	}
	o, err := a.loadOrder(r, a.Read, p, id)
	if err != nil {
		return err
	}
	events, err := OrderEvents(r.Context(), a.Read, id)
	if err != nil {
		return err
	}
	core.WriteJSON(w, http.StatusOK, overrideResultDTO{Order: a.orderDTO(o, p, events), Warnings: warnings})
	return nil
}

// overrideWarnings are the conflicts the overridden content has (worded like the refusals), for what the new status
// still holds: a car while submitted, accepted or in progress, a place also while bumped.
func overrideWarnings(ctx context.Context, q core.Querier, in Input, id int64, status string) ([]string, error) {
	out := []string{}
	conflicts, err := FindConflicts(ctx, q, in, id)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, c := range conflicts {
		if (c.Place && !holdsPlace(status)) || (!c.Place && !holdsCar(status)) {
			continue
		}
		if t := busyText(c); !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	return out, nil
}

// OverrideOrder stores the whole content and the status of an order as given (the manual override). The assigned
// men are replaced by in.Carriers.Bearers.
func OverrideOrder(ctx context.Context, tx *sql.Tx, id int64, in Input, status string, now time.Time) error {
	args := append(partArgs(in), status, now.Unix(), id)
	if _, err := tx.ExecContext(ctx, `UPDATE transport_orders SET `+setClause()+`, status = ?, updated_at = ? WHERE id = ?`, args...); err != nil {
		return err
	}
	if err := writeParts(ctx, tx, id, in); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM transport_order_stops WHERE order_id = ? AND part = 'bearers'", id); err != nil {
		return err
	}
	if in.Carriers == nil {
		return nil
	}
	for i, n := range in.Carriers.Bearers {
		if _, err := tx.ExecContext(ctx, "INSERT INTO transport_order_stops (order_id, part, position, place) VALUES (?, 'bearers', ?, ?)", id, i, n); err != nil {
			return err
		}
	}
	return nil
}

// --- the change list of a manual override -------------------------------------------------------------------

func orNone(s string) string {
	if strings.TrimSpace(s) == "" {
		return "—"
	}
	return s
}

func yesNo(b bool) string {
	if b {
		return "так"
	}
	return "ні"
}

func stopsText(s []string) string { return orNone(strings.Join(s, ", ")) }

func deliveryText(d *Delivery) string {
	if d == nil {
		return "—"
	}
	return core.JoinNames(d.Time, d.CarNumber, d.Departure+" → "+d.Destination)
}

func ritualText(r *Ritual) string {
	if r == nil {
		return "—"
	}
	if r.Place == "" || r.Time == "" {
		return orNone(r.Place + r.Time)
	}
	return r.Place + ", " + r.Time
}

func finalText(c *Carriers) string {
	switch {
	case c == nil:
		return "—"
	case c.Final == nil && c.CemeteryNumber != "":
		return "Кладовище № " + c.CemeteryNumber
	case c.Final == nil:
		return "—"
	case c.Final.Kind == FinalCremation:
		return "Кремація: " + c.Final.Place
	}
	return "Кладовище: " + c.Final.Place
}

func carriersText(c *Carriers) string {
	if c == nil {
		return "—"
	}
	return core.JoinNames(c.Time, c.CarNumber, strconv.Itoa(c.Count)+" носіїв", finalText(c))
}

func minutesText(n int) string { return strconv.Itoa(n) + " хв" }

// listOrEmpty joins a list for the change log of an added or removed part: "" (no line) when the list is empty.
func listOrEmpty(s []string) string { return strings.Join(s, ", ") }

// ritualPlaceText is the ritual place with its kind ("Морг №1 (морг)"), to tell apart two places of different kinds
// that share a name.
func ritualPlaceText(r *Ritual) string {
	if label := placeKindLabel[r.PlaceKind]; label != "" {
		return r.Place + " (" + label + ")"
	}
	return r.Place
}

// orderDiff lists, in Ukrainian, every field that differs between the stored order and the new content
// ("Час доставки: 09:00 → 10:00").
func orderDiff(old, next Order) []string {
	var out []string
	add := func(label, a, b string) {
		if a != b {
			out = append(out, label+": "+orNone(a)+" → "+orNone(b))
		}
	}
	add("День", old.ServiceDate, next.ServiceDate)
	add("Померлий", old.Deceased, next.Deceased)
	add("Примітка", old.Notes, next.Notes)
	add("Військове", yesNo(old.Military), yesNo(next.Military))
	add("Статус", statusNames[old.Status], statusNames[next.Status])
	switch od, nd := old.Delivery, next.Delivery; {
	case od == nil || nd == nil:
		// The summary line, then the fields it leaves out (a missing part counts as empty).
		add("Доставка", deliveryText(od), deliveryText(nd))
		if od == nil {
			od = &Delivery{}
		}
		if nd == nil {
			nd = &Delivery{}
		}
		add("Зупинки доставки", listOrEmpty(od.Stops), listOrEmpty(nd.Stops))
	default:
		add("Авто доставки", od.CarNumber, nd.CarNumber)
		add("Час доставки", od.Time, nd.Time)
		add("Звідки забрати", od.Departure, nd.Departure)
		add("Куди доставити", od.Destination, nd.Destination)
		add("Зупинки доставки", stopsText(od.Stops), stopsText(nd.Stops))
	}
	switch or, nr := old.Ritual, next.Ritual; {
	case or == nil || nr == nil:
		add("Прощання", ritualText(or), ritualText(nr))
		minutes := func(r *Ritual) string {
			if r == nil {
				return ""
			}
			return minutesText(r.Minutes)
		}
		add("Тривалість прощання", minutes(or), minutes(nr))
	default:
		add("Прощання", ritualText(or), ritualText(nr))
		if or.PlaceID != nr.PlaceID && ritualText(or) == ritualText(nr) {
			// Same name and time, another place (names are unique per kind only): show the kinds.
			add("Місце прощання", ritualPlaceText(or), ritualPlaceText(nr))
		}
		add("Тривалість прощання", minutesText(or.Minutes), minutesText(nr.Minutes))
	}
	switch oc, nc := old.Carriers, next.Carriers; {
	case oc == nil || nc == nil:
		// The summary line, then the fields it leaves out (a missing part counts as empty).
		add("Винос", carriersText(oc), carriersText(nc))
		if oc == nil {
			oc = &Carriers{}
		}
		if nc == nil {
			nc = &Carriers{}
		}
		add("Звідки винос", oc.Departure, nc.Departure)
		add("Зупинки виносу", listOrEmpty(oc.Stops), listOrEmpty(nc.Stops))
		add("Носії", listOrEmpty(oc.Bearers), listOrEmpty(nc.Bearers))
	default:
		add("Авто виносу", oc.CarNumber, nc.CarNumber)
		add("Час виносу", oc.Time, nc.Time)
		add("Звідки винос", oc.Departure, nc.Departure)
		add("Бригада виносу", strconv.Itoa(oc.Count), strconv.Itoa(nc.Count))
		add("Зупинки виносу", stopsText(oc.Stops), stopsText(nc.Stops))
		add("Кінцевий пункт", finalText(oc), finalText(nc))
		if of, nf := oc.Final, nc.Final; of != nil && nf != nil && of.PlaceID != nf.PlaceID && finalText(oc) == finalText(nc) {
			// A guard: names are unique per kind, so this needs a renamed place.
			add("Кінцевий пункт (місце)", "№ "+strconv.FormatInt(of.PlaceID, 10), "№ "+strconv.FormatInt(nf.PlaceID, 10))
		}
		add("Носії", stopsText(oc.Bearers), stopsText(nc.Bearers))
	}
	oldTrip, nextTrip := old.TripMinutes, next.TripMinutes
	if oldTrip == 0 {
		oldTrip = TripMinutes
	}
	if nextTrip == 0 {
		nextTrip = TripMinutes
	}
	add("Тривалість поїздки", minutesText(oldTrip), minutesText(nextTrip))
	return out
}
