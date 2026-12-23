package transport

import (
	"time"

	"legkyi/internal/core"
)

// The JSON shapes of the API (field order is the JSON order).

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
		if e.Kind == "bumped" && !seesAll(p) { // the military order's author works for another division
			e.UserName = ""
		}
		d.Events = append(d.Events, orderEventDTO{core.ServedTime(time.Unix(e.TS, 0)), e.UserName, e.Kind, e.Status, e.Note})
	}
	return d
}
