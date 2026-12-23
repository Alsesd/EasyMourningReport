package transport

import "reflect"

// keepUntouched fits a client order's correction to the transport order as it is now: what the caller did not change
// (equal in prev, what their order held before, and in) keeps the live value, which a dispatcher may have changed since
// the booking was made. It reports whether the caller changed the schedule (the day, the ritual or a trip); when not,
// the live parts are taken over whole, manual lengths and stops included.
func keepUntouched(prev Input, in *Input, live Order) bool {
	keep(prev.Deceased, &in.Deceased, live.Deceased)
	keep(prev.Notes, &in.Notes, live.Notes)
	keep(prev.Military, &in.Military, live.Military)
	if prev.ServiceDate == in.ServiceDate && prev.SameCar == in.SameCar && reflect.DeepEqual(prev.Ritual, in.Ritual) &&
		reflect.DeepEqual(prev.Delivery, in.Delivery) && reflect.DeepEqual(prev.Carriers, in.Carriers) {
		in.ServiceDate, in.Ritual, in.Delivery, in.Carriers, in.TripMinutes = live.ServiceDate, live.Ritual, live.Delivery, live.Carriers, live.TripMinutes
		in.SameCar = false // the live parts already name their cars
		return false
	}
	keep(prev.ServiceDate, &in.ServiceDate, live.ServiceDate)
	in.TripMinutes = live.TripMinutes
	if prev.SameCar && in.SameCar {
		in.SameCar = live.SameCar() // the dispatcher may have given the carriers a car of their own
	}

	if prev.Ritual != nil && in.Ritual != nil && live.Ritual != nil {
		keep(prev.Ritual.PlaceID, &in.Ritual.PlaceID, live.Ritual.PlaceID)
		keep(prev.Ritual.Time, &in.Ritual.Time, live.Ritual.Time)
		in.Ritual.Minutes = live.Ritual.Minutes
	} else if reflect.DeepEqual(prev.Ritual, in.Ritual) {
		in.Ritual = live.Ritual
	}
	samePlace := (in.Ritual == nil) == (live.Ritual == nil) && (in.Ritual == nil || in.Ritual.PlaceID == live.Ritual.PlaceID)

	if p, d, l := prev.Delivery, in.Delivery, live.Delivery; p != nil && d != nil && l != nil {
		if p.CarID == d.CarID {
			d.CarID, d.CarNumber = l.CarID, l.CarNumber
		}
		keep(p.Departure, &d.Departure, l.Departure)
		keep(p.Time, &d.Time, l.Time)
		if samePlace { // otherwise the delivery goes to the new ritual's place
			keep(p.Destination, &d.Destination, l.Destination)
		}
		d.Stops = l.Stops
	} else if reflect.DeepEqual(p, d) {
		in.Delivery = l
	}
	if p, c, l := prev.Carriers, in.Carriers, live.Carriers; p != nil && c != nil && l != nil {
		if p.CarID == c.CarID {
			c.CarID, c.CarNumber = l.CarID, l.CarNumber
		}
		keep(p.Count, &c.Count, l.Count)
		if reflect.DeepEqual(p.Final, c.Final) {
			c.Final = l.Final
		}
		if in.Ritual == nil { // with a ritual both follow from it
			keep(p.Departure, &c.Departure, l.Departure)
			keep(p.Time, &c.Time, l.Time)
		}
		c.Stops = l.Stops
	} else if reflect.DeepEqual(p, c) {
		in.Carriers = l
	}
	return true
}

// keep puts the live value back into a field the caller left as it was.
func keep[T comparable](prev T, now *T, live T) {
	if *now == prev {
		*now = live
	}
}
