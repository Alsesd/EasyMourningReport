// Package core holds the contracts shared by the platform and the feature modules
package core

import (
	"context"
	"database/sql"
	"time"
)

// Querier is satisfied by *sql.DB, *sql.Tx and *sql.Conn.
type Querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

type Scope = string

const (
	ScopePlatform     Scope = "platform"
	ScopeOrganisation Scope = "organisation"
)

// Permission is a capability a role can grant.
type Permission struct {
	Code, Label, Scope, Description string
}

// AccessLevel is a named set of permission codes offered for an access area: what the role editor shows instead of
// one checkbox per code. Roles still store plain codes; levels are never stored.
type AccessLevel struct {
	// Key names the level within its area.
	Key, Label, Description string
	// Codes is what choosing the level grants.
	Codes []string
	// Covers lists codes of the area that add nothing to Codes: a role that also holds them is still at this level.
	Covers []string
}

// AccessArea groups a module's permission codes into one choice of a level; "no access" is implicit. A code belongs
// to at most one area. A code in no area is an exception, which the role editor lists on its own with a warning.
type AccessArea struct {
	Key, Label, Description string // Key is unique among all modules
	Levels                  []AccessLevel
}

// OverviewStat is one figure a module shows on the administration overview.
type OverviewStat struct {
	Label, Value, Hint, Section string
}

// SeedTools are the platform services a module's demo seed may use, so a module never imports the platform.
type SeedTools struct {
	// CreateUser adds an active user (plain-text password) of an organisation with one role.
	CreateUser func(tx *sql.Tx, login, password string, orgID, roleID int64, now time.Time) error
}

// SeedFunc adds a module's demo data inside the first-run transaction. now is in the business zone (APP_TIMEZONE),
// so now.Format("2006-01-02") is the desks' today.
type SeedFunc func(ctx context.Context, tx *sql.Tx, now time.Time, tools SeedTools) error

// Notifier is what the platform hands to a module's scheduled reminder. It is bound to the reminder's transaction.
type Notifier interface {
	// Recipients lists the active users holding any of the permission codes; orgID > 0 limits it to one organisation.
	Recipients(orgID int64, codes ...string) ([]int64, error)
	// Notify writes a notification per user; a non-empty dedupe key makes it idempotent per user.
	Notify(userIDs []int64, kind, title, body, link, dedupe string) error
}

// Product kinds: goods are prepared for an order, services are only listed.
const (
	ProductGoods   = "goods"
	ProductService = "service"
)

// CatalogProduct is a product a desk may order (active, not archived): only what other modules need to know.
type CatalogProduct struct {
	ID   int64
	Name string
	// Kind is ProductGoods or ProductService.
	Kind string
	// PriceCents is the product's latest actual price in integer cents; nil when it has none.
	PriceCents *int64
	// FreePrice marks a product without a fixed price: whoever orders it types the amount (PriceCents is nil).
	FreePrice bool
}

// Module is everything the platform needs to know about a feature module.
type Module struct {
	Name, Title string
	// Routes returns the module's /api/v1 endpoints. The shell registers each behind the permission check its
	// Route declares, so a module never registers an unprotected route (see http.go).
	Routes      func(s Services) []Route
	Permissions []Permission
	// AccessAreas presents Permissions as levels in the role editor (see AccessArea).
	AccessAreas  []AccessArea
	AuditActions []string
	// UrgentKinds are the notification kinds a sleeping phone should show at once (Web Push "Urgency: high").
	UrgentKinds   []string
	DefaultGrants map[string][]string // built-in role key -> permission codes
	// OrganisationUsage counts the records the module holds per organisation id. An organisation
	// with records is archived instead of deleted.
	OrganisationUsage func(ctx context.Context, q Querier) (map[int64]int, error)
	// Seed adds demo data (DEMO=1 on an empty database), inside the first-run transaction.
	Seed SeedFunc
	// DailyReminder runs once a day, after the configured reminder time, inside a write transaction. now is in
	// the configured zone. It must be idempotent (use dedupe keys): a restart may run it again the same day.
	DailyReminder func(ctx context.Context, tx *sql.Tx, now time.Time, n Notifier) error
	// DayClose runs after every midnight (and at start) inside a write transaction; now is in the configured zone.
	// It closes the days that have ended and must be idempotent and catch up on days missed while the program was
	// off (a restart runs it again).
	DayClose func(ctx context.Context, tx *sql.Tx, now time.Time, n Notifier) error
	// Overview returns the figures the caller may see; can reports whether the caller holds any of
	// the given permission codes, period is the current YYYY-MM, now is the current time in the business zone.
	Overview func(ctx context.Context, q Querier, can func(codes ...string) bool, period string, now time.Time) ([]OverviewStat, error)
	// Dashboard returns the module's blocks for the management dashboard (see DashboardFunc). Who may see the
	// dashboard is decided once, by the management module's own permission, not by the module.
	Dashboard DashboardFunc
	// Startup runs once after the schema is ensured and demo data is seeded, inside one write transaction. It must be
	// idempotent and may only add data (a backfill), never rewrite or delete existing rows.
	Startup func(ctx context.Context, tx *sql.Tx, now time.Time) error
	// Catalog lists the products other modules may offer for ordering, sorted by name (the shell hands the first
	// module that provides it to every module as Services.Catalog).
	Catalog func(ctx context.Context, q Querier) ([]CatalogProduct, error)
	// ProductUse counts the module's records per catalogue product. A product in use is archived instead of deleted.
	ProductUse func(ctx context.Context, q Querier) (map[int64]int, error)
	// Bookings builds the module's offer of cars and places to other modules (see bookings.go) from the shell's
	// services; the shell hands the first module's provider to every module as Services.Bookings.
	Bookings func(s Services) Bookings
}
