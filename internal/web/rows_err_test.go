package web

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"legkyi/internal/core"
	"legkyi/internal/platform"
	"legkyi/internal/store"
)

// brokenDB is a database whose every query starts well and then fails while the rows are read (a cancelled
// request, a damaged page), which only rows.Err() reports.
type brokenDB struct{}

var errBrokenRows = errors.New("rows broke off")

func (brokenDB) Connect(context.Context) (driver.Conn, error) { return brokenDB{}, nil }
func (brokenDB) Driver() driver.Driver                        { return nil }
func (brokenDB) Prepare(string) (driver.Stmt, error)          { return brokenDB{}, nil }
func (brokenDB) Close() error                                 { return nil }
func (brokenDB) Begin() (driver.Tx, error)                    { return nil, errBrokenRows }
func (brokenDB) NumInput() int                                { return -1 }
func (brokenDB) Exec([]driver.Value) (driver.Result, error)   { return nil, errBrokenRows }
func (brokenDB) Query([]driver.Value) (driver.Rows, error)    { return brokenDB{}, nil }
func (brokenDB) Columns() []string                            { return []string{"c"} }
func (brokenDB) Next([]driver.Value) error                    { return errBrokenRows }

// breakOn sends the queries containing match to the broken database and the rest to the real one.
type breakOn struct {
	core.Querier
	match  string
	broken *sql.DB
}

func (b breakOn) QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error) {
	if strings.Contains(q, b.match) {
		return b.broken.QueryContext(ctx, q, args...)
	}
	return b.Querier.QueryContext(ctx, q, args...)
}

func TestListsReportRowsThatBreakOff(t *testing.T) {
	e := newEnv(t, nil)
	a := &App{Deps: e.depsForTest()}
	broken := sql.OpenDB(brokenDB{})
	defer broken.Close()
	ctx := context.Background()
	for match, list := range map[string]func(core.Querier) error{
		"COUNT(id) FROM users":  func(q core.Querier) error { _, err := a.organisationDTOs(ctx, q, nil); return err },
		"SELECT u.id, u.login":  func(q core.Querier) error { _, err := a.userDTOs(ctx, q, ""); return err },
		"SELECT role_id, COUNT": func(q core.Querier) error { _, err := a.roleDTOs(ctx, q, nil); return err },
	} {
		if err := list(e.st.R); err != nil {
			t.Fatalf("%s: %v", match, err)
		}
		if err := list(breakOn{e.st.R, match, broken}); !errors.Is(err, errBrokenRows) {
			t.Errorf("%s: a partial list was accepted (err %v)", match, err)
		}
	}

	a.Store = &store.Store{R: broken}
	w := httptest.NewRecorder()
	if err := a.listLogs(w, httptest.NewRequest("GET", "/x", nil), nil); !errors.Is(err, errBrokenRows) || w.Body.Len() != 0 {
		t.Errorf("listLogs: err %v, already answered %q", err, w.Body)
	}

	hash, err := platform.HashPassword("Boss-pass1", nil)
	if err != nil {
		t.Fatal(err)
	}
	p := &platform.Principal{User: platform.User{ID: 1, Login: "boss", PasswordHash: hash}}
	w = httptest.NewRecorder()
	r := httptest.NewRequest("POST", "https://testserver/x", strings.NewReader(`{"current_password":"Boss-pass1"}`))
	r.Header.Set("Origin", "https://testserver")
	r = r.WithContext(context.WithValue(r.Context(), sessionKey{}, &Session{}))
	if err := a.passkeyRegisterOptions(w, r, p); !errors.Is(err, errBrokenRows) || w.Body.Len() != 0 {
		t.Errorf("passkeyRegisterOptions: err %v, already answered %q", err, w.Body)
	}
}
