package platform

import (
	"context"
	"database/sql"
	"time"
)

// Notification is one in-app message for one user.
type Notification struct {
	ID                int64
	Kind, Title, Body string
	Link              string
	CreatedAt         int64
	Read              bool
}

// Notify writes one notification per user inside the caller's transaction, so a message exists exactly when the
// event that caused it was saved. A non-empty dedupe key makes it idempotent per user (INSERT OR IGNORE).
func Notify(tx *sql.Tx, now time.Time, userIDs []int64, kind, title, body, link, dedupe string) error {
	seen := map[int64]bool{}
	for _, id := range userIDs {
		if id == 0 || seen[id] {
			continue
		}
		seen[id] = true
		if _, err := tx.Exec(`INSERT OR IGNORE INTO notifications (user_id, kind, title, body, link, dedupe_key, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`, id, kind, title, body, link, dedupe, now.Unix()); err != nil {
			return err
		}
	}
	return nil
}

// Recipients lists the users who can sign in (see User.CanSignIn: active, and their organisation is not archived)
// and hold at least one of the permission codes (effective permissions, as they would have them when signed in).
// orgID > 0 limits it to that organisation's users; 0 means everyone, and the permission codes themselves keep
// platform staff and organisation staff apart. It runs inside write transactions, so the number of queries does
// not grow with the number of users.
func Recipients(ctx context.Context, q Querier, codesByScope func(scope string) map[string]bool, orgID int64, codes ...string) ([]int64, error) {
	roles, err := LoadRoles(ctx, q, "")
	if err != nil {
		return nil, err
	}
	grants := map[int64]bool{} // roles that give one of the codes
	for _, r := range roles {
		have := effectiveCodes(r, codesByScope)
		for _, c := range codes {
			if have[c] {
				grants[r.ID] = true
			}
		}
	}
	query, args := `SELECT u.id, ur.role_id FROM users u JOIN user_roles ur ON ur.user_id = u.id
		LEFT JOIN organisations o ON o.id = u.organisation_id
		WHERE u.active != 0 AND COALESCE(o.archived, 0) = 0`, []any{}
	if orgID > 0 {
		query, args = query+" AND u.organisation_id = ?", append(args, orgID)
	}
	rows, err := q.QueryContext(ctx, query+" ORDER BY u.id", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var uid, role int64
		if err := rows.Scan(&uid, &role); err != nil {
			return nil, err
		}
		if grants[role] && (len(out) == 0 || out[len(out)-1] != uid) { // a user's rows are together
			out = append(out, uid)
		}
	}
	return out, rows.Err()
}

// ListNotifications returns the user's newest notifications (newest first) and how many are unread in all.
func ListNotifications(ctx context.Context, q Querier, userID int64, limit int) ([]Notification, int, error) {
	var unread int
	if err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM notifications WHERE user_id = ? AND read_at = 0", userID).Scan(&unread); err != nil {
		return nil, 0, err
	}
	rows, err := q.QueryContext(ctx, `SELECT id, kind, title, body, link, created_at, read_at FROM notifications
		WHERE user_id = ? ORDER BY id DESC LIMIT ?`, userID, limit)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []Notification{}
	for rows.Next() {
		var n Notification
		var readAt int64
		if err := rows.Scan(&n.ID, &n.Kind, &n.Title, &n.Body, &n.Link, &n.CreatedAt, &readAt); err != nil {
			return nil, 0, err
		}
		n.Read = readAt != 0
		out = append(out, n)
	}
	return out, unread, rows.Err()
}

// MarkRead marks the user's own notification read (an id of someone else's changes nothing). id 0 marks all.
func MarkRead(tx *sql.Tx, userID, id int64, now time.Time) error {
	q, args := "UPDATE notifications SET read_at = ? WHERE user_id = ? AND read_at = 0", []any{now.Unix(), userID}
	if id != 0 {
		q, args = q+" AND id = ?", append(args, id)
	}
	_, err := tx.Exec(q, args...)
	return err
}

// PruneNotifications deletes read notifications older than readKeep and any older than allKeep.
func PruneNotifications(tx *sql.Tx, now time.Time, readKeep, allKeep time.Duration) error {
	_, err := tx.Exec("DELETE FROM notifications WHERE (read_at != 0 AND created_at < ?) OR created_at < ?",
		now.Add(-readKeep).Unix(), now.Add(-allKeep).Unix())
	return err
}
