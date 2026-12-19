package reports

import (
	"context"
	"database/sql"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"legkyi/internal/core"
)

// Days off («Неробочі дні»): dates a reviewer marks as not worked, for one division or for all of them (store_id 0),
// e.g. while the program already runs but the stores have not started using it, or on a holiday. The midnight close
// does not mark such a day missed and sends no notice about it. Marking a day that was already closed also clears
// its missed marks, so the red marks and the «Не надіслано вчасно» list go away. Removing a day off only allows
// the marks for later closes; it does not bring cleared marks back.

const allStores int64 = 0

// maxDaysOff caps one request (a range of dates).
const maxDaysOff = 62

// isDayOff reports whether day is marked off for the store or for every store.
func isDayOff(ctx context.Context, q core.Querier, storeID int64, day string) (bool, error) {
	var n int
	err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM report_days_off WHERE day = ? AND store_id IN (0, ?)", day, storeID).Scan(&n)
	return n > 0, err
}

type dayOffDTO struct {
	StoreID   int64  `json:"store_id"`
	StoreName string `json:"store_name"`
	Day       string `json:"day"`
	Note      string `json:"note"`
	By        string `json:"by"`
	At        int64  `json:"at"`
}

func (a *api) listDaysOff(w http.ResponseWriter, r *http.Request, p *core.Caller) error {
	period, err := a.parsePeriod(core.Query(r).String("period"))
	if err != nil {
		return err
	}
	rows, err := a.Read.QueryContext(r.Context(), `SELECT d.store_id, COALESCE(o.name, ''), d.day, d.note, d.created_by_name, d.created_at
		FROM report_days_off d LEFT JOIN organisations o ON o.id = d.store_id
		WHERE d.day >= ? AND d.day <= ? ORDER BY d.day, d.store_id`, period+"-01", period+"-31")
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []dayOffDTO{}
	for rows.Next() {
		var d dayOffDTO
		if err := rows.Scan(&d.StoreID, &d.StoreName, &d.Day, &d.Note, &d.By, &d.At); err != nil {
			return err
		}
		if d.StoreID == allStores {
			d.StoreName = "Усі підрозділи"
		}
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	core.WriteJSON(w, http.StatusOK, out)
	return nil
}

func parseDay(s string) (time.Time, bool) {
	if len(s) != 10 {
		return time.Time{}, false
	}
	t, err := time.Parse("2006-01-02", s)
	return t, err == nil
}

func (a *api) addDaysOff(w http.ResponseWriter, r *http.Request, p *core.Caller) error {
	body, err := core.ReadBody(r)
	if err != nil {
		return err
	}
	fromS := body.String("from", 10, 10)
	toS := body.OptString("to", "", 10)
	store := body.OptInt("store_id")
	note := strings.TrimSpace(body.OptString("note", "", 300))
	if err := body.Err(); err != nil {
		return err
	}
	if toS == "" {
		toS = fromS
	}
	from, ok1 := parseDay(fromS)
	to, ok2 := parseDay(toS)
	if !ok1 || !ok2 {
		return core.FormError{Message: "Дата має мати вигляд 2026-10-31"}
	}
	if to.Before(from) {
		return core.FormError{Message: "Кінець періоду раніше за початок"}
	}
	if days := int(to.Sub(from).Hours()/24) + 1; days > maxDaysOff {
		return core.FormError{Message: "Не більше " + strconv.Itoa(maxDaysOff) + " днів за раз"}
	}
	if utf8.RuneCountInString(note) > 300 {
		return core.FormError{Message: "Примітка — не довше 300 символів"}
	}
	storeID := allStores
	if store != nil {
		storeID = *store
	}
	ip := a.ClientIP(r)
	var added, cleared int64
	err = a.Write(r.Context(), func(tx *sql.Tx) error {
		ctx := r.Context()
		storeName := "усі підрозділи"
		if storeID != allStores {
			if err := tx.QueryRowContext(ctx, "SELECT name FROM organisations WHERE id = ?", storeID).Scan(&storeName); err == sql.ErrNoRows {
				return core.HTTPError{Status: 404, Detail: "Підрозділ не знайдено."}
			} else if err != nil {
				return err
			}
		}
		now := a.Now().Unix()
		for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
			day := d.Format("2006-01-02")
			res, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO report_days_off (store_id, day, note, created_by_name, created_at)
				VALUES (?, ?, ?, ?, ?)`, storeID, day, note, p.DisplayName(), now)
			if err != nil {
				return err
			}
			n, _ := res.RowsAffected()
			added += n
			// Clear the marks of a day the close already flagged.
			q := "UPDATE report_days SET missed = 0, revision = revision + 1 WHERE day = ? AND missed != 0"
			args := []any{day}
			if storeID != allStores {
				q += " AND report_id IN (SELECT id FROM reports WHERE store_id = ?)"
				args = append(args, storeID)
			}
			res, err = tx.ExecContext(ctx, q, args...)
			if err != nil {
				return err
			}
			n, _ = res.RowsAffected()
			cleared += n
		}
		if added == 0 && cleared == 0 {
			return nil
		}
		period := formatDay(fromS)
		if toS != fromS {
			period += "–" + formatDay(toS)
		}
		return a.Audit(tx, ip, p, "позначено неробочі дні", core.JoinNames(storeName, period, note))
	})
	if err != nil {
		return err
	}
	core.WriteJSON(w, http.StatusOK, map[string]int64{"added": added, "cleared": cleared})
	return nil
}

func (a *api) removeDayOff(w http.ResponseWriter, r *http.Request, p *core.Caller) error {
	pm := core.Query(r)
	day := pm.String("day")
	store := pm.Int("store_id", 0, 0, 1<<53)
	if err := pm.Err(); err != nil {
		return err
	}
	if _, ok := parseDay(day); !ok {
		return core.FormError{Message: "Дата має мати вигляд 2026-10-31"}
	}
	ip := a.ClientIP(r)
	err := a.Write(r.Context(), func(tx *sql.Tx) error {
		ctx := r.Context()
		var name string
		err := tx.QueryRowContext(ctx, `SELECT CASE WHEN d.store_id = 0 THEN 'усі підрозділи' ELSE COALESCE(o.name, '') END
			FROM report_days_off d LEFT JOIN organisations o ON o.id = d.store_id WHERE d.store_id = ? AND d.day = ?`, store, day).Scan(&name)
		if err == sql.ErrNoRows {
			return core.HTTPError{Status: 404, Detail: "Такого неробочого дня немає."}
		} else if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM report_days_off WHERE store_id = ? AND day = ?", store, day); err != nil {
			return err
		}
		return a.Audit(tx, ip, p, "знято неробочий день", core.JoinNames(name, formatDay(day)))
	})
	if err != nil {
		return err
	}
	core.WriteJSON(w, http.StatusOK, map[string]string{"message": "Неробочий день знято."})
	return nil
}
