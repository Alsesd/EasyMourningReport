package orders

import (
	"database/sql"
	"errors"
	"net/http"
	"sort"
	"strconv"

	"legkyi/internal/core"
)

func (a *api) setPrepared(w http.ResponseWriter, r *http.Request, c *core.Caller) error {
	pm := core.Query(r)
	id, itemID := pm.PathInt("oid"), pm.PathInt("iid")
	if err := pm.Err(); err != nil {
		return err
	}
	body, err := core.ReadBody(r)
	if err != nil {
		return err
	}
	prepared := body.Bool("prepared")
	if err := body.Err(); err != nil {
		return err
	}
	err = a.Write(r.Context(), func(tx *sql.Tx) error {
		o, err := loadOrder(r.Context(), tx, id)
		if errors.Is(err, errNotFound) || (err == nil && (c.Org == nil || c.Org.ID != o.OrgID)) {
			return err404
		}
		if err != nil {
			return err
		}
		if o.Status != Placed {
			return core.HTTPError{Status: 409, Detail: "Готувати можна лише оформлене замовлення."}
		}
		var it *Item
		for i := range o.Items {
			if o.Items[i].ID == itemID {
				it = &o.Items[i]
			}
		}
		if it == nil || it.Kind == core.ProductService {
			return core.HTTPError{Status: 404, Detail: "Такого товару в замовленні немає."}
		}
		if (it.PreparedAt != 0) == prepared {
			return nil
		}
		now := a.Now()
		at, by, kind, line := now.Unix(), c.DisplayName(), "prepared", "Підготовлено: "
		if !prepared {
			at, by, kind, line = 0, "", "unprepared", "Знято позначку: "
		}
		if _, err := tx.ExecContext(r.Context(), "UPDATE order_items SET prepared_at = ?, prepared_by_name = ? WHERE id = ?", at, by, itemID); err != nil {
			return err
		}
		return addEvent(r.Context(), tx, id, now, c, kind, "", []string{line + it.Name + " ×" + strconv.FormatInt(it.Quantity, 10)})
	})
	if err != nil {
		return err
	}
	return a.one(r.Context(), w, http.StatusOK, id, c, nil)
}

func (a *api) preparation(w http.ResponseWriter, r *http.Request, c *core.Caller) error {
	pm := core.Query(r)
	from, to, err := a.rangeOf(pm)
	if err != nil {
		return err
	}
	onlyUnready := pm.String("unready") == "1"
	list, err := a.scoped(r, c, from, to, Placed)
	if err != nil {
		return err
	}
	all, err := a.dtos(r.Context(), list, c)
	if err != nil {
		return err
	}
	out := []orderDTO{}
	for _, d := range all {
		if d.GoodsCount == 0 || (onlyUnready && d.PreparedCount == d.GoodsCount) {
			continue
		}
		out = append(out, d)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].ServiceDate != out[j].ServiceDate {
			return out[i].ServiceDate < out[j].ServiceDate
		}
		return out[i].FirstTime < out[j].FirstTime
	})
	core.WriteJSON(w, http.StatusOK, map[string]any{"from": from, "to": to, "items": out})
	return nil
}
