package store

import (
	"database/sql"
	_ "embed"
	"fmt"
	"strings"
)

//go:embed schema/fresh.sql
var freshSQL string

// goOwned is the DDL of the tables added after the base schema (schema/fresh.sql), applied to every database with
// IF NOT EXISTS. user_sessions holds server-side sessions: only the SHA-256 of the random token is stored, so a copy
// of the database or a backup never contains a usable credential.
var goOwned = []string{
	`CREATE TABLE IF NOT EXISTS user_sessions (
		token_hash TEXT NOT NULL PRIMARY KEY,
		user_id INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
		created_at INTEGER NOT NULL,
		expires_at INTEGER NOT NULL
	)`,
	`CREATE INDEX IF NOT EXISTS ix_user_sessions_user ON user_sessions (user_id)`,
	`CREATE INDEX IF NOT EXISTS ix_user_sessions_expires ON user_sessions (expires_at)`,
	// session_devices binds a session to the one browser it was issued to: a rolling device token (only its
	// SHA-256 is stored; the previous one stays valid for a grace period so parallel requests and a lost
	// response do not sign the user out). A session without a row here is not valid. ip, user_agent and last_seen (refreshed when the token rolls) feed the administrators' session list.
	`CREATE TABLE IF NOT EXISTS session_devices (
		token_hash TEXT NOT NULL PRIMARY KEY,
		device_hash TEXT NOT NULL,
		prev_hash TEXT NOT NULL DEFAULT '',
		rotated_at INTEGER NOT NULL,
		ip TEXT NOT NULL DEFAULT '',
		user_agent TEXT NOT NULL DEFAULT '',
		last_seen INTEGER NOT NULL DEFAULT 0
	)`,
	// passkeys are WebAuthn credentials (Face ID, fingerprint, Windows Hello, security keys) a user registered.
	// public_key is PKIX DER; credential_id is base64url.
	`CREATE TABLE IF NOT EXISTS passkeys (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		user_id INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
		credential_id TEXT NOT NULL UNIQUE,
		public_key BLOB NOT NULL,
		sign_count INTEGER NOT NULL DEFAULT 0,
		name TEXT NOT NULL,
		created_at INTEGER NOT NULL,
		last_used_at INTEGER NOT NULL DEFAULT 0
	)`,
	`CREATE INDEX IF NOT EXISTS ix_passkeys_user ON passkeys (user_id)`,
	// Transport orders (module transport). One order per deceased: an optional delivery part (car, time,
	// destination) and an optional carriers part (men, time, departure place, cemetery number), at least one.
	// The submitting employee is stored as id plus a name snapshot so the signature survives renames.
	`CREATE TABLE IF NOT EXISTS transport_orders (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		organisation_id INTEGER NOT NULL REFERENCES organisations (id),
		service_date TEXT NOT NULL,
		deceased TEXT NOT NULL,
		notes TEXT NOT NULL DEFAULT '',
		has_delivery INTEGER NOT NULL DEFAULT 0,
		delivery_car TEXT NOT NULL DEFAULT '',
		delivery_from TEXT NOT NULL DEFAULT '',
		delivery_time TEXT NOT NULL DEFAULT '',
		destination TEXT NOT NULL DEFAULT '',
		has_carriers INTEGER NOT NULL DEFAULT 0,
		carriers_car TEXT NOT NULL DEFAULT '',
		carriers_from TEXT NOT NULL DEFAULT '',
		carriers_count INTEGER NOT NULL DEFAULT 0,
		carriers_time TEXT NOT NULL DEFAULT '',
		cemetery_number TEXT NOT NULL DEFAULT '',
		is_military INTEGER NOT NULL DEFAULT 0,
		status TEXT NOT NULL,
		reply_note TEXT NOT NULL DEFAULT '',
		created_by_id INTEGER,
		created_by_name TEXT NOT NULL DEFAULT '',
		created_at INTEGER NOT NULL,
		updated_at INTEGER NOT NULL
	)`,
	`CREATE INDEX IF NOT EXISTS ix_transport_orders_date ON transport_orders (service_date)`,
	`CREATE INDEX IF NOT EXISTS ix_transport_orders_org ON transport_orders (organisation_id, service_date)`,
	`CREATE TABLE IF NOT EXISTS transport_order_stops (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		order_id INTEGER NOT NULL REFERENCES transport_orders (id) ON DELETE CASCADE,
		part TEXT NOT NULL,
		position INTEGER NOT NULL,
		place TEXT NOT NULL
	)`,
	`CREATE INDEX IF NOT EXISTS ix_transport_order_stops_order ON transport_order_stops (order_id)`,
	`CREATE TABLE IF NOT EXISTS transport_order_events (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		order_id INTEGER NOT NULL REFERENCES transport_orders (id) ON DELETE CASCADE,
		ts INTEGER NOT NULL,
		user_id INTEGER,
		user_name TEXT NOT NULL DEFAULT '',
		kind TEXT NOT NULL,
		status TEXT NOT NULL DEFAULT '',
		note TEXT NOT NULL DEFAULT ''
	)`,
	`CREATE INDEX IF NOT EXISTS ix_transport_order_events_order ON transport_order_events (order_id)`,
	// Transport v2 (module transport): the fleet, product requests from the desks, goods runs and the cargo that
	// ties a requested item to the order or run stop that carries it. All Go-owned; no base table is rebuilt
	// (the order's car ids are additive columns, see goOwnedColumns).
	`CREATE TABLE IF NOT EXISTS transport_cars (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		plate TEXT NOT NULL UNIQUE,
		nonstandard INTEGER NOT NULL DEFAULT 0,
		label TEXT NOT NULL DEFAULT '',
		active INTEGER NOT NULL DEFAULT 1,
		created_at INTEGER NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS product_requests (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		organisation_id INTEGER NOT NULL REFERENCES organisations (id),
		need_date TEXT NOT NULL,
		deceased TEXT NOT NULL DEFAULT '',
		notes TEXT NOT NULL DEFAULT '',
		status TEXT NOT NULL,
		reply_note TEXT NOT NULL DEFAULT '',
		car_id INTEGER NULL,
		car_plate TEXT NOT NULL DEFAULT '',
		created_by_id INTEGER,
		created_by_name TEXT NOT NULL DEFAULT '',
		created_at INTEGER NOT NULL,
		updated_at INTEGER NOT NULL
	)`,
	`CREATE INDEX IF NOT EXISTS ix_product_requests_org ON product_requests (organisation_id, need_date)`,
	`CREATE INDEX IF NOT EXISTS ix_product_requests_date ON product_requests (need_date)`,
	`CREATE TABLE IF NOT EXISTS product_request_items (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		request_id INTEGER NOT NULL REFERENCES product_requests (id) ON DELETE CASCADE,
		product_id INTEGER NOT NULL,
		product_name TEXT NOT NULL,
		quantity INTEGER NOT NULL CHECK (quantity > 0),
		unit_price_cents INTEGER NULL
	)`,
	`CREATE INDEX IF NOT EXISTS ix_product_request_items_request ON product_request_items (request_id)`,
	`CREATE TABLE IF NOT EXISTS transport_runs (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		service_date TEXT NOT NULL,
		car_id INTEGER NOT NULL,
		car_plate TEXT NOT NULL,
		time TEXT NOT NULL,
		departure TEXT NOT NULL DEFAULT '',
		notes TEXT NOT NULL DEFAULT '',
		status TEXT NOT NULL,
		created_by_id INTEGER,
		created_by_name TEXT NOT NULL DEFAULT '',
		created_at INTEGER NOT NULL,
		updated_at INTEGER NOT NULL
	)`,
	`CREATE INDEX IF NOT EXISTS ix_transport_runs_date ON transport_runs (service_date)`,
	`CREATE TABLE IF NOT EXISTS transport_run_stops (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		run_id INTEGER NOT NULL REFERENCES transport_runs (id) ON DELETE CASCADE,
		position INTEGER NOT NULL,
		organisation_id INTEGER NOT NULL,
		place TEXT NOT NULL
	)`,
	`CREATE INDEX IF NOT EXISTS ix_transport_run_stops_run ON transport_run_stops (run_id)`,
	`CREATE TABLE IF NOT EXISTS transport_cargo (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		item_id INTEGER NOT NULL REFERENCES product_request_items (id) ON DELETE CASCADE,
		quantity INTEGER NOT NULL,
		order_id INTEGER NULL REFERENCES transport_orders (id) ON DELETE CASCADE,
		run_stop_id INTEGER NULL REFERENCES transport_run_stops (id) ON DELETE CASCADE,
		CHECK ((order_id IS NULL) != (run_stop_id IS NULL))
	)`,
	`CREATE INDEX IF NOT EXISTS ix_transport_cargo_item ON transport_cargo (item_id)`,
	`CREATE INDEX IF NOT EXISTS ix_transport_cargo_order ON transport_cargo (order_id)`,
	`CREATE INDEX IF NOT EXISTS ix_transport_cargo_stop ON transport_cargo (run_stop_id)`,
	// Transport v3 (module transport): the places a ritual or a carrying-out ends at — mourning houses, morgues,
	// cemeteries — kept by the dispatcher. name_key (lower case, spaces collapsed) makes a name unique per kind.
	// Places are never deleted, only deactivated (orders keep a name snapshot and the id).
	`CREATE TABLE IF NOT EXISTS transport_places (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		kind TEXT NOT NULL CHECK (kind IN ('mourning_house', 'morgue', 'cemetery')),
		name TEXT NOT NULL,
		name_key TEXT NOT NULL,
		address TEXT NOT NULL DEFAULT '',
		note TEXT NOT NULL DEFAULT '',
		active INTEGER NOT NULL DEFAULT 1,
		created_at INTEGER NOT NULL,
		updated_at INTEGER NOT NULL,
		UNIQUE (kind, name_key)
	)`,
	// Daily reports: one row per store report (month) and day (YYYY-MM-DD). report_items stays the month's aggregate
	// (the sum of its days, rebuilt in the same transaction as every day save), so the summary, the Excel export and
	// the dashboard read the month directly. Each day is submitted (signed by the employee) and locked or unlocked (by
	// a reviewer) on its own; the reports row's status is derived: submitted when every day is.
	`CREATE TABLE IF NOT EXISTS report_days (
		report_id INTEGER NOT NULL REFERENCES reports (id) ON DELETE CASCADE,
		day TEXT NOT NULL,
		status TEXT NOT NULL DEFAULT 'draft',
		submitted_by_id INTEGER,
		submitted_by_name TEXT NOT NULL DEFAULT '',
		submitted_at INTEGER NOT NULL DEFAULT 0,
		locked_by_id INTEGER,
		locked_by_name TEXT NOT NULL DEFAULT '',
		locked_at INTEGER NOT NULL DEFAULT 0,
		PRIMARY KEY (report_id, day)
	)`,
	// The quantities of one day of a report, like report_items (rows with both quantities 0 are not stored).
	`CREATE TABLE IF NOT EXISTS report_day_items (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		report_id INTEGER NOT NULL,
		day TEXT NOT NULL,
		product_id INTEGER NOT NULL REFERENCES products (id),
		unit_price_cents INTEGER NOT NULL,
		quantity INTEGER NOT NULL,
		quantity_calc INTEGER NOT NULL DEFAULT 0,
		FOREIGN KEY (report_id, day) REFERENCES report_days (report_id, day) ON DELETE CASCADE
	)`,
	`CREATE INDEX IF NOT EXISTS ix_report_day_items_day ON report_day_items (report_id, day)`,
	// The days the midnight close has processed (one row per date), so a restart or a long downtime neither
	// closes a day twice nor skips one.
	`CREATE TABLE IF NOT EXISTS report_day_close (
		day TEXT NOT NULL PRIMARY KEY,
		closed_at INTEGER NOT NULL
	)`,
	// In-app notifications (the bell): one row per recipient. read_at is 0 while unread. dedupe_key makes a
	// reminder idempotent per user (a restart or a second evaluation inserts nothing); it is '' for events.
	// Rows change on every read and are pruned, so backups do not count them as a data change.
	`CREATE TABLE IF NOT EXISTS notifications (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		user_id INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
		kind TEXT NOT NULL,
		title TEXT NOT NULL,
		body TEXT NOT NULL DEFAULT '',
		link TEXT NOT NULL DEFAULT '',
		dedupe_key TEXT NOT NULL DEFAULT '',
		created_at INTEGER NOT NULL,
		read_at INTEGER NOT NULL DEFAULT 0,
		pushed_at INTEGER NOT NULL DEFAULT 0
	)`,
	`CREATE INDEX IF NOT EXISTS ix_notifications_user ON notifications (user_id, id)`,
	// Web Push subscriptions: one row per browser. The endpoint identifies the browser; whoever signs in on it owns
	// it (a shared device is reassigned, and signing out deletes it). Every forced sign-out (a password reset or
	// change, an administrator ending one or all of the user's sessions, a replayed session token) deletes all the
	// user's rows; browsers still signed in send theirs again on their next load. p256dh and auth are the browser's public key
	// and secret for message encryption, not credentials of this server.
	`CREATE TABLE IF NOT EXISTS push_subscriptions (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		user_id INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
		endpoint TEXT NOT NULL UNIQUE,
		p256dh TEXT NOT NULL,
		auth TEXT NOT NULL,
		created_at INTEGER NOT NULL
	)`,
	`CREATE INDEX IF NOT EXISTS ix_push_subscriptions_user ON push_subscriptions (user_id)`,
	// One row per (notification, device) still to be pushed. A pass turns a new notification into these rows, then
	// sends what is due and deletes a row once it is delivered, expired or dropped; next_at is the retry time (and, while
	// a send is under way, a short lease so overlapping passes never pick the same row). Volatile like notifications:
	// a change here is no reason for a backup copy.
	`CREATE TABLE IF NOT EXISTS push_deliveries (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		notification_id INTEGER NOT NULL REFERENCES notifications (id) ON DELETE CASCADE,
		subscription_id INTEGER NOT NULL REFERENCES push_subscriptions (id) ON DELETE CASCADE,
		attempts INTEGER NOT NULL DEFAULT 0,
		next_at INTEGER NOT NULL,
		expires_at INTEGER NOT NULL,
		UNIQUE (notification_id, subscription_id)
	)`,
	`CREATE INDEX IF NOT EXISTS ix_push_deliveries_next ON push_deliveries (next_at)`,
	`CREATE UNIQUE INDEX IF NOT EXISTS ux_notifications_dedupe ON notifications (user_id, dedupe_key) WHERE dedupe_key != ''`,
	// Order desk: a draft order's 20-minute reservation of a place or a car («Забронювати на 20 хв»). One row per
	// resource; ref names the client order ("orders:<id>"). A row counts as busy only while until (unix) is in the
	// future; expired rows are deleted at day close. start_at/end_at are wall-clock "YYYY-MM-DD HH:MM" like the orders.
	`CREATE TABLE IF NOT EXISTS transport_holds (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		ref TEXT NOT NULL,
		organisation_id INTEGER NOT NULL,
		user_name TEXT NOT NULL DEFAULT '',
		service_date TEXT NOT NULL,
		part TEXT NOT NULL,
		car TEXT NOT NULL DEFAULT '',
		car_text TEXT NOT NULL DEFAULT '',
		car_id INTEGER NOT NULL DEFAULT 0,
		place_id INTEGER NOT NULL DEFAULT 0,
		place_name TEXT NOT NULL DEFAULT '',
		place_kind TEXT NOT NULL DEFAULT '',
		start_at TEXT NOT NULL,
		end_at TEXT NOT NULL,
		until INTEGER NOT NULL
	)`,
	`CREATE INDEX IF NOT EXISTS ix_transport_holds_date ON transport_holds (service_date)`,
	`CREATE INDEX IF NOT EXISTS ix_transport_holds_ref ON transport_holds (ref)`,
	// Order desk (internal/orders): the client's order. status draft | placed | cancelled. booking is the desk's
	// choice of ritual place and cars as JSON (after «Готово» the transport booking is the truth). revision grows with every
	// save (a save based on an older one is refused). hold_until mirrors the last 20-minute hold (0 = none).
	`CREATE TABLE IF NOT EXISTS orders (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		organisation_id INTEGER NOT NULL REFERENCES organisations (id),
		status TEXT NOT NULL,
		service_date TEXT NOT NULL,
		deceased TEXT NOT NULL DEFAULT '',
		notes TEXT NOT NULL DEFAULT '',
		military INTEGER NOT NULL DEFAULT 0,
		booking TEXT NOT NULL DEFAULT '{}',
		hold_until INTEGER NOT NULL DEFAULT 0,
		revision INTEGER NOT NULL DEFAULT 0,
		created_by_id INTEGER,
		created_by_name TEXT NOT NULL DEFAULT '',
		updated_by_name TEXT NOT NULL DEFAULT '',
		created_at INTEGER NOT NULL,
		updated_at INTEGER NOT NULL,
		placed_at INTEGER NOT NULL DEFAULT 0
	)`,
	`CREATE INDEX IF NOT EXISTS ix_orders_org ON orders (organisation_id, status, service_date)`,
	// The same days over every division (orders.view_all, the rituals scheme).
	`CREATE INDEX IF NOT EXISTS ix_orders_date ON orders (service_date, status)`,
	// A goods or services line: name and unit price are snapshots taken from the catalogue when the line was chosen.
	// Goods lines carry the preparation tick (prepared_at 0 = not prepared) and an optional ready-by time.
	`CREATE TABLE IF NOT EXISTS order_items (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		order_id INTEGER NOT NULL REFERENCES orders (id) ON DELETE CASCADE,
		position INTEGER NOT NULL,
		kind TEXT NOT NULL,
		product_id INTEGER NOT NULL,
		name TEXT NOT NULL,
		unit_price_cents INTEGER NOT NULL,
		quantity INTEGER NOT NULL CHECK (quantity > 0),
		ready_by TEXT NOT NULL DEFAULT '',
		prepared_at INTEGER NOT NULL DEFAULT 0,
		prepared_by_name TEXT NOT NULL DEFAULT ''
	)`,
	`CREATE INDEX IF NOT EXISTS ix_order_items_order ON order_items (order_id)`,
	// The order's history: created, hold, hold_released, placed, correction (note = reason, lines = what changed),
	// cancelled, prepared, unprepared.
	`CREATE TABLE IF NOT EXISTS order_events (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		order_id INTEGER NOT NULL REFERENCES orders (id) ON DELETE CASCADE,
		at INTEGER NOT NULL,
		user_id INTEGER,
		user_name TEXT NOT NULL DEFAULT '',
		kind TEXT NOT NULL,
		note TEXT NOT NULL DEFAULT '',
		lines TEXT NOT NULL DEFAULT '[]'
	)`,
	`CREATE INDEX IF NOT EXISTS ix_order_events_order ON order_events (order_id)`,
	// Order desk settings. Private ritual providers whose name tags an order (the order keeps id and name); a retired one
	// is archived. Contract numbers of a division: prefix + next, given at «Готово» while auto = 1 (no row = off).
	`CREATE TABLE IF NOT EXISTS order_providers (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL,
		archived INTEGER NOT NULL DEFAULT 0
	)`,
	`CREATE TABLE IF NOT EXISTS order_numbering (
		organisation_id INTEGER PRIMARY KEY REFERENCES organisations (id) ON DELETE CASCADE,
		auto INTEGER NOT NULL DEFAULT 0,
		prefix TEXT NOT NULL DEFAULT '',
		next INTEGER NOT NULL DEFAULT 1
	)`,
}

