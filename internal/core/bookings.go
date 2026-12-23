package core

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
	"time"
)

// The booking contract: how a module that takes client orders (orders) reserves cars and places held by the module
// that owns them (transport) without importing it. The owner provides Module.Bookings; the shell hands it to every
// module as Services.Bookings (nil when no installed module provides it). Calls that change something take the
// caller's write transaction, so saving an order and booking its car commit together or not at all. The direction is
// one way: the caller asks, the provider never calls back; the caller reads the live state with State.

// HoldLength is how long one press of «Забронювати» keeps a place and cars for a draft order.
const HoldLength = 20 * time.Minute

// BookingRef names the client order a booking belongs to, e.g. "orders:42". The provider stores it and never parses it.
type BookingRef string

// Link is the page of the client order a ref names. A ref is "<module>:<id>" and the module's page is
// "/admin/<module>/<id>", so the provider can send a desk to its own order without knowing the module. "" when the ref
// has another form.
func (r BookingRef) Link() string {
	module, id, ok := strings.Cut(string(r), ":")
	if _, err := strconv.ParseInt(id, 10, 64); !ok || module == "" || err != nil {
		return ""
	}
	return "/admin/" + module + "/" + id
}

// RitualSlot is the farewell: a mourning house or a morgue from Start ("HH:MM").
type RitualSlot struct {
	PlaceID int64
	Start   string
}

// TripSlot is one car part of an order. For the delivery Place is the pickup place, for the carriers it is the final
// point (FinalKind "cemetery" or "cremation"). CarID 0 = no car chosen yet.
type TripSlot struct {
	PlaceID     int64
	Departure   string // free-text pickup when the place is not in the list
	Destination string // the delivery's free-text destination when there is no ritual
	FinalKind   string
	Time        string // "HH:MM"; for the carriers after a ritual the provider uses the ritual's end
	CarID       int64
	Count       int // the carriers' men (4 or 6); 0 for the delivery
}

// BookingRequest is everything the provider needs to check, hold or book an order's resources. By is the acting user
// (their organisation is the order's), IP their address for the audit log.
type BookingRequest struct {
	Ref         BookingRef
	By          *Caller
	IP          string
	ServiceDate string // YYYY-MM-DD
	Deceased    string
	Notes       string
	Military    bool
	Ritual      *RitualSlot
	Delivery    *TripSlot
	Carriers    *TripSlot
	SameCar     bool // the carriers use the delivery's car
	// Prev, on Amend, is what the asking order held before this change. What is the same in both was not touched by
	// the caller, so the provider keeps its own current value (a dispatcher may have changed it since).
	Prev *BookingRequest
	// Again, on Amend, sends a booking that lost its resources (BookingState.Attention) once more even when nothing in it
	// was changed.
	Again bool
}

// BusySpan is a stretch a resource is taken. Hold marks a draft's 20-minute reservation; Mine one of the asking
// order's own; Label is empty for other divisions (they are shown without names).
type BusySpan struct {
	Start, End string // "HH:MM"; End may be "24:00"
	Hold       bool
	Mine       bool
	Label      string
}

// PlaceSlots is a place's day: busy stretches and the ritual starts still free (FreeStarts: mourning houses and
// morgues only; cemeteries are listed with none, for the final-point picker).
type PlaceSlots struct {
	ID         int64
	Kind, Name string
	Address    string
	Busy       []BusySpan
	FreeStarts []string
}

// CarSlots is a car's day.
type CarSlots struct {
	ID           int64
	Plate, Label string
	Busy         []BusySpan
}

// Availability is a day of places and cars as the pickers show it.
type Availability struct {
	Date          string
	StepMinutes   int
	RitualMinutes int
	TripMinutes   int
	Places        []PlaceSlots
	Cars          []CarSlots
}

// BookingConflict is returned (as the error) when a resource is taken: Field names the request part
// ("ritual", "delivery", "carriers"), Message is the text the users read.
type BookingConflict struct {
	Field, Message string
}

func (e *BookingConflict) Error() string { return e.Message }

// BookingState is a booking as the provider holds it now (the dispatcher may have changed it since it was made).
type BookingState struct {
	Ref         BookingRef
	Status      string // the provider's status code
	StatusLabel string // as the users read it
	ServiceDate string
	Ritual      *StatePlace
	Delivery    *StateTrip
	Carriers    *StateTrip
	HoldUntil   *time.Time // a draft's live hold; nil when none or expired
	// Changes are the provider's history lines made by others after the booking (dispatcher, override), newest last.
	Changes []string
	// Attention: the booking was refused or lost its car, and nothing happens until the asker books again (Amend). A
	// refused booking holds nothing, so it comes without places and trips. Note is the provider's reason or last reply.
	Attention bool
	Note      string
}

// StatePlace is a place in a booking state.
type StatePlace struct {
	PlaceID    int64
	Name       string
	Start, End string
}

// StateTrip is a car part in a booking state.
type StateTrip struct {
	From, To   string
	Start, End string // the car's block
	CarID      int64
	Plate      string
	CarLabel   string
}

// RitualEntry is one use of a hall or a morgue in the provider's schedule, whatever it comes from: a booked client order
// (State.Ref names it), an order made in the provider's own form (no ref), or a hold or reservation (Hold). State.Ritual
// is always set. The reader decides whose names it may show.
type RitualEntry struct {
	State    BookingState
	OrgID    int64
	OrgName  string
	Deceased string // empty for holds: the asking module knows whom its order is for
	Hold     bool
}

// Bookings is what the owner of cars and places offers to other modules.
type Bookings interface {
	// Availability lists the day's places and cars; exclude is the asking order (its own hold/booking is Mine);
	// bookings of other organisations than orgID come without names.
	Availability(ctx context.Context, q Querier, date string, exclude BookingRef, orgID int64, now time.Time) (Availability, error)
	// Hold reserves the request's place and cars until now+HoldLength, replacing the ref's earlier hold. A taken
	// resource returns *BookingConflict and holds nothing.
	Hold(ctx context.Context, tx *sql.Tx, req BookingRequest, now time.Time) (until time.Time, err error)
	// Reserve keeps only the request's ritual place, until the end of the service date, replacing the ref's earlier hold.
	// Cars are never kept this long: a held car refuses everybody, a military order included.
	Reserve(ctx context.Context, tx *sql.Tx, req BookingRequest, now time.Time) (until time.Time, err error)
	// Release drops the ref's hold or reservation (no error when there is none).
	Release(ctx context.Context, tx *sql.Tx, ref BookingRef) error
	// Confirm books the request with every normal check (a taken resource: *BookingConflict) and drops the hold.
	Confirm(ctx context.Context, tx *sql.Tx, req BookingRequest, now time.Time) error
	// Amend changes a confirmed booking with the normal checks; reason goes to the provider's history. It returns
	// the lines describing what changed. A refused booking (Attention) is booked anew.
	Amend(ctx context.Context, tx *sql.Tx, req BookingRequest, reason string, now time.Time) ([]string, error)
	// Cancel cancels a confirmed booking.
	Cancel(ctx context.Context, tx *sql.Tx, ref BookingRef, reason string, by *Caller, ip string, now time.Time) error
	// Rituals lists every use of the halls and morgues with a service date in [from, to], from whatever source.
	Rituals(ctx context.Context, q Querier, from, to string, now time.Time) ([]RitualEntry, error)
	// State reads the live bookings of refs (missing refs are absent from the map). A hold comes with Status "hold" and
	// the place it keeps.
	State(ctx context.Context, q Querier, refs []BookingRef, now time.Time) (map[BookingRef]BookingState, error)
}
