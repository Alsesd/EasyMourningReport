package orders

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"legkyi/internal/core"
)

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
	// Rebook, on a correction, sends the transport booking again although nothing in it changed (it was refused or lost
	// its car, and the desk wants the same once more).
	Rebook bool `json:"rebook"`
	// ClientKey names a new draft on the device that creates it, so a retried create (the first reached the server
	// but its reply was lost) returns that draft instead of making a second one. Only POST /orders/drafts reads it.
	ClientKey string `json:"client_key"`
	// Reserve, on a new draft, books its slot ahead in the same step (POST /orders/drafts only).
	Reserve bool `json:"reserve"`
}

// ItemIn is a line as the desk sends it: the product and the quantity; the name and the price come from the
// catalogue (the desk never sets a price), refresh_price takes the catalogue's current price again. Only a product
// without a fixed price («Доплата») takes unit_price_cents from the desk; for any other it is ignored.
type ItemIn struct {
	ID           int64  `json:"id"`
	ProductID    int64  `json:"product_id"`
	Quantity     int64  `json:"quantity"`
	ReadyBy      string `json:"ready_by"`
	RefreshPrice bool   `json:"refresh_price"`
	UnitPrice    *int64 `json:"unit_price_cents"`
}

// maxFreePriceCents bounds a typed price as the catalogue bounds its own.
const maxFreePriceCents = 1_000_000_000

func optTime(s string) bool { return s == "" || core.ValidTime(s) }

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
	if !core.ValidDate(n.ServiceDate) {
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
	// Who signs for the executor is not the desk's to type: «Готово» sets it to the employee who places the order
	// and it stays theirs, through corrections too.
	n.Details.Signer = old.Details.Signer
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
			it.PriceMode = prev.PriceMode
			it.Kind, it.Name, it.UnitPriceCents = prev.Kind, prev.Name, prev.UnitPriceCents
		case !inCatalog:
			errs.add("Такого товару чи послуги немає в каталозі", "items", i, "product_id")
			continue
		default:
			if p.FreePrice {
				it.PriceMode = 1
			}
			it.Kind, it.Name = p.Kind, p.Name
			if it.Kind == "" {
				it.Kind = core.ProductGoods
			}
			if p.PriceCents != nil {
				it.UnitPriceCents = *p.PriceCents
			}
		}
		if it.PriceMode == 1 && li.UnitPrice != nil {
			if *li.UnitPrice < 0 || *li.UnitPrice > maxFreePriceCents {
				errs.add("Сума — від 0 до 10 000 000 грн", "items", i, "unit_price_cents")
			}
			it.UnitPriceCents = *li.UnitPrice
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

// Problem is something the order lacks (autosave never refuses for it). Without Later it keeps the order from «Готово»;
// with it the order is placed and the desk is reminded (see short.go).
type Problem struct {
	Field   string `json:"field"`
	Message string `json:"message"`
	Later   bool   `json:"later"`
}

// problems starts with what makes the contract valid to sign: the fields filled in on the owner's own example of a
// minimal contract. Its number is checked when it is given (needNumber). The grave's row and plot, the inscriptions, the
// payment and the hall and cars are not among them.
func problems(o Order) []Problem {
	out := []Problem{}
	need := func(ok bool, field, message string) {
		if !ok {
			out = append(out, Problem{Field: field, Message: message})
		}
	}
	d, b := o.Details, o.Booking
	need(d.Customer != "", "details.customer", "Вкажіть замовника")
	need(o.Deceased != "", "deceased", "Вкажіть ПІБ померлого")
	need(d.Certificate != "", "details.certificate", "Вкажіть свідоцтво про смерть")
	if b.Carriers == nil || b.Carriers.FinalKind != "cremation" {
		need(d.CemeteryID != 0 || (b.Carriers != nil && b.Carriers.PlaceID != 0), "details.cemetery_id", "Оберіть кладовище")
		need(d.BurialTime != "", "details.burial_time", "Вкажіть час поховання")
	}
	// п. 5; a chosen hall is that address.
	need(d.ServiceAddress != "" || (b.Ritual != nil && b.Ritual.PlaceID != 0), "details.service_address", "Вкажіть, куди прибути транспорту й організатору")
	need(len(o.Items) > 0, "items", "Додайте товари або послуги")
	for i, it := range o.Items {
		if it.UnitPriceCents <= 0 {
			out = append(out, Problem{"items." + strconv.Itoa(i), "«" + it.Name + "»: не вказано ціни", false})
		}
	}
	return append(out, bookingProblems(o.Booking)...)
}

// bookingProblems is what the choice of the hall and the cars still lacks to be booked.
func bookingProblems(b Booking) []Problem {
	var out []Problem
	if r := b.Ritual; r != nil {
		if r.PlaceID == 0 {
			out = append(out, Problem{"booking.ritual.place_id", "Оберіть місце прощання", true})
		}
		if r.Start == "" {
			out = append(out, Problem{"booking.ritual.start", "Оберіть час прощання", true})
		}
	}
	if r := b.Ritual; r != nil && b.Delivery == nil && b.Carriers == nil {
		out = append(out, Problem{"booking", "Прощання без транспорту: додайте доставку або винос", true})
	}
	if d := b.Delivery; d != nil {
		if d.PlaceID == 0 && d.Departure == "" {
			out = append(out, Problem{"booking.delivery.departure", "Звідки забрати померлого", true})
		}
		if d.Time == "" {
			out = append(out, Problem{"booking.delivery.time", "Вкажіть час доставки", true})
		}
		if d.CarID == 0 {
			out = append(out, Problem{"booking.delivery.car_id", "Оберіть авто для доставки", true})
		}
		if b.Ritual == nil && d.Destination == "" {
			out = append(out, Problem{"booking.delivery.destination", "Куди доставити", true})
		}
	}
	if c := b.Carriers; c != nil {
		if c.Count == 0 {
			out = append(out, Problem{"booking.carriers.count", "Скільки носіїв: 4 або 6", true})
		}
		if c.FinalKind == "" || c.PlaceID == 0 {
			out = append(out, Problem{"booking.carriers.final", "Оберіть кладовище або морг (кремація)", true})
		}
		if c.CarID == 0 && !(b.SameCar && b.Delivery != nil) {
			out = append(out, Problem{"booking.carriers.car_id", "Оберіть авто для виносу", true})
		}
		if b.Ritual == nil && c.Time == "" {
			out = append(out, Problem{"booking.carriers.time", "Вкажіть час виносу", true})
		}
	}
	return out
}
