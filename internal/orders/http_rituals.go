package orders

import (
	"cmp"
	"context"
	"net/http"
	"sort"
	"strconv"
	"time"

	"legkyi/internal/core"
)

// ritualDTO is an entry of the rituals schedule. Kind says what it is: "order" (a placed client order), "reservation"
// (booked ahead), "hold" (a draft's 20 minutes), "transport" (made in the transport form), "busy" (another division's).
type ritualDTO struct {
	Kind         string   `json:"kind"`
	OrderID      int64    `json:"order_id"`
	Date         string   `json:"date"`
	Start        string   `json:"start"`
	End          string   `json:"end"`
	PlaceID      int64    `json:"place_id"`
	Place        string   `json:"place"`
	Deceased     string   `json:"deceased"` // or whoever the slot is booked for
	Provider     string   `json:"provider"`
	Contact      string   `json:"contact"`
	Organisation string   `json:"organisation"`
	Status       string   `json:"status"`
	StatusLabel  string   `json:"status_label"`
	Route        []string `json:"route"`
	Cars         []string `json:"cars"`
	SumCents     int64    `json:"sum_cents"`
	ItemsCount   int      `json:"items_count"`
	Prepared     string   `json:"prepared"`
	Mine         bool     `json:"mine"`
	Hidden       bool     `json:"hidden"` // another division's ritual in a shared hall: time and place only
}

func (a *api) rituals(w http.ResponseWriter, r *http.Request, c *core.Caller) error {
	pm := core.Query(r)
	from, to, err := a.rangeOf(pm)
	if err != nil {
		return err
	}
	org, err := divisionOf(r, c)
	if err != nil {
		return err
	}
	out, err := a.schedule(r.Context(), c, org, from, to)
	if err != nil {
		return err
	}
	core.WriteJSON(w, http.StatusOK, map[string]any{"from": from, "to": to, "items": out})
	return nil
}

// ritualSource is one origin of schedule entries. The schedule is the sorted sum of its sources and knows nothing about
// orders, reservations or transport; a new origin (a crematorium's own list, say) is one more function in a.sources.
type ritualSource func(ctx context.Context, c *core.Caller, org *int64, from, to string) ([]ritualDTO, error)

func (a *api) sources() []ritualSource {
	return []ritualSource{a.hallRituals, a.slotsWithoutHall, a.ordersWithoutHall}
}

func (a *api) schedule(ctx context.Context, c *core.Caller, org *int64, from, to string) ([]ritualDTO, error) {
	out := []ritualDTO{}
	for _, src := range a.sources() {
		list, err := src(ctx, c, org, from, to)
		if err != nil {
			return nil, err
		}
		out = append(out, list...)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Date != out[j].Date {
			return out[i].Date < out[j].Date
		}
		return out[i].Start < out[j].Start
	})
	return out, nil
}

// hallRituals is every use of a hall as its owner (transport) knows it. An entry that belongs to a client order gets the
// order's details; another division's entry says only that the hall is taken.
func (a *api) hallRituals(ctx context.Context, c *core.Caller, org *int64, from, to string) ([]ritualDTO, error) {
	if a.Bookings == nil {
		return nil, nil
	}
	entries, err := a.Bookings.Rituals(ctx, a.Read, from, to, a.Now())
	if err != nil || len(entries) == 0 {
		return nil, err
	}
	list, err := listOrders(ctx, a.Read, "WHERE o.service_date >= ? AND o.service_date <= ? AND o.status <> ? ORDER BY o.id", from, to, Cancelled)
	if err != nil {
		return nil, err
	}
	byRef := map[core.BookingRef]Order{}
	for _, o := range list {
		byRef[o.Ref()] = o
	}
	out := make([]ritualDTO, 0, len(entries))
	for _, e := range entries {
		st := e.State
		d := ritualDTO{Kind: "transport", Date: st.ServiceDate, Start: st.Ritual.Start, End: st.Ritual.End, PlaceID: st.Ritual.PlaceID,
			Place: st.Ritual.Name, Route: []string{}, Cars: []string{}, Mine: c.Org != nil && c.Org.ID == e.OrgID}
		if org != nil && e.OrgID != *org {
			d.Kind, d.Hidden = "busy", true
			out = append(out, d)
			continue
		}
		d.Deceased, d.Organisation, d.Status, d.StatusLabel = e.Deceased, e.OrgName, st.Status, st.StatusLabel
		if st.Delivery != nil && st.Delivery.From != "" {
			d.Route = append(d.Route, st.Delivery.From)
		}
		d.Route = append(d.Route, st.Ritual.Name)
		if st.Carriers != nil && st.Carriers.To != "" {
			d.Route = append(d.Route, st.Carriers.To)
		}
		for _, t := range []*core.StateTrip{st.Delivery, st.Carriers} {
			if t == nil || t.Plate == "" {
				continue
			}
			s := t.Plate + " " + t.Start + "–" + t.End
			if len(d.Cars) == 0 || d.Cars[len(d.Cars)-1] != s {
				d.Cars = append(d.Cars, s)
			}
		}
		if o, ok := byRef[st.Ref]; ok {
			a.describe(&d, o, c)
		}
		out = append(out, d)
	}
	return out, nil
}