// goOwnedColumns are columns added to tables after their first release. CREATE TABLE IF NOT EXISTS does
// not touch an existing table, so each one is added once with ALTER TABLE (a constant default keeps old rows valid).
var goOwnedColumns = []struct{ table, column, def string }{
	{"report_items", "price_mode", "INTEGER NOT NULL DEFAULT -1 CHECK(price_mode IN (-1,0,1))"},
	{"report_day_items", "price_mode", "INTEGER NOT NULL DEFAULT -1 CHECK(price_mode IN (-1,0,1))"},
	{"order_items", "price_mode", "INTEGER NOT NULL DEFAULT -1 CHECK(price_mode IN (-1,0,1))"},

	// Order desk: goods are prepared for an order, services are only listed. Every older product is goods.
	{"products", "kind", "TEXT NOT NULL DEFAULT 'goods'"},
	// A product without a fixed price («Доплата»): the desk types the amount on each order.
	{"products", "free_price", "INTEGER NOT NULL DEFAULT 0"},
	// A transport order made from a client order (orders): its ref ("orders:<id>"); '' for a desk's own order.
	{"transport_orders", "source_ref", "TEXT NOT NULL DEFAULT ''"},
	// The order desk's general fields (the owner's contract form), JSON.
	{"orders", "details", "TEXT NOT NULL DEFAULT '{}'"},
	{"transport_orders", "is_military", "INTEGER NOT NULL DEFAULT 0"},
	// The order desk's key of a new draft, chosen by the device that creates it ('' for older drafts): a retried
	// create returns the draft it already made.
	{"orders", "client_key", "TEXT NOT NULL DEFAULT ''"},
	// reserved: the hall and the slot are booked ahead, to the end of the service date (hold_until), not for 20 minutes.
	// short: placed, its hall or cars still to choose; the desk is reminded until they are, or until it says nothing is needed.
	{"orders", "reserved", "INTEGER NOT NULL DEFAULT 0"},
	{"orders", "short", "INTEGER NOT NULL DEFAULT 0"},
	// A role's start page: an internal app path ("/admin/reports"); '' = the automatic choice.
	{"roles", "home_page", "TEXT NOT NULL DEFAULT ''"},
	// pushed_at: 0 = not yet handed to the push dispatcher (a stale row is retired by the dispatcher, never sent).
	{"notifications", "pushed_at", "INTEGER NOT NULL DEFAULT 0"},
	// Push devices: session_hash ties a subscription to the session it was registered from ('' = from before: it keeps
	// receiving until a sign-out that is not tied to a live session); confirmed_at = a person confirmed that a test
	// arrived; muted = removed from the list (the browser re-registers on every load, only an explicit tap turns it on
	// again); fails counts failed sends since the last success.
	{"push_subscriptions", "session_hash", "TEXT NOT NULL DEFAULT ''"},
	{"push_subscriptions", "user_agent", "TEXT NOT NULL DEFAULT ''"},
	{"push_subscriptions", "synced_at", "INTEGER NOT NULL DEFAULT 0"},
	{"push_subscriptions", "confirmed_at", "INTEGER NOT NULL DEFAULT 0"},
	{"push_subscriptions", "last_ok_at", "INTEGER NOT NULL DEFAULT 0"},
	{"push_subscriptions", "fails", "INTEGER NOT NULL DEFAULT 0"},
	{"push_subscriptions", "last_error", "TEXT NOT NULL DEFAULT ''"},
	{"push_subscriptions", "muted", "INTEGER NOT NULL DEFAULT 0"},
	// Fleet links of an order's two parts (NULL = a free-text car, or none yet). The text columns stay the snapshot.
	{"transport_orders", "delivery_car_id", "INTEGER"},
	{"transport_orders", "carriers_car_id", "INTEGER"},
	// Daily reports closed at midnight: missed = 1 when the store had not submitted the day by then (kept after a
	// late submission, as the record of it); auto_locked_at = when the day was closed automatically (0 = never).
	{"report_days", "missed", "INTEGER NOT NULL DEFAULT 0"},
	{"report_days", "auto_locked_at", "INTEGER NOT NULL DEFAULT 0"},
	// Several employees of one store fill in the same day: revision grows with every change (a save sent with an older
	// revision is refused instead of overwriting a colleague), saved_by_name/saved_at name the last one who saved.
	{"report_days", "revision", "INTEGER NOT NULL DEFAULT 0"},
	{"report_days", "saved_by_name", "TEXT NOT NULL DEFAULT ''"},
	{"report_days", "saved_at", "INTEGER NOT NULL DEFAULT 0"},
	// Transport v3: the farewell ritual (a place and a start; its length only changes through a manual override),
	// the car trip length and the carriers' final point (a cemetery, or a morgue for cremation). Old rows get no
	// ritual, the default lengths and final_kind '' (they keep their cemetery_number text).
	{"transport_orders", "has_ritual", "INTEGER NOT NULL DEFAULT 0"},
	{"transport_orders", "ritual_place_id", "INTEGER"},
	{"transport_orders", "ritual_place", "TEXT NOT NULL DEFAULT ''"},
	{"transport_orders", "ritual_time", "TEXT NOT NULL DEFAULT ''"},
	{"transport_orders", "ritual_minutes", "INTEGER NOT NULL DEFAULT 60"},
	{"transport_orders", "trip_minutes", "INTEGER NOT NULL DEFAULT 120"},
	{"transport_orders", "final_kind", "TEXT NOT NULL DEFAULT ''"},
	{"transport_orders", "final_place_id", "INTEGER"},
	{"transport_orders", "final_place", "TEXT NOT NULL DEFAULT ''"},
}

