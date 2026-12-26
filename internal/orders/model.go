package orders

import (
	"strconv"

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
	PriceMode      int    `json:"-"`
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
	Reserved                     bool // booked ahead: HoldUntil is the end of the service date (see reserve.go)
	Short                        bool // placed with parts still to fill in (see short.go)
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
