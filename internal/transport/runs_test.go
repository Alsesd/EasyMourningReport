package transport

import (
	"path/filepath"
	"reflect"
	"testing"

	"legkyi/internal/store"
)

func TestCountRunsByDay(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "runs.db"), "wal")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := db.EnsureSchema(); err != nil {
		t.Fatal(err)
	}
	if _, err := db.W.Exec(`
		INSERT INTO organisations (id, name, archived) VALUES (1, 'A', 0), (2, 'B', 0);
		INSERT INTO transport_cars (id, plate, label, created_at) VALUES (1, 'AA1001AA', '', 1);
		INSERT INTO transport_runs (id, service_date, car_id, car_plate, time, departure, status, created_at, updated_at) VALUES
			(1, '2026-11-05', 1, 'x', '08:00', '', 'done', 1, 1), (2, '2026-11-06', 1, 'x', '08:00', '', 'planned', 1, 1),
			(3, '2026-11-06', 1, 'x', '12:00', '', 'in_progress', 1, 1), (4, '2026-11-06', 1, 'x', '15:00', '', 'cancelled', 1, 1),
			(5, '2026-11-08', 1, 'x', '08:00', '', 'planned', 1, 1);
		INSERT INTO transport_run_stops (run_id, position, organisation_id, place) VALUES (1, 0, 2, ''), (2, 0, 1, ''), (2, 1, 1, ''), (3, 0, 2, ''), (4, 0, 1, '');`); err != nil {
		t.Fatal(err)
	}
	for org, want := range map[int64]map[string]int{
		0: {"2026-11-05": 1, "2026-11-06": 2},
		1: {"2026-11-06": 1}, // two stops of one run are one run
		2: {"2026-11-05": 1, "2026-11-06": 1},
	} {
		got, err := CountRunsByDay(t.Context(), db.R, "2026-11-05", "2026-11-07", org)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("organisation %d: %v, want %v (%v)", org, got, want, err)
		}
	}
}
