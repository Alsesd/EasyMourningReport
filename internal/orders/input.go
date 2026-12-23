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