// goOwnedColumnIndexes are indexes on goOwnedColumns: they are created after the columns exist.
var goOwnedColumnIndexes = []string{
	// The booking provider finds the transport orders of client orders by their ref.
	`CREATE INDEX IF NOT EXISTS ix_transport_orders_source ON transport_orders (source_ref)`,
	// The push dispatcher asks every few seconds; almost every row is already pushed.
	`CREATE INDEX IF NOT EXISTS ix_notifications_unpushed ON notifications (id) WHERE pushed_at = 0`,
	// The dashboard's counts of open orders and of cars taken by military ones.
	`CREATE INDEX IF NOT EXISTS ix_transport_orders_open ON transport_orders (service_date)
		WHERE status IN ('submitted', 'accepted', 'in_progress', 'bumped')`,
	`CREATE INDEX IF NOT EXISTS ix_transport_events_bumped ON transport_order_events (ts) WHERE kind = 'bumped'`,
}

// droppedIndexes are indexes of older databases that no query uses, or that repeat a UNIQUE constraint (owner's decision,
// 2026-12-23). Only indexes may be listed here: tables, columns and rows are never dropped.
var droppedIndexes = []string{"ix_audit_log_ts", "ix_audit_log_login", "ix_reports_store_id", "ix_product_prices_product_id", "ix_reports_status"}

