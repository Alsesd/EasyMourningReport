package reports

import (
	"context"
	"database/sql"
	"maps"
	"slices"
	"strings"

	"legkyi/internal/core"
)

type Product struct {
	ID         int64
	Name       string
	PriceCents int64
	Active     bool
	Archived   bool
	Kind       string // core.ProductGoods or core.ProductService
	FreePrice  bool   // no fixed price: the amount is typed each time
}

// FreeUnitCents is the price a free-price product keeps in the reports, where a line is quantity × price: 1 ₴, so its
// quantity is the amount in whole hryvnias and every sum stays right.
const FreeUnitCents int64 = 100

func loadModes(ctx context.Context, q core.Querier) (map[[2]int64]int, error) {
	rows, err := q.QueryContext(ctx, "SELECT product_id,cents,mode FROM report_modes")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[[2]int64]int{}
	for rows.Next() {
		var k [2]int64
		var m int
		if err := rows.Scan(&k[0], &k[1], &m); err != nil {
			return nil, err
		}
		out[k] = m
	}
	return out, rows.Err()
}

// InForm: products that appear in new report forms.
func (p Product) InForm() bool { return p.Active && !p.Archived }

type Report struct {
	ID      int64
	StoreID int64
	Period  string
	Status  string // "draft" | "submitted"
}

type Item struct {
	Mode         int
	ID           int64
	ProductID    int64
	Quantity     int64
	QuantityCalc int64
	UnitPrice    int64
}

// LoadProducts returns products ordered by name (SQL binary collation).
func LoadProducts(ctx context.Context, q core.Querier, where string, args ...any) ([]Product, error) {
	rows, err := q.QueryContext(ctx, "SELECT id, name, price_cents, active, archived, kind, free_price FROM products "+where+" ORDER BY name", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Product
	for rows.Next() {
		var p Product
		var a, ar int
		if err := rows.Scan(&p.ID, &p.Name, &p.PriceCents, &a, &ar, &p.Kind, &p.FreePrice); err != nil {
			return nil, err
		}
		p.Active, p.Archived = a != 0, ar != 0
		out = append(out, p)
	}
	return out, rows.Err()
}

// insertProduct adds an active product with its base price (BasePeriod) and returns its id.
func insertProduct(ctx context.Context, tx *sql.Tx, name string, cents int64, kind string, free bool) (int64, error) {
	if kind == "" {
		kind = core.ProductGoods
	}
	res, err := tx.ExecContext(ctx, "INSERT INTO products (name, price_cents, active, archived, kind, free_price) VALUES (?, ?, 1, 0, ?, ?)", name, cents, kind, core.BoolInt(free))
	if err != nil {
		return 0, err
	}
	id, _ := res.LastInsertId()
	_, err = tx.ExecContext(ctx, "INSERT INTO product_prices (product_id, period, price_cents) VALUES (?, ?, ?)", id, BasePeriod, cents)
	if err != nil {
		return 0, err
	}
	return id, recordMode(ctx, tx, id, cents, free)
}

func LoadProduct(ctx context.Context, q core.Querier, id int64) (*Product, error) {
	l, err := LoadProducts(ctx, q, "WHERE id = ?", id)
	if err != nil || len(l) == 0 {
		return nil, err
	}
	return &l[0], nil
}

// LoadHistory: product id -> sorted price history.
func LoadHistory(ctx context.Context, q core.Querier) (map[int64]History, error) {
	rows, err := q.QueryContext(ctx, "SELECT product_id, period, price_cents FROM product_prices ORDER BY period")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]History{}
	for rows.Next() {
		var pid, c int64
		var period string
		if err := rows.Scan(&pid, &period, &c); err != nil {
			return nil, err
		}
		out[pid] = append(out[pid], PricePoint{period, c})
	}
	for pid, h := range out {
		out[pid] = SortHistory(h)
	}
	return out, rows.Err()
}

// HistoryOf falls back to the product's own price when it has no history rows.
func HistoryOf(all map[int64]History, p Product) History {
	if h := all[p.ID]; len(h) > 0 {
		return SortHistory(h)
	}
	return History{{BasePeriod, p.PriceCents}}
}

