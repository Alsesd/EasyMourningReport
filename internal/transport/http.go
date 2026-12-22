package transport

import (
	"context"
	"database/sql"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"legkyi/internal/core"
)

type orgRefDTO struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type transportStatusDTO struct {
	Ready   bool   `json:"ready"`
	Message string `json:"message"`
}

type deliveryDTO struct {
	CarNumber   string   `json:"car_number"`
	CarID       *int64   `json:"car_id"`
	Departure   string   `json:"departure"`
	Time        string   `json:"time"`
	Destination string   `json:"destination"`
	Stops       []string `json:"stops"`
}

type carriersDTO struct {
	CarNumber      string    `json:"car_number"`
	CarID          *int64    `json:"car_id"`
	Departure      string    `json:"departure"`
	Count          int       `json:"count"`
	Time           string    `json:"time"`
	CemeteryNumber string    `json:"cemetery_number"`
	Stops          []string  `json:"stops"`
	Bearers        []string  `json:"bearers"`
	Final          *finalDTO `json:"final"` // null on old rows (they show cemetery_number)
	// TimeFromRitual: the carrying time is the ritual's end (computed, not typed).
	TimeFromRitual bool `json:"time_from_ritual"`
}

type finalDTO struct {
	Kind    string `json:"kind"`
	PlaceID *int64 `json:"place_id"`
	Place   string `json:"place"`
}

type ritualDTO struct {
	PlaceID   *int64 `json:"place_id"`
	Place     string `json:"place"`
	PlaceKind string `json:"place_kind"`
	Time      string `json:"time"`
	End       string `json:"end"`
	Minutes   int    `json:"minutes"`
}

// carBookingDTO is one block of a car the order holds (times "YYYY-MM-DDTHH:MM", wall clock).
type carBookingDTO struct {
	CarNumber string `json:"car_number"`
	CarID     *int64 `json:"car_id"`
	Start     string `json:"start"`
	End       string `json:"end"`
	Part      string `json:"part"`
}

const slotLayout = "2006-01-02T15:04"

type orderEventDTO struct {
	TS       string `json:"ts"`
	UserName string `json:"user_name"`
	Kind     string `json:"kind"`
	Status   string `json:"status"`
	Note     string `json:"note"`
}

type transportOrderDTO struct {
	ID           int64           `json:"id"`
	Kind         string          `json:"kind"`
	Organisation orgRefDTO       `json:"organisation"`
	ServiceDate  string          `json:"service_date"`
	Deceased     string          `json:"deceased"`
	Notes        string          `json:"notes"`
	SameCar      bool            `json:"same_car"`
	Military     bool            `json:"military"`
	Status       string          `json:"status"`
	ReplyNote    string          `json:"reply_note"`
	Delivery     *deliveryDTO    `json:"delivery"`
	Ritual       *ritualDTO      `json:"ritual"`
	Carriers     *carriersDTO    `json:"carriers"`
	TripMinutes  int             `json:"trip_minutes"`
	CarBookings  []carBookingDTO `json:"car_bookings"`
	CanOverride  bool            `json:"can_override"`
	SortTime     string          `json:"sort_time"`
	SubmittedBy  string          `json:"submitted_by"`
	CreatedAt    string          `json:"created_at"`
	UpdatedAt    string          `json:"updated_at"`
	CanEdit      bool            `json:"can_edit"`
	NextStatuses []string        `json:"next_statuses"`
	Events       []orderEventDTO `json:"events"`
	// Cargo is the manifest of the goods this order carries: one entry, the order's own organisation.
	Cargo []manifestEntryDTO `json:"cargo"`
}

// api holds the platform services the handlers use (core.Services is all the module gets from the shell).
type api struct{ core.Services }

