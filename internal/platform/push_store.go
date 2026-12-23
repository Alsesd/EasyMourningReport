package platform

import (
	"context"
	"database/sql"
	"time"
)

// maxPushPerUser bounds how many browsers one account can register; the least recently synced go first.
const maxPushPerUser = 20

// PushDevice is one registered browser of a user (the endpoint and keys are not part of it).
type PushDevice struct {
	ID          int64
	SessionHash string
	UserAgent   string
	SyncedAt    int64
	ConfirmedAt int64
	LastOkAt    int64
	Fails       int
	Muted       bool
}

// State is what a person is told about the device: muted (removed), failing (the last sends did not arrive),
// unconfirmed (nobody has checked yet that a message arrives) or ok.
func (d PushDevice) State() string {
	switch {
	case d.Muted:
		return "muted"
	case d.Fails > 0:
		return "failing"
	case d.ConfirmedAt == 0:
		return "unconfirmed"
	}
	return "ok"
}

// PushSave is what the page tells about the browser it registers.
type PushSave struct {
	SessionHash string // hash of the session token it was registered from
	UserAgent   string
	Enable      bool   // clears muted: the person turned notifications on here
	Replaces    string // the caller's own previous endpoint of this browser (the push service rotated it)
}

// SavePushSubscription registers a browser for the user and returns its row id. The endpoint is unique: signing in
// on a device that another person used before moves its subscription to the new user (confirmation, mute and
// failures reset, pending deliveries deleted in the same transaction), so nobody receives someone else's messages.
func SavePushSubscription(tx *sql.Tx, userID int64, sub PushSubscription, meta PushSave, now time.Time) (int64, error) {
	var id, owner int64
	err := tx.QueryRow("SELECT id, user_id FROM push_subscriptions WHERE endpoint = ?", sub.Endpoint).Scan(&id, &owner)
	switch {
	case err == sql.ErrNoRows:
		res, err := tx.Exec(`INSERT INTO push_subscriptions (user_id, endpoint, p256dh, auth, created_at, session_hash, user_agent, synced_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, userID, sub.Endpoint, sub.P256dh, sub.Auth, now.Unix(), meta.SessionHash, meta.UserAgent, now.Unix())
		if err != nil {
			return 0, err
		}
		if id, err = res.LastInsertId(); err != nil {
			return 0, err
		}
	case err != nil:
		return 0, err
	case owner != userID:
		if _, err := tx.Exec("DELETE FROM push_deliveries WHERE subscription_id = ?", id); err != nil {
			return 0, err
		}
		if _, err := tx.Exec(`UPDATE push_subscriptions SET user_id = ?, p256dh = ?, auth = ?, created_at = ?, session_hash = ?,
			user_agent = ?, synced_at = ?, confirmed_at = 0, last_ok_at = 0, fails = 0, last_error = '', muted = 0 WHERE id = ?`,
			userID, sub.P256dh, sub.Auth, now.Unix(), meta.SessionHash, meta.UserAgent, now.Unix(), id); err != nil {
			return 0, err
		}
	default:
		if _, err := tx.Exec(`UPDATE push_subscriptions SET p256dh = ?, auth = ?, session_hash = ?, user_agent = ?, synced_at = ? WHERE id = ?`,
			sub.P256dh, sub.Auth, meta.SessionHash, meta.UserAgent, now.Unix(), id); err != nil {
			return 0, err
		}
	}
	if meta.Replaces != "" && meta.Replaces != sub.Endpoint {
		var oldID, confirmed int64
		var muted int
		err := tx.QueryRow("SELECT id, confirmed_at, muted FROM push_subscriptions WHERE endpoint = ? AND user_id = ?", meta.Replaces, userID).
			Scan(&oldID, &confirmed, &muted)
		if err != nil && err != sql.ErrNoRows {
			return 0, err
		}
		if err == nil {
			if _, err := tx.Exec("UPDATE push_subscriptions SET confirmed_at = MAX(confirmed_at, ?), muted = MAX(muted, ?) WHERE id = ?", confirmed, muted, id); err != nil {
				return 0, err
			}
			// What was waiting for the old endpoint now goes to the new one (a row that exists for both stays on the new).
			if _, err := tx.Exec("UPDATE OR IGNORE push_deliveries SET subscription_id = ? WHERE subscription_id = ?", id, oldID); err != nil {
				return 0, err
			}
			if _, err := tx.Exec("DELETE FROM push_subscriptions WHERE id = ?", oldID); err != nil {
				return 0, err
			}
		}
	}
	if meta.Enable {
		if _, err := tx.Exec("UPDATE push_subscriptions SET muted = 0 WHERE id = ?", id); err != nil {
			return 0, err
		}
	}
	_, err = tx.Exec(`DELETE FROM push_subscriptions WHERE user_id = ? AND id NOT IN
		(SELECT id FROM push_subscriptions WHERE user_id = ? ORDER BY id = ? DESC, synced_at DESC, id DESC LIMIT ?)`, userID, userID, id, maxPushPerUser)
	return id, err
}

// DeletePushSubscription removes the user's own subscription (someone else's endpoint changes nothing).
func DeletePushSubscription(tx *sql.Tx, userID int64, endpoint string) error {
	_, err := tx.Exec("DELETE FROM push_subscriptions WHERE user_id = ? AND endpoint = ?", userID, endpoint)
	return err
}

// DeleteUserPush deletes every subscription of the user (a forced sign-out of all their devices).
func DeleteUserPush(tx *sql.Tx, userID int64) error {
	_, err := tx.Exec("DELETE FROM push_subscriptions WHERE user_id = ?", userID)
	return err
}

// DeleteSessionPush deletes the subscriptions registered from one session (hash of its token).
func DeleteSessionPush(tx *sql.Tx, sessionHash string) error {
	_, err := tx.Exec("DELETE FROM push_subscriptions WHERE session_hash = ? AND session_hash != ''", sessionHash)
	return err
}

// DeleteUntiedPush deletes the user's subscriptions that belong to no live session: from before sessions were
// recorded, or from a session that has expired (a lost phone). The other signed-in devices keep theirs.
func DeleteUntiedPush(tx *sql.Tx, userID int64, now time.Time) error {
	_, err := tx.Exec(`DELETE FROM push_subscriptions WHERE user_id = ? AND (session_hash = '' OR session_hash NOT IN
		(SELECT token_hash FROM user_sessions WHERE user_id = ? AND expires_at > ?))`, userID, userID, now.Unix())
	return err
}

const pushDeviceCols = `id, session_hash, user_agent, synced_at, confirmed_at, last_ok_at, fails, muted`

func scanPushDevice(sc interface{ Scan(...any) error }) (PushDevice, error) {
	var d PushDevice
	var muted int
	err := sc.Scan(&d.ID, &d.SessionHash, &d.UserAgent, &d.SyncedAt, &d.ConfirmedAt, &d.LastOkAt, &d.Fails, &muted)
	d.Muted = muted != 0
	return d, err
}

// ListPushDevices are the user's devices that are not muted, oldest first.
func ListPushDevices(ctx context.Context, q Querier, userID int64) ([]PushDevice, error) {
	rows, err := q.QueryContext(ctx, "SELECT "+pushDeviceCols+" FROM push_subscriptions WHERE user_id = ? AND muted = 0 ORDER BY id", userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PushDevice{}
	for rows.Next() {
		d, err := scanPushDevice(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// GetPushDevice returns the user's own device (nil for another user's id or none).
func GetPushDevice(ctx context.Context, q Querier, userID, id int64) (*PushDevice, error) {
	d, err := scanPushDevice(q.QueryRowContext(ctx, "SELECT "+pushDeviceCols+" FROM push_subscriptions WHERE id = ? AND user_id = ?", id, userID))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &d, nil
}
