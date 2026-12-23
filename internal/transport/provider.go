package transport

import (
	"context"
	"database/sql"
	"errors"
	"sort"
	"strings"
	"time"

	"legkyi/internal/core"
)

// The booking provider (core.Bookings): how the orders module reserves this module's cars and places without
// importing it. Every check is the one a desk's own order goes through (busy places refuse everybody, busy cars refuse
// ordinary orders, the military bump), so a picker can never offer what «Готово» would refuse.

type provider struct{ a *api }

func newBookings(s core.Services) core.Bookings { return &provider{a: &api{s}} }

// Ritual starts offered by the picker: every StepMinutes from the first to the last start that still ends by midnight.
const (
	StepMinutes      = 30
	firstRitualStart = 6 * 60
)

var errNoBlocks = core.FormError{Message: "Оберіть місце прощання з часом або авто з часом — тоді буде що бронювати."}

// asConflict turns a busy refusal (409) into the contract's conflict; other errors pass unchanged.
func asConflict(err error, field string) error {
	var he core.HTTPError
	if errors.As(err, &he) && he.Status == 409 {
		return &core.BookingConflict{Field: field, Message: he.Detail}
	}
	return err
}

func partOf(c Conflict, mine []Booking) string {
	if c.Place {
		return "ritual"
	}
	for _, b := range mine {
		if b.CarText == c.Car {
			if b.Part == PartCarry {
				return "carriers"
			}
			return "delivery"
		}
	}
	return "delivery"
}

// input turns a request into an order input. strict = the checks of a desk's order (Confirm, Amend); otherwise only
// what is filled in is checked (Hold: a draft may have no name or no car yet).
func (p *provider) input(ctx context.Context, q core.Querier, req core.BookingRequest, strict bool) (Input, error) {
	var errs []core.FieldError
	fail := func(loc []any, msg string) {
		errs = append(errs, core.FieldError{Loc: append([]any{"body"}, loc...), Msg: msg, Type: "value_error"})
	}
	in := Input{ServiceDate: strings.TrimSpace(req.ServiceDate), Deceased: strings.TrimSpace(req.Deceased),
		Notes: strings.TrimSpace(req.Notes), Military: req.Military, SameCar: req.SameCar, TripMinutes: TripMinutes}
	if !core.ValidDate(in.ServiceDate) {
		fail([]any{"service_date"}, "Дата має мати вигляд 2026-10-31")
	}
	if strict && in.Deceased == "" {
		fail([]any{"deceased"}, "Вкажіть ПІБ померлого")
	}
	if r := req.Ritual; r != nil {
		in.Ritual = &Ritual{PlaceID: r.PlaceID, Time: r.Start, Minutes: RitualMinutes}
		switch {
		case r.PlaceID == 0:
			fail([]any{"ritual", "place_id"}, "Оберіть місце прощання")
		case !core.ValidTime(r.Start):
			fail([]any{"ritual", "time"}, "Оберіть час прощання")
		case !endsByMidnight(r.Start, RitualMinutes):
			fail([]any{"ritual", "time"}, "Прощання має закінчитися до півночі")
		}
	}
	if d := req.Delivery; d != nil {
		dep := strings.TrimSpace(d.Departure)
		if d.PlaceID != 0 {
			pl, err := GetPlace(ctx, q, d.PlaceID)
			if errors.Is(err, ErrPlaceNotFound) {
				fail([]any{"delivery", "departure"}, "Такого місця немає")
			} else if err != nil {
				return in, err
			}
			dep = pl.Name
		}
		in.Delivery = &Delivery{CarID: d.CarID, Departure: dep, Destination: strings.TrimSpace(d.Destination), Time: d.Time}
		if strict {
			if dep == "" {
				fail([]any{"delivery", "departure"}, "Вкажіть, звідки забрати померлого")
			}
			if !core.ValidTime(d.Time) {
				fail([]any{"delivery", "time"}, "Вкажіть час доставки")
			}
			if in.Ritual == nil && in.Delivery.Destination == "" {
				fail([]any{"delivery", "destination"}, "Вкажіть, куди доставити")
			}
		}
	}
	if c := req.Carriers; c != nil {
		in.Carriers = &Carriers{CarID: c.CarID, Count: c.Count, Time: c.Time}
		switch c.FinalKind {
		case "":
		case FinalCemetery, FinalCremation:
			if c.PlaceID != 0 {
				in.Carriers.Final = &Final{Kind: c.FinalKind, PlaceID: c.PlaceID}
			}
		default:
			fail([]any{"carriers", "final"}, "Кінцевий пункт: кладовище або кремація")
		}
		if in.Ritual == nil {
			dep := strings.TrimSpace(c.Departure)
			if dep == "" && in.Delivery != nil {
				dep = in.Delivery.Destination
			}
			in.Carriers.Departure = dep
		}
		if strict {
			if !ValidCrew(c.Count) {
				fail([]any{"carriers", "count"}, "Бригада виносу — 4 або 6 осіб")
			}
			if in.Carriers.Final == nil {
				fail([]any{"carriers", "final"}, "Оберіть кінцевий пункт: кладовище або морг (кремація)")
			}
			if in.Ritual == nil && !core.ValidTime(c.Time) {
				fail([]any{"carriers", "time"}, "Вкажіть час виносу")
			}
			if in.Ritual == nil && in.Carriers.Departure == "" {
				fail([]any{"carriers", "departure"}, "Вкажіть, звідки винос")
			}
		}
	}
	if len(errs) > 0 {
		return in, core.ValidationError{Errs: errs}
	}
	if strict && in.Delivery == nil && in.Carriers == nil {
		return in, errNoParts
	}
	return in, nil
}

