package orders

import (
	"net/http"

	"legkyi/internal/core"
)

type busyDTO struct {
	Start string `json:"start"`
	End   string `json:"end"`
	Hold  bool   `json:"hold"`
	Mine  bool   `json:"mine"`
	Label string `json:"label"`
}

type placeSlotsDTO struct {
	ID         int64     `json:"id"`
	Kind       string    `json:"kind"`
	Name       string    `json:"name"`
	Address    string    `json:"address"`
	Busy       []busyDTO `json:"busy"`
	FreeStarts []string  `json:"free_starts"`
}

type carSlotsDTO struct {
	ID    int64     `json:"id"`
	Plate string    `json:"plate"`
	Label string    `json:"label"`
	Busy  []busyDTO `json:"busy"`
}

func busyList(in []core.BusySpan) []busyDTO {
	out := make([]busyDTO, 0, len(in))
	for _, b := range in {
		out = append(out, busyDTO{b.Start, b.End, b.Hold, b.Mine, b.Label})
	}
	return out
}

func (a *api) availability(w http.ResponseWriter, r *http.Request, c *core.Caller) error {
	if a.Bookings == nil {
		return errNoBook
	}
	pm := core.Query(r)
	date := pm.String("date")
	order := pm.OptInt("order")
	if err := pm.Err(); err != nil {
		return err
	}
	if !core.ValidDate(date) {
		return core.HTTPError{Status: 400, Detail: "Дата має мати вигляд 2026-10-31"}
	}
	var ref core.BookingRef
	if order != nil {
		ref = Order{ID: *order}.Ref()
	}
	av, err := a.Bookings.Availability(r.Context(), a.Read, date, ref, c.Org.ID, a.Now())
	if err != nil {
		return err
	}
	places := make([]placeSlotsDTO, 0, len(av.Places))
	for _, p := range av.Places {
		places = append(places, placeSlotsDTO{p.ID, p.Kind, p.Name, p.Address, busyList(p.Busy), p.FreeStarts})
	}
	cars := make([]carSlotsDTO, 0, len(av.Cars))
	for _, cs := range av.Cars {
		cars = append(cars, carSlotsDTO{cs.ID, cs.Plate, cs.Label, busyList(cs.Busy)})
	}
	core.WriteJSON(w, http.StatusOK, map[string]any{"date": av.Date, "step_minutes": av.StepMinutes, "ritual_minutes": av.RitualMinutes,
		"trip_minutes": av.TripMinutes, "places": places, "cars": cars})
	return nil
}
