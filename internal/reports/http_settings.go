package reports

import (
	"context"
	"database/sql"
	"net/http"
	"sort"
	"strings"

	"legkyi/internal/core"
)

func (a *api) settingsDTOs(ctx context.Context, q core.Querier, only *int64) ([]reportSettingsDTO, error) {
	enabled, err := CalculationEnabledIDs(ctx, q)
	if err != nil {
		return nil, err
	}
	counts, err := UsagePerOrganisation(ctx, q)
	if err != nil {
		return nil, err
	}
	rows, err := q.QueryContext(ctx, "SELECT id, name, archived FROM organisations")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []reportSettingsDTO{}
	for rows.Next() {
		var d reportSettingsDTO
		var arch int
		if err := rows.Scan(&d.OrganisationID, &d.OrganisationName, &arch); err != nil {
			return nil, err
		}
		if only != nil && d.OrganisationID != *only {
			continue
		}
		d.Archived, d.CalculationEnabled, d.ReportsCount = arch != 0, enabled[d.OrganisationID], counts[d.OrganisationID]
		out = append(out, d)
	}
	sort.SliceStable(out, func(i, j int) bool {
		return strings.ToLower(out[i].OrganisationName) < strings.ToLower(out[j].OrganisationName)
	})
	return out, rows.Err()
}

func (a *api) listReportSettings(w http.ResponseWriter, r *http.Request, p *core.Caller) error {
	l, err := a.settingsDTOs(r.Context(), a.Read, nil)
	if err != nil {
		return err
	}
	core.WriteJSON(w, http.StatusOK, l)
	return nil
}

func (a *api) updateReportSettings(w http.ResponseWriter, r *http.Request, p *core.Caller) error {
	pm := core.Query(r)
	oid := pm.PathInt("oid")
	if err := pm.Err(); err != nil {
		return err
	}
	body, err := core.ReadBody(r)
	if err != nil {
		return err
	}
	enable := body.Bool("calculation_enabled")
	if err := body.Err(); err != nil {
		return err
	}
	ip := a.ClientIP(r)
	err = a.Write(r.Context(), func(tx *sql.Tx) error {
		ctx := r.Context()
		org, err := a.orgOr404(ctx, tx, oid)
		if err != nil {
			return err
		}
		cur, err := CalculationEnabled(ctx, tx, oid)
		if err != nil {
			return err
		}
		if cur == enable {
			return nil
		}
		if err := SetCalculationEnabled(ctx, tx, oid, enable); err != nil {
			return err
		}
		state := "вимкнено"
		if enable {
			state = "увімкнено"
		}
		return a.Audit(tx, ip, p, "змінено налаштування звітів",
			org.Name+": режим «По розрахунку» "+state)
	})
	if err != nil {
		return err
	}
	l, err := a.settingsDTOs(r.Context(), a.Read, &oid)
	if err != nil || len(l) == 0 {
		return err
	}
	core.WriteJSON(w, http.StatusOK, l[0])
	return nil
}
