package web

import (
	"net/http"

	"legkyi/internal/platform"
)

type accessLevelDTO struct {
	Key         string   `json:"key"`
	Label       string   `json:"label"`
	Description string   `json:"description"`
	Codes       []string `json:"codes"`
	Covers      []string `json:"covers"`
}

type accessAreaDTO struct {
	Key         string           `json:"key"`
	Label       string           `json:"label"`
	Description string           `json:"description"`
	Module      string           `json:"module"`
	ModuleTitle string           `json:"module_title"`
	Levels      []accessLevelDTO `json:"levels"`
}

// listAccessAreas describes how the role editor groups the permission codes into levels. It is presentation only:
// roles are read and saved as plain codes.
func (a *App) listAccessAreas(w http.ResponseWriter, r *http.Request, p *platform.Principal) error {
	out := []accessAreaDTO{}
	for _, m := range a.Registry.AccessAreas() {
		for _, area := range m.Areas {
			d := accessAreaDTO{area.Key, area.Label, area.Description, m.Module, m.Title, []accessLevelDTO{}}
			for _, l := range area.Levels {
				d.Levels = append(d.Levels, accessLevelDTO{l.Key, l.Label, l.Description,
					append([]string{}, l.Codes...), append([]string{}, l.Covers...)})
			}
			out = append(out, d)
		}
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}
