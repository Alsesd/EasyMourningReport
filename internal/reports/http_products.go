package reports

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"legkyi/internal/core"
)

func (a *api) productDTO(p Product, used int, period string, history map[int64]History) productDTO {
	h := HistoryOf(history, p)
	d := productDTO{ID: p.ID, Name: p.Name, PriceCents: p.PriceCents, Active: p.Active, Archived: p.Archived, Kind: p.Kind, FreePrice: p.FreePrice,
		UsedCount: used, MonthPricesCents: MonthPriceTimeline(h, period), PriceHistory: []pricePointDTO{}}
	for _, pt := range h {
		d.PriceHistory = append(d.PriceHistory, pricePointDTO{pt.Period, pt.Cents})
	}
	return d
}

func (a *api) oneProductDTO(ctx context.Context, q core.Querier, id int64, withUsage bool) (productDTO, error) {
	p, err := LoadProduct(ctx, q, id)
	if err != nil || p == nil {
		return productDTO{}, err
	}
	history, err := LoadHistory(ctx, q)
	if err != nil {
		return productDTO{}, err
	}
	used := 0
	if withUsage {
		u, err := a.ProductUse(ctx, q)
		if err != nil {
			return productDTO{}, err
		}
		used = u[id]
	}
	return a.productDTO(*p, used, a.currentPeriod(), history), nil
}

func (a *api) listProducts(w http.ResponseWriter, r *http.Request, p *core.Caller) error {
	period, err := a.parsePeriod(core.Query(r).String("period"))
	if err != nil {
		return err
	}
	ctx := r.Context()
	used, err := a.ProductUse(ctx, a.Read)
	if err != nil {
		return err
	}
	history, err := LoadHistory(ctx, a.Read)
	if err != nil {
		return err
	}
	products, err := LoadProducts(ctx, a.Read, "")
	if err != nil {
		return err
	}
	out := make([]productDTO, 0, len(products))
	for _, pr := range products {
		out = append(out, a.productDTO(pr, used[pr.ID], period, history))
	}
	core.WriteJSON(w, http.StatusOK, out)
	return nil
}

func formErr(err error) error {
	if err == ErrBadPrice {
		return core.FormError{Message: err.Error()}
	}
	return err
}

func (a *api) createProduct(w http.ResponseWriter, r *http.Request, p *core.Caller) error {
	body, err := core.ReadBody(r)
	if err != nil {
		return err
	}
	rawName := body.String("name", 1, 100)
	free := body.OptBool("free_price", false)
	rawPrice := ""
	if !free { // a product without a fixed price needs none
		rawPrice = body.String("price", 1, 30)
	}
	kind := body.OptLiteral("kind", core.ProductGoods, core.ProductGoods, core.ProductService)
	if err := body.Err(); err != nil {
		return err
	}
	ip := a.ClientIP(r)
	var id int64
	err = a.Write(r.Context(), func(tx *sql.Tx) error {
		name, err := core.CleanName(rawName, "Назва")
		if err != nil {
			return err
		}
		cents, shown := FreeUnitCents, "вільна ціна"
		if !free {
			if cents, err = ToCents(rawPrice); err != nil {
				return formErr(err)
			}
			shown = FormatMoney(cents)
		}
		if id, err = insertProduct(r.Context(), tx, name, cents, kind); err != nil {
			return err
		}
		if free {
			if _, err := tx.ExecContext(r.Context(), "UPDATE products SET free_price = 1 WHERE id = ?", id); err != nil {
				return err
			}
		}
		if err := recordMode(r.Context(), tx, id, cents, free); err != nil {
			return err
		}
		return a.Audit(tx, ip, p, "додано товар", name+" · "+shown)
	})
	if err != nil {
		return err
	}
	d, err := a.oneProductDTO(r.Context(), a.Read, id, false)
	if err != nil {
		return err
	}
	core.WriteJSON(w, http.StatusCreated, d)
	return nil
}

// changePrice applies a price change for the current month inside the caller's transaction.
func (a *api) changePrice(ctx context.Context, tx *sql.Tx, pr *Product, cents int64, ip string, p *core.Caller) error {
	period := a.currentPeriod()
	all, err := LoadHistory(ctx, tx)
	if err != nil {
		return err
	}
	hist := HistoryOf(all, *pr)
	nh, prev, now, err := ApplyPriceChange(hist, period, cents)
	if err != nil {
		return err
	}
	if !slices.Equal(nh, hist) {
		if err := SaveHistory(ctx, tx, pr.ID, nh); err != nil {
			return err
		}
		latest, err := LatestPrice(nh)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE products SET price_cents = ? WHERE id = ?", latest, pr.ID); err != nil {
			return err
		}
		return a.Audit(tx, ip, p, "змінено ціну товару",
			pr.Name+" · "+FormatMoney(prev)+" → "+FormatMoney(now)+" з "+period)
	}
	return nil
}

