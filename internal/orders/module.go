// Package orders is the order desk: the client's order with its general
// fields, goods and services, drafts with autosave, the order's history, the preparation list and the rituals scheme.
// It owns no cars or places: it reserves them through core.Services.Bookings, which the transport module provides,
// and reads products through core.Services.Catalog, which the reports module provides. It imports core only.
package orders

import (
	"context"
	"net/http"

	"legkyi/internal/core"
)

const (
	// Create lets a desk take client orders for its division: drafts, holds, «Готово», «Коригування».
	Create = "orders.create"
	// View lets someone read the division's orders, the preparation list and the rituals scheme.
	View = "orders.view"
	// ViewAll is View for every division.
	ViewAll = "orders.view_all"
	// Prepare lets someone tick goods lines as prepared.
	Prepare = "orders.prepare"
	// Payment lets the cashier record how an order was paid (and the cheque) without being able to change the order.
	Payment = "orders.payment"
	// Settings lets an administrator keep the list of private providers and the divisions' contract numbers.
	Settings = "orders.settings.manage"
)

// No DefaultGrants: installing the module changes no existing role. An administrator gives the codes in «Ролі» to
// the roles that take client orders (orders.create also books halls and cars through transport).
var Module = core.Module{
	Name:  "orders",
	Title: "Замовлення",
	Permissions: []core.Permission{
		{Code: Create, Label: "Оформлення замовлень", Scope: "organisation",
			Description: "Приймати замовлення клієнтів свого підрозділу: чернетки, бронювання місця й авто на 20 хвилин, оформлення та коригування."},
		{Code: View, Label: "Перегляд замовлень підрозділу", Scope: "organisation",
			Description: "Бачити замовлення свого підрозділу, список підготовки та графік обрядів."},
		{Code: ViewAll, Label: "Перегляд усіх замовлень", Scope: "platform",
			Description: "Бачити замовлення, підготовку та обряди всіх підрозділів."},
		{Code: Prepare, Label: "Підготовка товарів до замовлень", Scope: "organisation",
			Description: "Позначати товари замовлень як підготовлені. Кожна позначка записується в історію замовлення."},
		{Code: Payment, Label: "Внесення оплати", Scope: "organisation",
			Description: "Вносити оплату оформлених замовлень свого підрозділу (готівка чи безготівково, номер і дата чека) у будь-якому статусі транспорту. Замовлення, товари й транспорт не змінюються; кожне внесення записується в історію."},
		{Code: Settings, Label: "Налаштування замовлень", Scope: "platform",
			Description: "Вести список приватних ритуальних служб і нумерацію договорів підрозділів."},
	},
	AccessAreas: []core.AccessArea{
		{Key: "orders.own", Label: "Замовлення свого підрозділу", Description: "Замовлення клієнтів, підготовка товарів та обряди.",
			Levels: []core.AccessLevel{
				{Key: "view", Label: "Перегляд", Codes: []string{View},
					Description: "Бачити замовлення свого підрозділу, список підготовки та графік обрядів."},
				{Key: "prepare", Label: "Підготовка", Codes: []string{View, Prepare},
					Description: "Бачити замовлення й позначати товари як підготовлені."},
				{Key: "payment", Label: "Каса", Codes: []string{View, Payment},
					Description: "Бачити замовлення й вносити оплату (готівка чи безготівково, номер і дата чека). Змінювати замовлення не можна."},
				{Key: "create", Label: "Оформлення", Codes: []string{Create}, Covers: []string{View, Payment},
					Description: "Бачити, приймати, оформлювати й коригувати замовлення, бронювати місце й авто."},
				{Key: "full", Label: "Оформлення й підготовка", Codes: []string{Create, Prepare}, Covers: []string{View, Payment},
					Description: "Оформлювати замовлення й позначати товари як підготовлені."},
			}},
		{Key: "orders.all", Label: "Замовлення всіх підрозділів", Description: "Замовлення, підготовка та обряди всіх підрозділів.",
			Levels: []core.AccessLevel{{Key: "view", Label: "Перегляд", Codes: []string{ViewAll},
				Description: "Бачити замовлення, підготовку та обряди всіх підрозділів. Лише перегляд."}}},
		{Key: "orders.settings", Label: "Налаштування замовлень", Description: "Приватні ритуальні служби та номери договорів.",
			Levels: []core.AccessLevel{{Key: "manage", Label: "Керування", Codes: []string{Settings},
				Description: "Додавати й перейменовувати служби, задавати нумерацію договорів підрозділів."}}},
	},
	AuditActions: []string{
		"створено чернетку замовлення", "видалено чернетку замовлення", "оформлено замовлення",
		"скориговано замовлення", "скасовано замовлення", "внесено оплату замовлення",
		"заброньовано час наперед", "знято нагадування замовлення", "змінено нумерацію договорів", "змінено приватні служби",
	},
	Routes:            routes,
	ProductUse:        productUse,
	OrganisationUsage: usage,
	DailyReminder:     remindUnfinished,
}

var anyCode = []string{Create, View, ViewAll, Prepare, Payment}

