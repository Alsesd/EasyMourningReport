package transport

import (
	"database/sql"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"legkyi/internal/core"
)

// orderFilter reads the day or range of a list request (date=, or from= and to=; today without either) and
// limits it to what the caller may see: a desk only its own division, staff every division or the one asked for.
func (a *api) orderFilter(r *http.Request, p *core.Caller) (Filter, error) {
	pm := core.Query(r)
	date, from, to := pm.String("date"), pm.String("from"), pm.String("to")
	status := pm.String("status")
	org := pm.OptInt("organisation_id")
	if err := pm.Err(); err != nil {
		return Filter{}, err
	}
	if date == "" && from == "" && to == "" {
		date = a.today()
	}
	if date == "" && (from == "" || to == "") {
		return Filter{}, core.HTTPError{Status: 400, Detail: "Вкажіть обидві дати діапазону: from і to."}
	}
	if date != "" {
		from, to = date, date
	}
	for _, v := range []string{from, to} {
		if v != "" && !core.ValidDate(v) {
			return Filter{}, errBadDate
		}
	}
	if from != "" && to != "" {
		f, _ := time.Parse("2006-01-02", from)
		t, _ := time.Parse("2006-01-02", to)
		if t.Before(f) || t.Sub(f) > 400*24*time.Hour {
			return Filter{}, core.HTTPError{Status: 400, Detail: "Некоректний діапазон дат."}
		}
	}
	scope, err := viewScope(p, org)
	if err != nil {
		return Filter{}, err
	}
	return Filter{From: from, To: to, Status: status, OrganisationID: scope}, nil
}

func (a *api) listTransportOrders(w http.ResponseWriter, r *http.Request, p *core.Caller) error {
	filter, err := a.orderFilter(r, p)
	if err != nil {
		return err
	}
	orders, err := ListOrders(r.Context(), a.Read, filter)
	if err != nil {
		return err
	}
	out := make([]transportOrderDTO, 0, len(orders))
	for _, o := range orders {
		out = append(out, a.orderDTO(o, p, nil))
	}
	core.WriteJSON(w, http.StatusOK, out)
	return nil
}

type transportDayDTO struct {
	Date  string `json:"date"`
	Total int    `json:"total"`
	// Open: orders still being worked on (submitted, accepted, in progress, car taken).
	Open int `json:"open"`
	// Attention: orders waiting for this caller. A dispatcher answers the submitted ones; a desk re-sends the
	// orders whose car was taken.
	Attention int `json:"attention"`
	// MilitaryOpen: open military orders (they take a car from an ordinary order).
	MilitaryOpen int            `json:"military_open"`
	ByStatus     map[string]int `json:"by_status"`
	// RequestsOpen: product requests needed that day that are not fully planned; Runs: goods runs of the day
	// (not cancelled).
	RequestsOpen int `json:"requests_open"`
	Runs         int `json:"runs"`
}