// looseResolve settles what a draft has chosen (places, and the cars that are picked) without requiring the rest.
func looseResolve(ctx context.Context, q core.Querier, in *Input) error {
	if err := resolvePlaces(ctx, q, in, nil, false); err != nil {
		return err
	}
	one := func(part string, id int64) (int64, string, error) {
		if id == 0 {
			return 0, "", nil
		}
		cid, shown, err := resolveCar(ctx, q, id, "", nil)
		if err != nil {
			return 0, "", carFieldError(part, "Такого авто немає в автопарку", "value_error")
		}
		return cid, shown, nil
	}
	var err error
	if in.Delivery != nil {
		if in.Delivery.CarID, in.Delivery.CarNumber, err = one("delivery", in.Delivery.CarID); err != nil {
			return err
		}
	}
	if in.Carriers != nil {
		if in.SameCar && in.Delivery != nil {
			in.Carriers.CarID, in.Carriers.CarNumber = in.Delivery.CarID, in.Delivery.CarNumber
		} else if in.Carriers.CarID, in.Carriers.CarNumber, err = one("carriers", in.Carriers.CarID); err != nil {
			return err
		}
	}
	return nil
}

// orderOf finds the live transport order booked for ref (nil when there is none).
func orderOf(ctx context.Context, q core.Querier, ref string) (*Order, error) {
	list, err := loadOrdersBare(ctx, q, `WHERE o.source_ref = ? AND o.status NOT IN (?, ?) ORDER BY o.id DESC LIMIT 1`, ref, Cancelled, Rejected)
	if err != nil || len(list) == 0 {
		return nil, err
	}
	return &list[0], nil
}

// refused reports whether the newest transport order of ref was rejected by the dispatcher (nothing is booked then).
func refused(ctx context.Context, q core.Querier, ref string) (bool, error) {
	list, err := loadOrdersBare(ctx, q, `WHERE o.source_ref = ? AND o.status <> ? ORDER BY o.id DESC LIMIT 1`, ref, Cancelled)
	return err == nil && len(list) > 0 && list[0].Status == Rejected, err
}

func (p *provider) Hold(ctx context.Context, tx *sql.Tx, req core.BookingRequest, now time.Time) (time.Time, error) {
	return p.keep(ctx, tx, req, now.Add(core.HoldLength), now)
}

