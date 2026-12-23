package transport

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
	"time"

	"legkyi/internal/core"
)

// Fixed lengths (the owner's rule): a car trip takes two hours, a ritual one hour. Each order stores its own
// lengths (trip_minutes, ritual_minutes), which are always these on the normal path; only a manual override changes them.
const (
	TripLength    = 2 * time.Hour
	RitualLength  = time.Hour
	TripMinutes   = int(TripLength / time.Minute)
	RitualMinutes = int(RitualLength / time.Minute)
)

// NormCar makes car numbers comparable. It is NormPlate: case, spaces, dashes and dots do not matter and Latin
// lookalikes equal their Cyrillic letters ("АА 1234 ВВ" = "aa-1234-bb"). Every old free-text car matches as before.
func NormCar(s string) string { return NormPlate(s) }

// Booking parts.
const (
	PartRoute    = "route"    // one car does the delivery and the carrying: one block from pickup to the final point
	PartDelivery = "delivery" // the delivery's car
	PartCarry    = "carry"    // the carriers' car (another car than the delivery's)
	PartRitual   = "ritual"   // the ritual's place
	PartRun      = "run"      // a goods run's car
)

// Booking is one block of time a resource (a car or a place) is held. Times are wall clock on the service date and
// may run past midnight.
type Booking struct {
	Car     string // normalised plate ("" for a place)
	CarText string // the car as the order spells it
	CarID   int64
	PlaceID int64 // 0 for a car
	Place   string
	Kind    string // the place's kind (mourning_house, morgue) when known
	Part    string
	Start   time.Time
	End     time.Time
}

// Key is the resource the booking holds: "car:<plate>" or "place:<id>".
func (b Booking) Key() string {
	if b.PlaceID != 0 {
		return "place:" + strconv.FormatInt(b.PlaceID, 10)
	}
	return "car:" + b.Car
}

// IsCar reports whether the booking holds a car.
func (b Booking) IsCar() bool { return b.PlaceID == 0 }

// Overlaps: touching ends are free ("exactly two hours apart is free").
func (b Booking) Overlaps(o Booking) bool { return b.Start.Before(o.End) && o.Start.Before(b.End) }

// Span is "09:00–13:00".
func (b Booking) Span() string { return b.Start.Format("15:04") + "–" + b.End.Format("15:04") }

func wallClock(date, at string) (time.Time, bool) {
	t, err := time.Parse("2006-01-02 15:04", date+" "+at)
	return t, err == nil
}

func minutesOr(n, def int) time.Duration {
	if n <= 0 {
		n = def
	}
	return time.Duration(n) * time.Minute
}

// orderBookings lists the blocks an order holds (the rule both the conflict check and the time sheet use):
//   - one car for the delivery and the carrying (normalised plates equal): ONE block from the earlier of the two
//     times to the later one plus the trip (part route);
//   - otherwise the delivery's car [T_d, T_d+trip) and the carriers' car [T_carry, T_carry+trip);
//   - the ritual's place [T_r, T_r+ritual).
//
// Parts without a car (not yet assigned) or with a broken time hold nothing.
func orderBookings(o Order) []Booking {
	trip := minutesOr(o.TripMinutes, TripMinutes)
	var out []Booking
	carBlock := func(car string, id int64, at, part string) (Booking, bool) {
		start, ok := wallClock(o.ServiceDate, at)
		if NormCar(car) == "" || !ok {
			return Booking{}, false
		}
		return Booking{Car: NormCar(car), CarText: strings.TrimSpace(car), CarID: id, Part: part, Start: start, End: start.Add(trip)}, true
	}
	var d, c Booking
	hasD, hasC := false, false
	if o.Delivery != nil {
		d, hasD = carBlock(o.Delivery.CarNumber, o.Delivery.CarID, o.Delivery.Time, PartDelivery)
	}
	if o.Carriers != nil {
		c, hasC = carBlock(o.Carriers.CarNumber, o.Carriers.CarID, o.Carriers.Time, PartCarry)
	}
	switch {
	case hasD && hasC && d.Car == c.Car:
		r := d
		r.Part = PartRoute
		if c.Start.Before(r.Start) {
			r.Start = c.Start
		}
		if c.End.After(r.End) {
			r.End = c.End
		}
		if r.CarID == 0 {
			r.CarID = c.CarID
		}
		out = append(out, r)
	default:
		if hasD {
			out = append(out, d)
		}
		if hasC {
			out = append(out, c)
		}
	}
	if rt := o.Ritual; rt != nil && rt.PlaceID != 0 {
		if start, ok := wallClock(o.ServiceDate, rt.Time); ok {
			out = append(out, Booking{PlaceID: rt.PlaceID, Place: rt.Place, Kind: rt.PlaceKind, Part: PartRitual,
				Start: start, End: start.Add(minutesOr(rt.Minutes, RitualMinutes))})
		}
	}
	return out
}

