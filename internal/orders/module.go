// Package orders is the order desk (BETA, registered only with BETA_ORDERS=1): the client's order with its general
// fields, goods and services, drafts with autosave, the order's history, the preparation list and the rituals scheme.
// It owns no cars or places: it reserves them through core.Services.Bookings, which the transport module provides,
// and reads products through core.Services.Catalog, which the reports module provides. It imports core only.
package orders

import (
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
)

// No DefaultGrants while the module is a beta: an administrator grants the codes by hand, so turning the beta off
// leaves no built-in role changed.
var Module = core.Module{
	Name:  "orders",
	Title: "Замовлення (бета)",
	Permissions: []core.Permission{
		{Code: Create, Label: "Оформлення замовлень (бета)", Scope: "organisation",
			Description: "Приймати замовлення клієнтів свого підрозділу: чернетки, бронювання місця й авто на 20 хвилин, оформлення та коригування."},
		{Code: View, Label: "Перегляд замовлень підрозділу (бета)", Scope: "organisation",
			Description: "Бачити замовлення свого підрозділу, список підготовки та графік обрядів."},
		{Code: ViewAll, Label: "Перегляд усіх замовлень (бета)", Scope: "platform",
			Description: "Бачити замовлення, підготовку та обряди всіх підрозділів."},
		{Code: Prepare, Label: "Підготовка товарів до замовлень (бета)", Scope: "organisation",
			Description: "Позначати товари замовлень як підготовлені. Кожна позначка записується в історію замовлення."},
	},
	AuditActions: []string{
		"створено чернетку замовлення", "видалено чернетку замовлення", "оформлено замовлення",
		"скориговано замовлення", "скасовано замовлення",
	},
	Routes: routes,
}

var anyCode = []string{Create, View, ViewAll, Prepare}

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
}

func routes(s core.Services) []core.Route {
	return []core.Route{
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
			core.WriteJSON(w, http.StatusOK, out)
			return nil
		}},
	}
}
