package transport

import (
	"context"
	"database/sql"
	"net/http"
	"strings"
	"unicode/utf8"

	"legkyi/internal/core"
)

// stopNames reads and checks a list of stop names.
func stopNames(b *core.Body) []string {
	raw := b.StringList("stops", 10)
	out := make([]string, 0, len(raw))
	for _, s := range raw {
		s = strings.TrimSpace(s)
		if n := utf8.RuneCountInString(s); n < 1 || n > 200 {
			b.Fail("stops", "Кожна зупинка — від 1 до 200 символів", "value_error")
			break
		}
		out = append(out, s)
	}
	return out
}

// reqString reads a required text field; blanks do not count as an answer.
func reqString(b *core.Body, name string, max int) string {
	v := strings.TrimSpace(b.String(name, 1, max))
	if v == "" {
		if b.Has(name) {
			b.Fail(name, "Поле обов’язкове", "value_error")
		}
	}
	return v
}

func timeField(b *core.Body, name string) string {
	t := strings.TrimSpace(b.String(name, 1, 5))
	if t != "" && !core.ValidTime(t) {
		b.Fail(name, "Час має мати вигляд ГГ:ХХ", "value_error")
	}
	return t
}

// optTime reads an optional HH:MM time ("" when absent or empty).
func optTime(b *core.Body, name string) string {
	t := strings.TrimSpace(b.OptString(name, "", 5))
	if t != "" && !core.ValidTime(t) {
		b.Fail(name, "Час має мати вигляд ГГ:ХХ", "value_error")
	}
	return t
}

// readOrder reads the content of an order body (errors collect in the body). override is the manual override path:
// the carriers' time may be given with a ritual (it is used as is), departures are kept when given, the final point
// may be left out (an old order keeps its cemetery number) and the midnight rule is not applied.
func readOrder(body *core.Body, override bool) Input {
	in := Input{
		ServiceDate: strings.TrimSpace(body.String("service_date", 10, 10)),
		Deceased:    reqString(body, "deceased", 200),
		Notes:       strings.TrimSpace(body.OptString("notes", "", 1000)),
		Military:    body.OptBool("military", false),
	}
	if in.ServiceDate != "" && !core.ValidDate(in.ServiceDate) {
		body.Fail("service_date", "Дата має мати вигляд 2026-10-31", "value_error")
	}
	if rb := body.Object("ritual"); rb != nil {
		in.Ritual = &Ritual{PlaceID: rb.Int("place_id", 1, false), Time: timeField(rb, "time"), Minutes: RitualMinutes}
		if !override && core.ValidTime(in.Ritual.Time) && !endsByMidnight(in.Ritual.Time, RitualMinutes) {
			rb.Fail("time", "Прощання має закінчитися до півночі", "value_error")
		}
	}
	if d := body.Object("delivery"); d != nil {
		car, id := carFields(d)
		in.Delivery = &Delivery{
			CarNumber: car,
			CarID:     id,
			Departure: reqString(d, "departure", 300),
			Time:      timeField(d, "time"),
			Stops:     stopNames(d),
		}
		if in.Ritual != nil { // the ritual's place when omitted
			in.Delivery.Destination = strings.TrimSpace(d.OptString("destination", "", 300))
		} else {
			in.Delivery.Destination = reqString(d, "destination", 300)
		}
	}
	if c := body.Object("carriers"); c != nil {
		n := c.Int("count", 1, false)
		if !ValidCrew(int(n)) {
			c.Fail("count", "Бригада виносу — 4 або 6 осіб", "value_error")
		}
		car, id := carFields(c)
		in.Carriers = &Carriers{CarNumber: car, CarID: id, Count: int(n), Stops: stopNames(c)}
		switch {
		case in.Ritual != nil && !override: // the carrying starts when the ritual ends: an input time is ignored
		case in.Ritual != nil:
			in.Carriers.Time = optTime(c, "time")
		default:
			in.Carriers.Time = timeField(c, "time")
		}
		if fb := c.Object("final"); fb != nil {
			in.Carriers.Final = &Final{Kind: fb.Literal("kind", FinalCemetery, FinalCremation), PlaceID: fb.Int("place_id", 1, false)}
		} else if !override {
			c.Fail("final", "Оберіть кінцевий пункт: кладовище або морг (кремація)", "missing")
		}
		in.SameCar = c.OptBool("same_car", false)
		// With a ritual the carriers leave from its place; otherwise from where the delivery ends unless the desk
		// names another place.
		dep := strings.TrimSpace(c.OptString("departure", "", 300))
		switch {
		case in.Ritual != nil && !override:
		case dep != "":
			in.Carriers.Departure = dep
		case in.Ritual != nil:
		case in.Delivery != nil && in.Delivery.Destination != "":
			in.Carriers.Departure = in.Delivery.Destination
		default:
			c.Fail("departure", "Поле обов’язкове", "value_error")
		}
	}
	return in
}

var errNoParts = core.FormError{Message: "Додайте доставку, винос або обидва пункти."}

// parseOrder validates a submitted order. At least one of delivery and carriers is required (a ritual alone is not
// an order for transport).
func parseOrder(r *http.Request) (Input, error) {
	body, err := core.ReadBody(r)
	if err != nil {
		return Input{}, err
	}
	in := readOrder(body, false)
	if err := body.Err(); err != nil {
		return in, err
	}
	if in.Delivery == nil && in.Carriers == nil {
		return in, errNoParts
	}
	return in, nil
}

func seqError(errs []core.FieldError, part, field, msg string) []core.FieldError {
	return append(errs, core.FieldError{Loc: []any{"body", part, field}, Msg: msg, Type: "value_error"})
}

// sameCar reports whether both parts of the content are on one car.
func (in Input) sameCar() bool {
	return in.Delivery != nil && in.Carriers != nil && NormCar(in.Delivery.CarNumber) != "" && NormCar(in.Delivery.CarNumber) == NormCar(in.Carriers.CarNumber)
}

// checkSequence applies the order of times on the normal path (after the cars and places are resolved): a ritual
// does not start before the car picks the deceased up, and the same car does not carry before it delivers.
func checkSequence(in Input) error {
	var errs []core.FieldError
	d := in.Delivery
	if r := in.Ritual; r != nil {
		if d != nil && core.ValidTime(d.Time) && r.Time < d.Time {
			errs = seqError(errs, "ritual", "time", "Прощання не може початися раніше, ніж авто забере померлого ("+d.Time+")")
		}
	} else if in.sameCar() && core.ValidTime(d.Time) && in.Carriers.Time < d.Time {
		errs = seqError(errs, "carriers", "time", "Винос тим самим авто не може бути раніше доставки ("+d.Time+")")
	}
	if len(errs) > 0 {
		return core.ValidationError{Errs: errs}
	}
	return nil
}

// prepareOrder settles cars and places of a desk's input and checks the order of times (inside the write tx).
func prepareOrder(ctx context.Context, tx *sql.Tx, in *Input, old *Order) error {
	keepCars, keepPlaces := map[int64]bool{}, map[int64]bool{}
	if old != nil {
		keepCars, keepPlaces = old.carIDs(), old.placeIDs()
	}
	if err := resolvePlaces(ctx, tx, in, keepPlaces, false); err != nil {
		return err
	}
	if err := resolveCars(ctx, tx, in, keepCars); err != nil {
		return err
	}
	if in.TripMinutes == 0 {
		in.TripMinutes = TripMinutes
	}
	return checkSequence(*in)
}
