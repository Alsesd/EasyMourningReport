package reports

import (
	"context"
	"net/http"

	"legkyi/internal/core"
)

func (a *api) listAdminReports(w http.ResponseWriter, r *http.Request, p *core.Caller) error {
	selected, err := a.parsePeriod(core.Query(r).String("period"))
	if err != nil {
		return err
	}
	ctx := r.Context()
	type rep struct {
		id     int64
		status string
		total  int64
		count  int
	}
	byStore := map[int64]rep{}
	rows, err := a.Read.QueryContext(ctx, `SELECT r.store_id, r.id, r.status, COALESCE(SUM(i.quantity * i.unit_price_cents), 0), COUNT(i.id)
		FROM reports r LEFT JOIN report_items i ON i.report_id = r.id WHERE r.period = ? GROUP BY r.id`, selected)
	if err != nil {
		return err
	}
	for rows.Next() {
		var sid int64
		var x rep
		if err := rows.Scan(&sid, &x.id, &x.status, &x.total, &x.count); err != nil {
			rows.Close()
			return err
		}
		byStore[sid] = x
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	dayCounts := map[int64][2]int{}
	drows, err := a.Read.QueryContext(ctx, `SELECT d.report_id, COUNT(*), COALESCE(SUM(`+submittedByStore+`), 0)
		FROM report_days d JOIN reports r ON r.id = d.report_id WHERE r.period = ? GROUP BY d.report_id`, selected)
	if err != nil {
		return err
	}
	for drows.Next() {
		var id int64
		var n, sub int
		if err := drows.Scan(&id, &n, &sub); err != nil {
			drows.Close()
			return err
		}
		dayCounts[id] = [2]int{n, sub}
	}
	drows.Close()
	if err := drows.Err(); err != nil {
		return err
	}
	orgs, err := a.Read.QueryContext(ctx, "SELECT id, name, archived FROM organisations ORDER BY name")
	if err != nil {
		return err
	}
	defer orgs.Close()
	out := []adminReportListItemDTO{}
	for orgs.Next() {
		var id int64
		var name string
		var arch int
		if err := orgs.Scan(&id, &name, &arch); err != nil {
			return err
		}
		x, has := byStore[id]
		if arch != 0 && !has {
			continue
		}
		d := adminReportListItemDTO{StoreID: id, StoreName: name, StoreArchived: arch != 0, Period: selected, Status: "none"}
		if has {
			rid := x.id
			d.ReportID, d.Status, d.TotalCents, d.ItemCount = &rid, x.status, x.total, x.count
			if c, ok := dayCounts[rid]; ok {
				d.DaysCount, d.DaysSubmitted = c[0], c[1]
			}
		}
		out = append(out, d)
	}
	if err := orgs.Err(); err != nil {
		return err
	}
	core.WriteJSON(w, http.StatusOK, out)
	return nil
}

func (a *api) adminReportHeader(ctx context.Context, q core.Querier, rep *Report) (adminReportDTO, []Item, error) {
	items, err := LoadItems(ctx, q, rep.ID)
	if err != nil {
		return adminReportDTO{}, nil, err
	}
	org, err := a.Organisation(ctx, q, rep.StoreID)
	if err != nil {
		return adminReportDTO{}, nil, err
	}
	enabled, err := CalculationEnabled(ctx, q, rep.StoreID)
	if err != nil {
		return adminReportDTO{}, nil, err
	}
	d := adminReportDTO{ReportID: rep.ID, StoreID: rep.StoreID, StoreName: "?", CalculationEnabled: enabled,
		Period: rep.Period, Status: rep.Status, TotalCents: ReportTotal(items), ItemCount: len(items)}
	if org != nil {
		d.StoreName, d.StoreArchived = org.Name, org.Archived
	}
	return d, items, nil
}

func reportOr404(ctx context.Context, q core.Querier, id int64) (*Report, error) {
	rep, err := GetReport(ctx, q, id)
	if err != nil {
		return nil, err
	}
	if rep == nil {
		return nil, core.HTTPError{Status: 404, Detail: "Звіт не знайдено."}
	}
	return rep, nil
}

func (a *api) readAdminReport(w http.ResponseWriter, r *http.Request, p *core.Caller) error {
	pm := core.Query(r)
	rid := pm.PathInt("rid")
	if err := pm.Err(); err != nil {
		return err
	}
	ctx := r.Context()
	rep, err := reportOr404(ctx, a.Read, rid)
	if err != nil {
		return err
	}
	head, items, err := a.adminReportHeader(ctx, a.Read, rep)
	if err != nil {
		return err
	}
	rows, inactive, total, err := BuildLines(ctx, a.Read, rep.Period, items, head.CalculationEnabled)
	if err != nil {
		return err
	}
	core.WriteJSON(w, http.StatusOK, adminReportDetailDTO{head, lineDTOs(rows), inactiveDTOs(inactive), total})
	return nil
}

func (a *api) readSummary(w http.ResponseWriter, r *http.Request, p *core.Caller) error {
	pm := core.Query(r)
	submittedOnly := pm.Bool("submitted_only", false)
	if err := pm.Err(); err != nil {
		return err
	}
	selected, day, err := a.summaryScope(pm.String("period"), pm.String("day"))
	if err != nil {
		return err
	}
	s, err := BuildSummaryFor(r.Context(), a.Read, selected, day, submittedOnly)
	if err != nil {
		return err
	}
	d := summaryDTO{Period: selected, Day: day, SubmittedOnly: submittedOnly, Stores: []summaryStoreDTO{}, Rows: []summaryRowDTO{},
		StoreTotalsCents: s.StoreTotals, GrandTotalCents: s.Grand}
	for _, st := range s.Stores {
		d.Stores = append(d.Stores, summaryStoreDTO{st.ID, st.Name, st.Archived, st.CalculationEnabled})
	}
	for _, row := range s.Rows {
		d.Rows = append(d.Rows, summaryRowDTO{row.Name, row.Note, row.Price, row.Label, row.Cells, row.CalculationCells, row.Qty, row.CalcQty, row.Sum, row.Unknown, row.Free})
	}
	core.WriteJSON(w, http.StatusOK, d)
	return nil
}
