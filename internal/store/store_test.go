package store

import (
	"database/sql"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func openTemp(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "reports.db"), "wal")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

// baseOnly builds an older database: only the base tables (schema/fresh.sql), none of the later ones or columns.
func baseOnly(t *testing.T, s *Store) {
	t.Helper()
	for _, o := range parseSchema(freshSQL) {
		if _, err := s.W.Exec(o.sql); err != nil {
			t.Fatalf("%s: %v", o.name, err)
		}
	}
}

func TestCreatesOnlyMissingTables(t *testing.T) {
	s := openTemp(t)
	if err := s.EnsureSchema(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.W.Exec("DROP TABLE report_settings"); err != nil {
		t.Fatal(err)
	}
	if err := s.EnsureSchema(); err != nil {
		t.Fatal(err)
	}
	var n int
	s.R.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE name='report_settings'").Scan(&n)
	if n != 1 {
		t.Fatal("missing table not created")
	}
}

func TestForeignKeysAndPragmasApplyToEveryConnection(t *testing.T) {
	s := openTemp(t)
	if err := s.EnsureSchema(); err != nil {
		t.Fatal(err)
	}
	for name, db := range map[string]*sql.DB{"W": s.W, "R": s.R} {
		var fk, sync int
		var jm string
		db.QueryRow("PRAGMA foreign_keys").Scan(&fk)
		db.QueryRow("PRAGMA synchronous").Scan(&sync)
		db.QueryRow("PRAGMA journal_mode").Scan(&jm)
		if fk != 1 || sync != 2 || jm != "wal" {
			t.Errorf("%s: foreign_keys=%d synchronous=%d journal_mode=%s", name, fk, sync, jm)
		}
	}
	if _, err := s.W.Exec("INSERT INTO users (login, password_hash, organisation_id) VALUES ('a','b',999)"); err == nil {
		t.Fatal("foreign key not enforced")
	}
}

// R12 (verified): modernc parses columns declared DATETIME/TIMESTAMP into time.Time, so a plain
// SELECT ts scanned into a string comes back as RFC3339 ("...T...Z"). Handlers must read such
// columns with CAST(col AS TEXT) and bind preformatted strings.
func TestDatetimeStaysText(t *testing.T) {
	s := openTemp(t)
	if err := s.EnsureSchema(); err != nil {
		t.Fatal(err)
	}
	const ts = "2026-11-06 09:08:07.123456"
	if _, err := s.W.Exec("INSERT INTO audit_log (ts, login, role, action, detail, ip) VALUES (?, 'a','r','x','d','1')", ts); err != nil {
		t.Fatal(err)
	}
	var got, plain string
	if err := s.R.QueryRow("SELECT CAST(ts AS TEXT) FROM audit_log").Scan(&got); err != nil || got != ts {
		t.Fatalf("got %q err %v", got, err)
	}
	s.R.QueryRow("SELECT ts FROM audit_log").Scan(&plain)
	if plain == ts {
		t.Log("driver no longer reformats DATETIME columns; the CAST rule may be relaxed")
	}
}

func newBackups(t *testing.T, s *Store, keep int) *Backups {
	return &Backups{Store: s, Dir: filepath.Join(t.TempDir(), "backups"), Keep: keep}
}

func TestBackupRoundTrip(t *testing.T) {
	s := openTemp(t)
	if err := s.EnsureSchema(); err != nil {
		t.Fatal(err)
	}
	s.W.Exec("INSERT INTO organisations (name, archived) VALUES ('Shop', 0)")
	b := newBackups(t, s, 5)
	dest, err := b.Run("")
	if err != nil || dest == "" {
		t.Fatalf("backup: %q %v", dest, err)
	}
	// Restore into a fresh location and read it with Go.
	restored := filepath.Join(t.TempDir(), "reports.db")
	data, _ := os.ReadFile(dest)
	os.WriteFile(restored, data, 0o644)
	r, err := Open(restored, "wal")
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	var name string
	if err := r.R.QueryRow("SELECT name FROM organisations").Scan(&name); err != nil || name != "Shop" {
		t.Fatalf("restored data: %q %v", name, err)
	}
	if v, _ := r.IntegrityCheck(); v != "ok" {
		t.Fatal(v)
	}
	if _, err := os.Stat(dest + "-wal"); err == nil {
		t.Fatal("backup must be a single self-contained file")
	}
}

func TestBackupSkipsWhenUnchangedAndSeesWALOnlyChange(t *testing.T) {
	s := openTemp(t)
	s.EnsureSchema()
	b := newBackups(t, s, 5)
	first, _ := b.Run("")
	if first == "" {
		t.Fatal("first backup missing")
	}
	// Age the backup so the comparison is not decided by clock granularity.
	old := time.Now().Add(-time.Hour)
	os.Chtimes(first, old, old)
	os.Chtimes(s.Path, old.Add(-time.Hour), old.Add(-time.Hour))
	os.Chtimes(s.Path+"-wal", old.Add(-time.Hour), old.Add(-time.Hour))
	if got, _ := b.Run(""); got != "" {
		t.Fatalf("unchanged database was backed up: %s", got)
	}
	// A write lands in the WAL only (no checkpoint): mtime of -wal moves, the main file does not.
	b.Now = func() time.Time { return time.Now().Add(2 * time.Second) }
	os.Chtimes(s.Path, old.Add(-time.Hour), old.Add(-time.Hour))
	s.W.Exec("INSERT INTO organisations (name, archived) VALUES ('WAL', 0)")
	os.Chtimes(s.Path, old.Add(-time.Hour), old.Add(-time.Hour))
	if got, err := b.Run(""); err != nil || got == "" {
		t.Fatalf("WAL-only change not backed up: %q %v", got, err)
	}
	// A tagged backup is never skipped.
	if got, _ := b.Run("before-delete"); !strings.HasSuffix(got, "-before-delete.db") {
		t.Fatalf("tagged backup: %q", got)
	}
}

func TestBackupRetentionAndSameSecondCollision(t *testing.T) {
	s := openTemp(t)
	s.EnsureSchema()
	b := newBackups(t, s, 3)
	clock := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	b.Now = func() time.Time { return clock }
	a, _ := b.Run("x")
	c, err := b.Run("x") // same second, same tag
	if err != nil || c == a || c == "" {
		t.Fatalf("collision not handled: %q %q %v", a, c, err)
	}
	if b.List()[0] != c {
		t.Fatalf("collision copy must sort newest, list=%v", b.List())
	}
	for i := 0; i < 4; i++ {
		clock = clock.Add(time.Minute)
		if _, err := b.Run("t"); err != nil {
			t.Fatal(err)
		}
	}
	if n := len(b.List()); n != 3 {
		t.Fatalf("retention kept %d, want 3", n)
	}
	names := b.List()
	if !strings.Contains(names[0], "20260102-030805Z-t") {
		t.Fatalf("newest first expected, got %v", names)
	}
}

func TestBackupNameFormat(t *testing.T) {
	s := openTemp(t)
	s.EnsureSchema()
	b := newBackups(t, s, 3)
	// The name is always UTC, whatever zone the clock is in.
	b.Now = func() time.Time { return time.Date(2026, 11, 6, 9, 8, 9, 0, time.FixedZone("Kyiv", 2*3600)) }
	got, _ := b.Run("")
	if filepath.Base(got) != "reports-20261106-070809Z.db" {
		t.Fatal(got)
	}
}

func TestBackupOrderMixesLegacyLocalAndUTCNames(t *testing.T) {
	s := openTemp(t)
	b := newBackups(t, s, 3)
	os.MkdirAll(b.Dir, 0o755)
	// A legacy name has no marker and is read as local time; a new name ends in Z and is UTC.
	local := time.Date(2026, 1, 2, 10, 0, 0, 0, time.Local)
	utcNew := local.Add(time.Hour).UTC()
	oldName := "reports-" + local.Format("20060102-150405") + ".db"
	newName := "reports-" + utcNew.Format("20060102-150405") + "Z.db"
	for _, n := range []string{oldName, newName} {
		os.WriteFile(filepath.Join(b.Dir, n), []byte("x"), 0o644)
	}
	if got := b.List(); filepath.Base(got[0]) != newName {
		t.Fatalf("the later copy must be first: %v", got)
	}
}

func TestBackupIgnoresSessionOnlyChanges(t *testing.T) {
	s := openTemp(t)
	s.EnsureSchema()
	must := func(q string) {
		t.Helper()
		if _, err := s.W.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	must("INSERT INTO organisations (name, archived) VALUES ('Shop', 0)")
	must("INSERT INTO users (login, password_hash) VALUES ('u', 'x')")
	b := newBackups(t, s, 5)
	if p, err := b.Run(""); err != nil || p == "" {
		t.Fatalf("first: %q %v", p, err)
	}
	if got, _ := b.Run(""); got != "" {
		t.Fatalf("unchanged data made a copy: %s", got)
	}
	// Session and device churn only: no new copy, although the database files were written.
	must("INSERT INTO user_sessions (token_hash, user_id, created_at, expires_at) VALUES ('h', (SELECT id FROM users LIMIT 1), 1, 2)")
	must("INSERT INTO session_devices (token_hash, device_hash, rotated_at) VALUES ('h', 'd', 1)")
	must("UPDATE session_devices SET last_seen = 99")
	must("INSERT INTO notifications (user_id, kind, title, created_at) VALUES ((SELECT id FROM users LIMIT 1), 'x', 'hello', 1)")
	must("UPDATE notifications SET read_at = 5")
	// Push devices and the delivery queue churn on every load and every send.
	must("INSERT INTO push_subscriptions (user_id, endpoint, p256dh, auth, created_at, session_hash, synced_at) VALUES ((SELECT id FROM users LIMIT 1), 'e', 'k', 'a', 1, 'h', 1)")
	must("UPDATE push_subscriptions SET synced_at = 9, fails = 3, last_error = 'HTTP 500', last_ok_at = 7, confirmed_at = 7, muted = 1")
	must("INSERT INTO push_deliveries (notification_id, subscription_id, next_at, expires_at) VALUES ((SELECT id FROM notifications LIMIT 1), (SELECT id FROM push_subscriptions LIMIT 1), 1, 2)")
	must("UPDATE push_deliveries SET attempts = 4, next_at = 99")
	if got, _ := b.Run(""); got != "" {
		t.Fatalf("a session write alone made a copy: %s", got)
	}
	must("INSERT INTO organisations (name, archived) VALUES ('Other', 0)")
	if got, err := b.Run(""); err != nil || got == "" {
		t.Fatalf("a data change was not backed up: %q %v", got, err)
	}
}

func TestSnapshotsDoNotCountAgainstKeep(t *testing.T) {
	s := openTemp(t)
	s.EnsureSchema()
	b := newBackups(t, s, 2)
	clock := time.Date(2026, 1, 2, 3, 0, 0, 0, time.UTC)
	b.Now = func() time.Time { return clock }
	b.Run("x")
	clock = clock.Add(time.Minute)
	b.Run("x")
	for i := 0; i < 4; i++ {
		clock = clock.Add(time.Minute)
		if _, err := b.Run(SnapshotTag); err != nil {
			t.Fatal(err)
		}
	}
	snaps, regular := 0, 0
	for _, f := range b.List() {
		if IsSnapshot(f) {
			snaps++
		} else {
			regular++
		}
	}
	if regular != 2 || snaps != 4 {
		t.Fatalf("regular=%d snapshots=%d, want 2 and 4", regular, snaps)
	}
}

func TestConcurrentBackupsAreSerialised(t *testing.T) {
	s := openTemp(t)
	s.EnsureSchema()
	b := newBackups(t, s, 50)
	b.Now = func() time.Time { return time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC) }
	const n = 5
	paths := make(chan string, n)
	errs := make(chan error, n)
	for i := 0; i < n; i++ {
		go func() {
			p, err := b.Run("x")
			paths <- p
			errs <- err
		}()
	}
	seen := map[string]bool{}
	for i := 0; i < n; i++ {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
		p := <-paths
		if p == "" || seen[p] {
			t.Fatalf("duplicate or empty backup path %q", p)
		}
		seen[p] = true
		if v, err := verifyCopy(p); err != nil || v != "ok" {
			t.Fatalf("%s: %v %s", p, err, v)
		}
	}
	if len(b.List()) != n {
		t.Fatalf("expected %d files, got %v", n, b.List())
	}
}

func TestGoOwnedTablesAreCreatedAndIdempotent(t *testing.T) {
	for _, name := range []string{"empty", "base tables only"} {
		s := openTemp(t)
		if name != "empty" {
			baseOnly(t, s)
		}
		for i := 0; i < 2; i++ { // the second start must change nothing
			if err := s.EnsureSchema(); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
		}
		for _, tb := range GoOwnedTables {
			var n int
			if err := s.R.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?", tb).Scan(&n); err != nil || n != 1 {
				t.Fatalf("%s: table %s missing", name, tb)
			}
		}
	}
	g := openTemp(t)
	if err := g.EnsureSchema(); err != nil {
		t.Fatal(err)
	}
	var n int
	g.R.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE name LIKE 'ix_user_sessions_%'").Scan(&n)
	if n != 2 {
		t.Fatalf("session indexes: %d", n)
	}
}

