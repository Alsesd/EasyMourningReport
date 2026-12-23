package transport

import (
	"context"
	"database/sql"
	"strings"

	"legkyi/internal/core"
)

func militaryMark(m bool) string {
	if m {
		return " · військове"
	}
	return ""
}

// claimOrder books the cars and the ritual place of an order (excludeID is the order itself on an edit; 0 for a
// new one) inside the writer's transaction. A place that is already taken refuses everybody (a military order too),
// before anything is bumped. An ordinary order that meets an active order or goods run on the same car is refused
// with 409. A military order refuses only when the car is already taken for the army, by a goods run or is out on a
// trip (in_progress); otherwise it takes the car: each order it meets is bumped, which keeps the order (and its
// hall), drops its car and tells the desk (history and audit).
func (a *api) claimOrder(ctx context.Context, tx *sql.Tx, in Input, excludeID int64, p *core.Caller, name, ip string) error {
	conflicts, err := FindConflicts(ctx, tx, in, excludeID, a.Now())
	if err != nil || len(conflicts) == 0 {
		return err
	}
	for _, c := range conflicts {
		if c.Place {
			return core.HTTPError{Status: 409, Detail: placeBusyText(c, a.zone())}
		}
	}
	if !in.Military {
		return core.HTTPError{Status: 409, Detail: busyText(conflicts[0], a.zone())}
	}
	for _, c := range conflicts {
		if c.Hold { // a reservation is not an order: there is nothing to bump, the desk must wait or choose another car
			return core.HTTPError{Status: 409, Detail: busyText(c, a.zone())}
		}
	}
	for _, c := range conflicts {
		if c.RunID != 0 { // a goods run has no "bumped" state: the army cannot take its car
			return core.HTTPError{Status: 409, Detail: busyText(c, a.zone())}
		}
		if c.Military {
			return core.HTTPError{Status: 409, Detail: "Авто " + c.Car + " уже зайняте іншим військовим замовленням: " + c.Span() + "."}
		}
		if c.Status == InProgress {
			return core.HTTPError{Status: 409, Detail: "Авто " + c.Car + " уже виконує замовлення (" + c.Span() + "), зняти його не можна. Зв’яжіться з диспетчером."}
		}
	}
	for _, c := range conflicts {
		o, err := GetOrder(ctx, tx, c.OrderID)
		if err != nil {
			return err
		}
		wasAccepted := o.Status == Accepted
		note := "Авто " + c.Car + " знято під військове замовлення" + takenFor(in, c.Car) + ". Змініть авто чи час і надішліть замовлення знову."
		if err := Bump(ctx, tx, c.OrderID, note, p.ID, name, a.Now()); err != nil {
			return err
		}
		if err := a.Audit(tx, ip, p, "знято авто із замовлення транспорту",
			o.OrganisationName+" · "+o.Deceased+" · "+c.Car+" → військове замовлення"); err != nil {
			return err
		}
		if err := a.Notify(tx, []int64{o.SubmittedByID}, "transport.bumped", "Авто знято з вашого замовлення",
			core.JoinNames(o.Deceased, o.ServiceDate, "авто "+c.Car+" передано військовому замовленню"+takenFor(in, c.Car)), deskLink(o)); err != nil {
			return err
		}
		if wasAccepted { // the dispatcher had already planned it
			if err := a.NotifyHolders(ctx, tx, p.ID, 0, []string{Manage}, "transport.bumped", "Прийняте замовлення втратило авто",
				core.JoinNames(o.OrganisationName, o.Deceased, o.ServiceDate+" "+o.SortTime(), "авто "+c.Car), orderLink(c.OrderID)); err != nil {
				return err
			}
		}
	}
	return nil
}

// takenFor is when the order in holds the car: " (09:00–13:00)", so the desk that lost it knows which hours to avoid.
func takenFor(in Input, car string) string {
	var spans []string
	for _, b := range orderBookings(in.order()) {
		if b.IsCar() && b.CarText == car {
			spans = append(spans, b.Span())
		}
	}
	if len(spans) == 0 {
		return ""
	}
	return " (" + strings.Join(spans, ", ") + ")"
}

// orderLine is the one-line summary of an order for a notification: desk, deceased, day and the earliest time.
func orderLine(org string, in Input) string {
	o := in.order()
	return core.JoinNames(org, in.Deceased, in.ServiceDate+" "+o.SortTime())
}
