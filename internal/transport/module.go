// Package transport is the transport module: orders for the deceased (delivery and carriers), the fleet registry,
// desks' product requests, goods-delivery runs and the cargo that ties requested items to the orders and runs that
// carry them.
package transport

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"legkyi/internal/core"
)

const (
	Create  = "transport.orders.create"
	ViewAll = "transport.orders.view_all"
	Manage  = "transport.orders.manage"
	// ScheduleView is a read-only view of the «Графік» (cars, halls, busy stretches) for a division, without the right to order.
	ScheduleView = "transport.schedule.view"
	// Override lets someone change any order in any status without the occupancy, time-order and status checks;
	// every change is written to the order's history and the audit log. In no default role.
	Override = "transport.orders.override"
)

var Module = core.Module{
	Name:  "transport",
	Title: "Транспорт",
	Permissions: []core.Permission{
		{Code: Create, Label: "Замовлення транспорту й продукції", Scope: "organisation",
			Description: "Створювати замовлення транспорту й заявки на продукцію від імені свого підрозділу, бачити їхній статус, рейси з їхньою продукцією та список автомобілів."},
		{Code: ScheduleView, Label: "Перегляд графіка транспорту", Scope: "organisation",
			Description: "Лише перегляд «Графіка»: зайнятість авто та залів по днях. Замовлень транспорту це не дозволяє."},
		{Code: ViewAll, Label: "Перегляд усіх замовлень транспорту й продукції", Scope: "platform",
			Description: "Лише перегляд: замовлення транспорту й заявки на продукцію всіх підрозділів, рейси, вантаж, автопарк та історія."},
		{Code: Manage, Label: "Обробка замовлень транспорту й продукції", Scope: "platform",
			Description: "Обробка замовлень і заявок на продукцію: бачити все всіх підрозділів, відповідати, змінювати статус, призначати авто, вантажити продукцію в замовлення та рейси, вести автопарк."},
		{Code: Override, Label: "Ручне коригування замовлень транспорту", Scope: "platform",
			Description: "Змінювати будь-яке замовлення транспорту в будь-якому статусі — день, час, авто, місця, тривалість, носіїв, статус — без перевірок зайнятості, порядку часу й статусу. Кожна зміна записується в історію замовлення та журнал дій."},
	},
	// transport.orders.override is in no area on purpose: the role editor offers it as an exception.
	AccessAreas: []core.AccessArea{
		{Key: "transport.own", Label: "Транспорт свого підрозділу", Description: "Замовлення транспорту й заявки на продукцію.",
			Levels: []core.AccessLevel{
				{Key: "schedule", Label: "Перегляд графіка", Codes: []string{ScheduleView},
					Description: "Лише перегляд «Графіка»: зайнятість авто та залів по днях. Замовляти не можна."},
				{Key: "create", Label: "Замовлення", Codes: []string{Create}, Covers: []string{ScheduleView},
					Description: "Замовляти транспорт і продукцію для свого підрозділу та бачити їхній статус."},
			}},
		{Key: "transport.all", Label: "Транспорт усіх підрозділів", Description: "Замовлення, рейси, вантаж та автопарк.",
			Levels: []core.AccessLevel{
				{Key: "view", Label: "Перегляд", Codes: []string{ViewAll},
					Description: "Бачити замовлення, заявки, рейси та автопарк усіх підрозділів. Лише перегляд."},
				{Key: "manage", Label: "Обробка", Codes: []string{Manage}, Covers: []string{ViewAll},
					Description: "Бачити й обробляти всі замовлення та заявки: статус, авто, вантаж, рейси, автопарк."},
			}},
	},
	AuditActions: []string{
		"створено замовлення транспорту", "змінено замовлення транспорту",
		"скасовано замовлення транспорту", "знято авто із замовлення транспорту", "змінено статус замовлення транспорту", "призначено носіїв замовлення транспорту",
		"змінено призначення замовлення транспорту", "змінено вантаж замовлення транспорту", "змінено замовлення транспорту вручну",
		"додано авто до автопарку", "змінено авто автопарку", "додано місце", "змінено місце",
		"створено заявку на продукцію", "змінено заявку на продукцію", "скасовано заявку на продукцію", "відхилено заявку на продукцію",
		"створено рейс доставки продукції", "змінено рейс доставки продукції", "змінено статус рейсу доставки продукції",
	},
	// The car or the order itself is gone: whoever planned around it must know now.
	UrgentKinds:       []string{"transport.cancelled", "transport.bumped"},
	ProductUse:        productUse,
	OrganisationUsage: usage,
	Seed:              seed,
	DailyReminder:     remindMissingOrders,
	Startup:           BackfillCars,
	Routes:            routes,
	Overview:          overview,
	Dashboard:         Dashboard,
	Bookings:          newBookings,
	DayClose:          closeDay,
}