func addColumn(tx *sql.Tx, c struct{ table, column, def string }) error {
	var n int
	if err := tx.QueryRow("SELECT COUNT(*) FROM pragma_table_info(?) WHERE name = ?", c.table, c.column).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	if _, err := tx.Exec("ALTER TABLE " + c.table + " ADD COLUMN " + c.column + " " + c.def); err != nil {
		return fmt.Errorf("add column %s.%s: %w", c.table, c.column, err)
	}
	return nil
}

// GoOwnedTables are the table names created from goOwned.
var GoOwnedTables = []string{"user_sessions", "session_devices", "passkeys", "transport_orders", "transport_order_stops", "transport_order_events", "notifications", "push_subscriptions", "push_deliveries",
	"transport_cars", "product_requests", "product_request_items", "transport_runs", "transport_run_stops", "transport_cargo", "report_days", "report_day_items", "report_day_close",
	"transport_places", "transport_holds", "orders", "order_items", "order_events", "order_providers", "order_numbering"}

type object struct {
	kind, name, table, sql string
}

// parseSchema reads the DDL blocks of schema/fresh.sql ("-- kind name (table t)" + SQL).
func parseSchema(text string) []object {
	var out []object
	lines := strings.Split(text, "\n")
	for i := 0; i < len(lines); i++ {
		l := lines[i]
		if !strings.HasPrefix(l, "-- table ") && !strings.HasPrefix(l, "-- index ") {
			continue
		}
		head := strings.TrimPrefix(l, "-- ")
		kind, rest, _ := strings.Cut(head, " ")
		name, tail, _ := strings.Cut(rest, " (table ")
		tbl := strings.TrimSuffix(tail, ")")
		var b []string
		for i++; i < len(lines) && strings.TrimSpace(lines[i]) != ""; i++ {
			b = append(b, lines[i])
		}
		out = append(out, object{kind, name, tbl, strings.TrimSuffix(strings.Join(b, "\n"), ";")})
	}
	return out
}