// SaveHistory makes the stored rows equal to the wanted history (update, delete, insert).
func SaveHistory(ctx context.Context, tx *sql.Tx, pid int64, wanted History) error {
	rows, err := tx.QueryContext(ctx, "SELECT period FROM product_prices WHERE product_id = ?", pid)
	if err != nil {
		return err
	}
	have := map[string]bool{}
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			rows.Close()
			return err
		}
		have[p] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil { // a cut-off read would insert periods that are already stored
		return err
	}
	want := map[string]int64{}
	for _, w := range wanted {
		want[w.Period] = w.Cents
	}
	for period := range have {
		if c, ok := want[period]; ok {
			if _, err := tx.ExecContext(ctx, "UPDATE product_prices SET price_cents = ? WHERE product_id = ? AND period = ?", c, pid, period); err != nil {
				return err
			}
		} else if _, err := tx.ExecContext(ctx, "DELETE FROM product_prices WHERE product_id = ? AND period = ?", pid, period); err != nil {
			return err
		}
	}
	for _, w := range wanted {
		if !have[w.Period] {
			if _, err := tx.ExecContext(ctx, "INSERT INTO product_prices (product_id, period, price_cents) VALUES (?, ?, ?)", pid, w.Period, w.Cents); err != nil {
				return err
			}
		}
	}
	return nil
}

// ProductUsage counts report rows per product.
func ProductUsage(ctx context.Context, q core.Querier) (map[int64]int, error) {
	return core.CountsBy(ctx, q, "SELECT product_id, COUNT(id) FROM report_items GROUP BY product_id")
}

// --- settings --------------------------------------------------------------------------

func CalculationEnabledIDs(ctx context.Context, q core.Querier) (map[int64]bool, error) {
	rows, err := q.QueryContext(ctx, "SELECT organisation_id FROM report_settings WHERE calculation_enabled != 0")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]bool{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

func CalculationEnabled(ctx context.Context, q core.Querier, org int64) (bool, error) {
	var v int
	err := q.QueryRowContext(ctx, "SELECT calculation_enabled FROM report_settings WHERE organisation_id = ?", org).Scan(&v)
	if err == sql.ErrNoRows {
		return false, nil
	}
	return v != 0, err
}

func SetCalculationEnabled(ctx context.Context, tx *sql.Tx, org int64, enabled bool) error {
	v := core.BoolInt(enabled)
	res, err := tx.ExecContext(ctx, "UPDATE report_settings SET calculation_enabled = ? WHERE organisation_id = ?", v, org)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		_, err = tx.ExecContext(ctx, "INSERT INTO report_settings (organisation_id, calculation_enabled) VALUES (?, ?)", org, v)
	}
	return err
}

// --- reports ---------------------------------------------------------------------------

func StorePeriods(ctx context.Context, q core.Querier, store int64) (map[string]bool, error) {
	rows, err := q.QueryContext(ctx, "SELECT period FROM reports WHERE store_id = ?", store)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		out[p] = true
	}
	return out, rows.Err()
}

func scanReport(row *sql.Row) (*Report, error) {
	var r Report
	err := row.Scan(&r.ID, &r.StoreID, &r.Period, &r.Status)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return &r, err
}

func FindReport(ctx context.Context, q core.Querier, store int64, period string) (*Report, error) {
	return scanReport(q.QueryRowContext(ctx, "SELECT id, store_id, period, status FROM reports WHERE store_id = ? AND period = ?", store, period))
}

func GetReport(ctx context.Context, q core.Querier, id int64) (*Report, error) {
	return scanReport(q.QueryRowContext(ctx, "SELECT id, store_id, period, status FROM reports WHERE id = ?", id))
}

// ensureReport returns the store's report for the period, creating a draft one when it has none yet.
func ensureReport(ctx context.Context, tx *sql.Tx, store int64, period string) (*Report, error) {
	rep, err := FindReport(ctx, tx, store, period)
	if err != nil || rep != nil {
		return rep, err
	}
	res, err := tx.ExecContext(ctx, "INSERT INTO reports (store_id, period, status) VALUES (?, ?, 'draft')", store, period)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return &Report{ID: id, StoreID: store, Period: period, Status: "draft"}, nil
}

func LoadItems(ctx context.Context, q core.Querier, reportID int64) ([]Item, error) {
	rows, err := q.QueryContext(ctx, "SELECT id, product_id, quantity, quantity_calc, unit_price_cents,price_mode FROM report_items WHERE report_id = ? ORDER BY id", reportID)
	if err != nil {
		return nil, err
	}
	return scanItems(rows)
}