// slotsWithoutHall is the slots booked ahead for which no hall is chosen: transport knows nothing of them.
func (a *api) slotsWithoutHall(ctx context.Context, c *core.Caller, org *int64, from, to string) ([]ritualDTO, error) {
	where, args := "WHERE o.service_date >= ? AND o.service_date <= ? AND o.reserved = 1 AND o.hold_until > ? AND o.status <> ?", []any{from, to, a.Now().Unix(), Cancelled}
	if org != nil {
		where, args = where+" AND o.organisation_id = ?", append(args, *org)
	}
	list, err := listOrders(ctx, a.Read, where+" ORDER BY o.id", args...)
	if err != nil {
		return nil, err
	}
	var out []ritualDTO
	for _, o := range list {
		r := o.Booking.Ritual
		if r == nil || r.PlaceID != 0 || r.Start == "" {
			continue
		}
		d := ritualDTO{Date: o.ServiceDate, Start: r.Start, End: hourAfter(r.Start), Route: []string{}, Cars: []string{},
			Mine: c.Org != nil && c.Org.ID == o.OrgID, Status: "hold"}
		a.describe(&d, o, c)
		out = append(out, d)
	}
	return out, nil
}

// ordersWithoutHall is the placed orders that take no hall: they stand at the hour the organiser arrives (п. 5 of the
// contract) or the burial, so that a day shows every funeral.
func (a *api) ordersWithoutHall(ctx context.Context, c *core.Caller, org *int64, from, to string) ([]ritualDTO, error) {
	where, args := "WHERE o.service_date >= ? AND o.service_date <= ? AND o.status = ?", []any{from, to, Placed}
	if org != nil {
		where, args = where+" AND o.organisation_id = ?", append(args, *org)
	}
	list, err := listOrders(ctx, a.Read, where+" ORDER BY o.id", args...)
	if err != nil {
		return nil, err
	}
	var out []ritualDTO
	for _, o := range list {
		start := cmp.Or(o.Details.ServiceTime, o.Details.BurialTime, firstTime(o, nil))
		if r := o.Booking.Ritual; start == "" || (r != nil && r.Start != "") {
			continue
		}
		d := ritualDTO{Date: o.ServiceDate, Start: start, End: hourAfter(start), Route: []string{}, Cars: []string{},
			Mine: c.Org != nil && c.Org.ID == o.OrgID, Status: "none"}
		for _, p := range []string{o.Details.ServiceAddress, o.Details.Cemetery} {
			if p != "" {
				d.Route = append(d.Route, p)
			}
		}
		if o.Short {
			d.StatusLabel = "Зал і транспорт не призначено"
		}
		a.describe(&d, o, c)
		out = append(out, d)
	}
	return out, nil
}

// hourAfter ends a slot whose hall (and so its length) is not known: an hour, as every ritual.
func hourAfter(start string) string {
	at, err := time.Parse("15:04", start)
	if err != nil || at.Hour() == 23 {
		return "24:00"
	}
	return at.Add(time.Hour).Format("15:04")
}

// describe adds what the order desk knows about an entry of one of its orders.
func (a *api) describe(d *ritualDTO, o Order, c *core.Caller) {
	d.Deceased, d.Organisation, d.Provider, d.Contact = who(o), o.OrgName, o.Details.Provider, o.Details.Contact
	if canSee(c, o) {
		d.OrderID = o.ID
	}
	switch {
	case o.Status == Placed:
		d.Kind = "order"
		if o.Reserved && o.Short {
			d.StatusLabel = "Транспорт ще не заброньовано"
		} else if o.Reserved {
			d.StatusLabel = "Без нашого транспорту"
		}
	case o.Reserved:
		d.Kind, d.StatusLabel = "reservation", "Попередня бронь"
	default:
		d.Kind, d.StatusLabel = "hold", "Резерв до "+a.hhmm(o.HoldUntil)
	}
	_, _, d.SumCents = o.Sums()
	d.ItemsCount = len(o.Items)
	goods, ready := 0, 0
	for _, it := range o.Items {
		if it.Kind != core.ProductService {
			goods++
			if it.PreparedAt != 0 {
				ready++
			}
		}
	}
	if goods > 0 {
		d.Prepared = strconv.Itoa(ready) + "/" + strconv.Itoa(goods)
	}
}