func productOr404(ctx context.Context, q core.Querier, id int64, allowArchived bool) (*Product, error) {
	pr, err := LoadProduct(ctx, q, id)
	if err != nil {
		return nil, err
	}
	if pr == nil || (pr.Archived && !allowArchived) {
		return nil, core.HTTPError{Status: 404, Detail: "Товар не знайдено."}
	}
	return pr, nil
}

// priceText reads a price sent as a string ("26,00") or a number (26.5); anything else is empty.
func priceText(raw json.RawMessage) string {
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return t
	case float64:
		b, _ := json.Marshal(t)
		return string(b)
	}
	return ""
}

func (a *api) updateProductPrice(w http.ResponseWriter, r *http.Request, p *core.Caller) error {
	pm := core.Query(r)
	pid := pm.PathInt("pid")
	if err := pm.Err(); err != nil {
		return err
	}
	body, err := core.ReadBody(r)
	if err != nil {
		return err
	}
	ip := a.ClientIP(r)
	err = a.Write(r.Context(), func(tx *sql.Tx) error {
		pr, err := productOr404(r.Context(), tx, pid, false)
		if err != nil {
			return err
		}
		if pr.FreePrice {
			return core.HTTPError{Status: 409, Detail: "У цієї позиції вільна ціна: суму вносять у замовленні."}
		}
		raw := strings.TrimSpace(priceText(body.Raw("price")))
		if raw == "" {
			return core.HTTPError{Status: 400, Detail: "Вкажіть нову ціну."}
		}
		cents, err := ToCents(raw)
		if err != nil {
			return formErr(err)
		}
		if err := recordMode(r.Context(), tx, pr.ID, cents, false); err != nil {
			return err
		}
		return a.changePrice(r.Context(), tx, pr, cents, ip, p)
	})
	if err != nil {
		return err
	}
	d, err := a.oneProductDTO(r.Context(), a.Read, pid, true)
	if err != nil {
		return err
	}
	core.WriteJSON(w, http.StatusOK, d)
	return nil
}

func (a *api) updateProduct(w http.ResponseWriter, r *http.Request, p *core.Caller) error {
	pm := core.Query(r)
	pid := pm.PathInt("pid")
	if err := pm.Err(); err != nil {
		return err
	}
	body, err := core.ReadBody(r)
	if err != nil {
		return err
	}
	rawName := body.String("name", 1, 100)
	rawPrice := body.String("price", 1, 30)
	active := body.Bool("active")
	kind := body.OptLiteral("kind", "", core.ProductGoods, core.ProductService)
	hasFree, free := body.Has("free_price"), body.OptBool("free_price", false)
	if err := body.Err(); err != nil {
		return err
	}
	ip := a.ClientIP(r)
	err = a.Write(r.Context(), func(tx *sql.Tx) error {
		ctx := r.Context()
		pr, err := productOr404(ctx, tx, pid, false)
		if err != nil {
			return err
		}
		name, err := core.CleanName(rawName, "Назва")
		if err != nil {
			return err
		}
		free := free
		if !hasFree {
			free = pr.FreePrice
		}
		cents, err := ToCents(rawPrice)
		if err != nil {
			return formErr(err)
		}
		if free {
			cents = FreeUnitCents
		}
		if err := recordMode(ctx, tx, pid, cents, free); err != nil {
			return err
		}
		if err := a.changePrice(ctx, tx, pr, cents, ip, p); err != nil {
			return err
		}
		var changed []string
		if pr.Name != name {
			changed = append(changed, "назва «"+pr.Name+"» → «"+name+"»")
		}
		if pr.Active != active {
			if active {
				changed = append(changed, "увімкнено")
			} else {
				changed = append(changed, "вимкнено")
			}
		}
		if kind == "" {
			kind = pr.Kind
		}
		if pr.Kind != kind {
			changed = append(changed, "тип: "+kindLabel(pr.Kind)+" → "+kindLabel(kind))
		}
		if pr.FreePrice != free {
			if free {
				changed = append(changed, "вільна ціна")
			} else {
				changed = append(changed, "фіксована ціна")
			}
		}
		if _, err := tx.ExecContext(ctx, "UPDATE products SET name = ?, active = ?, kind = ?, free_price = ? WHERE id = ?", name, core.BoolInt(active), kind, core.BoolInt(free), pid); err != nil {
			return err
		}
		if len(changed) > 0 {
			return a.Audit(tx, ip, p, "змінено товар", name+" · "+strings.Join(changed, "; "))
		}
		return nil
	})
	if err != nil {
		return err
	}
	d, err := a.oneProductDTO(r.Context(), a.Read, pid, true)
	if err != nil {
		return err
	}
	core.WriteJSON(w, http.StatusOK, d)
	return nil
}