// listTransportDays counts the orders of every day in the range (only days with orders), for the date strip.
func (a *api) listTransportDays(w http.ResponseWriter, r *http.Request, p *core.Caller) error {
	filter, err := a.orderFilter(r, p)
	if err != nil {
		return err
	}
	days, err := CountByDay(r.Context(), a.Read, filter)
	if err != nil {
		return err
	}
	waiting := ""
	switch {
	case p.Can(Manage):
		waiting = Submitted
	case p.Can(Create):
		waiting = Bumped
	}
	byDate := map[string]*transportDayDTO{}
	for _, d := range days {
		dto := &transportDayDTO{Date: d.Date, ByStatus: d.ByStatus, MilitaryOpen: d.MilitaryOpen}
		for s, n := range d.ByStatus {
			dto.Total += n
			if Open(s) {
				dto.Open += n
			}
		}
		if waiting != "" {
			dto.Attention = d.ByStatus[waiting]
		}
		byDate[d.Date] = dto
	}
	day := func(date string) *transportDayDTO {
		if byDate[date] == nil {
			byDate[date] = &transportDayDTO{Date: date, ByStatus: map[string]int{}}
		}
		return byDate[date]
	}
	// Days with only goods runs or only open product requests appear too.
	runs, err := CountRunsByDay(r.Context(), a.Read, filter.From, filter.To, filter.OrganisationID)
	if err != nil {
		return err
	}
	for date, n := range runs {
		day(date).Runs = n
	}
	where, args := "WHERE r.status = ? AND r.need_date >= ? AND r.need_date <= ?", []any{RequestSubmitted, filter.From, filter.To}
	if filter.OrganisationID != 0 {
		where += " AND r.organisation_id = ?"
		args = append(args, filter.OrganisationID)
	}
	reqs, err := LoadRequests(r.Context(), a.Read, where, args...)
	if err != nil {
		return err
	}
	for _, q := range reqs {
		if q.Open() {
			day(q.NeedDate).RequestsOpen++
		}
	}
	out := make([]transportDayDTO, 0, len(byDate))
	for _, d := range slices.Sorted(maps.Keys(byDate)) {
		out = append(out, *byDate[d])
	}
	core.WriteJSON(w, http.StatusOK, out)
	return nil
}

func (a *api) readTransportOrder(w http.ResponseWriter, r *http.Request, p *core.Caller) error {
	pm := core.Query(r)
	id := pm.PathInt("oid")
	if err := pm.Err(); err != nil {
		return err
	}
	return a.sendOrder(w, r, p, id, seesHistory(p))
}

func (a *api) createTransportOrder(w http.ResponseWriter, r *http.Request, p *core.Caller) error {
	in, err := parseOrder(r)
	if err != nil {
		return err
	}
	ip, name := a.ClientIP(r), p.DisplayName()
	var id int64
	err = a.Write(r.Context(), func(tx *sql.Tx) error {
		var err error
		if err = prepareOrder(r.Context(), tx, &in, nil); err != nil {
			return err
		}
		if err = a.claimOrder(r.Context(), tx, in, 0, p, name, ip); err != nil {
			return err
		}
		if id, err = CreateOrder(r.Context(), tx, p.Org.ID, p.ID, name, in, a.Now()); err != nil {
			return err
		}
		if err := a.Audit(tx, ip, p, "створено замовлення транспорту", in.Deceased+" · "+in.ServiceDate+militaryMark(in.Military)); err != nil {
			return err
		}
		title := "Нове замовлення транспорту"
		if in.Military {
			title = "Нове ВІЙСЬКОВЕ замовлення транспорту"
		}
		return a.NotifyHolders(r.Context(), tx, p.ID, 0, []string{Manage}, "transport.new", title, orderLine(p.Org.Name, in), "/admin/transport")
	})
	if err != nil {
		return err
	}
	return a.sendOrder(w, r, p, id, false)
}

var errCarRequired = core.HTTPError{Status: 409, Code: "car_required",
	Detail: "Призначте авто для кожної частини замовлення, перш ніж прийняти його."}

// errFromClientOrder: an order booked from the order desk (orders dev) changes only through that client order.
var errFromClientOrder = core.HTTPError{Status: 409, Detail: "Це замовлення оформлене на столі замовлень: змініть або скасуйте його через «Замовлення»."}

var errOrderLocked = core.HTTPError{Status: 409, Detail: "Замовлення вже розглянуто диспетчером, змінити його не можна."}