// routes lists the module's endpoints; the shell registers each behind its permission check.
func routes(s core.Services) []core.Route {
	a := &api{s}
	anyCode := []string{Create, ViewAll, Manage, Override}
	create := []string{Create}
	manage := []string{Manage}
	staff := []string{ViewAll, Manage, Override}
	return []core.Route{
		{Method: "GET", Path: "/transport/status", Codes: anyCode, Handler: func(w http.ResponseWriter, r *http.Request, p *core.Caller) error {
			core.WriteJSON(w, http.StatusOK, transportStatusDTO{true, "Замовлення транспорту: створюйте записи на день і стежте за відповіддю диспетчера."})
			return nil
		}},
		{Method: "GET", Path: "/transport/orders", Codes: anyCode, Handler: a.listTransportOrders},
		{Method: "GET", Path: "/transport/days", Codes: anyCode, Handler: a.listTransportDays},
		{Method: "GET", Path: "/transport/orders/{oid}", Codes: anyCode, Handler: a.readTransportOrder},
		{Method: "POST", Path: "/transport/orders", Codes: create, Member: true, Handler: a.createTransportOrder},
		{Method: "PUT", Path: "/transport/orders/{oid}", Codes: create, Member: true, Handler: a.updateTransportOrder},
		{Method: "POST", Path: "/transport/orders/{oid}/cancel", Codes: create, Member: true, Handler: a.cancelTransportOrder},
		{Method: "PUT", Path: "/transport/orders/{oid}/bearers", Codes: manage, Handler: a.setTransportBearers},
		{Method: "POST", Path: "/transport/orders/{oid}/status", Codes: manage, Handler: a.setTransportOrderStatus},
		{Method: "PATCH", Path: "/transport/orders/{oid}/assignment", Codes: manage, Handler: a.assignTransportOrder},
		{Method: "PUT", Path: "/transport/orders/{oid}/override", Codes: []string{Override}, Handler: a.overrideTransportOrder},
		{Method: "PUT", Path: "/transport/orders/{oid}/cargo", Codes: manage, Handler: a.putOrderCargo},
		{Method: "GET", Path: "/transport/cars", Codes: anyCode, Handler: a.listCars},
		{Method: "POST", Path: "/transport/cars", Codes: manage, Handler: a.createCar},
		{Method: "PATCH", Path: "/transport/cars/{cid}", Codes: manage, Handler: a.updateCar},
		{Method: "GET", Path: "/transport/places", Codes: anyCode, Handler: a.listPlaces},
		{Method: "POST", Path: "/transport/places", Codes: manage, Handler: a.createPlace},
		{Method: "PATCH", Path: "/transport/places/{pid}", Codes: manage, Handler: a.updatePlace},
		{Method: "GET", Path: "/transport/schedule", Codes: anyCode, Handler: a.schedule},
		{Method: "GET", Path: "/transport/catalog", Codes: anyCode, Handler: a.getCatalog},
		{Method: "GET", Path: "/transport/product-requests", Codes: anyCode, Handler: a.listRequests},
		{Method: "POST", Path: "/transport/product-requests", Codes: create, Member: true, Handler: a.createRequest},
		{Method: "PATCH", Path: "/transport/product-requests/{rid}", Codes: create, Member: true, Handler: a.updateRequest},
		{Method: "POST", Path: "/transport/product-requests/{rid}/cancel", Codes: create, Member: true, Handler: a.cancelRequest},
		{Method: "POST", Path: "/transport/product-requests/{rid}/reject", Codes: manage, Handler: a.rejectRequest},
		{Method: "GET", Path: "/transport/runs", Codes: anyCode, Handler: a.listRuns},
		{Method: "POST", Path: "/transport/runs", Codes: manage, Handler: a.createRun},
		{Method: "PATCH", Path: "/transport/runs/{rid}", Codes: manage, Handler: a.updateRun},
		{Method: "POST", Path: "/transport/runs/{rid}/status", Codes: manage, Handler: a.setRunStatus},
		{Method: "GET", Path: "/transport/board", Codes: staff, Handler: a.board},
	}
}

// seesAll: whoever holds view_all, manage or override sees every division's orders (a dispatcher may belong to a
// division or to none); everyone else only their own division's.
func seesAll(p *core.Caller) bool {
	return p.Can(ViewAll, Manage, Override)
}

// viewScope is the organisation a list is limited to: a desk its own (403 without one), staff the one asked for, or
// 0 for every organisation.
func viewScope(p *core.Caller, asked *int64) (int64, error) {
	if !seesAll(p) {
		if p.Org == nil {
			return 0, core.HTTPError{Status: 403, Detail: "Недостатньо прав для цієї дії."}
		}
		return p.Org.ID, nil
	}
	if asked != nil {
		return *asked, nil
	}
	return 0, nil
}

// seesHistory: the order history is for staff.
func seesHistory(p *core.Caller) bool { return seesAll(p) }

// canEdit reports whether the caller may edit or cancel the order in transport (the checks of updateTransportOrder):
// an order of their own division that the dispatcher has not answered and that was not booked from a client order.
func canEdit(o Order, p *core.Caller) bool {
	return p.Org != nil && p.Org.ID == o.OrganisationID && o.SourceRef == "" && (o.Status == Submitted || o.Status == Bumped) && p.Can(Create)
}