func TestOpenRefusesAnUnknownJournalMode(t *testing.T) {
	if _, err := Open(filepath.Join(t.TempDir(), "x.db"), "fancy"); err == nil {
		t.Fatal("an invalid journal mode must fail")
	}
}

func TestCheckpointAndPing(t *testing.T) {
	for _, mode := range []string{"wal", "delete"} {
		s, err := Open(filepath.Join(t.TempDir(), "x.db"), mode)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.Ping(); err != nil {
			t.Fatal(err)
		}
		if err := s.Checkpoint(); err != nil {
			t.Fatalf("%s: %v", mode, err)
		}
		s.Close()
	}
}

// A database from before is_military existed: its orders stay, the column appears with 0, a second start is a no-op.
func TestEnsureSchemaAddsIsMilitaryToExistingTransportOrders(t *testing.T) {
	s := openTemp(t)
	baseOnly(t, s)
	if _, err := s.W.Exec(`CREATE TABLE transport_orders (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		organisation_id INTEGER NOT NULL REFERENCES organisations (id),
		service_date TEXT NOT NULL, deceased TEXT NOT NULL, notes TEXT NOT NULL DEFAULT '',
		has_delivery INTEGER NOT NULL DEFAULT 0, delivery_car TEXT NOT NULL DEFAULT '', delivery_from TEXT NOT NULL DEFAULT '',
		delivery_time TEXT NOT NULL DEFAULT '', destination TEXT NOT NULL DEFAULT '',
		has_carriers INTEGER NOT NULL DEFAULT 0, carriers_car TEXT NOT NULL DEFAULT '', carriers_from TEXT NOT NULL DEFAULT '',
		carriers_count INTEGER NOT NULL DEFAULT 0, carriers_time TEXT NOT NULL DEFAULT '', cemetery_number TEXT NOT NULL DEFAULT '',
		status TEXT NOT NULL, reply_note TEXT NOT NULL DEFAULT '', created_by_id INTEGER, created_by_name TEXT NOT NULL DEFAULT '',
		created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	s.W.Exec("INSERT INTO organisations (name, archived) VALUES ('Shop', 0)")
	if _, err := s.W.Exec(`INSERT INTO transport_orders (organisation_id, service_date, deceased, status, created_at, updated_at)
		VALUES (1, '2026-11-06', 'Old order', 'submitted', 1, 1)`); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := s.EnsureSchema(); err != nil {
			t.Fatalf("start %d: %v", i, err)
		}
	}
	var mil int
	if err := s.R.QueryRow("SELECT is_military FROM transport_orders WHERE deceased = 'Old order'").Scan(&mil); err != nil || mil != 0 {
		t.Fatalf("is_military: %d %v", mil, err)
	}
}

// A database that already holds transport orders from before the fleet registry gets the new tables and the two
// additive car-id columns, keeps its rows, and a second start changes nothing.
func TestTransportV2TablesAndColumnsAppearOnAnExistingDatabase(t *testing.T) {
	for _, name := range []string{"base tables only"} {
		t.Run(name, func(t *testing.T) {
			s := openTemp(t)
			baseOnly(t, s)
			if _, err := s.W.Exec(`INSERT INTO organisations (name, archived) VALUES ('Філія', 0)`); err != nil {
				t.Fatal(err)
			}
			// The order table as the previous Go release created it (no car-id columns).
			if _, err := s.W.Exec(`CREATE TABLE transport_orders (
				id INTEGER PRIMARY KEY AUTOINCREMENT, organisation_id INTEGER NOT NULL REFERENCES organisations (id),
				service_date TEXT NOT NULL, deceased TEXT NOT NULL, notes TEXT NOT NULL DEFAULT '',
				has_delivery INTEGER NOT NULL DEFAULT 0, delivery_car TEXT NOT NULL DEFAULT '', delivery_from TEXT NOT NULL DEFAULT '',
				delivery_time TEXT NOT NULL DEFAULT '', destination TEXT NOT NULL DEFAULT '', has_carriers INTEGER NOT NULL DEFAULT 0,
				carriers_car TEXT NOT NULL DEFAULT '', carriers_from TEXT NOT NULL DEFAULT '', carriers_count INTEGER NOT NULL DEFAULT 0,
				carriers_time TEXT NOT NULL DEFAULT '', cemetery_number TEXT NOT NULL DEFAULT '', is_military INTEGER NOT NULL DEFAULT 0,
				status TEXT NOT NULL, reply_note TEXT NOT NULL DEFAULT '', created_by_id INTEGER, created_by_name TEXT NOT NULL DEFAULT '',
				created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL)`); err != nil {
				t.Fatal(err)
			}
			if _, err := s.W.Exec(`INSERT INTO transport_orders (organisation_id, service_date, deceased, has_delivery, delivery_car, status, created_at, updated_at)
				VALUES (1, '2026-11-06', 'Старий запис', 1, 'аа 1234 вв', 'submitted', 1, 1)`); err != nil {
				t.Fatal(err)
			}
			for i := 0; i < 2; i++ {
				if err := s.EnsureSchema(); err != nil {
					t.Fatal(err)
				}
			}
			has := func(table, column string) bool {
				var n int
				if err := s.R.QueryRow("SELECT COUNT(*) FROM pragma_table_info(?) WHERE name = ?", table, column).Scan(&n); err != nil {
					t.Fatal(err)
				}
				return n == 1
			}
			for _, c := range [][2]string{{"transport_orders", "delivery_car_id"}, {"transport_orders", "carriers_car_id"},
				{"transport_cars", "plate"}, {"product_requests", "need_date"}, {"product_request_items", "quantity"},
				{"transport_runs", "car_plate"}, {"transport_run_stops", "position"}, {"transport_cargo", "run_stop_id"}} {
				if !has(c[0], c[1]) {
					t.Errorf("%s.%s is missing", c[0], c[1])
				}
			}
			var car string
			var carID sql.NullInt64
			if err := s.R.QueryRow("SELECT delivery_car, delivery_car_id FROM transport_orders").Scan(&car, &carID); err != nil || car != "аа 1234 вв" || carID.Valid {
				t.Fatalf("old row changed: %q %v %v", car, carID, err)
			}
			if _, err := s.W.Exec("INSERT INTO transport_cars (plate, created_at) VALUES ('АА1234ВВ', 1)"); err != nil {
				t.Fatal(err)
			}
			if _, err := s.W.Exec("INSERT INTO transport_cars (plate, created_at) VALUES ('АА1234ВВ', 1)"); err == nil {
				t.Fatal("a plate must be unique")
			}
			// The cargo carrier is exactly one of order or run stop.
			if _, err := s.W.Exec("INSERT INTO transport_cargo (item_id, quantity) VALUES (1, 1)"); err == nil {
				t.Fatal("cargo without a carrier must be refused")
			}
		})
	}
}

// A database from before transport v3 (orders without ritual, trip length or final point; no places table) takes the
// new table and columns: old rows keep their data and get the defaults, a second start changes nothing.
func TestTransportV3PlacesAndOrderColumnsAppearOnAnOlderDatabase(t *testing.T) {
	s := openTemp(t)
	baseOnly(t, s)
	if _, err := s.W.Exec(`INSERT INTO organisations (name, archived) VALUES ('Філія', 0)`); err != nil {
		t.Fatal(err)
	}
	// The order table as the transport v2 release had it.
	if _, err := s.W.Exec(`CREATE TABLE transport_orders (
		id INTEGER PRIMARY KEY AUTOINCREMENT, organisation_id INTEGER NOT NULL REFERENCES organisations (id),
		service_date TEXT NOT NULL, deceased TEXT NOT NULL, notes TEXT NOT NULL DEFAULT '',
		has_delivery INTEGER NOT NULL DEFAULT 0, delivery_car TEXT NOT NULL DEFAULT '', delivery_from TEXT NOT NULL DEFAULT '',
		delivery_time TEXT NOT NULL DEFAULT '', destination TEXT NOT NULL DEFAULT '', has_carriers INTEGER NOT NULL DEFAULT 0,
		carriers_car TEXT NOT NULL DEFAULT '', carriers_from TEXT NOT NULL DEFAULT '', carriers_count INTEGER NOT NULL DEFAULT 0,
		carriers_time TEXT NOT NULL DEFAULT '', cemetery_number TEXT NOT NULL DEFAULT '', is_military INTEGER NOT NULL DEFAULT 0,
		status TEXT NOT NULL, reply_note TEXT NOT NULL DEFAULT '', created_by_id INTEGER, created_by_name TEXT NOT NULL DEFAULT '',
		created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL, delivery_car_id INTEGER, carriers_car_id INTEGER)`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.W.Exec(`INSERT INTO transport_orders (organisation_id, service_date, deceased, has_carriers, carriers_time, cemetery_number, status, created_at, updated_at)
		VALUES (1, '2026-11-06', 'Старий запис', 1, '12:00', '12', 'accepted', 1, 1)`); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := s.EnsureSchema(); err != nil {
			t.Fatalf("start %d: %v", i, err)
		}
	}
	var hasRitual, ritualMin, tripMin int
	var ritualPlace, finalKind, cemetery string
	var ritualID, finalID sql.NullInt64
	if err := s.R.QueryRow(`SELECT has_ritual, ritual_place_id, ritual_place, ritual_minutes, trip_minutes, final_kind, final_place_id, cemetery_number
		FROM transport_orders`).Scan(&hasRitual, &ritualID, &ritualPlace, &ritualMin, &tripMin, &finalKind, &finalID, &cemetery); err != nil {
		t.Fatal(err)
	}
	if hasRitual != 0 || ritualID.Valid || ritualPlace != "" || ritualMin != 60 || tripMin != 120 || finalKind != "" || finalID.Valid || cemetery != "12" {
		t.Fatalf("old row: %d %v %q %d %d %q %v %q", hasRitual, ritualID, ritualPlace, ritualMin, tripMin, finalKind, finalID, cemetery)
	}
	ins := func(kind, name, key string) error {
		_, err := s.W.Exec("INSERT INTO transport_places (kind, name, name_key, created_at, updated_at) VALUES (?, ?, ?, 1, 1)", kind, name, key)
		return err
	}
	if err := ins("mourning_house", "Зал №1", "зал №1"); err != nil {
		t.Fatal(err)
	}
	if err := ins("mourning_house", "ЗАЛ  №1", "зал №1"); err == nil {
		t.Fatal("a name must be unique within its kind")
	}
	if err := ins("morgue", "Зал №1", "зал №1"); err != nil {
		t.Fatalf("the same name of another kind is allowed: %v", err)
	}
	if err := ins("church", "Церква", "церква"); err == nil {
		t.Fatal("an unknown kind must be refused")
	}
}

// The order desk on production databases: a database from before the order desk (base tables only) gets its tables
// and every later column, and one whose orders table came from the first order-desk release (no details, no
// client_key) keeps its rows and gets the new columns with their defaults. Nothing is rebuilt.
func TestOrderDeskTablesAndColumnsAppearOnAnOlderDatabase(t *testing.T) {
	cols := func(s *Store, table string) map[string]bool {
		rows, err := s.R.Query("SELECT name FROM pragma_table_info(?)", table)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		out := map[string]bool{}
		for rows.Next() {
			var n string
			rows.Scan(&n)
			out[n] = true
		}
		return out
	}
	want := map[string][]string{
		"orders":           {"id", "organisation_id", "status", "service_date", "deceased", "notes", "military", "booking", "hold_until", "revision", "created_by_id", "created_by_name", "updated_by_name", "created_at", "updated_at", "placed_at", "details", "client_key", "reserved", "short"},
		"order_providers":  {"id", "name", "archived"},
		"order_numbering":  {"organisation_id", "auto", "prefix", "next"},
		"order_items":      {"id", "order_id", "position", "kind", "product_id", "name", "unit_price_cents", "quantity", "ready_by", "prepared_at", "prepared_by_name"},
		"order_events":     {"id", "order_id", "at", "user_id", "user_name", "kind", "note", "lines"},
		"transport_holds":  {"id", "ref", "organisation_id", "service_date", "part", "car_id", "place_id", "start_at", "end_at", "until"},
		"products":         {"kind", "free_price"},
		"transport_orders": {"source_ref"},
	}
	check := func(s *Store, label string) {
		for table, names := range want {
			have := cols(s, table)
			for _, c := range names {
				if !have[c] {
					t.Fatalf("%s: %s.%s missing", label, table, c)
				}
			}
		}
	}

	s := openTemp(t)
	baseOnly(t, s)
	if _, err := s.W.Exec(`INSERT INTO products (name, price_cents, active, archived) VALUES ('Труна', 150000, 1, 0)`); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := s.EnsureSchema(); err != nil {
			t.Fatalf("start %d: %v", i, err)
		}
	}
	check(s, "before the order desk")
	var kind string
	if err := s.R.QueryRow("SELECT kind FROM products").Scan(&kind); err != nil || kind != "goods" {
		t.Fatalf("an older product is goods: %q %v", kind, err)
	}

	s = openTemp(t)
	baseOnly(t, s)
	if _, err := s.W.Exec(`INSERT INTO organisations (name, archived) VALUES ('Філія', 0)`); err != nil {
		t.Fatal(err)
	}
	// The orders table as the first order-desk release created it.
	if _, err := s.W.Exec(`CREATE TABLE orders (
		id INTEGER PRIMARY KEY AUTOINCREMENT, organisation_id INTEGER NOT NULL REFERENCES organisations (id), status TEXT NOT NULL,
		service_date TEXT NOT NULL, deceased TEXT NOT NULL DEFAULT '', notes TEXT NOT NULL DEFAULT '', military INTEGER NOT NULL DEFAULT 0,
		booking TEXT NOT NULL DEFAULT '{}', hold_until INTEGER NOT NULL DEFAULT 0, revision INTEGER NOT NULL DEFAULT 0, created_by_id INTEGER,
		created_by_name TEXT NOT NULL DEFAULT '', updated_by_name TEXT NOT NULL DEFAULT '', created_at INTEGER NOT NULL,
		updated_at INTEGER NOT NULL, placed_at INTEGER NOT NULL DEFAULT 0)`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.W.Exec(`INSERT INTO orders (organisation_id, status, service_date, deceased, revision, created_at, updated_at)
		VALUES (1, 'placed', '2026-11-06', 'Старий запис', 3, 1, 1)`); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := s.EnsureSchema(); err != nil {
			t.Fatalf("start %d: %v", i, err)
		}
	}
	check(s, "first order-desk release")
	var deceased, details, key string
	var rev, reserved, short int
	if err := s.R.QueryRow("SELECT deceased, revision, details, client_key, reserved, short FROM orders").Scan(&deceased, &rev, &details, &key, &reserved, &short); err != nil {
		t.Fatal(err)
	}
	if deceased != "Старий запис" || rev != 3 || details != "{}" || key != "" || reserved != 0 || short != 0 {
		t.Fatalf("old order row: %q %d %q %q %d %d", deceased, rev, details, key, reserved, short)
	}
}

// An older database gets the order desk's indexes, and SQLite uses them for the queries they were made for.
func TestOrderIndexesReachAnOlderDatabaseAndAreUsed(t *testing.T) {
	s := openTemp(t)
	baseOnly(t, s)
	for i := 0; i < 2; i++ {
		if err := s.EnsureSchema(); err != nil {
			t.Fatalf("start %d: %v", i, err)
		}
	}
	for _, c := range []struct {
		index, query string
		args         []any
	}{
		// transport: orderOf and State
		{"ix_transport_orders_source", `SELECT o.id FROM transport_orders o JOIN organisations org ON org.id = o.organisation_id
			WHERE o.source_ref = ? AND o.status NOT IN (?, ?) ORDER BY o.id DESC LIMIT 1`, []any{"orders:1", "cancelled", "rejected"}},
		{"ix_transport_orders_source", `SELECT o.id FROM transport_orders o JOIN organisations org ON org.id = o.organisation_id
			WHERE o.source_ref IN (?, ?) AND o.status NOT IN (?, ?) ORDER BY o.id`, []any{"orders:1", "orders:2", "cancelled", "rejected"}},
		// orders: scoped (every division) and rituals
		{"ix_orders_date", `SELECT o.id, o.deceased FROM orders o JOIN organisations org ON org.id = o.organisation_id
			WHERE o.service_date >= ? AND o.service_date <= ? AND o.status IN (?) ORDER BY o.service_date, o.id`, []any{"2026-11-01", "2026-11-07", "placed"}},
		// one division keeps its own index
		{"ix_orders_org", `SELECT o.id, o.deceased FROM orders o JOIN organisations org ON org.id = o.organisation_id
			WHERE o.service_date >= ? AND o.service_date <= ? AND o.status IN (?) AND o.organisation_id = ? ORDER BY o.service_date, o.id`,
			[]any{"2026-11-01", "2026-11-07", "placed", 1}},
		// the push dispatcher (every few seconds) and the dashboard
		{"ix_notifications_unpushed", `SELECT id FROM notifications WHERE pushed_at = 0 ORDER BY id LIMIT 50`, nil},
		{"ix_transport_orders_open", `SELECT COUNT(*) FROM transport_orders WHERE status IN ('submitted', 'accepted', 'in_progress', 'bumped')`, nil},
		{"ix_transport_events_bumped", `SELECT COUNT(*) FROM transport_order_events WHERE kind = 'bumped' AND ts >= ? AND ts < ?`, []any{1, 2}},
	} {
		rows, err := s.R.Query("EXPLAIN QUERY PLAN "+c.query, c.args...)
		if err != nil {
			t.Fatal(err)
		}
		plan := ""
		for rows.Next() {
			var id, parent, unused int
			var detail string
			if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
				t.Fatal(err)
			}
			plan += detail + "\n"
		}
		rows.Close()
		t.Log(plan)
		if !strings.Contains(plan, "INDEX "+c.index) {
			t.Errorf("%s is not used:\n%s", c.index, plan)
		}
	}
}

// An older database loses the indexes nothing uses, and its rows stay; the UNIQUE constraints serve the lookups they repeated.
func TestUnusedIndexesAreDropped(t *testing.T) {
	s := openTemp(t)
	baseOnly(t, s)
	if _, err := s.W.Exec(`CREATE INDEX ix_audit_log_ts ON audit_log (ts); CREATE INDEX ix_audit_log_login ON audit_log (login);
		CREATE INDEX ix_reports_store_id ON reports (store_id); CREATE INDEX ix_product_prices_product_id ON product_prices (product_id);
		CREATE INDEX ix_reports_status ON reports (status);
		INSERT INTO audit_log (ts, login, role, action, detail, ip) VALUES ('2026-12-01 00:00:00', 'a', 'r', 'x', '', '')`); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := s.EnsureSchema(); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range droppedIndexes {
		var n int
		if err := s.R.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE name = ?", name).Scan(&n); err != nil || n != 0 {
			t.Errorf("%s: %d left (%v)", name, n, err)
		}
	}
	var rows int
	if err := s.R.QueryRow("SELECT COUNT(*) FROM audit_log").Scan(&rows); err != nil || rows != 1 {
		t.Fatalf("audit rows: %d (%v)", rows, err)
	}
	for _, q := range []string{"SELECT id FROM reports WHERE store_id = 1", "SELECT id FROM product_prices WHERE product_id = 1"} {
		var id, parent, unused int
		var detail string
		if err := s.R.QueryRow("EXPLAIN QUERY PLAN "+q).Scan(&id, &parent, &unused, &detail); err != nil || !strings.Contains(detail, "sqlite_autoindex_") {
			t.Errorf("%s: %s (%v)", q, detail, err)
		}
	}
}

// A database from before role start pages: its roles stay, each gets an empty home_page (the automatic choice), and a
// second start changes nothing.
func TestEnsureSchemaAddsHomePageToExistingRoles(t *testing.T) {
	s := openTemp(t)
	baseOnly(t, s)
	if _, err := s.W.Exec(`INSERT INTO roles (id, "key", name, scope) VALUES (7, NULL, 'Old role', 'platform')`); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := s.EnsureSchema(); err != nil {
			t.Fatalf("start %d: %v", i, err)
		}
	}
	var name, home string
	if err := s.R.QueryRow("SELECT name, home_page FROM roles WHERE id = 7").Scan(&name, &home); err != nil {
		t.Fatal(err)
	}
	if name != "Old role" || home != "" {
		t.Fatalf("role after migration: %q %q", name, home)
	}
}

// A database from before reliable notifications: push_subscriptions has only its old columns. They are added with
// their defaults, the old rows stay (and keep receiving: session_hash ” means "not tied to a session"), the
// delivery queue appears, a second start changes nothing, and its rows follow their notification and device away.
func TestPushDeviceColumnsAndDeliveriesAppearOnAnExistingDatabase(t *testing.T) {
	s := openTemp(t)
	baseOnly(t, s)
	for _, q := range []string{
		`CREATE TABLE notifications (id INTEGER PRIMARY KEY AUTOINCREMENT, user_id INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
			kind TEXT NOT NULL, title TEXT NOT NULL, body TEXT NOT NULL DEFAULT '', link TEXT NOT NULL DEFAULT '', dedupe_key TEXT NOT NULL DEFAULT '',
			created_at INTEGER NOT NULL, read_at INTEGER NOT NULL DEFAULT 0, pushed_at INTEGER NOT NULL DEFAULT 0)`,
		`CREATE TABLE push_subscriptions (id INTEGER PRIMARY KEY AUTOINCREMENT, user_id INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
			endpoint TEXT NOT NULL UNIQUE, p256dh TEXT NOT NULL, auth TEXT NOT NULL, created_at INTEGER NOT NULL)`,
		`INSERT INTO users (login, password_hash) VALUES ('u', 'x')`,
		`INSERT INTO push_subscriptions (user_id, endpoint, p256dh, auth, created_at) VALUES (1, 'https://fcm.googleapis.com/old', 'k', 'a', 5)`,
	} {
		if _, err := s.W.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	for i := 0; i < 2; i++ {
		if err := s.EnsureSchema(); err != nil {
			t.Fatalf("start %d: %v", i, err)
		}
	}
	var hash, ua, lastErr string
	var synced, confirmed, lastOK, fails, muted int64
	if err := s.R.QueryRow(`SELECT session_hash, user_agent, synced_at, confirmed_at, last_ok_at, fails, last_error, muted
		FROM push_subscriptions WHERE endpoint = 'https://fcm.googleapis.com/old'`).Scan(&hash, &ua, &synced, &confirmed, &lastOK, &fails, &lastErr, &muted); err != nil {
		t.Fatal(err)
	}
	if hash != "" || ua != "" || synced != 0 || confirmed != 0 || lastOK != 0 || fails != 0 || lastErr != "" || muted != 0 {
		t.Fatal("the old row must get the defaults")
	}
	s.W.Exec("INSERT INTO notifications (user_id, kind, title, created_at) VALUES (1, 'x', 't', 1)")
	if _, err := s.W.Exec("INSERT INTO push_deliveries (notification_id, subscription_id, next_at, expires_at) VALUES (1, 1, 1, 2)"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.W.Exec("INSERT INTO push_deliveries (notification_id, subscription_id, next_at, expires_at) VALUES (1, 1, 1, 2)"); err == nil {
		t.Fatal("a notification is queued once per device")
	}
	var n int
	s.W.Exec("DELETE FROM push_subscriptions WHERE id = 1") // foreign_keys is on for the writer connection
	if s.R.QueryRow("SELECT COUNT(*) FROM push_deliveries").Scan(&n); n != 0 {
		t.Fatal("a device's deliveries must be deleted with it")
	}
	if !slices.Contains(GoOwnedTables, "push_deliveries") {
		t.Fatal("push_deliveries must be listed in GoOwnedTables")
	}
}