// orderLink opens one order on the transport page (OrdersPanel reads ?order=).
func orderLink(id int64) string { return fmt.Sprintf("/admin/transport?tab=orders&order=%d", id) }

// deskLink opens an order for the desk that asked for it: the client order it was booked from, which is where the desk
// changes it, else the transport order.
func deskLink(o Order) string {
	if l := core.BookingRef(o.SourceRef).Link(); l != "" {
		return l
	}
	return orderLink(o.ID)
}

func usage(ctx context.Context, q core.Querier) (map[int64]int, error) {
	rows, err := q.QueryContext(ctx, `SELECT organisation_id, COUNT(*) FROM (
		SELECT organisation_id FROM transport_orders
		UNION ALL SELECT organisation_id FROM product_requests
		UNION ALL SELECT organisation_id FROM transport_run_stops) GROUP BY organisation_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]int{}
	for rows.Next() {
		var id int64
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		out[id] = n
	}
	return out, rows.Err()
}

// overview shows dispatchers what waits for an answer. now is in the business zone: "today" is the users' day.
func overview(ctx context.Context, q core.Querier, can func(codes ...string) bool, period string, now time.Time) ([]core.OverviewStat, error) {
	if !can(Manage, ViewAll) {
		return nil, nil
	}
	var waiting, today int
	if err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM transport_orders WHERE status = ?", Submitted).Scan(&waiting); err != nil {
		return nil, err
	}
	day := now.Format("2006-01-02")
	if err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM transport_orders WHERE service_date = ? AND status NOT IN (?, ?)", day, Cancelled, Rejected).Scan(&today); err != nil {
		return nil, err
	}
	return []core.OverviewStat{{Label: "Замовлень транспорту без відповіді", Value: fmt.Sprint(waiting),
		Hint: fmt.Sprintf("на сьогодні: %d", today)}}, nil
}

// seed adds two demo orders for the demo shops and lets the demo shop role place orders.
func seed(ctx context.Context, tx *sql.Tx, now time.Time, _ core.SeedTools) error {
	if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO role_permissions (role_id, permission)
		SELECT id, ? FROM roles WHERE "key" = 'store'`, Create); err != nil {
		return err
	}
	day := now.Format("2006-01-02") // now is in the business zone (core.SeedFunc)
	rows, err := tx.QueryContext(ctx, "SELECT u.id, u.login, u.organisation_id FROM users u WHERE u.organisation_id IS NOT NULL ORDER BY u.id LIMIT 2")
	if err != nil {
		return err
	}
	type demo struct {
		uid, org int64
		login    string
	}
	var users []demo
	for rows.Next() {
		var d demo
		if err := rows.Scan(&d.uid, &d.login, &d.org); err != nil {
			rows.Close()
			return err
		}
		users = append(users, d)
	}
	rows.Close()
	places, err := seedPlaces(ctx, tx, now)
	if err != nil {
		return err
	}
	for i, u := range users {
		in := Input{ServiceDate: day, Deceased: fmt.Sprintf("Іваненко І. І. (демо %d)", i+1), TripMinutes: TripMinutes}
		if i == 0 {
			hall := places["Зал прощання «Світлиця»"]
			in.Delivery = &Delivery{CarNumber: "АА 1234 ВВ", Departure: "вул. Квітуча, 5", Time: "09:30", Destination: hall.Name}
			in.Ritual = &Ritual{PlaceID: hall.ID, Place: hall.Name, PlaceKind: hall.Kind, Time: "10:30", Minutes: RitualMinutes}
			end, _ := addMinutes(in.Ritual.Time, RitualMinutes)
			cem := places["Байкове кладовище"]
			in.Carriers = &Carriers{CarNumber: "АА 1234 ВВ", Departure: hall.Name, Count: 6, Time: end,
				Final: &Final{Kind: FinalCemetery, PlaceID: cem.ID, Place: cem.Name}, Stops: []string{"Церква Св. Миколая"}}
		} else {
			in.Delivery = &Delivery{CarNumber: "ВС 5678 АА", Departure: "Морг №1 (вул. Оранжерейна)", Time: "11:15", Destination: "Берковецьке кладовище"}
		}
		if _, err := CreateOrder(ctx, tx, u.org, u.uid, u.login, in, now); err != nil {
			return err
		}
	}
	return seedFleet(ctx, tx, now)
}