func (a *api) orderDTO(o Order, p *core.Caller, events []Event) transportOrderDTO {
	d := transportOrderDTO{
		ID: o.ID, Kind: "deceased", Organisation: orgRefDTO{o.OrganisationID, o.OrganisationName},
		ServiceDate: o.ServiceDate, Deceased: o.Deceased, Notes: o.Notes, SameCar: o.SameCar(), Military: o.Military, Status: o.Status, ReplyNote: o.ReplyNote,
		SortTime: o.SortTime(), SubmittedBy: o.SubmittedByName,
		CreatedAt: core.ServedTime(time.Unix(o.CreatedAt, 0)), UpdatedAt: core.ServedTime(time.Unix(o.UpdatedAt, 0)),
		CanEdit:      canEdit(o, p),
		NextStatuses: []string{}, Events: []orderEventDTO{},
		Cargo: []manifestEntryDTO{{OrganisationID: o.OrganisationID, OrganisationName: o.OrganisationName, Place: o.OrganisationName, Lines: cargoDTOs(o.Cargo)}},
	}
	d.TripMinutes, d.CanOverride, d.CarBookings = o.TripMinutes, p.Can(Override), []carBookingDTO{}
	if o.Delivery != nil {
		d.Delivery = &deliveryDTO{o.Delivery.CarNumber, idPtr(o.Delivery.CarID), o.Delivery.Departure, o.Delivery.Time, o.Delivery.Destination, o.Delivery.Stops}
	}
	if rt := o.Ritual; rt != nil {
		d.Ritual = &ritualDTO{PlaceID: idPtr(rt.PlaceID), Place: rt.Place, PlaceKind: rt.PlaceKind, Time: rt.Time, End: rt.End(), Minutes: rt.Minutes}
	}
	if c := o.Carriers; c != nil {
		d.Carriers = &carriersDTO{CarNumber: c.CarNumber, CarID: idPtr(c.CarID), Departure: c.Departure, Count: c.Count, Time: c.Time,
			CemeteryNumber: c.CemeteryNumber, Stops: c.Stops, Bearers: c.Bearers, TimeFromRitual: o.Ritual != nil && c.Time == o.Ritual.End()}
		if c.Final != nil {
			d.Carriers.Final = &finalDTO{c.Final.Kind, idPtr(c.Final.PlaceID), c.Final.Place}
		}
	}
	for _, b := range orderBookings(o) {
		if b.IsCar() && showsCarBlock(o.Status) {
			d.CarBookings = append(d.CarBookings, carBookingDTO{b.CarText, idPtr(b.CarID), b.Start.Format(slotLayout), b.End.Format(slotLayout), b.Part})
		}
	}
	if p.Can(Manage) {
		d.NextStatuses = append(d.NextStatuses, ManagerNext[o.Status]...)
	}
	for _, e := range events {
		d.Events = append(d.Events, orderEventDTO{core.ServedTime(time.Unix(e.TS, 0)), e.UserName, e.Kind, e.Status, e.Note})
	}
	return d
}

// loadOrder resolves an order the caller may see; other divisions' orders answer 404 unless the caller may
// see every division's orders.
func (a *api) loadOrder(r *http.Request, q core.Querier, p *core.Caller, id int64) (Order, error) {
	return a.findOrder(r, q, p, id, seesAll(p))
}

// loadOwnOrder resolves an order of the caller's own division only. Editing and cancelling use it: seeing every
// division's orders (manage, view_all) never lets someone rewrite another division's order.
func (a *api) loadOwnOrder(r *http.Request, q core.Querier, p *core.Caller, id int64) (Order, error) {
	return a.findOrder(r, q, p, id, false)
}

func (a *api) findOrder(r *http.Request, q core.Querier, p *core.Caller, id int64, all bool) (Order, error) {
	o, err := GetOrder(r.Context(), q, id)
	if errors.Is(err, ErrNotFound) || (err == nil && !all && (p.Org == nil || o.OrganisationID != p.Org.ID)) {
		return o, core.HTTPError{Status: 404, Detail: "Замовлення не знайдено."}
	}
	return o, err
}

// reloadOrder reads an order after a change for the reply, with its history when asked.
func (a *api) reloadOrder(r *http.Request, p *core.Caller, id int64, history bool) (transportOrderDTO, error) {
	o, err := a.loadOrder(r, a.Read, p, id)
	if err != nil {
		return transportOrderDTO{}, err
	}
	var events []Event
	if history {
		if events, err = OrderEvents(r.Context(), a.Read, id); err != nil {
			return transportOrderDTO{}, err
		}
	}
	return a.orderDTO(o, p, events), nil
}

// sendOrder replies with the order (reloadOrder).
func (a *api) sendOrder(w http.ResponseWriter, r *http.Request, p *core.Caller, id int64, history bool) error {
	d, err := a.reloadOrder(r, p, id, history)
	if err != nil {
		return err
	}
	core.WriteJSON(w, http.StatusOK, d)
	return nil
}

// zone is the business time zone (APP_TIMEZONE), whatever the machine runs in.
func (a *api) zone() *time.Location { return core.ZoneOf(a.Services) }

func (a *api) today() string { return a.Now().In(a.zone()).Format("2006-01-02") }

var errBadDate = core.HTTPError{Status: 400, Detail: "Дата має мати вигляд 2026-10-31"}

// dateOrToday reads the day of a query: today when empty, else a YYYY-MM-DD date.
func (a *api) dateOrToday(date string) (string, error) {
	if date == "" {
		return a.today(), nil
	}
	if !ValidDate(date) {
		return "", errBadDate
	}
	return date, nil
}