// runBooking is the block a goods run holds its car: [T, T+trip).
func runBooking(date, car string, carID int64, at string) (Booking, bool) {
	start, ok := wallClock(date, at)
	if NormCar(car) == "" || !ok {
		return Booking{}, false
	}
	return Booking{Car: NormCar(car), CarText: strings.TrimSpace(car), CarID: carID, Part: PartRun, Start: start, End: start.Add(TripLength)}, true
}

// Conflict is an order or goods run that holds the same car or place at an overlapping time.
type Conflict struct {
	OrderID, OrganisationID int64
	RunID                   int64 // set when the car is held by a goods run (OrderID is 0 then)
	Status                  string
	Military                bool
	Place                   bool   // a place (mourning house, morgue), not a car
	PlaceKind               string // the place's kind when Place
	Car                     string // the car as the new order spells it, or the place's name
	Start, End              time.Time
	Day                     time.Time // midnight of the service date the check ran for (zero: unknown)
	// Hold: the resource is reserved by a draft client order for 20 minutes (orders dev), until HoldUntil.
	Hold      bool
	HoldUntil time.Time
}

// Span is the other side's busy block, "09:00–13:00". A time on another day than the one checked is marked, since
// the neighbouring days are read: "00:30 (наступного дня)–02:30 (наступного дня)", "23:30 (напередодні)–01:30".
func (c Conflict) Span() string {
	at := func(t time.Time) string {
		s := t.Format("15:04")
		if c.Day.IsZero() {
			return s
		}
		switch t.Format("2006-01-02") {
		case c.Day.Format("2006-01-02"):
			return s
		case c.Day.AddDate(0, 0, -1).Format("2006-01-02"):
			return s + " (напередодні)"
		case c.Day.AddDate(0, 0, 1).Format("2006-01-02"):
			return s + " (наступного дня)"
		}
		return t.Format("02.01") + " " + s
	}
	return at(c.Start) + "–" + at(c.End)
}

// Statuses that hold a car (done, rejected, cancelled and bumped orders release it). A place is held by bumped
// orders too: a military order takes the car, not the family's hall.
var placeHolderStatuses = []any{Submitted, Accepted, InProgress, Bumped}

func holdsCar(status string) bool {
	return status == Submitted || status == Accepted || status == InProgress
}

func holdsPlace(status string) bool { return holdsCar(status) || status == Bumped }

// showsCarBlock: whether an order's car blocks are shown (on its card and on the time sheet): while it holds the car
// and once done (the car was used). Bumped, rejected and cancelled orders hold no car, so they show none.
func showsCarBlock(status string) bool { return holdsCar(status) || status == Done }

// FindConflicts lists the orders and goods runs (other than the order excludeID) that hold a car or a place of the
// new content at an overlapping time. The parts of one order never clash with each other. Run it in the same
// transaction as the write that follows: with one writer that makes the check-and-book atomic.
// Live holds of draft client orders count as busy until they expire (now).
func FindConflicts(ctx context.Context, q core.Querier, in Input, excludeID int64, now time.Time) ([]Conflict, error) {
	return findConflicts(ctx, q, in.ServiceDate, orderBookings(in.order()), excludeID, 0, "", now)
}

// FindRunConflicts is the same check for a goods run's car (excludeRunID is the run itself on an edit).
func FindRunConflicts(ctx context.Context, q core.Querier, date, car, at string, excludeRunID int64, now time.Time) ([]Conflict, error) {
	var mine []Booking
	if b, ok := runBooking(date, car, 0, at); ok {
		mine = append(mine, b)
	}
	return findConflicts(ctx, q, date, mine, 0, excludeRunID, "", now)
}

// neighbourDays are the day before, the day and the day after (blocks cross midnight).
func neighbourDays(date string) ([]any, bool) {
	day, err := time.Parse("2006-01-02", date)
	if err != nil {
		return nil, false
	}
	return []any{day.AddDate(0, 0, -1).Format("2006-01-02"), date, day.AddDate(0, 0, 1).Format("2006-01-02")}, true
}

