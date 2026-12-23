package transport

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"

	"legkyi/internal/core"
)

type placeDTO struct {
	ID      int64  `json:"id"`
	Kind    string `json:"kind"`
	Name    string `json:"name"`
	Address string `json:"address"`
	Note    string `json:"note"`
	Active  bool   `json:"active"`
}

func placeJSON(p Place) placeDTO { return placeDTO{p.ID, p.Kind, p.Name, p.Address, p.Note, p.Active} }

var placeKindLabel = map[string]string{MourningHouse: "зал прощання", Morgue: "морг", Cemetery: "кладовище"}

var errPlaceDuplicate = core.HTTPError{Status: 409, Detail: "Таке місце вже є в списку."}

// placeName reads and checks a place name (2–200 characters after collapsing spaces).
func placeName(b *core.Body) string {
	raw := b.String("name", 1, 200)
	n := core.NormName(raw)
	if b.Has("name") && raw != "" && len([]rune(n)) < 2 {
		b.Fail("name", "Назва — від 2 до 200 символів", "value_error")
	}
	return n
}

// nameTaken reports whether another place of the kind already has the name.
func nameTaken(r *http.Request, q core.Querier, kind, name string, except int64) (bool, error) {
	var n int
	err := q.QueryRowContext(r.Context(), "SELECT COUNT(*) FROM transport_places WHERE kind = ? AND name_key = ? AND id != ?", kind, PlaceKey(name), except).Scan(&n)
	return n > 0, err
}

func (a *api) listPlaces(w http.ResponseWriter, r *http.Request, p *core.Caller) error {
	list, err := ListPlaces(r.Context(), a.Read)
	if err != nil {
		return err
	}
	items := make([]placeDTO, 0, len(list))
	for _, pl := range list {
		items = append(items, placeJSON(pl))
	}
	core.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
	return nil
}

func (a *api) createPlace(w http.ResponseWriter, r *http.Request, p *core.Caller) error {
	body, err := core.ReadBody(r)
	if err != nil {
		return err
	}
	kind := body.Literal("kind", MourningHouse, Morgue, Cemetery)
	name := placeName(body)
	address := strings.TrimSpace(body.OptString("address", "", 300))
	note := strings.TrimSpace(body.OptString("note", "", 300))
	if err := body.Err(); err != nil {
		return err
	}
	ip := a.ClientIP(r)
	var place Place
	err = a.Write(r.Context(), func(tx *sql.Tx) error {
		taken, err := nameTaken(r, tx, kind, name, 0)
		if err != nil {
			return err
		}
		if taken {
			return errPlaceDuplicate
		}
		now := a.Now().Unix()
		res, err := tx.ExecContext(r.Context(), `INSERT INTO transport_places (kind, name, name_key, address, note, active, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, 1, ?, ?)`, kind, name, PlaceKey(name), address, note, now, now)
		if err != nil {
			return err
		}
		id, _ := res.LastInsertId()
		if place, err = GetPlace(r.Context(), tx, id); err != nil {
			return err
		}
		return a.Audit(tx, ip, p, "додано місце", placeKindLabel[kind]+" · "+name)
	})
	if err != nil {
		return err
	}
	core.WriteJSON(w, http.StatusOK, placeJSON(place))
	return nil
}

func (a *api) updatePlace(w http.ResponseWriter, r *http.Request, p *core.Caller) error {
	pm := core.Query(r)
	id := pm.PathInt("pid")
	if err := pm.Err(); err != nil {
		return err
	}
	body, err := core.ReadBody(r)
	if err != nil {
		return err
	}
	var name, address, note *string
	if body.Has("name") {
		n := placeName(body)
		name = &n
	}
	if body.Has("address") {
		v := strings.TrimSpace(body.OptString("address", "", 300))
		address = &v
	}
	if body.Has("note") {
		v := strings.TrimSpace(body.OptString("note", "", 300))
		note = &v
	}
	var active *bool
	if body.Has("active") {
		v := body.Bool("active")
		active = &v
	}
	if err := body.Err(); err != nil {
		return err
	}
	ip := a.ClientIP(r)
	var place Place
	err = a.Write(r.Context(), func(tx *sql.Tx) error {
		var err error
		if place, err = GetPlace(r.Context(), tx, id); errors.Is(err, ErrPlaceNotFound) {
			return core.HTTPError{Status: 404, Detail: "Місце не знайдено."}
		} else if err != nil {
			return err
		}
		var changes []string
		if name != nil && *name != place.Name {
			taken, err := nameTaken(r, tx, place.Kind, *name, id)
			if err != nil {
				return err
			}
			if taken {
				return errPlaceDuplicate
			}
			changes = append(changes, "назва: "+place.Name+" → "+*name)
			place.Name = *name
		}
		if address != nil {
			place.Address = *address
		}
		if note != nil {
			place.Note = *note
		}
		if active != nil && *active != place.Active {
			place.Active = *active
			if *active {
				changes = append(changes, "повернуто в роботу")
			} else {
				changes = append(changes, "виведено з роботи")
			}
		}
		place.UpdatedAt = a.Now().Unix()
		if _, err := tx.ExecContext(r.Context(), "UPDATE transport_places SET name = ?, name_key = ?, address = ?, note = ?, active = ?, updated_at = ? WHERE id = ?",
			place.Name, PlaceKey(place.Name), place.Address, place.Note, core.BoolInt(place.Active), place.UpdatedAt, id); err != nil {
			return err
		}
		return a.Audit(tx, ip, p, "змінено місце", core.JoinNames(placeKindLabel[place.Kind], place.Name, strings.Join(changes, "; ")))
	})
	if err != nil {
		return err
	}
	core.WriteJSON(w, http.StatusOK, placeJSON(place))
	return nil
}