// orderFilter reads the day or range of a list request (date=, or from= and to=; today without either) and
// limits it to what the caller may see: a desk only its own division, staff every division or the one asked for.
func (a *api) orderFilter(r *http.Request, p *core.Caller) (Filter, error) {
	pm := core.Query(r)
	date, from, to := pm.String("date"), pm.String("from"), pm.String("to")
	status := pm.String("status")
	org := pm.OptInt("organisation_id")
	if err := pm.Err(); err != nil {
		return Filter{}, err
	}
	if date == "" && from == "" && to == "" {
		date = a.today()
	}
	if date == "" && (from == "" || to == "") {
		return Filter{}, core.HTTPError{Status: 400, Detail: "Вкажіть обидві дати діапазону: from і to."}
	}
	if date != "" {
		from, to = date, date
	}
	for _, v := range []string{from, to} {
		if v != "" && !ValidDate(v) {
			return Filter{}, errBadDate
		}
	}
	if from != "" && to != "" {
		f, _ := time.Parse("2006-01-02", from)
		t, _ := time.Parse("2006-01-02", to)
		if t.Before(f) || t.Sub(f) > 400*24*time.Hour {
			return Filter{}, core.HTTPError{Status: 400, Detail: "Некоректний діапазон дат."}
		}
	}
	scope, err := viewScope(p, org)
	if err != nil {
		return Filter{}, err
	}
	return Filter{From: from, To: to, Status: status, OrganisationID: scope}, nil
}

func (a *api) listTransportOrders(w http.ResponseWriter, r *http.Request, p *core.Caller) error {
	filter, err := a.orderFilter(r, p)
	if err != nil {
		return err
	}
	orders, err := ListOrders(r.Context(), a.Read, filter)
	if err != nil {
		return err
	}
	out := make([]transportOrderDTO, 0, len(orders))
	for _, o := range orders {
		out = append(out, a.orderDTO(o, p, nil))
	}
	core.WriteJSON(w, http.StatusOK, out)
	return nil
}

type transportDayDTO struct {
	Date  string `json:"date"`
	Total int    `json:"total"`
	// Open: orders still being worked on (submitted, accepted, in progress, car taken).
	Open int `json:"open"`
	// Attention: orders waiting for this caller. A dispatcher answers the submitted ones; a desk re-sends the
	// orders whose car was taken.
	Attention int `json:"attention"`
	// MilitaryOpen: open military orders (they take a car from an ordinary order).
	MilitaryOpen int            `json:"military_open"`
	ByStatus     map[string]int `json:"by_status"`
	// RequestsOpen: product requests needed that day that are not fully planned; Runs: goods runs of the day
	// (not cancelled).
	RequestsOpen int `json:"requests_open"`
	Runs         int `json:"runs"`
}

// listTransportDays counts the orders of every day in the range (only days with orders), for the date strip.
func (a *api) listTransportDays(w http.ResponseWriter, r *http.Request, p *core.Caller) error {
	filter, err := a.orderFilter(r, p)
	if err != nil {
		return err
	}
	days, err := CountByDay(r.Context(), a.Read, filter)
	if err != nil {
		return err
	}
	waiting := ""
	switch {
	case p.Can(Manage):
		waiting = Submitted
	case p.Can(Create):
		waiting = Bumped
	}
	byDate := map[string]*transportDayDTO{}
	for _, d := range days {
		dto := &transportDayDTO{Date: d.Date, ByStatus: d.ByStatus, MilitaryOpen: d.MilitaryOpen}
		for s, n := range d.ByStatus {
			dto.Total += n
			if Open(s) {
				dto.Open += n
			}
		}
		if waiting != "" {
			dto.Attention = d.ByStatus[waiting]
		}
		byDate[d.Date] = dto
	}
	day := func(date string) *transportDayDTO {
		if byDate[date] == nil {
			byDate[date] = &transportDayDTO{Date: date, ByStatus: map[string]int{}}
		}
		return byDate[date]
	}
	// Days with only goods runs or only open product requests appear too.
	runs, err := ListRuns(r.Context(), a.Read, RunFilter{From: filter.From, To: filter.To, OrganisationID: filter.OrganisationID})
	if err != nil {
		return err
	}
	for _, run := range runs {
		if run.Status != RunCancelled {
			day(run.ServiceDate).Runs++
		}
	}
	where, args := "WHERE r.status = ? AND r.need_date >= ? AND r.need_date <= ?", []any{RequestSubmitted, filter.From, filter.To}
	if filter.OrganisationID != 0 {
		where += " AND r.organisation_id = ?"
		args = append(args, filter.OrganisationID)
	}
	reqs, err := LoadRequests(r.Context(), a.Read, where, args...)
	if err != nil {
		return err
	}
	for _, q := range reqs {
		if q.Open() {
			day(q.NeedDate).RequestsOpen++
		}
	}
	out := make([]transportDayDTO, 0, len(byDate))
	for _, d := range slices.Sorted(maps.Keys(byDate)) {
		out = append(out, *byDate[d])
	}
	core.WriteJSON(w, http.StatusOK, out)
	return nil
}

func (a *api) readTransportOrder(w http.ResponseWriter, r *http.Request, p *core.Caller) error {
	pm := core.Query(r)
	id := pm.PathInt("oid")
	if err := pm.Err(); err != nil {
		return err
	}
	return a.sendOrder(w, r, p, id, seesHistory(p))
}

// stopNames reads and checks a list of stop names.
func stopNames(b *core.Body) []string {
	raw := b.StringList("stops", 10)
	out := make([]string, 0, len(raw))
	for _, s := range raw {
		s = strings.TrimSpace(s)
		if n := utf8.RuneCountInString(s); n < 1 || n > 200 {
			b.Fail("stops", "Кожна зупинка — від 1 до 200 символів", "value_error")
			break
		}
		out = append(out, s)
	}
	return out
}