func existingTables(tx *sql.Tx) (map[string]bool, error) {
	rows, err := tx.Query("SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%'")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := map[string]bool{}
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		m[n] = true
	}
	return m, rows.Err()
}

// EnsureSchema brings the file to a usable state without ever rebuilding a table: missing base tables are created
// with their indexes, the later tables with IF NOT EXISTS, and later columns are added once.
func (s *Store) EnsureSchema() error {
	tx, err := s.W.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Pre-contract executables must also be fenced by the installer.
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS data_compat(id INTEGER PRIMARY KEY CHECK(id=1), min_read INTEGER NOT NULL,min_write INTEGER NOT NULL);
 INSERT OR IGNORE INTO data_compat VALUES(1,1,1);
 CREATE TABLE IF NOT EXISTS report_modes(product_id INTEGER NOT NULL REFERENCES products(id) ON DELETE CASCADE, cents INTEGER NOT NULL, mode INTEGER NOT NULL CHECK(mode IN (0,1)), PRIMARY KEY(product_id,cents))`); err != nil {
		return err
	}
	var read, write int
	if err := tx.QueryRow("SELECT min_read,min_write FROM data_compat WHERE id=1").Scan(&read, &write); err != nil {
		return err
	}
	if read != 1 || write != 1 {
		return fmt.Errorf("unsupported data contract read=%d write=%d", read, write)
	}
	tables, err := existingTables(tx)
	if err != nil {
		return err
	}
	objs := parseSchema(freshSQL)
	created := map[string]bool{}
	for _, o := range objs {
		if o.kind == "table" && !tables[o.name] {
			if _, err := tx.Exec(o.sql); err != nil {
				return fmt.Errorf("create table %s: %w", o.name, err)
			}
			created[o.name] = true
		}
	}
	for _, o := range objs {
		if o.kind == "index" && created[o.table] {
			if _, err := tx.Exec(o.sql); err != nil {
				return fmt.Errorf("create index %s: %w", o.name, err)
			}
		}
	}
	for _, ddl := range goOwned {
		if _, err := tx.Exec(ddl); err != nil {
			return fmt.Errorf("go-owned schema: %w", err)
		}
	}
	for _, c := range goOwnedColumns {
		if err := addColumn(tx, c); err != nil {
			return err
		}
	}
	for _, ddl := range goOwnedColumnIndexes {
		if _, err := tx.Exec(ddl); err != nil {
			return fmt.Errorf("go-owned column index: %w", err)
		}
	}
	for _, name := range droppedIndexes {
		if _, err := tx.Exec("DROP INDEX IF EXISTS " + name); err != nil {
			return fmt.Errorf("drop index %s: %w", name, err)
		}
	}
	// Only non-unit prices prove a legacy report line was fixed. Leave all ambiguous rows untouched.
	if _, err := tx.Exec(`UPDATE report_items SET price_mode=0 WHERE price_mode=-1 AND unit_price_cents<>100;
 UPDATE report_day_items SET price_mode=0 WHERE price_mode=-1 AND unit_price_cents<>100;
 INSERT OR IGNORE INTO report_modes SELECT id,price_cents,free_price FROM products`); err != nil {
		return err
	}
	return tx.Commit()
}