func (a *api) updateTransportOrder(w http.ResponseWriter, r *http.Request, p *core.Caller) error {
	pm := core.Query(r)
	id := pm.PathInt("oid")
	if err := pm.Err(); err != nil {
		return err
	}
	in, err := parseOrder(r)
	if err != nil {
		return err
	}
	ip, name := a.ClientIP(r), p.DisplayName()
	err = a.Write(r.Context(), func(tx *sql.Tx) error {
		o, err := a.loadOwnOrder(r, tx, p, id)
		if err != nil {
			return err
		}
		if o.SourceRef != "" {
			return errFromClientOrder
		}
		if o.Status != Submitted && o.Status != Bumped {
			return errOrderLocked
		}
		if err := prepareOrder(r.Context(), tx, &in, &o); err != nil {
			return err
		}
		if err := a.claimOrder(r.Context(), tx, in, id, p, name, ip); err != nil {
			return err
		}
		if err := UpdateOrder(r.Context(), tx, id, p.ID, name, in, a.Now()); err != nil {
			return err
		}
		if err := a.Audit(tx, ip, p, "змінено замовлення транспорту", in.Deceased+" · "+in.ServiceDate+militaryMark(in.Military)); err != nil {
			return err
		}
		if o.Status == Bumped { // sent again after the car was taken: the dispatchers should look again
			return a.NotifyHolders(r.Context(), tx, p.ID, 0, []string{Manage}, "transport.new", "Замовлення надіслано знову", orderLine(p.Org.Name, in), "/admin/transport")
		}
		return nil
	})
	if err != nil {
		return err
	}
	return a.sendOrder(w, r, p, id, false)
}

func (a *api) cancelTransportOrder(w http.ResponseWriter, r *http.Request, p *core.Caller) error {
	pm := core.Query(r)
	id := pm.PathInt("oid")
	if err := pm.Err(); err != nil {
		return err
	}
	ip, name := a.ClientIP(r), p.DisplayName()
	err := a.Write(r.Context(), func(tx *sql.Tx) error {
		o, err := a.loadOwnOrder(r, tx, p, id)
		if err != nil {
			return err
		}
		if o.SourceRef != "" {
			return errFromClientOrder
		}
		if o.Status != Submitted && o.Status != Bumped {
			return core.HTTPError{Status: 409, Detail: "Замовлення вже розглянуто диспетчером. Зв’яжіться з ним, щоб скасувати."}
		}
		if err := SetOrderStatus(r.Context(), tx, id, Cancelled, "", p.ID, name, a.Now()); err != nil {
			return err
		}
		if err := a.Audit(tx, ip, p, "скасовано замовлення транспорту", o.Deceased+" · "+o.ServiceDate); err != nil {
			return err
		}
		return a.NotifyHolders(r.Context(), tx, p.ID, 0, []string{Manage}, "transport.cancelled", "Замовлення скасовано",
			core.JoinNames(o.OrganisationName, o.Deceased, o.ServiceDate), "/admin/transport")
	})
	if err != nil {
		return err
	}
	return a.sendOrder(w, r, p, id, false)
}

func (a *api) setTransportOrderStatus(w http.ResponseWriter, r *http.Request, p *core.Caller) error {
	pm := core.Query(r)
	id := pm.PathInt("oid")
	if err := pm.Err(); err != nil {
		return err
	}
	body, err := core.ReadBody(r)
	if err != nil {
		return err
	}
	status := body.Literal("status", Accepted, InProgress, Done, Rejected)
	note := strings.TrimSpace(body.OptString("note", "", 500))
	if err := body.Err(); err != nil {
		return err
	}
	if status == Rejected && note == "" {
		return core.FormError{Message: "Вкажіть причину відмови."}
	}
	ip, name := a.ClientIP(r), p.DisplayName()
	err = a.Write(r.Context(), func(tx *sql.Tx) error {
		o, err := a.loadOrder(r, tx, p, id)
		if err != nil {
			return err
		}
		if !CanSet(o.Status, status) {
			return core.HTTPError{Status: 409, Detail: "Цей статус не можна встановити для замовлення в поточному стані."}
		}
		if (status == Accepted || status == InProgress) && !o.HasCars() {
			return errCarRequired
		}
		if err := SetOrderStatus(r.Context(), tx, id, status, note, p.ID, name, a.Now()); err != nil {
			return err
		}
		if err := a.Audit(tx, ip, p, "змінено статус замовлення транспорту",
			o.OrganisationName+" · "+o.Deceased+" → "+status); err != nil {
			return err
		}
		if o.SubmittedByID == p.ID {
			return nil
		}
		return a.Notify(tx, []int64{o.SubmittedByID}, "transport.status", "Замовлення «"+o.Deceased+"»: "+statusLabel(status),
			core.JoinNames(note, o.ServiceDate), "/admin/transport")
	})
	if err != nil {
		return err
	}
	return a.sendOrder(w, r, p, id, true)
}

