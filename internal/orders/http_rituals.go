package orders

import (
	"net/http"
	"sort"
	"strconv"

	"legkyi/internal/core"
)

type ritualDTO struct {
	OrderID      int64    `json:"order_id"`
	Date         string   `json:"date"`
	Start        string   `json:"start"`
	End          string   `json:"end"`
	PlaceID      int64    `json:"place_id"`
	Place        string   `json:"place"`
	Deceased     string   `json:"deceased"`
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
	all, err := listOrders(r.Context(), a.Read, "WHERE o.service_date >= ? AND o.service_date <= ? AND o.status = ? ORDER BY o.id", from, to, Placed)
	if err != nil {
		return err
	}
	sts, err := a.states(r.Context(), all)
	if err != nil {
		return err
	}
	out := []ritualDTO{}
	for _, o := range all {
		st, ok := sts[o.Ref()]
		if !ok || st.Ritual == nil {
			continue
		}
		d := ritualDTO{OrderID: o.ID, Date: o.ServiceDate, Start: st.Ritual.Start, End: st.Ritual.End, PlaceID: st.Ritual.PlaceID, Place: st.Ritual.Name,
			Status: st.Status, StatusLabel: st.StatusLabel, Route: []string{}, Cars: []string{}, Mine: c.Org != nil && c.Org.ID == o.OrgID}
		if org != nil && o.OrgID != *org {
			d.OrderID, d.Hidden, d.Status, d.StatusLabel = 0, true, "", ""
			out = append(out, d)
			continue
		}
		d.Deceased, d.Organisation = o.Deceased, o.OrgName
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
		out = append(out, d)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Date != out[j].Date {
			return out[i].Date < out[j].Date
		}
		return out[i].Start < out[j].Start
	})
	core.WriteJSON(w, http.StatusOK, map[string]any{"from": from, "to": to, "items": out})
	return nil
}