// keep checks what the request has chosen and holds it until until.
func (p *provider) keep(ctx context.Context, tx *sql.Tx, req core.BookingRequest, until, now time.Time) (time.Time, error) {
	if req.By == nil || req.By.Org == nil {
		return time.Time{}, core.HTTPError{Status: 403, Detail: "Бронювати може лише працівник підрозділу."}
	}
	in, err := p.input(ctx, tx, req, false)
	if err != nil {
		return time.Time{}, err
	}
	if err := looseResolve(ctx, tx, &in); err != nil {
		return time.Time{}, err
	}
	blocks := orderBookings(in.order())
	if len(blocks) == 0 {
		return time.Time{}, errNoBlocks
	}
	conflicts, err := findConflicts(ctx, tx, in.ServiceDate, blocks, 0, 0, string(req.Ref), now)
	if err != nil {
		return time.Time{}, err
	}
	sort.SliceStable(conflicts, func(i, j int) bool { return conflicts[i].Place && !conflicts[j].Place })
	if len(conflicts) > 0 {
		return time.Time{}, &core.BookingConflict{Field: partOf(conflicts[0], blocks), Message: busyText(conflicts[0], p.a.zone())}
	}
	return until, writeHolds(ctx, tx, string(req.Ref), req.By.Org.ID, req.By.DisplayName(), in.ServiceDate, blocks, until)
}

// dayEnd is the midnight that ends a service date in the business zone: how long a reservation lasts.
func dayEnd(date string, zone *time.Location) (time.Time, bool) {
	d, err := time.ParseInLocation("2006-01-02", date, zone)
	return d.AddDate(0, 0, 1), err == nil
}

// Reserve is Hold for the ritual place alone, until the end of the service date (an advance booking).
func (p *provider) Reserve(ctx context.Context, tx *sql.Tx, req core.BookingRequest, now time.Time) (time.Time, error) {
	req.Delivery, req.Carriers, req.SameCar = nil, nil, false
	until, ok := dayEnd(req.ServiceDate, p.a.zone())
	if ok && !until.After(now) {
		return time.Time{}, core.FormError{Message: "Ця дата вже минула."}
	}
	return p.keep(ctx, tx, req, until, now)
}

func (p *provider) Release(ctx context.Context, tx *sql.Tx, ref core.BookingRef) error {
	return releaseHolds(ctx, tx, string(ref))
}

func (p *provider) Confirm(ctx context.Context, tx *sql.Tx, req core.BookingRequest, now time.Time) error {
	by := req.By
	if by == nil || by.Org == nil {
		return core.HTTPError{Status: 403, Detail: "Оформлювати може лише працівник підрозділу."}
	}
	if o, err := orderOf(ctx, tx, string(req.Ref)); err != nil {
		return err
	} else if o != nil {
		return core.HTTPError{Status: 409, Detail: "Транспорт для цього замовлення вже заброньовано."}
	}
	in, err := p.input(ctx, tx, req, true)
	if err != nil {
		return err
	}
	if err := prepareOrder(ctx, tx, &in, nil); err != nil {
		return err
	}
	// The order's own hold must not block it; it ends here either way (the transaction rolls back on a refusal).
	if err := releaseHolds(ctx, tx, string(req.Ref)); err != nil {
		return err
	}
	name := by.DisplayName()
	if err := p.a.claimOrder(ctx, tx, in, 0, by, name, req.IP); err != nil {
		return asConflict(err, "")
	}
	id, err := CreateOrder(ctx, tx, by.Org.ID, by.ID, name, in, now)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE transport_orders SET source_ref = ? WHERE id = ?", string(req.Ref), id); err != nil {
		return err
	}
	if err := p.a.Audit(tx, req.IP, by, "створено замовлення транспорту", in.Deceased+" · "+in.ServiceDate+militaryMark(in.Military)+" · із замовлення"); err != nil {
		return err
	}
	title := "Нове замовлення транспорту"
	if in.Military {
		title = "Нове ВІЙСЬКОВЕ замовлення транспорту"
	}
	return p.a.NotifyHolders(ctx, tx, by.ID, 0, []string{Manage}, "transport.new", title, orderLine(by.Org.Name, in), orderLink(id))
}

