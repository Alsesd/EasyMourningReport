// Package registry lists the installed modules, platform first.
// Only this package and cmd/server may import the module packages.
package registry

import (
	"context"
	"database/sql"
	"maps"
	"slices"
	"time"

	"legkyi/internal/config"
	"legkyi/internal/core"
	"legkyi/internal/management"
	"legkyi/internal/orders"
	"legkyi/internal/platform"
	"legkyi/internal/reports"
	"legkyi/internal/transport"
)

type Registry struct{ Modules []core.Module }

// Beta modules (the order desk) are installed only in a beta build (config.Beta, true on the beta branch). In main
// the orders module does not exist: no routes, permissions or menu entry; its tables stay empty and transport behaves
// as without it.
func Installed() *Registry {
	return installed(config.Beta)
}

// Main is the module set of a main build, without the beta modules. The frozen API contracts describe it, so the
// contract test runs against it even on the beta branch: the beta must not change what main serves.
func Main() *Registry { return installed(false) }

func installed(betaOrders bool) *Registry {
	mods := []core.Module{platform.Module, reports.Module, transport.Module, management.Module}
	if betaOrders {
		mods = append(mods, orders.Module)
	}
	return &Registry{Modules: mods}
}

func (r *Registry) Permission(code string) (core.Module, core.Permission, bool) {
	for _, m := range r.Modules {
		for _, p := range m.Permissions {
			if p.Code == code {
				return m, p, true
			}
		}
	}
	return core.Module{}, core.Permission{}, false
}

// Codes returns the permission codes of a scope ("" = all).
func (r *Registry) Codes(scope string) map[string]bool {
	out := map[string]bool{}
	for _, m := range r.Modules {
		for _, p := range m.Permissions {
			if scope == "" || p.Scope == scope {
				out[p.Code] = true
			}
		}
	}
	return out
}

func (r *Registry) AuditActions() []string {
	var seen []string
	have := map[string]bool{}
	for _, m := range r.Modules {
		for _, a := range m.AuditActions {
			if !have[a] {
				have[a] = true
				seen = append(seen, a)
			}
		}
	}
	return seen
}

func (r *Registry) DefaultGrants() map[string][]string {
	out := map[string][]string{}
	for _, m := range r.Modules {
		for k, v := range m.DefaultGrants {
			out[k] = append(out[k], v...)
		}
	}
	return out
}

func (r *Registry) Names() []string {
	n := make([]string, len(r.Modules))
	for i, m := range r.Modules {
		n[i] = m.Name
	}
	return n
}

// UsageEntry is one module's record count for an organisation.
type UsageEntry struct {
	Module string
	Count  int
}

// OrganisationUsage: organisation id -> per-module counts (module order), non-zero only.
func (r *Registry) OrganisationUsage(ctx context.Context, q core.Querier) (map[int64][]UsageEntry, error) {
	out := map[int64][]UsageEntry{}
	for _, m := range r.Modules {
		if m.OrganisationUsage == nil {
			continue
		}
		counts, err := m.OrganisationUsage(ctx, q)
		if err != nil {
			return nil, err
		}
		for _, id := range slices.Sorted(maps.Keys(counts)) {
			if counts[id] != 0 {
				out[id] = append(out[id], UsageEntry{m.Name, counts[id]})
			}
		}
	}
	return out, nil
}

// Seeds returns the demo-data hooks of the installed modules.
func (r *Registry) Seeds() []core.SeedFunc {
	var out []core.SeedFunc
	for _, m := range r.Modules {
		if m.Seed != nil {
			out = append(out, m.Seed)
		}
	}
	return out
}

// Startups returns the start-up hooks (idempotent backfills) of the installed modules.
func (r *Registry) Startups() []func(ctx context.Context, tx *sql.Tx, now time.Time) error {
	var out []func(ctx context.Context, tx *sql.Tx, now time.Time) error
	for _, m := range r.Modules {
		if m.Startup != nil {
			out = append(out, m.Startup)
		}
	}
	return out
}
