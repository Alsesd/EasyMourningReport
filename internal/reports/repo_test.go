package reports

import (
	"context"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"legkyi/internal/store"
)

func reportStore(t *testing.T) *store.Store {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "reports.db"), "wal")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := db.EnsureSchema(); err != nil {
		t.Fatal(err)
	}
	_, err = db.W.Exec(`
		INSERT INTO organisations (id, name, archived) VALUES (1, 'A', 0), (2, 'B', 0), (3, 'C', 1);
		INSERT INTO report_settings (organisation_id, calculation_enabled) VALUES (1, 1);
		INSERT INTO products (id, name, price_cents, active, archived) VALUES
			(1, 'Goods', 100, 1, 0), (2, 'Old', 200, 0, 1), (3, 'Paused', 300, 0, 0);
		INSERT INTO reports (id, store_id, period, status) VALUES
			(1, 1, '2026-11', 'submitted'), (2, 2, '2026-11', 'draft'), (3, 2, '2026-10', 'submitted');
		INSERT INTO report_items (report_id, product_id, quantity, quantity_calc, unit_price_cents) VALUES
			(1, 1, 2, 3, 100), (1, 1, 1, 0, 90), (2, 1, 4, 6, 100), (2, 2, 1, 0, 200), (3, 1, 5, 0, 100); UPDATE report_items SET price_mode=0;`)
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func TestSummaryWithOneReader(t *testing.T) {
	db := reportStore(t)
	// A summary must finish even when other requests occupy every other reader.
	db.R.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	sum, err := BuildSummaryFor(ctx, db.R, "2026-11", "", false)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Grand != 890 || !slices.Equal(sum.StoreTotals, []int64{290, 600}) {
		t.Fatalf("grand %d, store totals %v", sum.Grand, sum.StoreTotals)
	}
	if len(sum.Rows) != 3 || sum.Rows[0].Sum != 600 || sum.Rows[0].CalcQty != 3 ||
		sum.Rows[1].Label != "saved" || sum.Rows[1].Price != 90 || sum.Rows[2].Name != "Old" {
		t.Fatalf("unexpected summary rows %+v", sum.Rows)
	}
}

func TestReportFormPreservesCalculationOnlyPrices(t *testing.T) {
	db := reportStore(t)
	items := []Item{
		{ProductID: 1, UnitPrice: 90, QuantityCalc: 2},
		{ProductID: 1, UnitPrice: 90, QuantityCalc: 3},
		{ProductID: 2, UnitPrice: 200, Quantity: 1, QuantityCalc: 2},
	}
	rows, inactive, total, err := BuildLines(t.Context(), db.R, "2026-11", items, true)
	if err != nil {
		t.Fatal(err)
	}
	want := []InputRow{{Price: 100}, {Price: 90, QtyCalc: 5, Label: "saved"}}
	if len(rows) != 1 || rows[0].Sum != 0 || !slices.Equal(rows[0].Inputs, want) {
		t.Fatalf("unexpected form rows %+v", rows)
	}
	if total != 200 || len(inactive) != 1 || inactive[0].Lines != "1 × 2.00; по розрахунку: 2 × 2.00" {
		t.Fatalf("inactive total %d, rows %+v", total, inactive)
	}
}

func TestOverviewCounts(t *testing.T) {
	db := reportStore(t)
	stats, err := Overview(t.Context(), db.R, func(...string) bool { return true }, "2026-11", time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if len(stats) != 2 || stats[0].Value != "1 / 2" || stats[0].Hint != "чернеток: 1" ||
		stats[1].Value != "1" || stats[1].Hint != "в архіві: 1" {
		t.Fatalf("unexpected overview %+v", stats)
	}
}

func TestLegacyModeAndCompatibility(t *testing.T) {
	db := reportStore(t)
	if _, err := db.W.Exec("UPDATE report_items SET price_mode=-1"); err != nil {
		t.Fatal(err)
	}
	if err := db.EnsureSchema(); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := db.R.QueryRow("SELECT count(*) FROM report_items WHERE price_mode=-1").Scan(&n); err != nil || n != 3 {
		t.Fatal(n, err)
	}
	if _, err := db.W.Exec("UPDATE data_compat SET min_write=2"); err != nil {
		t.Fatal(err)
	}
	if db.EnsureSchema() == nil {
		t.Fatal("future writer accepted")
	}
}

func TestMixedUnitsAtSamePriceStaySeparate(t *testing.T) {
	db := reportStore(t)
	// One submitted store, one draft, and a legacy month, all at one hryvnia.
	_, err := db.W.Exec("UPDATE report_items SET price_mode=1 WHERE report_id=1 AND unit_price_cents=100; UPDATE report_items SET price_mode=-1 WHERE report_id=3; UPDATE products SET free_price=1 WHERE id=1")
	if err != nil {
		t.Fatal(err)
	}
	for _, current := range []int{0, 1, 0} {
		if _, err := db.W.Exec("UPDATE products SET free_price=? WHERE id=1", current); err != nil {
			t.Fatal(err)
		}
		s, err := BuildSummaryFor(t.Context(), db.R, "2026-11", "", false)
		if err != nil {
			t.Fatal(err)
		}
		got := map[bool]int64{}
		for _, r := range s.Rows {
			if r.Price == 100 {
				got[r.Free] += r.Qty
			}
		}
		if got[true] != 2 || got[false] != 4 {
			t.Fatalf("mode=%d totals=%v", current, got)
		}
		prev, err := BuildSummaryFor(t.Context(), db.R, "2026-10", "", false)
		if err != nil {
			t.Fatal(err)
		}
		if len(prev.Rows) == 0 || !prev.Rows[0].Unknown || prev.Rows[0].Sum != 500 {
			t.Fatalf("legacy amount lost or guessed: %+v", prev.Rows)
		}
	}
}
