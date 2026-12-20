package reports

import (
	"context"
	"fmt"
	"time"

	"legkyi/internal/core"
)

// monthCounts reads the overview and dashboard figures from one snapshot.
// The denominator counts active divisions. Historical reports remain in the totals after archival.
func monthCounts(ctx context.Context, q core.Querier, period string) (stores, submitted, drafts int, err error) {
	err = q.QueryRowContext(ctx, `SELECT
		(SELECT COUNT(*) FROM organisations WHERE archived = 0),
		COUNT(*) FILTER (WHERE status = 'submitted'),
		COUNT(*) FILTER (WHERE status = 'draft')
		FROM reports WHERE period = ?`, period).Scan(&stores, &submitted, &drafts)
	return
}

// Overview adds the report figures to the administration overview.
func Overview(ctx context.Context, q core.Querier, can func(codes ...string) bool, period string, _ time.Time) ([]core.OverviewStat, error) {
	var stats []core.OverviewStat
	if can(Review) {
		stores, submitted, drafts, err := monthCounts(ctx, q, period)
		if err != nil {
			return nil, err
		}
		stats = append(stats, core.OverviewStat{Label: "Надіслано звітів за місяць", Value: fmt.Sprintf("%d / %d", submitted, stores),
			Hint: fmt.Sprintf("чернеток: %d", drafts)})
	}
	if can(CatalogManage) {
		var active, archived int
		err := q.QueryRowContext(ctx, `SELECT
			COUNT(*) FILTER (WHERE active = 1 AND archived = 0),
			COUNT(*) FILTER (WHERE archived = 1)
			FROM products`).Scan(&active, &archived)
		if err != nil {
			return nil, err
		}
		stats = append(stats, core.OverviewStat{Label: "Активних товарів", Value: fmt.Sprint(active),
			Hint: fmt.Sprintf("в архіві: %d", archived), Section: "products"})
	}
	return stats, nil
}
