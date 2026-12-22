package orders

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"legkyi/internal/core"
)

// Statuses of a client order.
const (
	Draft     = "draft"
	Placed    = "placed"
	Cancelled = "cancelled"
)

// Booking is the desk's choice of the ritual place and the cars (sent to transport as a core.BookingRequest).
type Booking struct {
	Ritual   *RitualPick `json:"ritual"`
	Delivery *TripPick   `json:"delivery"`
	Carriers *TripPick   `json:"carriers"`
	SameCar  bool        `json:"same_car"`
}

// RitualPick is the farewell: a hall or morgue and its start.
type RitualPick struct {
	PlaceID int64  `json:"place_id"`
	Start   string `json:"start"`
}

// TripPick is a car part. Delivery: PlaceID/Departure is where the deceased is picked up, Destination (without a
// ritual) where to. Carriers: FinalKind + PlaceID is the cemetery or the crematorium morgue, Count the men.
type TripPick struct {
	PlaceID     int64  `json:"place_id"`
	Departure   string `json:"departure"`
	Destination string `json:"destination"`
	FinalKind   string `json:"final_kind"`
	Time        string `json:"time"`
	CarID       int64  `json:"car_id"`
	Count       int    `json:"count"`
}

// Empty reports whether nothing is chosen.
func (b Booking) Empty() bool { return b.Ritual == nil && b.Delivery == nil && b.Carriers == nil }

// Item is a goods or services line.
type Item struct {
	ID             int64  `json:"id"`
	Kind           string `json:"kind"`
	ProductID      int64  `json:"product_id"`
	Name           string `json:"name"`
	UnitPriceCents int64  `json:"unit_price_cents"`
	Quantity       int64  `json:"quantity"`
	ReadyBy        string `json:"ready_by"`
	PreparedAt     int64  `json:"prepared_at"`
	PreparedBy     string `json:"prepared_by"`
}

// Sum is the line's total.
func (it Item) Sum() int64 { return it.UnitPriceCents * it.Quantity }

// Order is a client order with its lines.
type Order struct {
	ID, OrgID                    int64
	OrgName                      string
	Status                       string
	ServiceDate, Deceased, Notes string
	Military                     bool
	Booking                      Booking
	HoldUntil                    int64
	Revision                     int64
	CreatedByID                  int64
	CreatedByName                string
	UpdatedByName                string
	CreatedAt, UpdatedAt         int64
	PlacedAt                     int64
	Details                      Details
	Items                        []Item
}

// Ref is the order's name in the booking contract.
func (o Order) Ref() core.BookingRef { return core.BookingRef("orders:" + strconv.FormatInt(o.ID, 10)) }

// Sums returns goods, services and total.
func (o Order) Sums() (goods, services, total int64) {
	for _, it := range o.Items {
		if it.Kind == core.ProductService {
			services += it.Sum()
		} else {
			goods += it.Sum()
		}
	}
	return goods, services, goods + services
}

var errNotFound = errors.New("order not found")

const orderCols = `o.id, o.organisation_id, org.name, o.status, o.service_date, o.deceased, o.notes, o.military, o.booking, o.hold_until,
	o.revision, COALESCE(o.created_by_id, 0), o.created_by_name, o.updated_by_name, o.created_at, o.updated_at, o.placed_at, o.details`

type scanner interface{ Scan(dest ...any) error }

func scanOrder(r scanner) (Order, error) {
	var o Order
	var mil int
	var booking, details string
	err := r.Scan(&o.ID, &o.OrgID, &o.OrgName, &o.Status, &o.ServiceDate, &o.Deceased, &o.Notes, &mil, &booking, &o.HoldUntil,
		&o.Revision, &o.CreatedByID, &o.CreatedByName, &o.UpdatedByName, &o.CreatedAt, &o.UpdatedAt, &o.PlacedAt, &details)
	if err != nil {
		return o, err
	}
	o.Military = mil != 0
	_ = json.Unmarshal([]byte(booking), &o.Booking)
	_ = json.Unmarshal([]byte(details), &o.Details)
	if o.Details.Ribbons == nil {
		o.Details.Ribbons = []string{}
	}
	return o, nil
}

