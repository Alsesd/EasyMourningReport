package reports

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"legkyi/internal/core"
)

// A database whose reads break off while the rows are fetched (a full disk, a corrupt page): such an error arrives
// only through rows.Err(). Queries containing broken fail that way, every other query finds nothing.
type brokenDB struct{ broken string }

var errBroken = errors.New("disk I/O error")

func (d brokenDB) Connect(context.Context) (driver.Conn, error) { return d, nil }
func (d brokenDB) Driver() driver.Driver                        { return nil }
func (d brokenDB) Prepare(string) (driver.Stmt, error)          { return nil, errors.New("not used") }
func (d brokenDB) Close() error                                 { return nil }
func (d brokenDB) Begin() (driver.Tx, error)                    { return d, nil }
func (d brokenDB) Commit() error                                { return nil }
func (d brokenDB) Rollback() error                              { return nil }
func (d brokenDB) ExecContext(context.Context, string, []driver.NamedValue) (driver.Result, error) {
	return driver.RowsAffected(1), nil
}
func (d brokenDB) QueryContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	if strings.Contains(query, d.broken) {
		return brokenRows{errBroken}, nil
	}
	return brokenRows{io.EOF}, nil
}

type brokenRows struct{ err error }

func (brokenRows) Columns() []string           { return []string{"x"} }
func (brokenRows) Close() error                { return nil }
func (r brokenRows) Next([]driver.Value) error { return r.err }

func TestSaveHistoryReportsABrokenRead(t *testing.T) {
	db := sql.OpenDB(brokenDB{"SELECT period FROM product_prices"})
	defer db.Close()
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if err := SaveHistory(context.Background(), tx, 1, History{{BasePeriod, 100}}); !errors.Is(err, errBroken) {
		t.Fatalf("error %v", err)
	}
}

func TestRegistersReportABrokenRead(t *testing.T) {
	for _, broken := range []string{"FROM reports r LEFT JOIN", "FROM report_days d", "FROM organisations"} {
		db := sql.OpenDB(brokenDB{broken})
		a := &api{core.Services{Read: db, Now: func() time.Time { return time.Date(2026, 11, 6, 9, 0, 0, 0, time.UTC) }, Zone: time.UTC}}
		w := httptest.NewRecorder()
		if err := a.listAdminReports(w, httptest.NewRequest("GET", "/admin/reports", nil), nil); !errors.Is(err, errBroken) {
			t.Errorf("%s: error %v", broken, err)
		}
		if w.Body.Len() != 0 {
			t.Errorf("%s: a partial list was sent: %s", broken, w.Body)
		}
		db.Close()
	}
}