// setTransportBearers: the dispatcher names the men who will carry (at most the crew size ordered).
func (a *api) setTransportBearers(w http.ResponseWriter, r *http.Request, p *core.Caller) error {
	pm := core.Query(r)
	id := pm.PathInt("oid")
	if err := pm.Err(); err != nil {
		return err
	}
	body, err := core.ReadBody(r)
	if err != nil {
		return err
	}
	raw := body.StringList("names", 6)
	if err := body.Err(); err != nil {
		return err
	}
	names := make([]string, 0, len(raw))
	for _, n := range raw {
		n = strings.TrimSpace(n)
		if c := utf8.RuneCountInString(n); c < 1 || c > 100 {
			return core.FormError{Message: "Кожне прізвище — від 1 до 100 символів."}
		}
		names = append(names, n)
	}
	ip, name := a.ClientIP(r), p.DisplayName()
	err = a.Write(r.Context(), func(tx *sql.Tx) error {
		o, err := a.loadOrder(r, tx, p, id)
		if err != nil {
			return err
		}
		if o.Carriers == nil {
			return core.HTTPError{Status: 409, Detail: "У замовленні немає виносу."}
		}
		if o.Status == Rejected || o.Status == Cancelled {
			return core.HTTPError{Status: 409, Detail: "Замовлення відхилено або скасовано."}
		}
		if len(names) > o.Carriers.Count {
			return core.FormError{Message: "Носіїв більше, ніж замовлено (" + strconv.Itoa(o.Carriers.Count) + ")."}
		}
		if err := SetBearers(r.Context(), tx, id, names, p.ID, name, a.Now()); err != nil {
			return err
		}
		return a.Audit(tx, ip, p, "призначено носіїв замовлення транспорту",
			o.OrganisationName+" · "+o.Deceased+" · "+strings.Join(names, ", "))
	})
	if err != nil {
		return err
	}
	return a.sendOrder(w, r, p, id, true)
}

func statusLabel(s string) string {
	switch s {
	case Accepted:
		return "прийнято"
	case InProgress:
		return "виконується"
	case Done:
		return "виконано"
	case Rejected:
		return "відхилено"
	}
	return s
}

// board is the dispatcher's one call for a day: orders, goods runs, open product requests and the active fleet.
func (a *api) board(w http.ResponseWriter, r *http.Request, p *core.Caller) error {
	pm := core.Query(r)
	date := pm.String("date")
	if err := pm.Err(); err != nil {
		return err
	}
	date, err := a.dateOrToday(date)
	if err != nil {
		return err
	}
	orders, err := ListOrders(r.Context(), a.Read, Filter{From: date, To: date})
	if err != nil {
		return err
	}
	runs, err := ListRuns(r.Context(), a.Read, RunFilter{From: date, To: date})
	if err != nil {
		return err
	}
	open, err := openRequests(a, r, 0, date)
	if err != nil {
		return err
	}
	cars, err := ListCars(r.Context(), a.Read, false)
	if err != nil {
		return err
	}
	carByID, err := a.carMap(r, a.Read)
	if err != nil {
		return err
	}
	od := make([]transportOrderDTO, 0, len(orders))
	for _, o := range orders {
		od = append(od, a.orderDTO(o, p, nil))
	}
	cd := make([]carDTO, 0, len(cars))
	for _, c := range cars {
		cd = append(cd, carJSON(c))
	}
	core.WriteJSON(w, http.StatusOK, map[string]any{"orders": od, "runs": runsJSON(runs, carByID, 0), "open_requests": requestsJSON(open), "cars": cd})
	return nil
}
