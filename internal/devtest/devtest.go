// Package devtest is the dev build's test mode (dev branch only; deleted with the dev): a database of test data
// only, never a copy of the live one, where anyone can sign in as any user without a password.
//
// Test mode is on only when all three hold: the program is a dev build (config.Dev), it is started with
// LEGKYI_TEST_DATA=1, and its database was created empty in test mode (it carries the dev_test_data table, which no
// other code creates). A live database therefore never runs in test mode, whatever the environment says.
package devtest

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"legkyi/internal/core"
	"legkyi/internal/platform"
)

// Requested reports whether the process asks for test mode (dev build and LEGKYI_TEST_DATA=1).
func Requested(dev bool, getenv func(string) string) bool {
	return dev && strings.TrimSpace(getenv("LEGKYI_TEST_DATA")) == "1"
}

// IsTestDB reports whether the database was created in test mode.
func IsTestDB(ctx context.Context, q core.Querier) (bool, error) {
	var n int
	err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'dev_test_data'").Scan(&n)
	return n > 0, err
}

// Fresh reports whether the database has no users yet (the first run).
func Fresh(ctx context.Context, q core.Querier) (bool, error) {
	var any int
	err := q.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM users)").Scan(&any)
	return any == 0, err
}

// Getenv is the environment the first-run seed sees in test mode: the modules' demo data on.
func Getenv(getenv func(string) string) func(string) string {
	return func(k string) string {
		if k == "DEMO" {
			return "1"
		}
		return getenv(k)
	}
}

type role struct {
	name, scope string
	codes       []string
}

var roles = []role{
	{"Тест: стіл замовлень", "organisation", []string{"orders.create", "orders.view", "orders.prepare", "reports.submit", "transport.orders.create"}},
	{"Тест: склад", "organisation", []string{"orders.view", "orders.prepare"}},
	{"Тест: касир", "organisation", []string{"orders.view", "orders.prepare", "orders.payment", "transport.schedule.view"}},
	{"Тест: диспетчер", "platform", []string{"transport.orders.view_all", "transport.orders.manage", "transport.orders.override"}},
	{"Тест: керівник", "platform", []string{"reports.review", "management.dashboard.view", "orders.view_all", "transport.orders.view_all"}},
}

