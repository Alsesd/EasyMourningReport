package transport

import (
	"errors"
	"net/http"
	"time"

	"legkyi/internal/core"
)

// api holds the platform services the handlers use (core.Services is all the module gets from the shell).
type api struct{ core.Services }

// routes lists the module's endpoints; the shell registers each behind its permission check.
func routes(s core.Services) []core.Route {
	a := &api{s}
	anyCode := []string{Create, ViewAll, Manage, Override}
	create := []string{Create}
	manage := []string{Manage}
	staff := []string{ViewAll, Manage, Override}
	return []core.Route{
		{Method: "GET", Path: "/transport/status", Codes: anyCode, Handler: func(w http.ResponseWriter, r *http.Request, p *core.Caller) error {
			core.WriteJSON(w, http.StatusOK, transportStatusDTO{true, "Замовлення транспорту: створюйте записи на день і стежте за відповіддю диспетчера."})
			return nil
		}},
		{Method: "GET", Path: "/transport/orders", Codes: anyCode, Handler: a.listTransportOrders},
		{Method: "GET", Path: "/transport/days", Codes: anyCode, Handler: a.listTransportDays},
		{Method: "GET", Path: "/transport/orders/{oid}", Codes: anyCode, Handler: a.readTransportOrder},
		{Method: "POST", Path: "/transport/orders", Codes: create, Member: true, Handler: a.createTransportOrder},
		{Method: "PUT", Path: "/transport/orders/{oid}", Codes: create, Member: true, Handler: a.updateTransportOrder},
		{Method: "POST", Path: "/transport/orders/{oid}/cancel", Codes: create, Member: true, Handler: a.cancelTransportOrder},
		{Method: "PUT", Path: "/transport/orders/{oid}/bearers", Codes: manage, Handler: a.setTransportBearers},
		{Method: "POST", Path: "/transport/orders/{oid}/status", Codes: manage, Handler: a.setTransportOrderStatus},
		{Method: "PATCH", Path: "/transport/orders/{oid}/assignment", Codes: manage, Handler: a.assignTransportOrder},
		{Method: "PUT", Path: "/transport/orders/{oid}/override", Codes: []string{Override}, Handler: a.overrideTransportOrder},
		{Method: "PUT", Path: "/transport/orders/{oid}/cargo", Codes: manage, Handler: a.putOrderCargo},
		{Method: "GET", Path: "/transport/cars", Codes: anyCode, Handler: a.listCars},
		{Method: "POST", Path: "/transport/cars", Codes: manage, Handler: a.createCar},
		{Method: "PATCH", Path: "/transport/cars/{cid}", Codes: manage, Handler: a.updateCar},
		{Method: "GET", Path: "/transport/places", Codes: anyCode, Handler: a.listPlaces},
		{Method: "POST", Path: "/transport/places", Codes: manage, Handler: a.createPlace},
		{Method: "PATCH", Path: "/transport/places/{pid}", Codes: manage, Handler: a.updatePlace},
		{Method: "GET", Path: "/transport/schedule", Codes: append([]string{ScheduleView}, anyCode...), Handler: a.schedule},
		{Method: "GET", Path: "/transport/catalog", Codes: anyCode, Handler: a.getCatalog},
		{Method: "GET", Path: "/transport/product-requests", Codes: anyCode, Handler: a.listRequests},
		{Method: "POST", Path: "/transport/product-requests", Codes: create, Member: true, Handler: a.createRequest},
		{Method: "PATCH", Path: "/transport/product-requests/{rid}", Codes: create, Member: true, Handler: a.updateRequest},
		{Method: "POST", Path: "/transport/product-requests/{rid}/cancel", Codes: create, Member: true, Handler: a.cancelRequest},
		{Method: "POST", Path: "/transport/product-requests/{rid}/reject", Codes: manage, Handler: a.rejectRequest},
		{Method: "GET", Path: "/transport/runs", Codes: anyCode, Handler: a.listRuns},
		{Method: "POST", Path: "/transport/runs", Codes: manage, Handler: a.createRun},
		{Method: "PATCH", Path: "/transport/runs/{rid}", Codes: manage, Handler: a.updateRun},
		{Method: "POST", Path: "/transport/runs/{rid}/status", Codes: manage, Handler: a.setRunStatus},
		{Method: "GET", Path: "/transport/board", Codes: staff, Handler: a.board},
	}
}