// seedPlaces adds the demo places (mourning houses, morgues, cemeteries) and returns them by name.
func seedPlaces(ctx context.Context, tx *sql.Tx, now time.Time) (map[string]Place, error) {
	list := []struct{ kind, name, address string }{
		{MourningHouse, "Зал прощання «Світлиця»", "вул. Квітуча, 12"},
		{MourningHouse, "Зал прощання на Лук’янівці", "вул. Мельникова, 4"},
		{Morgue, "Морг №1 (вул. Оранжерейна)", "вул. Оранжерейна, 9"},
		{Morgue, "Морг №2 (вул. Пирогова)", "вул. Пирогова, 9"},
		{Cemetery, "Байкове кладовище", "вул. Байкова, 6"},
		{Cemetery, "Берковецьке кладовище", "вул. Дорогожицька, 20"},
		{Cemetery, "Лісове кладовище", "вул. Пластова, 1"},
	}
	out := map[string]Place{}
	for _, p := range list {
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO transport_places (kind, name, name_key, address, note, active, created_at, updated_at)
			VALUES (?, ?, ?, ?, '', 1, ?, ?)`, p.kind, p.name, PlaceKey(p.name), p.address, now.Unix(), now.Unix()); err != nil {
			return nil, err
		}
		pl, err := scanPlace(tx.QueryRowContext(ctx, `SELECT `+placeColumns+` FROM transport_places WHERE kind = ? AND name_key = ?`, p.kind, PlaceKey(p.name)))
		if err != nil {
			return nil, err
		}
		out[p.name] = pl
	}
	return out, nil
}

// seedFleet adds demo cars (three standard plates and one nonstandard) and links the demo orders to them.
func seedFleet(ctx context.Context, tx *sql.Tx, now time.Time) error {
	cars := []struct {
		plate, label string
		nonstandard  bool
	}{
		{"АА1234ВВ", "Катафалк Mercedes", false},
		{"ВС5678АА", "Катафалк Ford", false},
		{"КА0101КК", "Вантажний Renault", false},
		{"ЗСУ1234", "Військовий (демо)", true},
	}
	for _, c := range cars {
		if _, err := tx.ExecContext(ctx, "INSERT OR IGNORE INTO transport_cars (plate, nonstandard, label, active, created_at) VALUES (?, ?, ?, 1, ?)",
			c.plate, core.BoolInt(c.nonstandard), c.label, now.Unix()); err != nil {
			return err
		}
	}
	for _, part := range []string{"delivery", "carriers"} {
		if _, err := tx.ExecContext(ctx, `UPDATE transport_orders SET `+part+`_car_id = (SELECT id FROM transport_cars WHERE plate = REPLACE(`+part+`_car, ' ', ''))
			WHERE `+part+`_car != '' AND `+part+`_car_id IS NULL`); err != nil {
			return err
		}
	}
	return nil
}

func productUse(ctx context.Context, q core.Querier) (map[int64]int, error) {
	return core.CountsBy(ctx, q, "SELECT product_id, COUNT(*) FROM product_request_items GROUP BY product_id")
}
