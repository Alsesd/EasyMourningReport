package orders

import (
	"context"
	"database/sql"
	"time"
)

// DevRoleName is the role the module creates at start (the module exists only in the dev build), so the desk can be
// tried at once: create a user inside a division and give them this role. It belongs to no division, so it can be
// given to a user of any division. The orders routes need a division, so a platform account without one (the
// administrator) cannot take orders even with these codes.
const DevRoleName = "Стіл замовлень (dev)"

func ensureDevRole(ctx context.Context, tx *sql.Tx, _ time.Time) error {
	var n int
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM roles WHERE name = ? AND organisation_id IS NULL", DevRoleName).Scan(&n); err != nil || n > 0 {
		return err
	}
	res, err := tx.ExecContext(ctx, "INSERT INTO roles (name, scope, organisation_id) VALUES (?, 'organisation', NULL)", DevRoleName)
	if err != nil {
		return err
	}
	id, _ := res.LastInsertId()
	for _, code := range []string{Create, View, Prepare} {
		if _, err := tx.ExecContext(ctx, "INSERT INTO role_permissions (role_id, permission) VALUES (?, ?)", id, code); err != nil {
			return err
		}
	}
	return nil
}