// seesAll: whoever holds view_all, manage or override sees every division's orders (a dispatcher may belong to a
// division or to none); everyone else only their own division's.
func seesAll(p *core.Caller) bool {
	return p.Can(ViewAll, Manage, Override)
}

// viewScope is the organisation a list is limited to: a desk its own (403 without one), staff the one asked for, or
// 0 for every organisation.
func viewScope(p *core.Caller, asked *int64) (int64, error) {
	if !seesAll(p) {
		if p.Org == nil {
			return 0, core.HTTPError{Status: 403, Detail: "Недостатньо прав для цієї дії."}
		}
		return p.Org.ID, nil
	}
	if asked != nil {
		return *asked, nil
	}
	return 0, nil
}

// seesHistory: the order history is for staff.
func seesHistory(p *core.Caller) bool { return seesAll(p) }

// loadOrder resolves an order the caller may see; other divisions' orders answer 404 unless the caller may
// see every division's orders.
func (a *api) loadOrder(r *http.Request, q core.Querier, p *core.Caller, id int64) (Order, error) {
	return a.findOrder(r, q, p, id, seesAll(p))
}

// loadOwnOrder resolves an order of the caller's own division only. Editing and cancelling use it: seeing every
// division's orders (manage, view_all) never lets someone rewrite another division's order.
func (a *api) loadOwnOrder(r *http.Request, q core.Querier, p *core.Caller, id int64) (Order, error) {
	return a.findOrder(r, q, p, id, false)
}

func (a *api) findOrder(r *http.Request, q core.Querier, p *core.Caller, id int64, all bool) (Order, error) {
	o, err := GetOrder(r.Context(), q, id)
	if errors.Is(err, ErrNotFound) || (err == nil && !all && (p.Org == nil || o.OrganisationID != p.Org.ID)) {
		return o, core.HTTPError{Status: 404, Detail: "Замовлення не знайдено."}
	}
	return o, err
}

// reloadOrder reads an order after a change for the reply, with its history when asked.
func (a *api) reloadOrder(r *http.Request, p *core.Caller, id int64, history bool) (transportOrderDTO, error) {
	o, err := a.loadOrder(r, a.Read, p, id)
	if err != nil {
		return transportOrderDTO{}, err
	}
	var events []Event
	if history {
		if events, err = OrderEvents(r.Context(), a.Read, id); err != nil {
			return transportOrderDTO{}, err
		}
	}
	return a.orderDTO(o, p, events), nil
}

// sendOrder replies with the order (reloadOrder).
func (a *api) sendOrder(w http.ResponseWriter, r *http.Request, p *core.Caller, id int64, history bool) error {
	d, err := a.reloadOrder(r, p, id, history)
	if err != nil {
		return err
	}
	core.WriteJSON(w, http.StatusOK, d)
	return nil
}

// zone is the business time zone (APP_TIMEZONE), whatever the machine runs in.
func (a *api) zone() *time.Location { return core.ZoneOf(a.Services) }

func (a *api) today() string { return a.Now().In(a.zone()).Format("2006-01-02") }

var errBadDate = core.HTTPError{Status: 400, Detail: "Дата має мати вигляд 2026-10-31"}

// dateOrToday reads the day of a query: today when empty, else a YYYY-MM-DD date.
func (a *api) dateOrToday(date string) (string, error) {
	if date == "" {
		return a.today(), nil
	}
	if !core.ValidDate(date) {
		return "", errBadDate
	}
	return date, nil
}