func (a *api) deleteProduct(w http.ResponseWriter, r *http.Request, p *core.Caller) error {
	pm := core.Query(r)
	pid := pm.PathInt("pid")
	if err := pm.Err(); err != nil {
		return err
	}
	ctx := r.Context()
	ip := a.ClientIP(r)
	if _, err := productOr404(ctx, a.Read, pid, true); err != nil {
		return err
	}
	usage, err := a.ProductUse(ctx, a.Read)
	if err != nil {
		return err
	}
	if usage[pid] == 0 { // snapshot before a permanent delete, outside the writer
		if err := a.Snapshot("before-delete"); err != nil {
			return err
		}
	}
	var out mutationDTO
	err = a.Write(ctx, func(tx *sql.Tx) error {
		pr, err := productOr404(ctx, tx, pid, true)
		if err != nil {
			return err
		}
		usage, err := a.ProductUse(ctx, tx)
		if err != nil {
			return err
		}
		if used := usage[pid]; used > 0 {
			if _, err := tx.ExecContext(ctx, "UPDATE products SET archived = 1, active = 0 WHERE id = ?", pid); err != nil {
				return err
			}
			if err := a.Audit(tx, ip, p, "архівовано товар", pr.Name+" · використань: "+strconv.Itoa(used)); err != nil {
				return err
			}
			out = mutationDTO{ID: pid, Archived: true, Message: "«" + pr.Name + "» переміщено в архів. Дані звітів збережено."}
			return nil
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM product_prices WHERE product_id = ?", pid); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM products WHERE id = ?", pid); err != nil {
			return err
		}
		if err := a.Audit(tx, ip, p, "видалено товар", pr.Name); err != nil {
			return err
		}
		out = mutationDTO{ID: pid, Deleted: true, Message: "Товар «" + pr.Name + "» остаточно видалено."}
		return nil
	})
	if err != nil {
		return err
	}
	core.WriteJSON(w, http.StatusOK, out)
	return nil
}

func (a *api) restoreProduct(w http.ResponseWriter, r *http.Request, p *core.Caller) error {
	pm := core.Query(r)
	pid := pm.PathInt("pid")
	if err := pm.Err(); err != nil {
		return err
	}
	ip := a.ClientIP(r)
	err := a.Write(r.Context(), func(tx *sql.Tx) error {
		pr, err := productOr404(r.Context(), tx, pid, true)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(r.Context(), "UPDATE products SET archived = 0, active = 1 WHERE id = ?", pid); err != nil {
			return err
		}
		return a.Audit(tx, ip, p, "відновлено товар", pr.Name)
	})
	if err != nil {
		return err
	}
	d, err := a.oneProductDTO(r.Context(), a.Read, pid, true)
	if err != nil {
		return err
	}
	core.WriteJSON(w, http.StatusOK, d)
	return nil
}

// kindLabel is a product kind as the users read it (the audit line of a change).
func kindLabel(kind string) string {
	if kind == core.ProductService {
		return "послуга"
	}
	return "товар"
}

// The day editor identifies a cell by product and price. Never reuse that pair for another unit.
func recordMode(ctx context.Context, tx *sql.Tx, id, cents int64, free bool) error {
	if _, err := tx.ExecContext(ctx, "INSERT OR IGNORE INTO report_modes VALUES(?,?,?)", id, cents, core.BoolInt(free)); err != nil {
		return err
	}
	var ambiguous bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM report_day_items WHERE product_id=? AND unit_price_cents=? AND price_mode=-1 UNION ALL SELECT 1 FROM report_items WHERE product_id=? AND unit_price_cents=? AND price_mode=-1)`, id, cents, id, cents).Scan(&ambiguous); err != nil {
		return err
	}
	if ambiguous {
		return core.HTTPError{Status: 409, Detail: "Спершу звірте одиниці історичних звітів."}
	}
	var stored bool
	if err := tx.QueryRowContext(ctx, "SELECT mode FROM report_modes WHERE product_id=? AND cents=?", id, cents).Scan(&stored); err != nil {
		return err
	}
	if stored != free {
		return core.HTTPError{Status: 409, Detail: "Для іншої одиниці створіть окремий товар."}
	}
	return nil
}