// listOrders reads orders with their items. where starts with WHERE (on o.*).
func listOrders(ctx context.Context, q core.Querier, where string, args ...any) ([]Order, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+orderCols+` FROM orders o JOIN organisations org ON org.id = o.organisation_id `+where, args...)
	if err != nil {
		return nil, err
	}
	var out []Order
	idx := map[int64]int{}
	for rows.Next() {
		o, err := scanOrder(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		idx[o.ID] = len(out)
		out = append(out, o)
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(out) == 0 {
		return out, err
	}
	ids := make([]any, 0, len(out))
	for _, o := range out {
		ids = append(ids, o.ID)
	}
	irows, err := q.QueryContext(ctx, `SELECT order_id, id, kind, product_id, name, unit_price_cents, quantity, ready_by, prepared_at, prepared_by_name
		FROM order_items WHERE order_id IN (`+strings.TrimSuffix(strings.Repeat("?, ", len(ids)), ", ")+`) ORDER BY order_id, position, id`, ids...)
	if err != nil {
		return nil, err
	}
	defer irows.Close()
	for irows.Next() {
		var oid int64
		var it Item
		if err := irows.Scan(&oid, &it.ID, &it.Kind, &it.ProductID, &it.Name, &it.UnitPriceCents, &it.Quantity, &it.ReadyBy, &it.PreparedAt, &it.PreparedBy); err != nil {
			return nil, err
		}
		o := &out[idx[oid]]
		o.Items = append(o.Items, it)
	}
	return out, irows.Err()
}

func loadOrder(ctx context.Context, q core.Querier, id int64) (Order, error) {
	l, err := listOrders(ctx, q, "WHERE o.id = ?", id)
	if err != nil {
		return Order{}, err
	}
	if len(l) == 0 {
		return Order{}, errNotFound
	}
	return l[0], nil
}

// saveOrder writes the order's fields and lines (lines with an id are updated, new ones inserted, missing ones
// deleted), bumps the revision and returns it.
func saveOrder(ctx context.Context, tx *sql.Tx, o *Order, userName string, now time.Time) error {
	booking, _ := json.Marshal(o.Booking)
	details, _ := json.Marshal(o.Details)
	o.Revision++
	if _, err := tx.ExecContext(ctx, `UPDATE orders SET service_date = ?, deceased = ?, notes = ?, military = ?, booking = ?, details = ?, revision = ?,
		updated_by_name = ?, updated_at = ? WHERE id = ?`, o.ServiceDate, o.Deceased, o.Notes, b2i(o.Military), string(booking), string(details), o.Revision,
		userName, now.Unix(), o.ID); err != nil {
		return err
	}
	keep := []any{o.ID}
	for i := range o.Items {
		it := &o.Items[i]
		if it.ID != 0 {
			if _, err := tx.ExecContext(ctx, `UPDATE order_items SET position = ?, kind = ?, product_id = ?, name = ?, unit_price_cents = ?, quantity = ?,
				ready_by = ?, prepared_at = ?, prepared_by_name = ? WHERE id = ? AND order_id = ?`, i, it.Kind, it.ProductID, it.Name, it.UnitPriceCents,
				it.Quantity, it.ReadyBy, it.PreparedAt, it.PreparedBy, it.ID, o.ID); err != nil {
				return err
			}
		} else {
			res, err := tx.ExecContext(ctx, `INSERT INTO order_items (order_id, position, kind, product_id, name, unit_price_cents, quantity, ready_by,
				prepared_at, prepared_by_name) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, o.ID, i, it.Kind, it.ProductID, it.Name, it.UnitPriceCents,
				it.Quantity, it.ReadyBy, it.PreparedAt, it.PreparedBy)
			if err != nil {
				return err
			}
			it.ID, _ = res.LastInsertId()
		}
		keep = append(keep, it.ID)
	}
	q := `DELETE FROM order_items WHERE order_id = ?`
	if len(keep) > 1 {
		q += ` AND id NOT IN (` + strings.TrimSuffix(strings.Repeat("?, ", len(keep)-1), ", ") + `)`
	}
	_, err := tx.ExecContext(ctx, q, keep...)
	return err
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// Event is a line of the order's history.
type Event struct {
	At       int64    `json:"at"`
	UserName string   `json:"user_name"`
	Kind     string   `json:"kind"`
	Note     string   `json:"note"`
	Lines    []string `json:"lines"`
}

func addEvent(ctx context.Context, tx *sql.Tx, orderID int64, now time.Time, c *core.Caller, kind, note string, lines []string) error {
	if lines == nil {
		lines = []string{}
	}
	l, _ := json.Marshal(lines)
	_, err := tx.ExecContext(ctx, `INSERT INTO order_events (order_id, at, user_id, user_name, kind, note, lines) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		orderID, now.Unix(), c.ID, c.DisplayName(), kind, note, string(l))
	return err
}

func loadEvents(ctx context.Context, q core.Querier, orderID int64) ([]Event, error) {
	rows, err := q.QueryContext(ctx, `SELECT at, user_name, kind, note, lines FROM order_events WHERE order_id = ? ORDER BY id`, orderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Event{}
	for rows.Next() {
		var e Event
		var lines string
		if err := rows.Scan(&e.At, &e.UserName, &e.Kind, &e.Note, &lines); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(lines), &e.Lines)
		if e.Lines == nil {
			e.Lines = []string{}
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// --- input -------------------------------------------------------------------------------------------------------

// Input is what the desk sends: a draft save, a correction or a new draft.
type Input struct {
	Revision    *int64   `json:"revision"`
	ServiceDate string   `json:"service_date"`
	Deceased    string   `json:"deceased"`
	Notes       string   `json:"notes"`
	Military    bool     `json:"military"`
	Booking     Booking  `json:"booking"`
	Details     Details  `json:"details"`
	Items       []ItemIn `json:"items"`
	Reason      string   `json:"reason"`
	// ClientKey names a new draft on the device that creates it, so a retried create (the first reached the server
	// but its reply was lost) returns that draft instead of making a second one. Only POST /orders/drafts reads it.
	ClientKey string `json:"client_key"`
}

// ItemIn is a line as the desk sends it: the product and the quantity; the name and the price come from the
// catalogue (the desk never sets a price), refresh_price takes the catalogue's current price again.
type ItemIn struct {
	ID           int64  `json:"id"`
	ProductID    int64  `json:"product_id"`
	Quantity     int64  `json:"quantity"`
	ReadyBy      string `json:"ready_by"`
	RefreshPrice bool   `json:"refresh_price"`
}

var (
	timeRE = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)
	dateRE = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
)

func validDate(s string) bool {
	if !dateRE.MatchString(s) {
		return false
	}
	_, err := time.Parse("2006-01-02", s)
	return err == nil
}

func optTime(s string) bool { return s == "" || timeRE.MatchString(s) }

type fieldErrs []core.FieldError

func (e *fieldErrs) add(msg string, loc ...any) {
	*e = append(*e, core.FieldError{Loc: append([]any{"body"}, loc...), Msg: msg, Type: "value_error"})
}

// apply builds the new content of old from in: well-formedness only (a draft saves anything well-formed;
// completeness is checked at «Готово»). Lines keep their snapshot unless the product changes or refresh_price.
// A ticked line whose product or quantity changes loses its tick.
func apply(old Order, in Input, catalog map[int64]core.CatalogProduct) (Order, error) {
	var errs fieldErrs
	n := old
	n.ServiceDate = strings.TrimSpace(in.ServiceDate)
	if !validDate(n.ServiceDate) {
		errs.add("Дата має мати вигляд 2026-10-31", "service_date")
	}
	n.Deceased = strings.TrimSpace(in.Deceased)
	if utf8.RuneCountInString(n.Deceased) > 200 {
		errs.add("Не довше 200 символів", "deceased")
	}
	n.Notes = strings.TrimSpace(in.Notes)
	if utf8.RuneCountInString(n.Notes) > 1000 {
		errs.add("Не довше 1000 символів", "notes")
	}
	n.Military = in.Military
	n.Details = in.Details.clean(&errs)
	b := in.Booking
	if r := b.Ritual; r != nil && !optTime(r.Start) {
		errs.add("Час має мати вигляд 09:30", "booking", "ritual", "start")
	}
	// In the form's order, never over a map: the first error is the one the desk is shown.
	for _, part := range []struct {
		name string
		trip *TripPick
	}{{"delivery", b.Delivery}, {"carriers", b.Carriers}} {
		name, t := part.name, part.trip
		if t == nil {
			continue
		}
		t.Departure, t.Destination = strings.TrimSpace(t.Departure), strings.TrimSpace(t.Destination)
		if !optTime(t.Time) {
			errs.add("Час має мати вигляд 09:30", "booking", name, "time")
		}
		if utf8.RuneCountInString(t.Departure) > 300 || utf8.RuneCountInString(t.Destination) > 300 {
			errs.add("Не довше 300 символів", "booking", name)
		}
		if t.Count != 0 && t.Count != 4 && t.Count != 6 {
			errs.add("Бригада виносу — 4 або 6 осіб", "booking", name, "count")
		}
		if t.FinalKind != "" && t.FinalKind != "cemetery" && t.FinalKind != "cremation" {
			errs.add("Кладовище або кремація", "booking", name, "final_kind")
		}
	}
	n.Booking = b
	if len(in.Items) > 200 {
		errs.add("Не більше 200 позицій", "items")
	}
	byID := map[int64]Item{}
	for _, it := range old.Items {
		byID[it.ID] = it
	}
	used := map[int64]bool{}
	n.Items = nil
	for i, li := range in.Items {
		if li.Quantity < 1 || li.Quantity > 100000 {
			errs.add("Кількість — від 1 до 100 000", "items", i, "quantity")
		}
		if !optTime(li.ReadyBy) {
			errs.add("Час має мати вигляд 09:30", "items", i, "ready_by")
		}
		prev, had := byID[li.ID]
		if li.ID != 0 && !had {
			errs.add("Такої позиції немає в замовленні", "items", i, "id")
			continue
		}
		if had && used[li.ID] { // both would be written to one row, and the first one lost
			errs.add("Позиція повторюється", "items", i, "id")
			continue
		}
		used[li.ID] = true
		it := Item{ID: li.ID, ProductID: li.ProductID, Quantity: li.Quantity, ReadyBy: li.ReadyBy}
		p, inCatalog := catalog[li.ProductID]
		switch {
		case had && prev.ProductID == li.ProductID && !li.RefreshPrice:
			it.Kind, it.Name, it.UnitPriceCents = prev.Kind, prev.Name, prev.UnitPriceCents
		case !inCatalog:
			errs.add("Такого товару чи послуги немає в каталозі", "items", i, "product_id")
			continue
		default:
			it.Kind, it.Name = p.Kind, p.Name
			if it.Kind == "" {
				it.Kind = core.ProductGoods
			}
			if p.PriceCents != nil {
				it.UnitPriceCents = *p.PriceCents
			}
		}
		if had && prev.ProductID == it.ProductID && prev.Quantity == it.Quantity {
			it.PreparedAt, it.PreparedBy = prev.PreparedAt, prev.PreparedBy
		}
		n.Items = append(n.Items, it)
	}
	if len(errs) > 0 {
		return old, core.ValidationError{Errs: errs}
	}
	return n, nil
}

// Problem is something that keeps a draft from «Готово» (shown on the field; autosave never refuses for it).
type Problem struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

func problems(o Order) []Problem {
	out := []Problem{}
	if o.Deceased == "" {
		out = append(out, Problem{"deceased", "Вкажіть ПІБ померлого"})
	}
	if o.Details.Customer == "" {
		out = append(out, Problem{"details.customer", "Вкажіть замовника"})
	}
	for i, it := range o.Items {
		if it.UnitPriceCents <= 0 {
			out = append(out, Problem{"items." + strconv.Itoa(i), "«" + it.Name + "»: ціни немає в каталозі"})
		}
	}
	b := o.Booking
	if r := b.Ritual; r != nil {
		if r.PlaceID == 0 {
			out = append(out, Problem{"booking.ritual.place_id", "Оберіть місце прощання"})
		}
		if r.Start == "" {
			out = append(out, Problem{"booking.ritual.start", "Оберіть час прощання"})
		}
	}
	if r := b.Ritual; r != nil && b.Delivery == nil && b.Carriers == nil {
		out = append(out, Problem{"booking", "Прощання без транспорту: додайте доставку або винос"})
	}
	if d := b.Delivery; d != nil {
		if d.PlaceID == 0 && d.Departure == "" {
			out = append(out, Problem{"booking.delivery.departure", "Звідки забрати померлого"})
		}
		if d.Time == "" {
			out = append(out, Problem{"booking.delivery.time", "Вкажіть час доставки"})
		}
		if d.CarID == 0 {
			out = append(out, Problem{"booking.delivery.car_id", "Оберіть авто для доставки"})
		}
		if b.Ritual == nil && d.Destination == "" {
			out = append(out, Problem{"booking.delivery.destination", "Куди доставити"})
		}
	}
	if c := b.Carriers; c != nil {
		if c.Count == 0 {
			out = append(out, Problem{"booking.carriers.count", "Скільки носіїв: 4 або 6"})
		}
		if c.FinalKind == "" || c.PlaceID == 0 {
			out = append(out, Problem{"booking.carriers.final", "Оберіть кладовище або морг (кремація)"})
		}
		if c.CarID == 0 && !(b.SameCar && b.Delivery != nil) {
			out = append(out, Problem{"booking.carriers.car_id", "Оберіть авто для виносу"})
		}
		if b.Ritual == nil && c.Time == "" {
			out = append(out, Problem{"booking.carriers.time", "Вкажіть час виносу"})
		}
	}
	return out
}

// request is the order seen by the booking contract.
func request(o Order, c *core.Caller, ip string) core.BookingRequest {
	r := core.BookingRequest{Ref: o.Ref(), By: c, IP: ip, ServiceDate: o.ServiceDate, Deceased: o.Deceased, Notes: o.Notes,
		Military: o.Military, SameCar: o.Booking.SameCar}
	if p := o.Booking.Ritual; p != nil {
		r.Ritual = &core.RitualSlot{PlaceID: p.PlaceID, Start: p.Start}
	}
	trip := func(t *TripPick) *core.TripSlot {
		if t == nil {
			return nil
		}
		return &core.TripSlot{PlaceID: t.PlaceID, Departure: t.Departure, Destination: t.Destination, FinalKind: t.FinalKind,
			Time: t.Time, CarID: t.CarID, Count: t.Count}
	}
	r.Delivery, r.Carriers = trip(o.Booking.Delivery), trip(o.Booking.Carriers)
	return r
}

// --- the change lines of a correction ----------------------------------------------------------------------------

// Money formats cents as «1 250,00 грн».
func Money(c int64) string {
	neg := c < 0
	if neg {
		c = -c
	}
	whole := strconv.FormatInt(c/100, 10)
	var b strings.Builder
	for i, r := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteRune(' ')
		}
		b.WriteRune(r)
	}
	s := fmt.Sprintf("%s,%02d грн", b.String(), c%100)
	if neg {
		return "−" + s
	}
	return s
}

func orNone(s string) string {
	if strings.TrimSpace(s) == "" {
		return "—"
	}
	return s
}

// diffLines lists what a correction changes in the order's own content (transport adds its lines from Amend).
func diffLines(old, n Order) []string {
	var out []string
	if old.Deceased != n.Deceased {
		out = append(out, "ПІБ: "+orNone(old.Deceased)+" → "+orNone(n.Deceased))
	}
	if old.ServiceDate != n.ServiceDate {
		out = append(out, "Дата: "+old.ServiceDate+" → "+n.ServiceDate)
	}
	if old.Notes != n.Notes {
		out = append(out, "Примітки: "+orNone(old.Notes)+" → "+orNone(n.Notes))
	}
	out = append(out, detailDiff(old.Details, n.Details)...)
	if old.Military != n.Military {
		out = append(out, map[bool]string{true: "Позначено як військове", false: "Знято позначку «військове»"}[n.Military])
	}
	prev := map[int64]Item{}
	for _, it := range old.Items {
		prev[it.ID] = it
	}
	seen := map[int64]bool{}
	for _, it := range n.Items {
		p, ok := prev[it.ID]
		if it.ID == 0 || !ok {
			out = append(out, fmt.Sprintf("Додано: %s ×%d (%s)", it.Name, it.Quantity, Money(it.Sum())))
			continue
		}
		seen[it.ID] = true
		if p.ProductID != it.ProductID {
			out = append(out, fmt.Sprintf("Замінено: %s → %s ×%d", p.Name, it.Name, it.Quantity))
			continue
		}
		if p.Quantity != it.Quantity {
			out = append(out, fmt.Sprintf("%s: ×%d → ×%d", it.Name, p.Quantity, it.Quantity))
		}
		if p.UnitPriceCents != it.UnitPriceCents {
			out = append(out, fmt.Sprintf("%s: ціна %s → %s", it.Name, Money(p.UnitPriceCents), Money(it.UnitPriceCents)))
		}
		if p.ReadyBy != it.ReadyBy {
			out = append(out, fmt.Sprintf("%s: підготувати до %s → %s", it.Name, orNone(p.ReadyBy), orNone(it.ReadyBy)))
		}
		if p.PreparedAt != 0 && it.PreparedAt == 0 {
			out = append(out, it.Name+": позначку «підготовлено» знято (змінено позицію)")
		}
	}
	for _, it := range old.Items {
		if !seen[it.ID] {
			out = append(out, fmt.Sprintf("Вилучено: %s ×%d", it.Name, it.Quantity))
		}
	}
	return out
}

// sameBooking reports whether two choices are equal.
func sameBooking(a, b Booking) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}
