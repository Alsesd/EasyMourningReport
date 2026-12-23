package store

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"testing"
)

// brokenDB fails while the rows of a query are read, which only rows.Err() reports.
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
func (brokenDB) Columns() []string                            { return []string{"name"} }
func (brokenDB) Next([]driver.Value) error                    { return errBrokenRows }

// A fingerprint over part of the tables would look like "nothing changed" and skip a copy.
func TestFingerprintFailsWhenTheTableListBreaksOff(t *testing.T) {
	db := sql.OpenDB(brokenDB{})
	defer db.Close()
	b := &Backups{Store: &Store{R: db}}
	if sum, err := b.fingerprint(); !errors.Is(err, errBrokenRows) {
		t.Fatalf("sum %q, err %v", sum, err)
	}
}
