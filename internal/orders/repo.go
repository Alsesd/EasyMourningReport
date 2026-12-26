package orders

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"legkyi/internal/core"
)

var errNotFound = errors.New("order not found")

const orderCols = `o.id, o.organisation_id, org.name, o.status, o.service_date, o.deceased, o.notes, o.military, o.booking, o.hold_until,
	o.revision, COALESCE(o.created_by_id, 0), o.created_by_name, o.updated_by_name, o.created_at, o.updated_at, o.placed_at, o.details, o.reserved, o.short`

type scanner interface{ Scan(dest ...any) error }

func scanOrder(r scanner) (Order, error) {
	var o Order
	var mil int
	var booking, details string
	err := r.Scan(&o.ID, &o.OrgID, &o.OrgName, &o.Status, &o.ServiceDate, &o.Deceased, &o.Notes, &mil, &booking, &o.HoldUntil,
		&o.Revision, &o.CreatedByID, &o.CreatedByName, &o.UpdatedByName, &o.CreatedAt, &o.UpdatedAt, &o.PlacedAt, &details, &o.Reserved, &o.Short)
	if err != nil {
		return o, err
	}
	o.Military = mil != 0
	_ = json.Unmarshal([]byte(booking), &o.Booking)
	if err := json.Unmarshal([]byte(details), &o.Details); err != nil {
		return o, err
	}
	if o.Details.Ribbons == nil {
		o.Details.Ribbons = []string{}
	}
	return o, nil
}

// listOrders reads orders with their items. where starts with WHERE (on o.*).
func listOrders(ctx context.Context, q core.Querier, where string, args ...any) ([]Order, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+orderCols+` FROM orders o JOIN organisations org ON org.id = o.organisation_id `+where, args...)
	if err != nil {
		return nil, err
	}
	var out []Order
	idx := map[int64]int{}
	for rows.Next() {
		o, err := scanOrder(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		idx[o.ID] = len(out)
		out = append(out, o)
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(out) == 0 {
		return out, err
	}
	ids := make([]any, 0, len(out))
	for _, o := range out {
		ids = append(ids, o.ID)
	}
	irows, err := q.QueryContext(ctx, `SELECT order_id, price_mode,id, kind, product_id, name, unit_price_cents, quantity, ready_by, prepared_at, prepared_by_name
		FROM order_items WHERE order_id IN (`+core.Placeholders(len(ids))+`) ORDER BY order_id, position, id`, ids...)
	if err != nil {
		return nil, err
	}
	defer irows.Close()
	for irows.Next() {
		var oid int64
		var it Item
		if err := irows.Scan(&oid, &it.PriceMode, &it.ID, &it.Kind, &it.ProductID, &it.Name, &it.UnitPriceCents, &it.Quantity, &it.ReadyBy, &it.PreparedAt, &it.PreparedBy); err != nil {
			return nil, err
		}
		o := &out[idx[oid]]
		o.Items = append(o.Items, it)
	}
	return out, irows.Err()
}

func loadOrder(ctx context.Context, q core.Querier, id int64) (Order, error) {
	l, err := listOrders(ctx, q, "WHERE o.id = ?", id)
	if err != nil {
		return Order{}, err
	}
	if len(l) == 0 {
		return Order{}, errNotFound
	}
	return l[0], nil
}

// saveOrder writes the order's fields and lines (lines with an id are updated, new ones inserted, missing ones
// deleted), bumps the revision and returns it.
func saveOrder(ctx context.Context, tx *sql.Tx, o *Order, userName string, now time.Time) error {
	booking, _ := json.Marshal(o.Booking)
	var raw string
	if err := tx.QueryRowContext(ctx, "SELECT details FROM orders WHERE id=?", o.ID).Scan(&raw); err != nil {
		return err
	}
	details, err := mergeDetails(raw, o.Details)
	if err != nil {
		return err
	}
	o.Revision++
	if _, err := tx.ExecContext(ctx, `UPDATE orders SET service_date = ?, deceased = ?, notes = ?, military = ?, booking = ?, details = ?, revision = ?,
		updated_by_name = ?, updated_at = ? WHERE id = ?`, o.ServiceDate, o.Deceased, o.Notes, core.BoolInt(o.Military), string(booking), string(details), o.Revision,
		userName, now.Unix(), o.ID); err != nil {
		return err
	}
	keep := []any{o.ID}
	for i := range o.Items {
		it := &o.Items[i]
		if it.ID != 0 {
			if _, err := tx.ExecContext(ctx, `UPDATE order_items SET position = ?, price_mode=?, kind = ?, product_id = ?, name = ?, unit_price_cents = ?, quantity = ?,
				ready_by = ?, prepared_at = ?, prepared_by_name = ? WHERE id = ? AND order_id = ?`, i, it.PriceMode, it.Kind, it.ProductID, it.Name, it.UnitPriceCents,
				it.Quantity, it.ReadyBy, it.PreparedAt, it.PreparedBy, it.ID, o.ID); err != nil {
				return err
			}
		} else {
			res, err := tx.ExecContext(ctx, `INSERT INTO order_items (order_id, position,price_mode, kind, product_id, name, unit_price_cents, quantity, ready_by,
				prepared_at, prepared_by_name) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?,?)`, o.ID, i, it.PriceMode, it.Kind, it.ProductID, it.Name, it.UnitPriceCents,
				it.Quantity, it.ReadyBy, it.PreparedAt, it.PreparedBy)
			if err != nil {
				return err
			}
			it.ID, _ = res.LastInsertId()
		}
		keep = append(keep, it.ID)
	}
	q := `DELETE FROM order_items WHERE order_id = ?`
	if len(keep) > 1 {
		q += ` AND id NOT IN (` + core.Placeholders(len(keep)-1) + `)`
	}
	_, err = tx.ExecContext(ctx, q, keep...)
	return err
}

// Event is a line of the order's history.
type Event struct {
	At       int64    `json:"at"`
	UserName string   `json:"user_name"`
	Kind     string   `json:"kind"`
	Note     string   `json:"note"`
	Lines    []string `json:"lines"`
}

func addEvent(ctx context.Context, tx *sql.Tx, orderID int64, now time.Time, c *core.Caller, kind, note string, lines []string) error {
	if lines == nil {
		lines = []string{}
	}
	l, _ := json.Marshal(lines)
	_, err := tx.ExecContext(ctx, `INSERT INTO order_events (order_id, at, user_id, user_name, kind, note, lines) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		orderID, now.Unix(), c.ID, c.DisplayName(), kind, note, string(l))
	return err
}

func loadEvents(ctx context.Context, q core.Querier, orderID int64) ([]Event, error) {
	rows, err := q.QueryContext(ctx, `SELECT at, user_name, kind, note, lines FROM order_events WHERE order_id = ? ORDER BY id`, orderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Event{}
	for rows.Next() {
		var e Event
		var lines string
		if err := rows.Scan(&e.At, &e.UserName, &e.Kind, &e.Note, &lines); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(lines), &e.Lines)
		if e.Lines == nil {
			e.Lines = []string{}
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// Keep unknown top-level values byte-precise across edits, including large numbers and nulls.
func mergeDetails(raw string, d Details) ([]byte, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &fields); err != nil {
		return nil, err
	}
	if fields == nil {
		return nil, errors.New("invalid order details")
	}
	known, err := json.Marshal(d)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(known, &fields); err != nil {
		return nil, err
	}
	return json.Marshal(fields)
}
