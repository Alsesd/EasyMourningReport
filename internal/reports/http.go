package reports

import (
	"context"
	"database/sql"
	"regexp"

	"legkyi/internal/core"
)

var periodRE = regexp.MustCompile(`^\d{4}-(0[1-9]|1[0-2])$`)

// parsePeriod: empty means the current month (business zone); otherwise YYYY-MM or a 400.
func (a *api) parsePeriod(p string) (string, error) {
	if p == "" {
		p = a.currentPeriod()
	}
	if !periodRE.MatchString(p) {
		return "", core.HTTPError{Status: 400, Detail: "Період має мати вигляд 2026-10"}
	}
	return p, nil
}

// api holds the platform services the handlers use (core.Services is all the module gets from the shell).
type api struct{ core.Services }

func (a *api) orgOr404(ctx context.Context, q core.Querier, id int64) (*core.Org, error) {
	o, err := a.Organisation(ctx, q, id)
	if err != nil {
		return nil, err
	}
	if o == nil {
		return nil, core.HTTPError{Status: 404, Detail: "Підрозділ не знайдено."}
	}
	return o, nil
}

// currentPeriod is this month in the business zone (APP_TIMEZONE), not the machine's.
func (a *api) currentPeriod() string { return a.Now().In(core.ZoneOf(a.Services)).Format("2006-01") }

// routes lists the module's endpoints; the shell registers each behind its permission check.
func routes(s core.Services) []core.Route {
	a := &api{s}
	cm := []string{CatalogManage}
	rv := []string{Review}
	sm := []string{SettingsManage}
	sub := []string{Submit}
	return []core.Route{
		{Method: "GET", Path: "/admin/products", Codes: cm, Handler: a.listProducts},
		{Method: "POST", Path: "/admin/products", Codes: cm, Handler: a.createProduct},
		{Method: "PUT", Path: "/admin/products/{pid}/price", Codes: cm, Handler: a.updateProductPrice},
		{Method: "PUT", Path: "/admin/products/{pid}", Codes: cm, Handler: a.updateProduct},
		{Method: "DELETE", Path: "/admin/products/{pid}", Codes: cm, Handler: a.deleteProduct},
		{Method: "POST", Path: "/admin/products/{pid}/restore", Codes: cm, Handler: a.restoreProduct},
		{Method: "POST", Path: "/admin/products/import", Codes: cm, Handler: a.importProducts},

		{Method: "GET", Path: "/store/reports/{period}/days", Codes: sub, Member: true, Handler: a.readStoreDays},
		{Method: "GET", Path: "/store/reports/{period}/days/{day}", Codes: sub, Member: true, Handler: a.readStoreDay},
		{Method: "PUT", Path: "/store/reports/{period}/days/{day}", Codes: sub, Member: true, Handler: a.saveStoreDay},

		{Method: "GET", Path: "/admin/reports", Codes: rv, Handler: a.listAdminReports},
		{Method: "GET", Path: "/admin/reports/{rid}", Codes: rv, Handler: a.readAdminReport},
		{Method: "GET", Path: "/admin/reports/{rid}/days", Codes: rv, Handler: a.readAdminDays},
		{Method: "GET", Path: "/admin/reports/{rid}/days/{day}", Codes: rv, Handler: a.readAdminDay},
		{Method: "PATCH", Path: "/admin/reports/{rid}/days/{day}", Codes: rv, Handler: a.updateAdminDayStatus},
		{Method: "POST", Path: "/admin/reports/{rid}/days/{day}/clear-missed", Codes: rv, Handler: a.clearMissed},
		{Method: "GET", Path: "/admin/daily-reports", Codes: rv, Handler: a.listDailyReports},
		{Method: "GET", Path: "/admin/missed-days", Codes: rv, Handler: a.listMissedDays},
		{Method: "GET", Path: "/admin/summary", Codes: rv, Handler: a.readSummary},
		{Method: "GET", Path: "/admin/summary.xlsx", Codes: rv, Handler: a.exportSummary},

		{Method: "GET", Path: "/reports/settings", Codes: sm, Handler: a.listReportSettings},
		{Method: "PUT", Path: "/reports/settings/{oid}", Codes: sm, Handler: a.updateReportSettings},
	}
}

type saveLine struct {
	product, price, qty int64
	calc                *int64
}

// checkedQuantities validates the posted lines against the products a store can edit and the prices offered for
// the period (plus prices already saved in items with a quantity), and returns the editable products and the new
// quantities ({product: {price: (qty, calc)}}). A line without quantity_calc keeps the saved one.
func checkedQuantities(ctx context.Context, tx *sql.Tx, period string, items []Item, lines []saveLine) (map[int64]bool, map[int64]map[int64][2]int64, error) {
	history, err := LoadHistory(ctx, tx)
	if err != nil {
		return nil, nil, err
	}
	active, err := LoadProducts(ctx, tx, "WHERE active != 0 AND archived = 0")
	if err != nil {
		return nil, nil, err
	}
	allowed := map[int64]map[int64]bool{}
	editable := map[int64]bool{}
	for _, pr := range active {
		set := map[int64]bool{}
		for _, c := range OfferedPrices(HistoryOf(history, pr), period) {
			set[c] = true
		}
		allowed[pr.ID], editable[pr.ID] = set, true
	}
	existingCalc := map[[2]int64]int64{}
	for _, it := range items {
		if set, ok := allowed[it.ProductID]; ok && (it.Quantity > 0 || it.QuantityCalc > 0) {
			set[it.UnitPrice] = true
		}
		if it.Mode < 0 {
			return nil, nil, core.HTTPError{Status: 409, Detail: "Потрібно звірити одиниці історичного звіту."}
		}
		existingCalc[[2]int64{it.ProductID, it.UnitPrice}] += it.QuantityCalc
	}
	seen := map[[2]int64]bool{}
	quantities := map[int64]map[int64][2]int64{}
	for _, l := range lines {
		key := [2]int64{l.product, l.price}
		if seen[key] {
			return nil, nil, core.HTTPError{Status: 422, Detail: "Повторюється рядок товару/ціни."}
		}
		seen[key] = true
		calc := existingCalc[key]
		if l.calc != nil {
			calc = *l.calc
		}
		if l.qty == 0 && calc == 0 {
			continue
		}
		if !allowed[l.product][l.price] {
			return nil, nil, core.HTTPError{Status: 409, Detail: "Список товарів або ціни змінилися. Оновіть звіт і повторіть збереження."}
		}
		if quantities[l.product] == nil {
			quantities[l.product] = map[int64][2]int64{}
		}
		quantities[l.product][l.price] = [2]int64{l.qty, calc}
	}
	return editable, quantities, nil
}
