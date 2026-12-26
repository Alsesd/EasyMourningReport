package orders

import (
	"context"
	"time"

	"legkyi/internal/core"
)

// The JSON shapes of the API (field order is the JSON order).

type itemDTO struct {
	Item
	SumCents          int64  `json:"sum_cents"`
	CatalogPriceCents *int64 `json:"catalog_price_cents"`  // the catalogue's price now (nil: not in the catalogue any more)
	FreePrice         bool   `json:"free_price,omitempty"` // the desk types this line's price
	Due               string `json:"due"`                  // the effective ready-by time: its own, else the order's first booked time
	Overdue           bool   `json:"overdue"`
}

type placeDTO struct {
	PlaceID int64  `json:"place_id"`
	Name    string `json:"name"`
	Start   string `json:"start"`
	End     string `json:"end"`
}

type tripDTO struct {
	From     string `json:"from"`
	To       string `json:"to"`
	Start    string `json:"start"`
	End      string `json:"end"`
	CarID    int64  `json:"car_id"`
	Plate    string `json:"plate"`
	CarLabel string `json:"car_label"`
}

type transportDTO struct {
	Status      string    `json:"status"`
	StatusLabel string    `json:"status_label"`
	Ritual      *placeDTO `json:"ritual"`
	Delivery    *tripDTO  `json:"delivery"`
	Carriers    *tripDTO  `json:"carriers"`
	Changes     []string  `json:"changes"`
	// NeedsAction: the dispatcher refused the booking or a military order took its car; the desk must book again. Note
	// is the reason.
	NeedsAction bool   `json:"needs_action"`
	Note        string `json:"note"`
}

type orderDTO struct {
	ID               int64         `json:"id"`
	Status           string        `json:"status"`
	OrganisationID   int64         `json:"organisation_id"`
	OrganisationName string        `json:"organisation_name"`
	ServiceDate      string        `json:"service_date"`
	Deceased         string        `json:"deceased"`
	Notes            string        `json:"notes"`
	Military         bool          `json:"military"`
	Booking          Booking       `json:"booking"`
	Details          Details       `json:"details"`
	Items            []itemDTO     `json:"items"`
	GoodsSumCents    int64         `json:"goods_sum_cents"`
	ServicesSumCents int64         `json:"services_sum_cents"`
	SumCents         int64         `json:"sum_cents"`
	GoodsCount       int           `json:"goods_count"`
	PreparedCount    int           `json:"prepared_count"`
	FirstTime        string        `json:"first_time"` // the order's first booked time (pickup, else ritual, else carrying)
	Revision         int64         `json:"revision"`
	CreatedBy        string        `json:"created_by"`
	UpdatedBy        string        `json:"updated_by"`
	UpdatedAt        int64         `json:"updated_at"`
	PlacedAt         int64         `json:"placed_at"`
	HoldUntil        *int64        `json:"hold_until"`
	Reserved         bool          `json:"reserved"`    // booked ahead: hold_until is the end of the service date
	Reservation      *placeDTO     `json:"reservation"` // the hall it really keeps (nil: a slot without a hall)
	ReserveNote      string        `json:"reserve_note,omitempty"`
	Short            bool          `json:"short"` // placed, problems is what is still to fill in
	Stale            bool          `json:"stale"`
	Problems         []Problem     `json:"problems"`
	Transport        *transportDTO `json:"transport"`
	History          []Event       `json:"history,omitempty"`
	HoldDropped      bool          `json:"hold_dropped,omitempty"`
	Mine             bool          `json:"mine"`
}

// firstTime is the order's first booked time: transport's live booking when there is one, else the desk's choice.
func firstTime(o Order, st *core.BookingState) string {
	if st != nil && st.Status != "hold" {
		switch {
		case st.Delivery != nil && st.Delivery.Start != "":
			return st.Delivery.Start
		case st.Ritual != nil:
			return st.Ritual.Start
		case st.Carriers != nil:
			return st.Carriers.Start
		}
	}
	b := o.Booking
	switch {
	case b.Delivery != nil && b.Delivery.Time != "":
		return b.Delivery.Time
	case b.Ritual != nil && b.Ritual.Start != "":
		return b.Ritual.Start
	case b.Carriers != nil:
		return b.Carriers.Time
	}
	return ""
}