var errOnTheRoad = core.HTTPError{Status: 409, Detail: "Авто вже в дорозі або замовлення виконано — змінити транспорт не можна."}

func (p *provider) Amend(ctx context.Context, tx *sql.Tx, req core.BookingRequest, reason string, now time.Time) ([]string, error) {
	by := req.By
	if by == nil {
		return nil, core.HTTPError{Status: 403, Detail: "Недостатньо прав для цієї дії."}
	}
	o, err := orderOf(ctx, tx, string(req.Ref))
	if err != nil {
		return nil, err
	}
	if o == nil {
		was, err := refused(ctx, tx, string(req.Ref))
		if err != nil {
			return nil, err
		}
		if !was {
			return nil, core.HTTPError{Status: 404, Detail: "Транспорт для цього замовлення не заброньовано."}
		}
		// The dispatcher rejected it, which is final for that transport order: the desk's answer is a new one.
		if err := p.Confirm(ctx, tx, req, now); err != nil {
			return nil, err
		}
		return []string{"Транспорт заброньовано знову"}, nil
	}
	if o.Status == InProgress || o.Status == Done {
		return nil, errOnTheRoad
	}
	in, err := p.input(ctx, tx, req, true)
	if err != nil {
		return nil, err
	}
	full, err := GetOrder(ctx, tx, o.ID)
	if err != nil {
		return nil, err
	}
	schedule := true // whether the caller changed the day, the ritual or a trip
	if req.Prev != nil {
		prev, err := p.input(ctx, tx, *req.Prev, false)
		if err != nil {
			return nil, err
		}
		schedule = keepUntouched(prev, &in, full)
	}
	if schedule {
		if err := prepareOrder(ctx, tx, &in, &full); err != nil {
			return nil, err
		}
	}
	next := in.order()
	next.Status = full.Status
	if full.Carriers != nil && next.Carriers != nil {
		next.Carriers.Bearers = full.Carriers.Bearers
	}
	lines := orderDiff(full, next)
	if len(lines) == 0 {
		if !req.Again || full.Status != Bumped {
			return nil, nil
		}
		lines = []string{"Транспорт надіслано знову без змін"}
	}
	name := by.DisplayName()
	// With the cars and times as they were there is nothing new to claim (a manual override may have allowed an overlap);
	// a bumped order lost its car and must claim one again.
	if schedule || in.Military != full.Military || full.Status == Bumped {
		if err := p.a.claimOrder(ctx, tx, in, o.ID, by, name, req.IP); err != nil {
			return nil, asConflict(err, "")
		}
	}
	if err := UpdateOrder(ctx, tx, o.ID, by.ID, name, in, now); err != nil {
		return nil, err
	}
	if err := addEvent(ctx, tx, o.ID, now, by.ID, name, "correction", "", strings.TrimSpace(reason)+"\n"+strings.Join(lines, "\n")); err != nil {
		return nil, err
	}
	if err := p.a.Audit(tx, req.IP, by, "змінено замовлення транспорту", core.JoinNames(in.Deceased, in.ServiceDate, "коригування: "+reason)); err != nil {
		return nil, err
	}
	switch full.Status {
	case Bumped: // sent again after the car was taken: the dispatchers should look again (like updateTransportOrder)
		if err := p.a.NotifyHolders(ctx, tx, by.ID, 0, []string{Manage}, "transport.new", "Замовлення надіслано знову",
			orderLine(full.OrganisationName, in), orderLink(o.ID)); err != nil {
			return nil, err
		}
	case Accepted: // the dispatcher already planned it: tell them
		if err := p.a.NotifyHolders(ctx, tx, by.ID, 0, []string{Manage}, "transport.changed", "Замовлення скориговано",
			core.JoinNames(full.OrganisationName, in.Deceased, reason), orderLink(o.ID)); err != nil {
			return nil, err
		}
	}
	return lines, nil
}

