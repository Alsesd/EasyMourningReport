package transport

import (
	"context"
	"database/sql"
	"time"

	"legkyi/internal/core"
)

// Holds: a draft client order's 20-minute reservation of a place or a car (orders beta, «Забронювати на 20 хв»).
// A hold is busy for everybody else until it expires; it never blocks its own order (ref).

const holdLayout = "2006-01-02 15:04"

type holdRow struct {
	Booking
	Ref      string
	OrgID    int64
	UserName string
	Until    time.Time
}

// liveHolds reads the unexpired holds on the given service dates, leaving out excludeRef's own.
func liveHolds(ctx context.Context, q core.Querier, days []any, excludeRef string, now time.Time) ([]holdRow, error) {
	rows, err := q.QueryContext(ctx, `SELECT ref, organisation_id, user_name, part, car, car_text, car_id, place_id, place_name, place_kind,
		start_at, end_at, until FROM transport_holds WHERE service_date IN (?, ?, ?) AND until > ? AND ref != ? ORDER BY id`,
		append(append([]any{}, days...), now.Unix(), excludeRef)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []holdRow
	for rows.Next() {
		var h holdRow
		var start, end string
		var until int64
		if err := rows.Scan(&h.Ref, &h.OrgID, &h.UserName, &h.Part, &h.Car, &h.CarText, &h.CarID, &h.PlaceID, &h.Place, &h.Kind,
			&start, &end, &until); err != nil {
			return nil, err
		}
		s, err1 := time.Parse(holdLayout, start)
		e, err2 := time.Parse(holdLayout, end)
		if err1 != nil || err2 != nil {
			continue
		}
		h.Start, h.End, h.Until = s, e, time.Unix(until, 0)
		out = append(out, h)
	}
	return out, rows.Err()
}

// writeHolds replaces ref's holds with the given blocks, held until until.
func writeHolds(ctx context.Context, tx *sql.Tx, ref string, orgID int64, userName, date string, blocks []Booking, until time.Time) error {
	if err := releaseHolds(ctx, tx, ref); err != nil {
		return err
	}
	for _, b := range blocks {
		if _, err := tx.ExecContext(ctx, `INSERT INTO transport_holds (ref, organisation_id, user_name, service_date, part, car, car_text,
			car_id, place_id, place_name, place_kind, start_at, end_at, until) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			ref, orgID, userName, date, b.Part, b.Car, b.CarText, b.CarID, b.PlaceID, b.Place, b.Kind,
			b.Start.Format(holdLayout), b.End.Format(holdLayout), until.Unix()); err != nil {
			return err
		}
	}
	return nil
}

// releaseHolds drops ref's holds (none is fine).
func releaseHolds(ctx context.Context, tx *sql.Tx, ref string) error {
	_, err := tx.ExecContext(ctx, "DELETE FROM transport_holds WHERE ref = ?", ref)
	return err
}

// purgeHolds deletes expired holds (they are already ignored; this only keeps the table small).
func purgeHolds(ctx context.Context, tx *sql.Tx, now time.Time) error {
	_, err := tx.ExecContext(ctx, "DELETE FROM transport_holds WHERE until <= ?", now.Unix())
	return err
}

// closeDay runs after midnight: expired holds of draft client orders are deleted.
func closeDay(ctx context.Context, tx *sql.Tx, now time.Time, _ core.Notifier) error {
	return purgeHolds(ctx, tx, now)
}

// holdsBetween reads the live holds with a service date in [from, to].
func holdsBetween(ctx context.Context, q core.Querier, from, to string, now time.Time) ([]holdRow, error) {
	var out []holdRow
	start, err := time.Parse("2006-01-02", from)
	if err != nil {
		return nil, err
	}
	for d := start; d.Format("2006-01-02") <= to; d = d.AddDate(0, 0, 3) {
		days := []any{d.Format("2006-01-02"), d.AddDate(0, 0, 1).Format("2006-01-02"), d.AddDate(0, 0, 2).Format("2006-01-02")}
		rows, err := liveHolds(ctx, q, days, "", now)
		if err != nil {
			return nil, err
		}
		out = append(out, rows...)
	}
	return out, nil
}
