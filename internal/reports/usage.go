package reports

import (
	"context"

	"legkyi/internal/core"
)

// UsagePerOrganisation counts submitted and draft reports per store (organisation).
func UsagePerOrganisation(ctx context.Context, q core.Querier) (map[int64]int, error) {
	return core.CountsBy(ctx, q, "SELECT store_id, COUNT(id) FROM reports GROUP BY store_id")
}