// reqString reads a required text field; blanks do not count as an answer.
func reqString(b *core.Body, name string, max int) string {
	v := strings.TrimSpace(b.String(name, 1, max))
	if v == "" {
		if b.Has(name) {
			b.Fail(name, "Поле обов’язкове", "value_error")
		}
	}
	return v
}

func timeField(b *core.Body, name string) string {
	t := strings.TrimSpace(b.String(name, 1, 5))
	if t != "" && !ValidTime(t) {
		b.Fail(name, "Час має мати вигляд ГГ:ХХ", "value_error")
	}
	return t
}

// optTime reads an optional HH:MM time ("" when absent or empty).
func optTime(b *core.Body, name string) string {
	t := strings.TrimSpace(b.OptString(name, "", 5))
	if t != "" && !ValidTime(t) {
		b.Fail(name, "Час має мати вигляд ГГ:ХХ", "value_error")
	}
	return t
}

// readOrder reads the content of an order body (errors collect in the body). override is the manual override path:
// the carriers' time may be given with a ritual (it is used as is), departures are kept when given, the final point
// may be left out (an old order keeps its cemetery number) and the midnight rule is not applied.
func readOrder(body *core.Body, override bool) Input {
	in := Input{
		ServiceDate: strings.TrimSpace(body.String("service_date", 10, 10)),
		Deceased:    reqString(body, "deceased", 200),
		Notes:       strings.TrimSpace(body.OptString("notes", "", 1000)),
		Military:    body.OptBool("military", false),
	}
	if in.ServiceDate != "" && !ValidDate(in.ServiceDate) {
		body.Fail("service_date", "Дата має мати вигляд 2026-10-31", "value_error")
	}
	if rb := body.Object("ritual"); rb != nil {
		in.Ritual = &Ritual{PlaceID: rb.Int("place_id", 1, false), Time: timeField(rb, "time"), Minutes: RitualMinutes}
		if !override && ValidTime(in.Ritual.Time) && !endsByMidnight(in.Ritual.Time, RitualMinutes) {
			rb.Fail("time", "Прощання має закінчитися до півночі", "value_error")
		}
	}
	if d := body.Object("delivery"); d != nil {
		car, id := carFields(d)
		in.Delivery = &Delivery{
			CarNumber: car,
			CarID:     id,
			Departure: reqString(d, "departure", 300),
			Time:      timeField(d, "time"),
			Stops:     stopNames(d),
		}
		if in.Ritual != nil { // the ritual's place when omitted
			in.Delivery.Destination = strings.TrimSpace(d.OptString("destination", "", 300))
		} else {
			in.Delivery.Destination = reqString(d, "destination", 300)
		}
	}
	if c := body.Object("carriers"); c != nil {
		n := c.Int("count", 1, false)
		if !ValidCrew(int(n)) {
			c.Fail("count", "Бригада виносу — 4 або 6 осіб", "value_error")
		}
		car, id := carFields(c)
		in.Carriers = &Carriers{CarNumber: car, CarID: id, Count: int(n), Stops: stopNames(c)}
		switch {
		case in.Ritual != nil && !override: // the carrying starts when the ritual ends: an input time is ignored
		case in.Ritual != nil:
			in.Carriers.Time = optTime(c, "time")
		default:
			in.Carriers.Time = timeField(c, "time")
		}
		if fb := c.Object("final"); fb != nil {
			in.Carriers.Final = &Final{Kind: fb.Literal("kind", FinalCemetery, FinalCremation), PlaceID: fb.Int("place_id", 1, false)}
		} else if !override {
			c.Fail("final", "Оберіть кінцевий пункт: кладовище або морг (кремація)", "missing")
		}
		in.SameCar = c.OptBool("same_car", false)
		// With a ritual the carriers leave from its place; otherwise from where the delivery ends unless the desk
		// names another place.
		dep := strings.TrimSpace(c.OptString("departure", "", 300))
		switch {
		case in.Ritual != nil && !override:
		case dep != "":
			in.Carriers.Departure = dep
		case in.Ritual != nil:
		case in.Delivery != nil && in.Delivery.Destination != "":
			in.Carriers.Departure = in.Delivery.Destination
		default:
			c.Fail("departure", "Поле обов’язкове", "value_error")
		}
	}
	return in
}

var errNoParts = core.FormError{Message: "Додайте доставку, винос або обидва пункти."}

// parseOrder validates a submitted order. At least one of delivery and carriers is required (a ritual alone is not
// an order for transport).
func parseOrder(r *http.Request) (Input, error) {
	body, err := core.ReadBody(r)
	if err != nil {
		return Input{}, err
	}
	in := readOrder(body, false)
	if err := body.Err(); err != nil {
		return in, err
	}
	if in.Delivery == nil && in.Carriers == nil {
		return in, errNoParts
	}
	return in, nil
}

func seqError(errs []core.FieldError, part, field, msg string) []core.FieldError {
	return append(errs, core.FieldError{Loc: []any{"body", part, field}, Msg: msg, Type: "value_error"})
}