func (p *provider) Cancel(ctx context.Context, tx *sql.Tx, ref core.BookingRef, reason string, by *core.Caller, ip string, now time.Time) error {
	if err := releaseHolds(ctx, tx, string(ref)); err != nil {
		return err
	}
	o, err := orderOf(ctx, tx, string(ref))
	if err != nil || o == nil {
		return err
	}
	if o.Status == InProgress || o.Status == Done {
		return errOnTheRoad
	}
	name := by.DisplayName()
	if err := SetOrderStatus(ctx, tx, o.ID, Cancelled, strings.TrimSpace(reason), by.ID, name, now); err != nil {
		return err
	}
	if err := p.a.Audit(tx, ip, by, "скасовано замовлення транспорту", core.JoinNames(o.OrganisationName, o.Deceased, o.ServiceDate, reason)); err != nil {
		return err
	}
	return p.a.NotifyHolders(ctx, tx, by.ID, 0, []string{Manage}, "transport.cancelled", "Замовлення скасовано",
		core.JoinNames(o.OrganisationName, o.Deceased, o.ServiceDate, reason), orderLink(o.ID))
}

func hhmm(day, t time.Time) string {
	d0 := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
	switch {
	case t.Before(d0) || t.Equal(d0):
		return "00:00"
	case !t.Before(d0.AddDate(0, 0, 1)):
		return "24:00"
	}
	return t.Format("15:04")
}

// eventLabels are the kinds of an order's history lines as the desks read them. Every kind this package writes with
// addEvent must be here (TestEveryEventKindHasALabel).
var eventLabels = map[string]string{
	"created":    "створено",
	"edited":     "змінено замовлення",
	"status":     "змінено статус",
	"bumped":     "авто знято",
	"override":   "змінено вручну",
	"assignment": "змінено призначення",
	"bearers":    "змінено носіїв",
	"cargo":      "змінено вантаж",
	"correction": "скориговано",
}

// eventLabel names an event: a status change by its new status, anything else by its kind.
func eventLabel(e Event) string {
	if e.Kind == "status" && statusNames[e.Status] != "" {
		return statusNames[e.Status]
	}
	if l := eventLabels[e.Kind]; l != "" {
		return l
	}
	return "змінено замовлення"
}

// holdState is a live hold as the booking contract shows it.
func holdState(h holdRow) core.BookingState {
	st := core.BookingState{Ref: core.BookingRef(h.Ref), Status: "hold", StatusLabel: "Зарезервовано", ServiceDate: h.Start.Format("2006-01-02"),
		HoldUntil: &h.Until}
	if h.PlaceID != 0 {
		st.Ritual = &core.StatePlace{PlaceID: h.PlaceID, Name: h.Place, Start: hhmm(h.Start, h.Start), End: hhmm(h.Start, h.End)}
	}
	return st
}

// orderState is a transport order as the booking contract shows it, without its history; label names the cars.
func orderState(o Order, label map[int64]string) core.BookingState {
	st := core.BookingState{Ref: core.BookingRef(o.SourceRef), Status: o.Status, StatusLabel: statusNames[o.Status], ServiceDate: o.ServiceDate,
		Attention: o.Status == Rejected || o.Status == Bumped, Note: o.ReplyNote}
	if o.Status == Rejected { // nothing is held any more
		return st
	}
	trip := func(car string, id int64, at, from, to string) *core.StateTrip {
		t := &core.StateTrip{From: from, To: to, Start: at, CarID: id, Plate: CarText(car), CarLabel: label[id]}
		if end, ok := addMinutes(at, o.TripMinutes); ok {
			t.End = end
		}
		return t
	}
	if r := o.Ritual; r != nil {
		st.Ritual = &core.StatePlace{PlaceID: r.PlaceID, Name: r.Place, Start: r.Time, End: r.End()}
	}
	if d := o.Delivery; d != nil {
		st.Delivery = trip(d.CarNumber, d.CarID, d.Time, d.Departure, d.Destination)
	}
	if c := o.Carriers; c != nil {
		to := ""
		if c.Final != nil {
			to = c.Final.Place
		}
		st.Carriers = trip(c.CarNumber, c.CarID, c.Time, c.Departure, to)
	}
	return st
}