// scanItems reads rows of (id, product_id, quantity, quantity_calc, unit_price_cents) and closes them.
func scanItems(rows *sql.Rows) ([]Item, error) {
	defer rows.Close()
	var out []Item
	for rows.Next() {
		var it Item
		if err := rows.Scan(&it.ID, &it.ProductID, &it.Quantity, &it.QuantityCalc, &it.UnitPrice, &it.Mode); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// ReportTotal: financial totals use the ordinary quantity, never the calculation quantity.
func ReportTotal(items []Item) int64 {
	var s int64
	for _, i := range items {
		s += i.Quantity * i.UnitPrice
	}
	return s
}

// --- lines and summary -----------------------------------------------------------------

type InputRow struct {
	Price, Qty, QtyCalc int64
	Label               string
	Free                bool // the quantity is an amount in hryvnias
}

type LineRow struct {
	ID       int64
	Name     string
	Inputs   []InputRow
	Repriced bool
	Sum      int64
}

type InactiveRow struct {
	Name     string
	Archived bool
	Lines    string
	Sum      int64
}

type quantities struct{ regular, calc int64 }

// BuildLines builds the report form rows for a period, keeping the two quantities independent.
func BuildLines(ctx context.Context, q core.Querier, period string, items []Item, calcEnabled bool) ([]LineRow, []InactiveRow, int64, error) {
	history, err := LoadHistory(ctx, q)
	if err != nil {
		return nil, nil, 0, err
	}
	products, err := LoadProducts(ctx, q, "")
	if err != nil {
		return nil, nil, 0, err
	}
	modes, err := loadModes(ctx, q)
	if err != nil {
		return nil, nil, 0, err
	}
	saved := map[int64]map[int64]quantities{} // product -> price -> quantities
	for _, it := range items {
		if saved[it.ProductID] == nil {
			saved[it.ProductID] = map[int64]quantities{}
		}
		modes[[2]int64{it.ProductID, it.UnitPrice}] = it.Mode
		cell := saved[it.ProductID][it.UnitPrice]
		cell.regular += it.Quantity
		cell.calc += it.QuantityCalc
		saved[it.ProductID][it.UnitPrice] = cell
	}
	rows, inactive := []LineRow{}, []InactiveRow{}
	var inactiveTotal int64
	for _, p := range products {
		byPrice := saved[p.ID]
		var prices []int64
		for pr, qty := range byPrice {
			if qty.regular > 0 || qty.calc > 0 {
				prices = append(prices, pr)
			}
		}
		slices.Sort(prices)
		if p.InForm() {
			derived := OfferedPrices(HistoryOf(history, p), period)
			row := LineRow{ID: p.ID, Name: p.Name, Repriced: len(derived) > 1, Inputs: []InputRow{}}
			for _, l := range LineLabels(derived, prices) {
				qty := byPrice[l.Price]
				in := InputRow{Price: l.Price, Qty: qty.regular, QtyCalc: qty.calc, Label: l.Label, Free: modes[[2]int64{p.ID, l.Price}] == 1}
				if modes[[2]int64{p.ID, l.Price}] < 0 {
					row.Name = p.Name + " (одиницю не звірено)"
				}
				row.Inputs = append(row.Inputs, in)
				row.Sum += in.Price * in.Qty
			}
			rows = append(rows, row)
			continue
		}
		var parts []string
		for _, pr := range prices {
			qty := byPrice[pr]
			if qty.regular != 0 {
				parts = append(parts, FormatInt(qty.regular)+" × "+FormatMoney(pr))
			}
			if calcEnabled && qty.calc != 0 {
				parts = append(parts, "по розрахунку: "+FormatInt(qty.calc)+" × "+FormatMoney(pr))
			}
		}
		if len(parts) > 0 {
			var sum int64
			for pr, qty := range byPrice {
				sum += pr * qty.regular
			}
			inactive = append(inactive, InactiveRow{Name: p.Name, Archived: p.Archived, Lines: strings.Join(parts, "; "), Sum: sum})
			inactiveTotal += sum
		}
	}
	return rows, inactive, inactiveTotal, nil
}

type SummaryStore struct {
	ID                 int64
	Name               string
	Archived           bool
	CalculationEnabled bool
}

type SummaryRow struct {
	Unknown          bool
	Name             string
	Note             string
	Price            int64
	Label            string
	Cells            []int64
	CalculationCells []int64
	Qty, CalcQty     int64
	Sum              int64
	Free             bool // Qty is an amount in hryvnias
}

type Summary struct {
	Stores      []SummaryStore
	Rows        []SummaryRow
	StoreTotals []int64
	Grand       int64
}

type cellKey struct{ pid, price, sid, mode int64 }

// BuildSummaryFor aggregates saved quantities per product, price and store for the whole month (day "") or one day
// (YYYY-MM-DD) of it. Submitted only counts the days the stores submitted.
func BuildSummaryFor(ctx context.Context, q core.Querier, period, day string, submittedOnly bool) (*Summary, error) {
	query := `SELECT r.store_id, i.product_id, i.quantity, i.quantity_calc, i.unit_price_cents,i.price_mode
		FROM report_items i JOIN reports r ON i.report_id = r.id WHERE r.period = ?`
	args := []any{period}
	if submittedOnly || day != "" {
		query = "SELECT s.store_id, s.product_id, s.quantity, s.quantity_calc, s.unit_price_cents,s.price_mode FROM (" + statusItemsSQL + ") s WHERE s.period = ?"
		if day != "" {
			query += " AND s.day = ?"
			args = append(args, day)
		}
		if submittedOnly {
			query += " AND s.status = 'submitted'"
		}
	}
	// Finish reading settings before opening the item cursor. A second concurrent
	// read here could wait indefinitely when all pool connections serve summaries.
	enabled, err := CalculationEnabledIDs(ctx, q)
	if err != nil {
		return nil, err
	}
	rs, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	units := map[[2]int64]map[int64]bool{}
	cells := map[cellKey]quantities{}
	dataSids := map[int64]bool{}
	dataPrices := map[int64]map[int64]bool{}
	for rs.Next() {
		var sid, pid, n, cn, price, mode int64
		if err := rs.Scan(&sid, &pid, &n, &cn, &price, &mode); err != nil {
			rs.Close()
			return nil, err
		}
		if !enabled[sid] {
			cn = 0
		}
		if n == 0 && cn == 0 {
			continue
		}
		pair := [2]int64{pid, price}
		if units[pair] == nil {
			units[pair] = map[int64]bool{}
		}
		units[pair][mode] = true
		k := cellKey{pid, price, sid, mode}
		cell := cells[k]
		cell.regular += n
		cell.calc += cn
		cells[k] = cell
		dataSids[sid] = true
		if dataPrices[pid] == nil {
			dataPrices[pid] = map[int64]bool{}
		}
		dataPrices[pid][price] = true
	}
	rs.Close()
	if err := rs.Err(); err != nil {
		return nil, err
	}
	orgRows, err := q.QueryContext(ctx, "SELECT id, name, archived FROM organisations ORDER BY name")
	if err != nil {
		return nil, err
	}
	sum := &Summary{Stores: []SummaryStore{}, Rows: []SummaryRow{}}
	for orgRows.Next() {
		var s SummaryStore
		var arch int
		if err := orgRows.Scan(&s.ID, &s.Name, &arch); err != nil {
			orgRows.Close()
			return nil, err
		}
		s.Archived, s.CalculationEnabled = arch != 0, enabled[s.ID]
		if !s.Archived || dataSids[s.ID] {
			sum.Stores = append(sum.Stores, s)
		}
	}
	orgRows.Close()
	if err := orgRows.Err(); err != nil {
		return nil, err
	}
	sum.StoreTotals = make([]int64, len(sum.Stores))
	history, err := LoadHistory(ctx, q)
	if err != nil {
		return nil, err
	}
	all, err := LoadProducts(ctx, q, "")
	if err != nil {
		return nil, err
	}
	registered, err := loadModes(ctx, q)
	if err != nil {
		return nil, err
	}
	for _, p := range all {
		if !p.InForm() && len(dataPrices[p.ID]) == 0 {
			continue
		}
		offered := OfferedPrices(HistoryOf(history, p), period)
		saved := slices.Sorted(maps.Keys(dataPrices[p.ID]))
		for _, line := range LineLabels(offered, saved) {
			modes := slices.Sorted(maps.Keys(units[[2]int64{p.ID, line.Price}]))
			if len(modes) == 0 {
				modes = []int64{int64(registered[[2]int64{p.ID, line.Price}])}
			}
			for _, mode := range modes {
				row := SummaryRow{Name: p.Name, Price: line.Price, Label: line.Label, Free: mode == 1, Unknown: mode < 0,
					Cells: make([]int64, len(sum.Stores)), CalculationCells: make([]int64, len(sum.Stores))}
				for i, s := range sum.Stores {
					cell := cells[cellKey{p.ID, line.Price, s.ID, mode}]
					row.Cells[i], row.CalculationCells[i] = cell.regular, cell.calc
					row.Qty += cell.regular
					row.CalcQty += cell.calc
					sum.StoreTotals[i] += cell.regular * line.Price
				}
				row.Sum = row.Qty * line.Price
				sum.Grand += row.Sum
				if len(offered) >= 2 || row.Label == "saved" {
					names := map[string]string{"old": "стара ціна", "new": "нова ціна", "saved": "раніше збережена"}
					n := names[row.Label]
					if n == "" {
						n = "ціна"
					}
					row.Note = FormatMoney(row.Price) + " · " + n
				}
				if row.Unknown {
					row.Name += " (одиницю не звірено)"
				}
				sum.Rows = append(sum.Rows, row)
			}
		}
	}
	return sum, nil
}