// SeedFixtures turns the first-run demo data into the test set (inside the first-run transaction, after the
// modules' demo seeds and start-up hooks): marks the database, gives everyone a simple test name, adds the test
// roles, users, goods and services. Orders are added later through the API (SeedOrders).
func SeedFixtures(ctx context.Context, tx *sql.Tx, now time.Time) error {
	if _, err := tx.ExecContext(ctx, `CREATE TABLE dev_test_data (key TEXT PRIMARY KEY, value TEXT NOT NULL)`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO dev_test_data (key, value) VALUES ('created', ?)`, now.Format("2006-01-02 15:04")); err != nil {
		return err
	}
	for _, s := range []struct{ q string }{
		{`UPDATE users SET login = 'test-admin', full_name = 'Тест Адміністратор' WHERE login = 'admin'`},
		{`UPDATE users SET login = 'test1', full_name = 'Тест Перший' WHERE login = 'store1'`},
		{`UPDATE users SET login = 'test2', full_name = 'Тест Другий' WHERE login = 'store2'`},
		{`UPDATE organisations SET name = 'Тест Підрозділ 1' WHERE name = 'Підрозділ 1'`},
		{`UPDATE organisations SET name = 'Тест Підрозділ 2' WHERE name = 'Підрозділ 2'`},
		{`UPDATE roles SET name = 'Тест: звіти підрозділу' WHERE "key" = 'store'`},
	} {
		if _, err := tx.ExecContext(ctx, s.q); err != nil {
			return err
		}
	}
	roleID := map[string]int64{}
	for _, r := range roles {
		res, err := tx.ExecContext(ctx, `INSERT INTO roles (name, scope) VALUES (?, ?)`, r.name, r.scope)
		if err != nil {
			return err
		}
		id, _ := res.LastInsertId()
		roleID[r.name] = id
		for _, c := range r.codes {
			if _, err := tx.ExecContext(ctx, "INSERT INTO role_permissions (role_id, permission) VALUES (?, ?)", id, c); err != nil {
				return err
			}
		}
	}
	org := func(name string) (*int64, error) {
		var id int64
		err := tx.QueryRowContext(ctx, "SELECT id FROM organisations WHERE name = ?", name).Scan(&id)
		return &id, err
	}
	org1, err := org("Тест Підрозділ 1")
	if err != nil {
		return err
	}
	for _, login := range []string{"test1", "test2"} {
		if _, err := tx.ExecContext(ctx, `INSERT INTO user_roles (user_id, role_id) SELECT id, ? FROM users WHERE login = ?`, roleID["Тест: стіл замовлень"], login); err != nil {
			return err
		}
	}
	extra := []struct {
		login, name, role string
		org               *int64
	}{
		{"test-sklad", "Тест Склад", "Тест: склад", org1},
		{"test-kasyr", "Тест Касир", "Тест: касир", org1},
		{"test-dispatcher", "Тест Диспетчер", "Тест: диспетчер", nil},
		{"test-boss", "Тест Керівник", "Тест: керівник", nil},
	}
	for _, u := range extra {
		hash, err := NoPasswordHash()
		if err != nil {
			return err
		}
		id, err := platform.CreateUser(tx, u.login, hash, u.org, now, roleID[u.role])
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE users SET full_name = ? WHERE id = ?", u.name, id); err != nil {
			return err
		}
	}
	// Nobody knows the demo passwords: test users sign in without one.
	rows, err := tx.QueryContext(ctx, "SELECT id FROM users WHERE login IN ('test-admin', 'test1', 'test2')")
	if err != nil {
		return err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	rows.Close()
	for _, id := range ids {
		hash, err := NoPasswordHash()
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE users SET password_hash = ? WHERE id = ?", hash, id); err != nil {
			return err
		}
	}
	// The reports demo brings groceries; the test set sells funeral goods only.
	if _, err := tx.ExecContext(ctx, `UPDATE products SET active = 0, archived = 1 WHERE name IN ('Яблука, кг', 'Хліб', 'Молоко, 1 л')`); err != nil {
		return err
	}
	return seedProducts(ctx, tx)
}

func seedProducts(ctx context.Context, tx *sql.Tx) error {
	list := []struct {
		name, kind string
		cents      int64
	}{
		{"Труна соснова", "goods", 850000},
		{"Труна дубова лакована", "goods", 2400000},
		{"Хрест дерев’яний", "goods", 180000},
		{"Вінок великий", "goods", 160000},
		{"Вінок малий", "goods", 90000},
		{"Стрічка траурна з написом", "goods", 25000},
		{"Покривало ритуальне", "goods", 60000},
		{"Табличка на хрест", "goods", 40000},
		{"Оформлення договору замовлення", "service", 3400},
		{"Копання могили", "service", 350000},
		{"Автокатафалк", "service", 365600},
		{"Доставка предметів ритуальної належності", "service", 55200},
		{"Перенесення труни з тілом, 4 особи", "service", 104600},
		{"Організація та проведення обряду", "service", 200000},
		{"Підготовка тіла", "service", 150000},
		{"Супровід оркестру", "service", 300000},
	}
	for _, p := range list {
		res, err := tx.ExecContext(ctx, "INSERT INTO products (name, price_cents, active, archived, kind) VALUES (?, ?, 1, 0, ?)", p.name, p.cents, p.kind)
		if err != nil {
			return fmt.Errorf("product %s: %w", p.name, err)
		}
		id, _ := res.LastInsertId()
		if _, err := tx.ExecContext(ctx, "INSERT INTO product_prices (product_id, period, price_cents) VALUES (?, '0000-00', ?)", id, p.cents); err != nil {
			return err
		}
	}
	return nil
}

// NoPasswordHash is the hash of a random password nobody knows (test users sign in without one).
func NoPasswordHash() (string, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return platform.HashPassword("Tt1-"+hex.EncodeToString(b), nil)
}