// carLabels names every car of the fleet, retired ones included.
func carLabels(ctx context.Context, q core.Querier) (map[int64]string, error) {
	cars, err := ListCars(ctx, q, true)
	label := map[int64]string{}
	for _, c := range cars {
		label[c.ID] = c.Label
	}
	return label, err
}

// Rituals is the halls' schedule: every order that holds its place (made here or booked for a client order) and every
// live hold.
func (p *provider) Rituals(ctx context.Context, q core.Querier, from, to string, now time.Time) ([]core.RitualEntry, error) {
	orders, err := loadOrdersBare(ctx, q, `WHERE o.service_date >= ? AND o.service_date <= ? AND o.status IN (?, ?, ?, ?, ?) ORDER BY o.id`,
		from, to, Submitted, Accepted, InProgress, Done, Bumped)
	if err != nil {
		return nil, err
	}
	label, err := carLabels(ctx, q)
	if err != nil {
		return nil, err
	}
	out := []core.RitualEntry{}
	for _, o := range orders {
		if o.Ritual != nil {
			out = append(out, core.RitualEntry{State: orderState(o, label), OrgID: o.OrganisationID, OrgName: o.OrganisationName, Deceased: o.Deceased})
		}
	}
	holds, err := holdsBetween(ctx, q, from, to, now)
	if err != nil {
		return nil, err
	}
	for _, h := range holds {
		if h.PlaceID != 0 {
			out = append(out, core.RitualEntry{State: holdState(h), OrgID: h.OrgID, Hold: true})
		}
	}
	return out, nil
}