func (a *api) dto(o Order, st *core.BookingState, catalog map[int64]core.CatalogProduct, c *core.Caller) orderDTO {
	now := a.Now()
	goods, services, total := o.Sums()
	d := orderDTO{ID: o.ID, Status: o.Status, OrganisationID: o.OrgID, OrganisationName: o.OrgName, ServiceDate: o.ServiceDate,
		Deceased: o.Deceased, Notes: o.Notes, Military: o.Military, Booking: o.Booking, Details: o.Details, Items: []itemDTO{},
		GoodsSumCents: goods, ServicesSumCents: services, SumCents: total, Revision: o.Revision, CreatedBy: o.CreatedByName,
		UpdatedBy: o.UpdatedByName, UpdatedAt: o.UpdatedAt, PlacedAt: o.PlacedAt, Problems: []Problem{},
		Mine: c != nil && c.Org != nil && c.Org.ID == o.OrgID}
	d.FirstTime = firstTime(o, st)
	if o.Status == Draft {
		d.Problems = problems(o)
		d.Stale = !o.Reserved && now.Sub(time.Unix(o.UpdatedAt, 0)) > 7*24*time.Hour
	} else if o.Status == Placed && o.Short {
		d.Short, d.Problems = true, missing(o)
	}
	if o.HoldUntil > now.Unix() {
		u := o.HoldUntil
		d.HoldUntil, d.Reserved = &u, o.Reserved
		if st != nil && st.Status == "hold" && o.Reserved && st.Ritual != nil {
			d.Reservation = &placeDTO{st.Ritual.PlaceID, st.Ritual.Name, st.Ritual.Start, st.Ritual.End}
		}
	}
	for _, it := range o.Items {
		x := itemDTO{Item: it, FreePrice: it.PriceMode == 1, SumCents: it.Sum(), Due: it.ReadyBy}
		if p, ok := catalog[it.ProductID]; ok {
			x.CatalogPriceCents = p.PriceCents
		}
		if it.Kind != core.ProductService {
			d.GoodsCount++
			if it.PreparedAt != 0 {
				d.PreparedCount++
			}
			if x.Due == "" {
				x.Due = d.FirstTime
			}
			if o.Status == Placed && it.PreparedAt == 0 && x.Due != "" {
				if at, err := time.ParseInLocation("2006-01-02 15:04", o.ServiceDate+" "+x.Due, a.zone()); err == nil && now.After(at) {
					x.Overdue = true
				}
			}
		} else {
			x.Due = ""
		}
		d.Items = append(d.Items, x)
	}
	if st != nil && st.Status != "hold" {
		t := &transportDTO{Status: st.Status, StatusLabel: st.StatusLabel, Changes: st.Changes,
			NeedsAction: st.Attention && o.Status == Placed, Note: st.Note}
		if t.Changes == nil {
			t.Changes = []string{}
		}
		if r := st.Ritual; r != nil {
			t.Ritual = &placeDTO{r.PlaceID, r.Name, r.Start, r.End}
		}
		trip := func(x *core.StateTrip) *tripDTO {
			if x == nil {
				return nil
			}
			return &tripDTO{x.From, x.To, x.Start, x.End, x.CarID, x.Plate, x.CarLabel}
		}
		t.Delivery, t.Carriers = trip(st.Delivery), trip(st.Carriers)
		d.Transport = t
	}
	return d
}

func (a *api) dtos(ctx context.Context, list []Order, c *core.Caller) ([]orderDTO, error) {
	cat, err := a.catalog(ctx)
	if err != nil {
		return nil, err
	}
	sts, err := a.states(ctx, list)
	if err != nil {
		return nil, err
	}
	out := make([]orderDTO, 0, len(list))
	for _, o := range list {
		var st *core.BookingState
		if s, ok := sts[o.Ref()]; ok {
			st = &s
		}
		out = append(out, a.dto(o, st, cat, c))
	}
	return out, nil
}