type catalogItemDTO struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	PriceCents *int64 `json:"price_cents"`
}

type catalogDTO struct {
	Goods    []catalogItemDTO `json:"goods"`
	Services []catalogItemDTO `json:"services"`
	// Bookings says whether a module that books cars and places is installed (the pickers need it).
	Bookings bool `json:"bookings"`
	// Providers are the private ritual providers an order may be tagged with; NextNumber the contract number the next
	// placed order of the caller's division gets ("" when numbers are typed by hand).
	Providers  []providerDTO `json:"providers"`
	NextNumber string        `json:"next_number"`
}

func routes(s core.Services) []core.Route {
	a := &api{s}
	create := []string{Create}
	prepare := []string{Prepare}
	return []core.Route{
		{Method: "GET", Path: "/orders", Codes: anyCode, Handler: a.listPlaced},
		{Method: "GET", Path: "/orders/catalog", Codes: anyCode, Handler: func(w http.ResponseWriter, r *http.Request, c *core.Caller) error {
			out := catalogDTO{Goods: []catalogItemDTO{}, Services: []catalogItemDTO{}, Bookings: s.Bookings != nil}
			if s.Catalog != nil {
				list, err := s.Catalog(r.Context(), s.Read)
				if err != nil {
					return err
				}
				for _, p := range list {
					item := catalogItemDTO{ID: p.ID, Name: p.Name, PriceCents: p.PriceCents}
					if p.Kind == core.ProductService {
						out.Services = append(out.Services, item)
					} else {
						out.Goods = append(out.Goods, item)
					}
				}
			}
			var err error
			if out.Providers, err = listProviders(r.Context(), s.Read, false); err != nil {
				return err
			}
			if c.Org != nil {
				if out.NextNumber, err = nextNumber(r.Context(), s.Read, c.Org.ID); err != nil {
					return err
				}
			}
			core.WriteJSON(w, http.StatusOK, out)
			return nil
		}},
		{Method: "GET", Path: "/orders/drafts", Codes: create, Member: true, Handler: a.listDrafts},
		{Method: "POST", Path: "/orders/drafts", Codes: create, Member: true, Handler: a.createDraft},
		{Method: "GET", Path: "/orders/availability", Codes: create, Member: true, Handler: a.availability},
		{Method: "GET", Path: "/orders/preparation", Codes: anyCode, Handler: a.preparation},
		{Method: "GET", Path: "/orders/rituals", Codes: anyCode, Handler: a.rituals},
		{Method: "GET", Path: "/orders/{oid}", Codes: anyCode, Handler: a.getOrder},
		{Method: "GET", Path: "/orders/{oid}/contract.xlsx", Codes: anyCode, Handler: a.exportContract},
		{Method: "PUT", Path: "/orders/{oid}/draft", Codes: create, Member: true, Handler: a.saveDraft},
		{Method: "POST", Path: "/orders/{oid}/hold", Codes: create, Member: true, Handler: a.hold},
		{Method: "DELETE", Path: "/orders/{oid}/hold", Codes: create, Member: true, Handler: a.release},
		{Method: "POST", Path: "/orders/{oid}/reserve", Codes: create, Member: true, Handler: a.reserveDraft},
		{Method: "POST", Path: "/orders/{oid}/settle", Codes: create, Member: true, Handler: a.settle},
		{Method: "GET", Path: "/order-settings", Codes: []string{Settings}, Handler: a.getSettings},
		{Method: "PUT", Path: "/order-settings/numbering/{org}", Codes: []string{Settings}, Handler: a.putNumbering},
		{Method: "POST", Path: "/order-settings/providers", Codes: []string{Settings}, Handler: a.addProvider},
		{Method: "PUT", Path: "/order-settings/providers/{pid}", Codes: []string{Settings}, Handler: a.putProvider},
		{Method: "POST", Path: "/orders/{oid}/complete", Codes: create, Member: true, Handler: a.complete},
		{Method: "DELETE", Path: "/orders/{oid}", Codes: create, Member: true, Handler: a.deleteDraft},
		{Method: "POST", Path: "/orders/{oid}/correction", Codes: create, Member: true, Handler: a.correct},
		{Method: "POST", Path: "/orders/{oid}/cancel", Codes: create, Member: true, Handler: a.cancel},
		{Method: "PUT", Path: "/orders/{oid}/items/{iid}/prepared", Codes: prepare, Member: true, Handler: a.setPrepared},
		{Method: "POST", Path: "/orders/{oid}/payment", Codes: []string{Payment, Create}, Member: true, Handler: a.payment},
	}
}

// usage counts the orders per organisation: an organisation with orders is archived instead of deleted.
func usage(ctx context.Context, q core.Querier) (map[int64]int, error) {
	rows, err := q.QueryContext(ctx, "SELECT organisation_id, COUNT(*) FROM orders GROUP BY organisation_id")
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

func productUse(ctx context.Context, q core.Querier) (map[int64]int, error) {
	return core.CountsBy(ctx, q, "SELECT product_id, COUNT(*) FROM order_items GROUP BY product_id")
}