// State reads all refs at once (three queries whatever their number): the rituals scheme and the preparation list
// ask for a week of orders.
func (p *provider) State(ctx context.Context, q core.Querier, refs []core.BookingRef, now time.Time) (map[core.BookingRef]core.BookingState, error) {
	out := map[core.BookingRef]core.BookingState{}
	if len(refs) == 0 {
		return out, nil
	}
	args := make([]any, len(refs))
	for i, r := range refs {
		args[i] = string(r)
	}
	// the newest order per ref; a rejected one counts until the desk books again
	list, err := loadOrdersBare(ctx, q, `WHERE o.source_ref IN (`+core.Placeholders(len(refs))+`) AND o.status <> ? ORDER BY o.id`,
		append(append([]any{}, args...), Cancelled)...)
	if err != nil {
		return nil, err
	}
	byRef := map[string]Order{}
	for _, o := range list {
		byRef[o.SourceRef] = o
	}
	label, err := carLabels(ctx, q)
	if err != nil {
		return nil, err
	}
	events := map[int64][]Event{}
	if len(byRef) > 0 {
		ids := make([]any, 0, len(byRef))
		for _, o := range byRef {
			ids = append(ids, o.ID)
		}
		rows, err := q.QueryContext(ctx, `SELECT order_id, id, ts, COALESCE(user_id, 0), user_name, kind, status, note FROM transport_order_events
			WHERE order_id IN (`+core.Placeholders(len(ids))+`) ORDER BY id`, ids...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var oid int64
			var e Event
			if err := rows.Scan(&oid, &e.ID, &e.TS, &e.UserID, &e.UserName, &e.Kind, &e.Status, &e.Note); err != nil {
				rows.Close()
				return nil, err
			}
			events[oid] = append(events[oid], e)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	held := map[string]holdRow{}
	hrows, err := readHolds(ctx, q, `ref IN (`+core.Placeholders(len(refs))+`) AND until > ?`, append(append([]any{}, args...), now.Unix())...)
	if err != nil {
		return nil, err
	}
	for _, h := range hrows {
		if _, seen := held[h.Ref]; !seen || h.PlaceID != 0 { // the place when the hold has one
			held[h.Ref] = h
		}
	}
	for _, ref := range refs {
		o, ok := byRef[string(ref)]
		if !ok {
			if h, ok := held[string(ref)]; ok {
				out[ref] = holdState(h)
			}
			continue
		}
		st := orderState(o, label)
		for _, e := range events[o.ID] {
			if e.UserID == o.SubmittedByID && e.Kind != "bumped" {
				continue // the desk's own steps are in the client order's history already
			}
			line := eventLabel(e)
			if e.Kind != "bumped" { // whose order took the car is another division's business
				line = e.UserName + ": " + line
			}
			if n := strings.TrimSpace(e.Note); n != "" {
				line += " — " + strings.ReplaceAll(n, "\n", "; ")
			}
			st.Changes = append(st.Changes, line)
		}
		out[ref] = st
	}
	return out, nil
}

func (p *provider) Availability(ctx context.Context, q core.Querier, date string, exclude core.BookingRef, orgID int64, now time.Time) (core.Availability, error) {
	out := core.Availability{Date: date, StepMinutes: StepMinutes, RitualMinutes: RitualMinutes, TripMinutes: TripMinutes,
		Places: []core.PlaceSlots{}, Cars: []core.CarSlots{}}
	if !core.ValidDate(date) {
		return out, errBadDate
	}
	day, _ := time.Parse("2006-01-02", date)
	dayEnd := day.AddDate(0, 0, 1)
	// The same list the busy check reads: what is free here is what a booking accepts.
	blocks, err := busyBlocks(ctx, q, date, now)
	if err != nil {
		return out, err
	}
	byKey := map[string][]core.BusySpan{}
	other := map[string][]Booking{} // what blocks the asking order (not its own hold or booking)
	for _, b := range blocks {
		if !b.Start.Before(dayEnd) || !day.Before(b.End) {
			continue
		}
		mine := exclude != "" && ((b.Hold && b.HoldRef == string(exclude)) || (b.OrderID != 0 && b.SourceRef == string(exclude)))
		label := ""
		switch {
		case b.Hold:
			label = "Резерв"
		case b.RunID != 0:
			label = "Рейс продукції"
		case b.OrgID == orgID:
			label = b.Deceased
		}
		key := b.Key()
		byKey[key] = append(byKey[key], core.BusySpan{Start: hhmm(day, b.Start), End: hhmm(day, b.End), Hold: b.Hold, Mine: mine, Label: label})
		if !mine {
			other[key] = append(other[key], b.Booking)
		}
	}
	for k := range byKey {
		sort.SliceStable(byKey[k], func(i, j int) bool { return byKey[k][i].Start < byKey[k][j].Start })
	}
	cars, err := ListCars(ctx, q, false)
	if err != nil {
		return out, err
	}
	for _, c := range cars {
		busy := byKey[(Booking{Car: c.Plate}).Key()]
		if busy == nil {
			busy = []core.BusySpan{}
		}
		out.Cars = append(out.Cars, core.CarSlots{ID: c.ID, Plate: c.Display(), Label: c.Label, Busy: busy})
	}
	places, err := ListPlaces(ctx, q)
	if err != nil {
		return out, err
	}
	for _, pl := range places {
		if !pl.Active {
			continue
		}
		key := (Booking{PlaceID: pl.ID}).Key()
		ps := core.PlaceSlots{ID: pl.ID, Kind: pl.Kind, Name: pl.Name, Address: pl.Address, Busy: byKey[key], FreeStarts: []string{}}
		if ps.Busy == nil {
			ps.Busy = []core.BusySpan{}
		}
		if !pl.RitualKind() {
			// Cemeteries: listed for the final-point picker; nothing is booked there, no ritual starts.
			out.Places = append(out.Places, ps)
			continue
		}
		for m := firstRitualStart; m+RitualMinutes <= 24*60; m += StepMinutes {
			start := day.Add(time.Duration(m) * time.Minute)
			cand := Booking{PlaceID: pl.ID, Start: start, End: start.Add(RitualLength)}
			free := true
			for _, b := range other[key] {
				if cand.Overlaps(b) {
					free = false
					break
				}
			}
			if free {
				ps.FreeStarts = append(ps.FreeStarts, start.Format("15:04"))
			}
		}
		out.Places = append(out.Places, ps)
	}
	return out, nil
}
