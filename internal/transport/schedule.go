package transport

import (
	"net/http"
	"sort"
	"strconv"
	"time"

	"legkyi/internal/core"
)

// The weekly time sheet: when each car, mourning house and morgue is booked and when it is free.

type scheduleResourceDTO struct {
	Key    string `json:"key"` // "car:12", "plate:АА1234ВВ" (old free text not in the fleet), "place:3"
	Kind   string `json:"kind"`
	ID     *int64 `json:"id"`
	Label  string `json:"label"`
	Note   string `json:"note"`
	Active bool   `json:"active"`
}

type scheduleBookingDTO struct {
	Resource     string `json:"resource"`
	Start        string `json:"start"`
	End          string `json:"end"`
	Part         string `json:"part"`
	Source       string `json:"source"` // "order" or "run"
	ID           int64  `json:"id"`
	Status       string `json:"status"`
	Military     bool   `json:"military"`
	Mine         bool   `json:"mine"`
	Organisation string `json:"organisation"`
	Title        string `json:"title"`
	Holds        bool   `json:"holds"`
}

type scheduleDTO struct {
	From          string                `json:"from"`
	To            string                `json:"to"`
	TripMinutes   int                   `json:"trip_minutes"`
	RitualMinutes int                   `json:"ritual_minutes"`
	Resources     []scheduleResourceDTO `json:"resources"`
	Bookings      []scheduleBookingDTO  `json:"bookings"`
}

// mondayOf is the Monday of the week of t (a calendar date).
func mondayOf(t time.Time) time.Time {
	d := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	return d.AddDate(0, 0, -((int(d.Weekday()) + 6) % 7))
}

