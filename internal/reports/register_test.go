package reports

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"legkyi/internal/core"
)

type countingReads struct {
	core.Querier
	n int
}

func (c *countingReads) QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error) {
	c.n++
	return c.Querier.QueryContext(ctx, q, args...)
}

func (c *countingReads) QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row {
	c.n++
	return c.Querier.QueryRowContext(ctx, q, args...)
}

// The register of a day: each store with its own state and total, in the same few queries however many stores.
func TestDayRegisterReadsAllStoresAtOnce(t *testing.T) {
	db := reportStore(t)
	if _, err := db.W.Exec(`
		INSERT INTO organisations (id, name, archived) VALUES (4, 'D', 0), (5, 'E', 1);
		INSERT INTO reports (id, store_id, period, status) VALUES (4, 3, '2026-11', 'draft');
		INSERT INTO report_days (report_id, day, status, missed, submitted_by_name, submitted_at) VALUES
			(1, '2026-11-03', 'submitted', 0, 'Оксана', 100), (1, '2026-11-04', 'draft', 0, '', 0), (4, '2026-11-03', 'draft', 1, '', 0);
		INSERT INTO report_day_items (report_id, day, product_id, unit_price_cents, quantity) VALUES
			(1, '2026-11-03', 1, 100, 2), (1, '2026-11-03', 1, 90, 1), (1, '2026-11-04', 1, 100, 50);`); err != nil {
		t.Fatal(err)
	}
	reads := &countingReads{Querier: db.R}
	a := &api{core.Services{Read: reads, Now: time.Now, Zone: time.UTC}}
	w := httptest.NewRecorder()
	if err := a.listDailyReports(w, httptest.NewRequest("GET", "/admin/daily-reports?day=2026-11-03", nil), nil); err != nil {
		t.Fatal(err)
	}
	var got []dailyListItemDTO
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	// E is archived without a day and left out; B has a month but no such day; C is archived with one.
	if len(got) != 4 {
		t.Fatalf("stores: %s", w.Body)
	}
	for i, want := range []struct {
		name, status string
		report       bool
		total        int64
		count        int
		missed       bool
	}{{"A", "submitted", true, 290, 2, false}, {"B", "none", true, 0, 0, false}, {"C", "draft", true, 0, 0, true}, {"D", "none", false, 0, 0, false}} {
		g := got[i]
		if g.StoreName != want.name || g.Status != want.status || (g.ReportID != nil) != want.report || g.TotalCents != want.total ||
			g.ItemCount != want.count || g.Missed != want.missed {
			t.Errorf("%s: %+v", want.name, g)
		}
	}
	if s := got[0].Submission; s == nil || s.By != "Оксана" {
		t.Errorf("signature: %+v", s)
	}
	if reads.n != 4 {
		t.Errorf("%d queries, want 4 whatever the number of stores", reads.n)
	}
}