// sameCar reports whether both parts of the content are on one car.
func (in Input) sameCar() bool {
	return in.Delivery != nil && in.Carriers != nil && NormCar(in.Delivery.CarNumber) != "" && NormCar(in.Delivery.CarNumber) == NormCar(in.Carriers.CarNumber)
}

// checkSequence applies the order of times on the normal path (after the cars and places are resolved): a ritual
// does not start before the car picks the deceased up, and the same car does not carry before it delivers.
func checkSequence(in Input) error {
	var errs []core.FieldError
	d := in.Delivery
	if r := in.Ritual; r != nil {
		if d != nil && ValidTime(d.Time) && r.Time < d.Time {
			errs = seqError(errs, "ritual", "time", "Прощання не може початися раніше, ніж авто забере померлого ("+d.Time+")")
		}
	} else if in.sameCar() && ValidTime(d.Time) && in.Carriers.Time < d.Time {
		errs = seqError(errs, "carriers", "time", "Винос тим самим авто не може бути раніше доставки ("+d.Time+")")
	}
	if len(errs) > 0 {
		return core.ValidationError{Errs: errs}
	}
	return nil
}

// prepareOrder settles cars and places of a desk's input and checks the order of times (inside the write tx).
func prepareOrder(ctx context.Context, tx *sql.Tx, in *Input, old *Order) error {
	keepCars, keepPlaces := map[int64]bool{}, map[int64]bool{}
	if old != nil {
		keepCars, keepPlaces = old.carIDs(), old.placeIDs()
	}
	if err := resolvePlaces(ctx, tx, in, keepPlaces, false); err != nil {
		return err
	}
	if err := resolveCars(ctx, tx, in, keepCars); err != nil {
		return err
	}
	in.TripMinutes = TripMinutes
	return checkSequence(*in)
}

func (a *api) createTransportOrder(w http.ResponseWriter, r *http.Request, p *core.Caller) error {
	in, err := parseOrder(r)
	if err != nil {
		return err
	}
	ip, name := a.ClientIP(r), p.DisplayName()
	var id int64
	err = a.Write(r.Context(), func(tx *sql.Tx) error {
		var err error
		if err = prepareOrder(r.Context(), tx, &in, nil); err != nil {
			return err
		}
		if err = a.claimOrder(r.Context(), tx, in, 0, p, name, ip); err != nil {
			return err
		}
		if id, err = CreateOrder(r.Context(), tx, p.Org.ID, p.ID, name, in, a.Now()); err != nil {
			return err
		}
		if err := a.Audit(tx, ip, p, "створено замовлення транспорту", in.Deceased+" · "+in.ServiceDate+militaryMark(in.Military)); err != nil {
			return err
		}
		title := "Нове замовлення транспорту"
		if in.Military {
			title = "Нове ВІЙСЬКОВЕ замовлення транспорту"
		}
		return a.NotifyHolders(r.Context(), tx, p.ID, 0, []string{Manage}, "transport.new", title, orderLine(p.Org.Name, in), "/admin/transport")
	})
	if err != nil {
		return err
	}
	return a.sendOrder(w, r, p, id, false)
}

var errCarRequired = core.HTTPError{Status: 409, Code: "car_required",
	Detail: "Призначте авто для кожної частини замовлення, перш ніж прийняти його."}

// errFromClientOrder: an order booked from the order desk (orders dev) changes only through that client order.
var errFromClientOrder = core.HTTPError{Status: 409, Detail: "Це замовлення оформлене на столі замовлень: змініть або скасуйте його через «Замовлення»."}

var errOrderLocked = core.HTTPError{Status: 409, Detail: "Замовлення вже розглянуто диспетчером, змінити його не можна."}

func (a *api) updateTransportOrder(w http.ResponseWriter, r *http.Request, p *core.Caller) error {
	pm := core.Query(r)
	id := pm.PathInt("oid")
	if err := pm.Err(); err != nil {
		return err
	}
	in, err := parseOrder(r)
	if err != nil {
		return err
	}
	ip, name := a.ClientIP(r), p.DisplayName()
	err = a.Write(r.Context(), func(tx *sql.Tx) error {
		o, err := a.loadOwnOrder(r, tx, p, id)
		if err != nil {
			return err
		}
		if o.SourceRef != "" {
			return errFromClientOrder
		}
		if o.Status != Submitted && o.Status != Bumped {
			return errOrderLocked
		}
		if err := prepareOrder(r.Context(), tx, &in, &o); err != nil {
			return err
		}
		if err := a.claimOrder(r.Context(), tx, in, id, p, name, ip); err != nil {
			return err
		}
		if err := UpdateOrder(r.Context(), tx, id, p.ID, name, in, a.Now()); err != nil {
			return err
		}
		if err := a.Audit(tx, ip, p, "змінено замовлення транспорту", in.Deceased+" · "+in.ServiceDate+militaryMark(in.Military)); err != nil {
			return err
		}
		if o.Status == Bumped { // sent again after the car was taken: the dispatchers should look again
			return a.NotifyHolders(r.Context(), tx, p.ID, 0, []string{Manage}, "transport.new", "Замовлення надіслано знову", orderLine(p.Org.Name, in), "/admin/transport")
		}
		return nil
	})
	if err != nil {
		return err
	}
	return a.sendOrder(w, r, p, id, false)
}