// loadOrdersBare reads orders without their stops and cargo (enough for the booking rules).
func loadOrdersBare(ctx context.Context, q core.Querier, where string, args ...any) ([]Order, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+orderColumns+` FROM transport_orders o JOIN organisations org ON org.id = o.organisation_id `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Order
	for rows.Next() {
		o, err := scanOrder(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

func clash(mine, theirs []Booking) (Booking, Booking, bool) {
	for _, m := range mine {
		for _, t := range theirs {
			if m.Key() == t.Key() && m.Overlaps(t) {
				return m, t, true
			}
		}
	}
	return Booking{}, Booking{}, false
}

// busyBlock is a block of time a resource is held, with who holds it: an order (OrderID), a goods run (RunID) or a
// draft client order's live hold (Hold). It is the one list both the busy check (findConflicts) and the pickers
// (the bookings provider's Availability) read, so a picker never offers what a booking would refuse.
type busyBlock struct {
	Booking
	OrderID, OrgID, RunID int64
	Status                string
	Military              bool
	Deceased, SourceRef   string
	Hold                  bool
	HoldRef               string
	HoldUntil             time.Time
}

// busyBlocks lists every block held on the service date and its neighbours (blocks cross midnight): active orders
// (cars while submitted, accepted or in progress; places also while bumped), planned or running goods runs, and live
// holds. Order blocks come first, by order id, then holds, then runs.
func busyBlocks(ctx context.Context, q core.Querier, date string, now time.Time) ([]busyBlock, error) {
	days, ok := neighbourDays(date)
	if !ok {
		return nil, nil
	}
	orders, err := loadOrdersBare(ctx, q, `WHERE o.service_date IN (?, ?, ?) AND o.status IN (?, ?, ?, ?) ORDER BY o.id`,
		append(append([]any{}, days...), placeHolderStatuses...)...)
	if err != nil {
		return nil, err
	}
	var out []busyBlock
	for _, o := range orders {
		for _, b := range orderBookings(o) {
			if (b.IsCar() && holdsCar(o.Status)) || (!b.IsCar() && holdsPlace(o.Status)) {
				out = append(out, busyBlock{Booking: b, OrderID: o.ID, OrgID: o.OrganisationID, Status: o.Status, Military: o.Military,
					Deceased: o.Deceased, SourceRef: o.SourceRef})
			}
		}
	}
	holds, err := liveHolds(ctx, q, days, "", now)
	if err != nil {
		return nil, err
	}
	for _, h := range holds {
		out = append(out, busyBlock{Booking: h.Booking, OrgID: h.OrgID, Hold: true, HoldRef: h.Ref, HoldUntil: h.Until})
	}
	rrows, err := q.QueryContext(ctx, `SELECT id, status, service_date, car_plate, time FROM transport_runs
		WHERE service_date IN (?, ?, ?) AND status IN ('planned', 'in_progress') ORDER BY id`, days...)
	if err != nil {
		return nil, err
	}
	defer rrows.Close()
	for rrows.Next() {
		var id int64
		var status, runDay, plate, at string
		if err := rrows.Scan(&id, &status, &runDay, &plate, &at); err != nil {
			return nil, err
		}
		if b, ok := runBooking(runDay, plate, 0, at); ok {
			out = append(out, busyBlock{Booking: b, RunID: id, Status: status})
		}
	}
	return out, rrows.Err()
}

// findConflicts: the blocks of others that the new blocks (mine) overlap. Per order at most one place clash and one
// car clash (place first: it refuses everybody); each hold and each run that overlaps. excludeOrderID/excludeRunID
// are the order or run being edited, excludeRef a client order whose own hold never blocks it.
func findConflicts(ctx context.Context, q core.Querier, date string, mine []Booking, excludeOrderID, excludeRunID int64, excludeRef string, now time.Time) ([]Conflict, error) {
	if len(mine) == 0 {
		return nil, nil
	}
	blocks, err := busyBlocks(ctx, q, date, now)
	if err != nil || blocks == nil {
		return nil, err
	}
	day, _ := time.Parse("2006-01-02", date) // valid: busyBlocks parsed it
	var placeMine, carMine []Booking
	for _, m := range mine {
		if m.IsCar() {
			carMine = append(carMine, m)
		} else {
			placeMine = append(placeMine, m)
		}
	}
	fill := func(c *Conflict, m, t Booking) {
		c.Start, c.End, c.Day = t.Start, t.End, day
		if m.IsCar() {
			c.Car = m.CarText
			return
		}
		c.Place, c.Car, c.PlaceKind = true, m.Place, m.Kind
		if c.PlaceKind == "" {
			c.PlaceKind = t.Kind
		}
	}
	var out []Conflict
	// orders: group their blocks
	var ids []int64
	byOrder := map[int64][]busyBlock{}
	for _, b := range blocks {
		if b.OrderID != 0 && b.OrderID != excludeOrderID {
			if _, seen := byOrder[b.OrderID]; !seen {
				ids = append(ids, b.OrderID)
			}
			byOrder[b.OrderID] = append(byOrder[b.OrderID], b)
		}
	}
	for _, id := range ids {
		list := byOrder[id]
		theirs := make([]Booking, len(list))
		for i, b := range list {
			theirs[i] = b.Booking
		}
		for _, set := range [][]Booking{placeMine, carMine} {
			if m, t, ok := clash(set, theirs); ok {
				c := Conflict{OrderID: id, OrganisationID: list[0].OrgID, Status: list[0].Status, Military: list[0].Military}
				fill(&c, m, t)
				out = append(out, c)
			}
		}
	}
	for _, b := range blocks {
		switch {
		case b.Hold && b.HoldRef != excludeRef:
			if m, t, ok := clash(mine, []Booking{b.Booking}); ok {
				c := Conflict{OrganisationID: b.OrgID, Hold: true, HoldUntil: b.HoldUntil}
				fill(&c, m, t)
				out = append(out, c)
			}
		}
	}
	for _, b := range blocks {
		if b.RunID != 0 && b.RunID != excludeRunID {
			if m, t, ok := clash(mine, []Booking{b.Booking}); ok {
				c := Conflict{RunID: b.RunID, Status: b.Status}
				fill(&c, m, t)
				out = append(out, c)
			}
		}
	}
	return out, nil
}

// reservedAhead tells an advance booking (it lasts to the end of its day, see Reserve) from a 20-minute hold.
func reservedAhead(until time.Time, zone *time.Location) bool {
	return until.In(zone).Format("15:04:05") == "00:00:00"
}

// placeBusyText explains a place refusal. zone is the business zone: a hold ends at a real moment, unlike the
// bookings, which are wall clock already.
func placeBusyText(c Conflict, zone *time.Location) string {
	if c.Hold && reservedAhead(c.HoldUntil, zone) {
		return "Місце «" + c.Car + "» заброньоване заздалегідь: " + c.Span() + ". Оберіть інший час або місце."
	}
	if c.Hold {
		return "Місце «" + c.Car + "» зарезервоване іншим замовленням до " + c.HoldUntil.In(zone).Format("15:04") + " (" + c.Span() + "). Оберіть інший час або місце."
	}
	if c.PlaceKind == MourningHouse {
		// Halls are usually named «Зал прощання …»: do not say «Зал» twice.
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(c.Car)), "зал") {
			return strings.TrimSpace(c.Car) + " уже зайнятий: " + c.Span() + ". Оберіть інший час або місце."
		}
		return "Зал «" + c.Car + "» уже зайнятий: " + c.Span() + ". Оберіть інший час або місце."
	}
	return "Місце «" + c.Car + "» уже зайняте: " + c.Span() + ". Оберіть інший час або місце."
}

// busyText explains a car refusal (an order or a goods run holds the car).
func busyText(c Conflict, zone *time.Location) string {
	if c.Place {
		return placeBusyText(c, zone)
	}
	if c.Hold {
		return "Авто " + c.Car + " зарезервоване іншим замовленням до " + c.HoldUntil.In(zone).Format("15:04") + " (" + c.Span() + "). Оберіть інший час або авто."
	}
	if c.RunID != 0 {
		return "Авто " + c.Car + " уже зайняте рейсом з доставки продукції: " + c.Span() + ". Оберіть інший час або авто."
	}
	return "Авто " + c.Car + " уже зайняте: " + c.Span() + ". Оберіть інший час або авто."
}

// Bump takes the car away from an order: it becomes bumped (it holds no car, but keeps its ritual place) and keeps
// its history.
func Bump(ctx context.Context, tx *sql.Tx, id int64, note string, userID int64, userName string, now time.Time) error {
	if _, err := tx.ExecContext(ctx, "UPDATE transport_orders SET status = ?, reply_note = ?, updated_at = ? WHERE id = ?",
		Bumped, note, now.Unix(), id); err != nil {
		return err
	}
	return addEvent(ctx, tx, id, now, userID, userName, "bumped", Bumped, note)
}
