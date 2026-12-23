package transport

import (
	"path/filepath"
	"testing"

	"legkyi/internal/store"
)

// openItemsSQL must agree with Request.Open for every way an item can be loaded.
func TestOpenItemsSQLMatchesOpen(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "requests.db"), "wal")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := db.EnsureSchema(); err != nil {
		t.Fatal(err)
	}
	if _, err := db.W.Exec(`
		INSERT INTO organisations (id, name, archived) VALUES (1, 'A', 0);
		INSERT INTO transport_cars (id, plate, label, created_at) VALUES (1, 'AA1001AA', '', 1);
		INSERT INTO transport_orders (id, organisation_id, service_date, deceased, status, created_by_name, created_at, updated_at) VALUES
			(1, 1, '2026-11-05', 'x', 'done', '', 1, 1), (2, 1, '2026-11-05', 'x', 'cancelled', '', 1, 1);
		INSERT INTO transport_runs (id, service_date, car_id, car_plate, time, departure, status, created_at, updated_at) VALUES
			(1, '2026-11-05', 1, 'x', '08:00', '', 'planned', 1, 1), (2, '2026-11-05', 1, 'x', '08:00', '', 'cancelled', 1, 1);
		INSERT INTO transport_run_stops (id, run_id, position, organisation_id, place) VALUES (1, 1, 0, 1, ''), (2, 2, 0, 1, '');`); err != nil {
		t.Fatal(err)
	}
	// Each request has two items of 3; the cargo rows are (item 0 or 1, quantity, order id, stop id).
	type load struct{ item, qty, order, stop int }
	cases := []struct {
		name  string
		loads []load
		open  bool
	}{
		{"nothing loaded", nil, true},
		{"partly", []load{{0, 3, 1, 0}}, true},
		{"all by an order", []load{{0, 3, 1, 0}, {1, 3, 1, 0}}, false},
		{"all by an order and a run", []load{{0, 2, 1, 0}, {0, 1, 0, 1}, {1, 3, 0, 1}}, false},
		{"a cancelled order", []load{{0, 3, 1, 0}, {1, 3, 2, 0}}, true},
		{"a cancelled run", []load{{0, 3, 1, 0}, {1, 3, 0, 2}}, true},
	}
	null := func(n int) any {
		if n == 0 {
			return nil
		}
		return n
	}
	for i, c := range cases {
		id := i + 1
		if _, err := db.W.Exec(`INSERT INTO product_requests (id, organisation_id, need_date, deceased, notes, status, created_by_name, created_at, updated_at)
			VALUES (?, 1, '2026-11-05', '', '', 'submitted', '', 1, 1)`, id); err != nil {
			t.Fatal(err)
		}
		for k := range 2 {
			if _, err := db.W.Exec("INSERT INTO product_request_items (id, request_id, product_id, product_name, quantity) VALUES (?, ?, 1, 'x', 3)", id*10+k, id); err != nil {
				t.Fatal(err)
			}
		}
		for _, l := range c.loads {
			if _, err := db.W.Exec("INSERT INTO transport_cargo (item_id, quantity, order_id, run_stop_id) VALUES (?, ?, ?, ?)", id*10+l.item, l.qty, null(l.order), null(l.stop)); err != nil {
				t.Fatal(err)
			}
		}
		all, err := LoadRequests(t.Context(), db.R, "WHERE r.id = ?", id)
		if err != nil {
			t.Fatal(err)
		}
		found, err := LoadRequests(t.Context(), db.R, "WHERE r.id = ? AND "+openItemsSQL, id)
		if err != nil {
			t.Fatal(err)
		}
		if all[0].Open() != c.open || (len(found) == 1) != c.open {
			t.Errorf("%s: Open %v, SQL %v, want %v", c.name, all[0].Open(), len(found) == 1, c.open)
		}
	}
}