func (a *api) cancelTransportOrder(w http.ResponseWriter, r *http.Request, p *core.Caller) error {
	pm := core.Query(r)
	id := pm.PathInt("oid")
	if err := pm.Err(); err != nil {
		return err
	}
	ip, name := a.ClientIP(r), p.DisplayName()
	err := a.Write(r.Context(), func(tx *sql.Tx) error {
		o, err := a.loadOwnOrder(r, tx, p, id)
		if err != nil {
			return err
		}
		if o.SourceRef != "" {
			return errFromClientOrder
		}
		if o.Status != Submitted && o.Status != Bumped {
			return core.HTTPError{Status: 409, Detail: "Замовлення вже розглянуто диспетчером. Зв’яжіться з ним, щоб скасувати."}
		}
		if err := SetOrderStatus(r.Context(), tx, id, Cancelled, "", p.ID, name, a.Now()); err != nil {
			return err
		}
		if err := a.Audit(tx, ip, p, "скасовано замовлення транспорту", o.Deceased+" · "+o.ServiceDate); err != nil {
			return err
		}
		return a.NotifyHolders(r.Context(), tx, p.ID, 0, []string{Manage}, "transport.cancelled", "Замовлення скасовано",
			core.JoinNames(o.OrganisationName, o.Deceased, o.ServiceDate), "/admin/transport")
	})
	if err != nil {
		return err
	}
	return a.sendOrder(w, r, p, id, false)
}

func (a *api) setTransportOrderStatus(w http.ResponseWriter, r *http.Request, p *core.Caller) error {
	pm := core.Query(r)
	id := pm.PathInt("oid")
	if err := pm.Err(); err != nil {
		return err
	}
	body, err := core.ReadBody(r)
	if err != nil {
		return err
	}
	status := body.Literal("status", Accepted, InProgress, Done, Rejected)
	note := strings.TrimSpace(body.OptString("note", "", 500))
	if err := body.Err(); err != nil {
		return err
	}
	if status == Rejected && note == "" {
		return core.FormError{Message: "Вкажіть причину відмови."}
	}
	ip, name := a.ClientIP(r), p.DisplayName()
	err = a.Write(r.Context(), func(tx *sql.Tx) error {
		o, err := a.loadOrder(r, tx, p, id)
		if err != nil {
			return err
		}
		if !CanSet(o.Status, status) {
			return core.HTTPError{Status: 409, Detail: "Цей статус не можна встановити для замовлення в поточному стані."}
		}
		if (status == Accepted || status == InProgress) && !o.HasCars() {
			return errCarRequired
		}
		if err := SetOrderStatus(r.Context(), tx, id, status, note, p.ID, name, a.Now()); err != nil {
			return err
		}
		if err := a.Audit(tx, ip, p, "змінено статус замовлення транспорту",
			o.OrganisationName+" · "+o.Deceased+" → "+status); err != nil {
			return err
		}
		if o.SubmittedByID == p.ID {
			return nil
		}
		return a.Notify(tx, []int64{o.SubmittedByID}, "transport.status", "Замовлення «"+o.Deceased+"»: "+statusLabel(status),
			core.JoinNames(note, o.ServiceDate), "/admin/transport")
	})
	if err != nil {
		return err
	}
	return a.sendOrder(w, r, p, id, true)
}

// setTransportBearers: the dispatcher names the men who will carry (at most the crew size ordered).
func (a *api) setTransportBearers(w http.ResponseWriter, r *http.Request, p *core.Caller) error {
	pm := core.Query(r)
	id := pm.PathInt("oid")
	if err := pm.Err(); err != nil {
		return err
	}
	body, err := core.ReadBody(r)
	if err != nil {
		return err
	}
	raw := body.StringList("names", 6)
	if err := body.Err(); err != nil {
		return err
	}
	names := make([]string, 0, len(raw))
	for _, n := range raw {
		n = strings.TrimSpace(n)
		if c := utf8.RuneCountInString(n); c < 1 || c > 100 {
			return core.FormError{Message: "Кожне прізвище — від 1 до 100 символів."}
		}
		names = append(names, n)
	}
	ip, name := a.ClientIP(r), p.DisplayName()
	err = a.Write(r.Context(), func(tx *sql.Tx) error {
		o, err := a.loadOrder(r, tx, p, id)
		if err != nil {
			return err
		}
		if o.Carriers == nil {
			return core.HTTPError{Status: 409, Detail: "У замовленні немає виносу."}
		}
		if o.Status == Rejected || o.Status == Cancelled {
			return core.HTTPError{Status: 409, Detail: "Замовлення відхилено або скасовано."}
		}
		if len(names) > o.Carriers.Count {
			return core.FormError{Message: "Носіїв більше, ніж замовлено (" + strconv.Itoa(o.Carriers.Count) + ")."}
		}
		if err := SetBearers(r.Context(), tx, id, names, p.ID, name, a.Now()); err != nil {
			return err
		}
		return a.Audit(tx, ip, p, "призначено носіїв замовлення транспорту",
			o.OrganisationName+" · "+o.Deceased+" · "+strings.Join(names, ", "))
	})
	if err != nil {
		return err
	}
	return a.sendOrder(w, r, p, id, true)
}