// schedule answers GET /transport/schedule?from=YYYY-MM-DD&days=N (days 1–14, default 7; from defaults to the
// Monday of the current week in the business zone).
func (a *api) schedule(w http.ResponseWriter, r *http.Request, p *core.Caller) error {
	pm := core.Query(r)
	from := pm.String("from")
	days := pm.Int("days", 7, 1, 14)
	if err := pm.Err(); err != nil {
		return err
	}
	if from == "" {
		from = mondayOf(a.Now().In(core.ZoneOf(a.Services))).Format("2006-01-02")
	}
	if !core.ValidDate(from) {
		return errBadDate
	}
	all := seesAll(p)
	var own int64
	if !all {
		if p.Org == nil {
			return core.HTTPError{Status: 403, Detail: "Недостатньо прав для цієї дії."}
		}
		own = p.Org.ID
	}
	start, _ := time.Parse("2006-01-02", from)
	end := start.AddDate(0, 0, int(days)) // exclusive
	to := end.AddDate(0, 0, -1).Format("2006-01-02")
	readFrom, readTo := start.AddDate(0, 0, -1).Format("2006-01-02"), end.Format("2006-01-02")
	ctx := r.Context()

	cars, err := ListCars(ctx, a.Read, true)
	if err != nil {
		return err
	}
	places, err := ListPlaces(ctx, a.Read)
	if err != nil {
		return err
	}
	carByID, carByPlate := map[int64]Car{}, map[string]Car{}
	for _, c := range cars {
		carByID[c.ID], carByPlate[c.Plate] = c, c
	}
	placeByID := map[int64]Place{}
	for _, pl := range places {
		placeByID[pl.ID] = pl
	}
	used := map[string]bool{}
	plates := map[string]string{} // free-text plates with a booking: normalised -> shown
	carKey := func(b Booking) string {
		if c, ok := carByID[b.CarID]; ok && b.CarID != 0 {
			return "car:" + strconv.FormatInt(c.ID, 10)
		}
		if c, ok := carByPlate[b.Car]; ok {
			return "car:" + strconv.FormatInt(c.ID, 10)
		}
		plates[b.Car] = CarText(b.CarText)
		return "plate:" + b.Car
	}
	inRange := func(b Booking) bool { return b.Start.Before(end) && start.Before(b.End) }
	out := scheduleDTO{From: from, To: to, TripMinutes: TripMinutes, RitualMinutes: RitualMinutes,
		Resources: []scheduleResourceDTO{}, Bookings: []scheduleBookingDTO{}}

	orders, err := loadOrdersBare(ctx, a.Read, `WHERE o.service_date >= ? AND o.service_date <= ? AND o.status IN (?, ?, ?, ?, ?) ORDER BY o.id`,
		readFrom, readTo, Submitted, Accepted, InProgress, Done, Bumped)
	if err != nil {
		return err
	}
	for _, o := range orders {
		visible := all || o.OrganisationID == own
		for _, b := range orderBookings(o) {
			if !inRange(b) || (b.IsCar() && !showsCarBlock(o.Status)) { // a bumped order holds only its hall
				continue
			}
			dto := scheduleBookingDTO{Start: b.Start.Format(slotLayout), End: b.End.Format(slotLayout), Part: b.Part, Source: "order", ID: o.ID,
				Status: o.Status, Military: o.Military, Mine: own != 0 && o.OrganisationID == own}
			if b.IsCar() {
				dto.Resource, dto.Holds = carKey(b), holdsCar(o.Status)
			} else {
				pl, ok := placeByID[b.PlaceID]
				if !ok || pl.Kind == Cemetery {
					continue
				}
				dto.Resource, dto.Holds = b.Key(), holdsPlace(o.Status)
			}
			if visible {
				dto.Organisation, dto.Title = o.OrganisationName, o.Deceased
			}
			used[dto.Resource] = true
			out.Bookings = append(out.Bookings, dto)
		}
	}
	runs, err := ListRuns(ctx, a.Read, RunFilter{From: readFrom, To: readTo})
	if err != nil {
		return err
	}
	for _, run := range runs {
		if run.Status != RunPlanned && run.Status != RunInProgress && run.Status != RunDone {
			continue
		}
		b, ok := runBooking(run.ServiceDate, run.CarPlate, run.CarID, run.Time)
		if !ok || !inRange(b) {
			continue
		}
		stop := false
		for _, st := range run.Stops {
			if own != 0 && st.OrganisationID == own {
				stop = true
			}
		}
		dto := scheduleBookingDTO{Resource: carKey(b), Start: b.Start.Format(slotLayout), End: b.End.Format(slotLayout), Part: PartRun, Source: "run",
			ID: run.ID, Status: run.Status, Mine: stop, Holds: run.Status != RunDone}
		if all || stop {
			dto.Title = "Рейс продукції"
		}
		used[dto.Resource] = true
		out.Bookings = append(out.Bookings, dto)
	}

	// Live holds of draft client orders (orders dev): busy for everybody until they expire.
	holds, err := holdsBetween(ctx, a.Read, readFrom, readTo, a.Now())
	if err != nil {
		return err
	}
	for _, h := range holds {
		if !inRange(h.Booking) {
			continue
		}
		dto := scheduleBookingDTO{Start: h.Start.Format(slotLayout), End: h.End.Format(slotLayout), Part: h.Part, Source: "hold",
			Status: "hold", Mine: own != 0 && h.OrgID == own, Holds: true, Title: "Резерв до " + h.Until.In(core.ZoneOf(a.Services)).Format("15:04")}
		if reservedAhead(h.Until, core.ZoneOf(a.Services)) {
			dto.Title = "Попередня бронь"
		}
		if h.IsCar() {
			dto.Resource = carKey(h.Booking)
		} else {
			dto.Resource = h.Key()
		}
		if all || dto.Mine {
			dto.Organisation = h.UserName
		}
		used[dto.Resource] = true
		out.Bookings = append(out.Bookings, dto)
	}

	// Resources: cars (active, then any other with a booking, then old free-text plates), mourning houses, morgues.
	order := map[string]int{}
	addRes := func(res scheduleResourceDTO) {
		order[res.Key] = len(out.Resources)
		out.Resources = append(out.Resources, res)
	}
	for _, active := range []bool{true, false} {
		for _, c := range cars {
			key := "car:" + strconv.FormatInt(c.ID, 10)
			if c.Active == active && (active || used[key]) {
				addRes(scheduleResourceDTO{Key: key, Kind: "car", ID: idPtr(c.ID), Label: c.Display(), Note: c.Label, Active: c.Active})
			}
		}
	}
	plateKeys := make([]string, 0, len(plates))
	for k := range plates {
		plateKeys = append(plateKeys, k)
	}
	sort.Strings(plateKeys)
	for _, k := range plateKeys {
		addRes(scheduleResourceDTO{Key: "plate:" + k, Kind: "car", Label: plates[k], Active: false})
	}
	for _, kind := range []string{MourningHouse, Morgue} {
		for _, active := range []bool{true, false} {
			for _, pl := range places {
				key := "place:" + strconv.FormatInt(pl.ID, 10)
				if pl.Kind == kind && pl.Active == active && (active || used[key]) {
					note := pl.Address
					if note == "" {
						note = pl.Note
					}
					addRes(scheduleResourceDTO{Key: key, Kind: kind, ID: idPtr(pl.ID), Label: pl.Name, Note: note, Active: pl.Active})
				}
			}
		}
	}
	sort.SliceStable(out.Bookings, func(i, j int) bool {
		a, b := out.Bookings[i], out.Bookings[j]
		if order[a.Resource] != order[b.Resource] {
			return order[a.Resource] < order[b.Resource]
		}
		return a.Start < b.Start
	})
	core.WriteJSON(w, http.StatusOK, out)
	return nil
}
