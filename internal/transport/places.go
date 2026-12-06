package transport

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"legkyi/internal/core"
)

// Place kinds. A ritual takes place in a mourning house or a morgue; the carrying-out ends at a cemetery, or at a
// morgue when there is a cremation.
const (
	MourningHouse = "mourning_house"
	Morgue        = "morgue"
	Cemetery      = "cemetery"
)

// Final point kinds of the carriers' part.
const (
	FinalCemetery  = "cemetery"
	FinalCremation = "cremation"
)

// placeKindOrder is the order of the kinds in lists (mourning houses, morgues, cemeteries).
var placeKindOrder = map[string]int{MourningHouse: 0, Morgue: 1, Cemetery: 2}

// Place is an entry of the dispatcher's list of places.
type Place struct {
	ID                        int64
	Kind, Name, Address, Note string
	Active                    bool
	CreatedAt, UpdatedAt      int64
}

// RitualKind reports whether a ritual may take place there.
func (p Place) RitualKind() bool { return p.Kind == MourningHouse || p.Kind == Morgue }

var ErrPlaceNotFound = errors.New("place not found")

// PlaceKey is the duplicate-check form of a name: lower case, runs of spaces collapsed.
func PlaceKey(name string) string { return strings.ToLower(core.NormName(name)) }

const placeColumns = `id, kind, name, address, note, active, created_at, updated_at`

func scanPlace(r scanner) (Place, error) {
	var p Place
	var act int
	err := r.Scan(&p.ID, &p.Kind, &p.Name, &p.Address, &p.Note, &act, &p.CreatedAt, &p.UpdatedAt)
	p.Active = act == 1
	return p, err
}

// ListPlaces returns every place (inactive ones too), ordered by kind (mourning houses, morgues, cemeteries), then name.
func ListPlaces(ctx context.Context, q core.Querier) ([]Place, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+placeColumns+` FROM transport_places
		ORDER BY CASE kind WHEN 'mourning_house' THEN 0 WHEN 'morgue' THEN 1 ELSE 2 END, name_key, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Place{}
	for rows.Next() {
		p, err := scanPlace(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// GetPlace returns one place or ErrPlaceNotFound.
func GetPlace(ctx context.Context, q core.Querier, id int64) (Place, error) {
	p, err := scanPlace(q.QueryRowContext(ctx, `SELECT `+placeColumns+` FROM transport_places WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrPlaceNotFound
	}
	return p, err
}

// placeIDs lists the places the order already uses (an edit may keep a place that was deactivated since).
func (o Order) placeIDs() map[int64]bool {
	m := map[int64]bool{}
	if o.Ritual != nil && o.Ritual.PlaceID != 0 {
		m[o.Ritual.PlaceID] = true
	}
	if o.Carriers != nil && o.Carriers.Final != nil && o.Carriers.Final.PlaceID != 0 {
		m[o.Carriers.Final.PlaceID] = true
	}
	return m
}

func placeFieldError(loc []any, msg string) error {
	return core.ValidationError{Errs: []core.FieldError{{Loc: append([]any{"body"}, loc...), Msg: msg, Type: "value_error"}}}
}

// lookupPlace loads a place an order names. keep lists the places the order already has; inactiveOK = the override path,
// which takes deactivated places too.
func lookupPlace(ctx context.Context, q core.Querier, id int64, loc []any, keep map[int64]bool, inactiveOK bool) (Place, error) {
	p, err := GetPlace(ctx, q, id)
	if errors.Is(err, ErrPlaceNotFound) {
		return p, placeFieldError(loc, "Місце не знайдено в списку місць")
	}
	if err != nil {
		return p, err
	}
	if !p.Active && !keep[id] && !inactiveOK {
		return p, placeFieldError(loc, "Місце «"+p.Name+"» виведено з роботи")
	}
	return p, nil
}

// resolvePlaces settles the ritual place and the carriers' final point of an input (names snapshotted, kinds
// checked) and fills the defaults that follow from the ritual: the delivery's destination when omitted, the
// carriers' departure and their time. override keeps given departures and times, and takes inactive places.
func resolvePlaces(ctx context.Context, q core.Querier, in *Input, keep map[int64]bool, override bool) error {
	if in.Ritual != nil {
		p, err := lookupPlace(ctx, q, in.Ritual.PlaceID, []any{"ritual", "place_id"}, keep, override)
		if err != nil {
			return err
		}
		if !p.RitualKind() {
			return placeFieldError([]any{"ritual", "place_id"}, "Прощання проводять у залі прощання або в морзі")
		}
		in.Ritual.Place, in.Ritual.PlaceKind = p.Name, p.Kind
		if in.Ritual.Minutes == 0 {
			in.Ritual.Minutes = RitualMinutes
		}
	}
	if in.Carriers != nil && in.Carriers.Final != nil {
		f := in.Carriers.Final
		p, err := lookupPlace(ctx, q, f.PlaceID, []any{"carriers", "final"}, keep, override)
		if err != nil {
			return err
		}
		want := Cemetery
		if f.Kind == FinalCremation {
			want = Morgue
		}
		if p.Kind != want {
			return placeFieldError([]any{"carriers", "final"}, "Для поховання оберіть кладовище, для кремації — морг")
		}
		f.Place = p.Name
	}
	if in.Ritual == nil {
		return nil
	}
	if in.Delivery != nil && in.Delivery.Destination == "" {
		in.Delivery.Destination = in.Ritual.Place
	}
	if in.Carriers != nil {
		if !override || in.Carriers.Departure == "" {
			in.Carriers.Departure = in.Ritual.Place
		}
		if !override || in.Carriers.Time == "" {
			t, ok := addMinutes(in.Ritual.Time, in.Ritual.Minutes)
			if !ok && override {
				return placeFieldError([]any{"carriers", "time"}, "Прощання закінчується опівночі або пізніше: вкажіть час виносу")
			}
			if !ok {
				return placeFieldError([]any{"ritual", "time"}, msgCarryPastMidnight)
			}
			in.Carriers.Time = t
		}
	}
	return nil
}