func militaryMark(m bool) string {
	if m {
		return " · військове"
	}
	return ""
}

// claimOrder books the cars and the ritual place of an order (excludeID is the order itself on an edit; 0 for a
// new one) inside the writer's transaction. A place that is already taken refuses everybody (a military order too),
// before anything is bumped. An ordinary order that meets an active order or goods run on the same car is refused
// with 409. A military order refuses only when the car is already taken for the army, by a goods run or is out on a
// trip (in_progress); otherwise it takes the car: each order it meets is bumped, which keeps the order (and its
// hall), drops its car and tells the desk (history and audit).
func (a *api) claimOrder(ctx context.Context, tx *sql.Tx, in Input, excludeID int64, p *core.Caller, name, ip string) error {
	conflicts, err := FindConflicts(ctx, tx, in, excludeID, a.Now())
	if err != nil || len(conflicts) == 0 {
		return err
	}
	for _, c := range conflicts {
		if c.Place {
			return core.HTTPError{Status: 409, Detail: placeBusyText(c, a.zone())}
		}
	}
	if !in.Military {
		return core.HTTPError{Status: 409, Detail: busyText(conflicts[0], a.zone())}
	}
	for _, c := range conflicts {
		if c.Hold { // a reservation is not an order: there is nothing to bump, the desk must wait or choose another car
			return core.HTTPError{Status: 409, Detail: busyText(c, a.zone())}
		}
	}
	for _, c := range conflicts {
		if c.RunID != 0 { // a goods run has no "bumped" state: the army cannot take its car
			return core.HTTPError{Status: 409, Detail: busyText(c, a.zone())}
		}
		if c.Military {
			return core.HTTPError{Status: 409, Detail: "Авто " + c.Car + " уже зайняте іншим військовим замовленням: " + c.Span() + "."}
		}
		if c.Status == InProgress {
			return core.HTTPError{Status: 409, Detail: "Авто " + c.Car + " уже виконує замовлення (" + c.Span() + "), зняти його не можна. Зв’яжіться з диспетчером."}
		}
	}
	for _, c := range conflicts {
		o, err := GetOrder(ctx, tx, c.OrderID)
		if err != nil {
			return err
		}
		note := "Авто знято під військове замовлення. Змініть авто чи час і надішліть замовлення знову."
		if err := Bump(ctx, tx, c.OrderID, note, p.ID, name, a.Now()); err != nil {
			return err
		}
		if err := a.Audit(tx, ip, p, "знято авто із замовлення транспорту",
			o.OrganisationName+" · "+o.Deceased+" · "+c.Car+" → військове замовлення"); err != nil {
			return err
		}
		if err := a.Notify(tx, []int64{o.SubmittedByID}, "transport.bumped", "Авто знято з вашого замовлення",
			core.JoinNames(o.Deceased, o.ServiceDate, "авто "+c.Car+" передано військовому замовленню"), "/admin/transport"); err != nil {
			return err
		}
	}
	return nil
}

// orderLine is the one-line summary of an order for a notification: desk, deceased, day and the earliest time.
func orderLine(org string, in Input) string {
	o := in.order()
	return core.JoinNames(org, in.Deceased, in.ServiceDate+" "+o.SortTime())
}

func statusLabel(s string) string {
	switch s {
	case Accepted:
		return "прийнято"
	case InProgress:
		return "виконується"
	case Done:
		return "виконано"
	case Rejected:
		return "відхилено"
	}
	return s
}

// board is the dispatcher's one call for a day: orders, goods runs, open product requests and the active fleet.
func (a *api) board(w http.ResponseWriter, r *http.Request, p *core.Caller) error {
	pm := core.Query(r)
	date := pm.String("date")
	if err := pm.Err(); err != nil {
		return err
	}
	date, err := a.dateOrToday(date)
	if err != nil {
		return err
	}
	orders, err := ListOrders(r.Context(), a.Read, Filter{From: date, To: date})
	if err != nil {
		return err
	}
	runs, err := ListRuns(r.Context(), a.Read, RunFilter{From: date, To: date})
	if err != nil {
		return err
	}
	open, err := openRequests(a, r, 0, date)
	if err != nil {
		return err
	}
	cars, err := ListCars(r.Context(), a.Read, false)
	if err != nil {
		return err
	}
	carByID, err := a.carMap(r, a.Read)
	if err != nil {
		return err
	}
	od := make([]transportOrderDTO, 0, len(orders))
	for _, o := range orders {
		od = append(od, a.orderDTO(o, p, nil))
	}
	cd := make([]carDTO, 0, len(cars))
	for _, c := range cars {
		cd = append(cd, carJSON(c))
	}
	core.WriteJSON(w, http.StatusOK, map[string]any{"orders": od, "runs": runsJSON(runs, carByID, 0), "open_requests": requestsJSON(open), "cars": cd})
	return nil
}
