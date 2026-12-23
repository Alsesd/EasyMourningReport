# Architecture

One Go process (`cmd/server`) serves the REST API and the compiled React app, which is embedded in the binary. The code is split into a **platform** that every feature uses and **feature modules** that each live in one package on the backend and one folder on the frontend. Adding a feature means adding those two and one line in each registry. The core is not edited.

```text
cmd/server/main.go         # entry point: config, schema, bootstrap, backups, tunnel, HTTP server, shutdown
internal/
├── config/                # environment, data/backup folder resolution, journal mode
├── store/                 # SQLite open (pragmas, reader/writer pools), schema/fresh.sql, backups
├── core/                  # the Module contract (permissions, audit actions, grants, seed, overview)
├── platform/              # accounts rules, principal and permissions, bootstrap (roles, first admin), passwords
├── reports/               # feature module: catalogue, price history, money, XLSX import/export, seed
├── transport/             # feature module: transport orders, fleet, places, product requests, runs (also a template)
├── orders/                # feature module: the order desk (client orders, goods, preparation, rituals)
├── tunnelbin/             # the pinned cloudflared embedded into bundled builds (-tags bundle)
├── management/            # management dashboard: no data of its own, one view-only permission
├── devtest/               # test data and passwordless test sign-in, only in a dev build (docs/modules/orders.md)
├── system/                # cloudflared supervisor, database health and metrics, the error-log ring
├── update/                # self-update from GitHub Releases (check, verify, swap, restart)
├── registry/              # platform + installed modules (with cmd/server, the only code that imports modules)
├── web/                   # HTTP: router, sessions, CSRF, rate limit, client IP, handlers
└── assets/                # embedded static/ (PWA files) and static/app/ (the Vite build)

frontend/src/
├── app/                   # shell: App.tsx, layout, login page, routing, registry.ts
├── platform/              # API client, auth, i18n, theme, offline drafts, module contract,
│                          # admin/ (the «Адміністрування» hub), access/ (users, orgs, roles),
│                          # account/ (account menu, own password, passkeys), audit/, system/ (health, tunnel,
│                          # update, backups), device/ (notification and install prompts), notifications/, offline/
├── ui/                    # design-system primitives
└── modules/
    ├── index.ts           # installedModules = [reportsModule, ordersModule, transportModule, managementModule]
    ├── reports/           # module.tsx, api.ts, permissions.ts, i18n.ts, pages/, settings/, components/
    ├── transport/         # transport orders, time sheet, product requests, runs, fleet, places
    ├── orders/            # the order desk and the printed contract
    └── management/        # management dashboard (view-only, no data of its own)
```

## Module contract

**Backend** (`internal/core/module.go`). A module exposes `var Module = core.Module{...}` from its package with:

| Field | Purpose |
|---|---|
| `Name`, `Title` | Identifier and Ukrainian title |
| `Permissions` | `core.Permission{Code, Label, Scope, Description}`; they appear in the role editor automatically |
| `AccessAreas` | How the role editor presents those codes: `core.AccessArea` with named `core.AccessLevel`s (see «Access levels» below). A test in `internal/registry` fails when a new code is in no area |
| `AuditActions` | Audit action names offered as log filters |
| `DefaultGrants` | Permissions a built-in role receives, e.g. `{"store": {reports.Submit}}` |
| `OrganisationUsage` | Records held per organisation id. An organisation with data in any module is archived instead of deleted |
| `Seed` | Demo data for `DEMO=1` on an empty database |
| `Overview` | Figures for the «Адміністрування» overview, filtered by the caller's permissions |
| `Dashboard` | Blocks for the management dashboard: tiles, bar series and ranked lists with a unit (`count`, `money_cents`, `percent`, `minutes`; the client formats). The shell collects them for the `management` module (`core.Services.Dashboard`); the module itself decides nothing about access |
| `DailyReminder` | A job the scheduler runs once a day at `REMINDER_AT` (transport: desks without an order for tomorrow); it reaches the platform only through `core.Notifier` |
| `DayClose` | A job the scheduler runs after every midnight in `APP_TIMEZONE` (and at start); idempotent, catches up after a downtime (reports: closes the ended days, marks the ones not submitted, tells the reviewers) |
| `Startup` | Runs once at start-up after the schema and the demo seed, in one write transaction; idempotent and insert-only (transport backfills the fleet from old orders) |
| `Catalog` | Products other modules may offer for ordering (reports supplies its active catalogue with the latest price); the shell hands the first provider to every module as `core.Services.Catalog`, so transport reads products without importing reports |
| `Bookings` | Cars and places other modules may reserve (`core.Bookings` in `core/bookings.go`: availability, 20-minute holds, a hall reserved to the end of a day, every ritual of a range, confirm, amend, cancel, live state). Transport provides it (`internal/transport/provider.go`), the order desk uses it; the shell hands the first provider to every module as `core.Services.Bookings`. Calls that change something run in the caller's write transaction, so an order and its booking commit together. One way only: the caller asks, the provider never calls back ([ADR 0005](adr/0005-booking-contract-between-modules.md)) |
| `Routes` | The module's HTTP endpoints (see below) |

A module lists its endpoints in `core.Module.Routes` (`internal/<module>/http.go`: `core.Route{Method, Path, Codes, Member, Handler}`); `internal/web/modules.go` registers each one behind `a.authed(codes, ...)` / `a.member(codes, ...)`, so a module cannot add an unprotected route. Handlers receive a `core.Caller` and `core.Services` (the shell builds both: read and write transactions, clock, client IP, audit, notifications, snapshot, organisation lookup, dashboard, catalogue). Errors are `core.HTTPError{Status, Detail, Code}` (sent as `{"detail", "code"}`; `Code` is an optional machine-readable reason such as `car_required`), `core.FormError` and validation errors with field paths. The module is listed in `internal/registry/registry.go`.

**Frontend** (`src/platform/modules.ts`). A module exports an `AppModule` from `module.tsx` with:

- `routes`: shell pages relative to `/admin` or at an absolute path (`/report`, still inside the shell), or `layout: "standalone"` full-screen pages;
- `nav` items;
- `admin` sections, each with `id`, `label`, `description`, `group` (`access`, `catalog`, `system` or `activity`), `icon`, `permissions` and `component`;
- `landing` pages with priorities.

**Start pages.** A role may name a start page (`roles.home_page`: an internal app path, `''` = automatic). The «Ролі» form offers only the menu items of the current build, built-in roles included (their permissions stay locked); the server accepts only an app path (one leading `/`, no scheme, host, `..`, API or static path). The session lists the start pages of the user's roles as `home_pages`, earliest-created role (lowest id) first. One rule (`app/routing/landing.ts`) serves the post-login redirect and the app's name in the corner: the first of those pages that is a menu item of an installed module the user may open; otherwise the automatic choice from the modules' `landing` lists.

Every entry lists the permission codes that unlock it. The shell builds routing, navigation, the «Адміністрування» hub (`/admin/manage`, one URL per section: `/admin/manage/<id>`) and the post-login redirect from these lists. The hub's menu item appears for anyone who can open at least one section. Sections receive a `notify(text, kind)` prop for the hub's shared status message.

**Calendar.** The server includes the configured IANA `time_zone` in the session. A single `BusinessDayProvider` supplies `useToday()` to the report register, dashboard, order desk, transport and date pickers. It checks the date every minute and when the page returns to the foreground. A device that cannot resolve the zone uses its local calendar. Explicitly selected dates take priority. Day locks and submissions remain server decisions.

**Report queries.** The overview and dashboard share the same monthly counts. A summary loads the division calculation settings before opening the item cursor so it works with one available reader. The aggregation keeps regular and calculation quantities together for each product, price and division. Only regular quantities contribute to revenue.

**Boundaries:**

- A module package imports only `core`. Shell services reach it as `core` interfaces (`Notifier`, `SeedTools`, `Services`), and the shell reaches the module through `core.Module` hooks (`Seed`, `DailyReminder`, `DayClose`, `Dashboard`, `Routes`). `core.Services.Zone` is the business zone (`APP_TIMEZONE`): modules count "today" and "this month" in it, never in the machine's local time. A module never imports another module, `store` or `platform`.
- `core`, `store`, `platform` and `web` never import a module package. `registry` and `cmd/server` are the only wiring points. Enforced by `internal/registry/boundaries_test.go`.
- On the frontend, `platform/` and `ui/` never import `modules/` or `app/`, and a module imports neither another module nor `app/` (enforced by `frontend/src/boundaries.test.ts`; `app/registry.test.ts` covers the composed registry). Platform pages receive the registry through `ModuleRegistryContext`.

### Adding a module, e.g. transport orders

1. Backend: copy `internal/transport` to a new package, declare the permissions and `core.Module`, add the tables to `goOwned` in `internal/store/schema.go` (list them in `GoOwnedTables`), write repo functions and HTTP handlers in the module package and list them in `Module.Routes` (`Codes`, `Member`). Scope organisation data with the principal's organisation. Add tests, and list the module in `internal/registry/registry.go`.
2. Frontend: add pages under `src/modules/<name>/pages/` and list them in `module.tsx` and `src/modules/index.ts`. Mirror the permission codes in `permissions.ts`.
3. Update `src/platform/api/schema.d.ts` and `types.ts` by hand, and `docs/API.md`.
4. Grant the new permissions to roles in «Адміністрування → Ролі». Optionally set `DefaultGrants` for built-in roles.

## Accounts and access

- **Organisation** (in the interface: **підрозділ**, division): a customer-side unit. Every store from earlier releases became one. It can have many users. Archived organisations keep their data, and their users cannot sign in.
- **User**: `organisation_id = NULL` means platform staff, who act across organisations. Users can be disabled (`active = false`).
- **Role**: a named, plain set of permissions (any codes; the stored `scope` is legacy and informational). A role can be shared by all divisions or limited to one. A user may hold several roles. The user's division is the scope of what they see; seeing other divisions needs a permission that says so (for example `transport.orders.manage`, `reports.review`).
  - Built-in **Адміністратор** (`platform_admin`) always holds every platform-scope permission, including those of modules installed later. A new database starts with this role only.
  - **Підрозділ** (`store`, editable, starts with `reports.submit`) is the only other built-in role, created on demand: by the `DEMO=1` seed (as «Підрозділ (демо)»), or by `POST /organisations` with `first_user` (`platform.EnsureStoreRole`, with the modules' default grants). Otherwise the roles for the divisions are made in «Ролі».
- **Access levels** are a view over the codes, never stored. A level grants `Codes`; `Covers` are redundant codes that still match it. A role whose codes fit no level shows «Особливий набір» and is never changed by itself. A code in no area (`transport.orders.override`) is offered separately as a warned exception.
- **Effective permissions** are the union of what the user's roles grant (`internal/platform/principal.go`); the built-in administrator holds every platform-level code.
- **Escalation guards**: organisation managers (`org.users.manage`) only see and edit their own organisation, and only hand out roles whose permissions they hold themselves. The last active platform administrator cannot be disabled, demoted or deleted.

| Permission | Scope | Unlocks |
|---|---|---|
| `platform.organisations.manage` | platform | Organisations |
| `platform.users.manage` | platform | All user accounts |
| `platform.roles.manage` | platform | Role editor |
| `platform.audit.view` | platform | Audit log |
| `platform.system.manage` | platform | Backups, database health, Cloudflare Tunnel, program updates |
| `org.users.manage` | organisation | Own organisation's users |
| `reports.submit` | organisation | Fill and submit own monthly report |
| `reports.review` | platform | Summary, report list/detail, lock/unlock, Excel |
| `reports.catalog.manage` | platform | Products and prices |
| `reports.settings.manage` | platform | «По розрахунку» per organisation |
| `management.dashboard.view` | platform | Management dashboard (view-only; no other permission opens it) |
| `transport.orders.create` | organisation | Place transport orders and product requests for the own division, edit or cancel them until something happened, see the runs carrying them and the fleet list |
| `transport.orders.view_all` | platform | Read-only: all orders, requests, runs, cargo, the fleet and the history |
| `transport.orders.manage` | platform | Handle orders and requests: statuses, car assignment, cargo, goods runs, rejecting requests, the fleet |
| `transport.orders.override` | platform | See every order and rewrite any of them in any status without the occupancy, time-order and status checks, with a reason (logged). In no default role |
| `orders.create` | organisation | The division's client orders: drafts, 20-minute holds, «Готово», «Коригування», cancelling; books halls and cars through transport |
| `orders.view` | organisation | Read the division's placed orders, preparation list and rituals |
| `orders.view_all` | platform | The same for every division |
| `orders.prepare` | organisation | Tick goods of the division's placed orders as prepared |

## Persistence and schema

SQLite runs inside the app process (decision and load-test numbers: [ADR 0003](adr/0003-keep-sqlite.md)). Every connection uses `synchronous=FULL`, foreign keys, and WAL on local disks or the rollback journal on shared folders (`internal/store/open.go`, `internal/config`). `LEGKYI_DATA_DIR` and `LEGKYI_BACKUPS_DIR` set the persistent folders (by default the data lives next to the program). A single writer connection runs each mutation in one immediate transaction; reads use a separate pool.

Backups (`internal/store/backup.go`) run inside the app: at start-up, every `BACKUP_EVERY_MIN` minutes when the **data** changed, on demand, and at shutdown. "Changed" is a content fingerprint of every table except the volatile ones (`user_sessions`, `session_devices`, `passkeys`, `notifications`), so sign-ins, token rolling and read marks alone never make a copy; right after start-up, before there is a fingerprint, the file times decide. Each copy is a verified single file (`VACUUM INTO` plus `quick_check`) named `reports-YYYYMMDD-HHMMSSZ[-tag].db` in **UTC** (older names without `Z` are read as local time), ordered by that time. The newest `BACKUP_KEEP` regular copies are kept; download snapshots (`-snapshot`, taken by every download) have their own cap of 10 and never push regular copies out. Start-up runs `PRAGMA quick_check` (logged only).

Notifications (`internal/platform/notifications.go`, `internal/web/notifications.go`): a Go-owned `notifications` table, one row per recipient, written in the same transaction as the event (new/cancelled/bumped transport orders, status replies, submitted reports). Recipients are resolved by effective permission code, so the shell never names a module. `RunScheduler` (a minute loop started by `cmd/server`) sends the reminder to desks without an order for tomorrow at `REMINDER_AT` (default `14:30`, `off` disables) in `APP_TIMEZONE` (default `Europe/Kyiv`; zone data is embedded), idempotent per user and day by a dedupe key, and prunes old rows (read: 30 days, any: 180). The UI polls the bell every 20 s and raises device notifications through the service worker while the app is open.

**Web Push** (reaches a closed app; `internal/platform/webpush.go`, `internal/web/push.go`, `sw.js`): stdlib-only RFC 8030/8291 (aes128gcm, checked against the RFC's worked example in a test) and RFC 8292 (VAPID). The key pair lives in `<data>/vapid.key` (0600, created once, never regenerated: a new key would invalidate every subscription) or `VAPID_PRIVATE_KEY`; it is a file and not a table so a backup never holds a key that can send as this server. `VAPID_SUBJECT` is the contact URL pushed services see (default: the project's GitHub URL; never a personal e-mail). Subscriptions (`push_subscriptions`, Go-owned) are the person's devices: each records the session it was registered from (`session_hash`), the user agent, when it last synced, whether a person confirmed that a message arrived, the last success, a failure count and a mute flag. They belong to whoever is signed in on that browser, are re-sent on every signed-in load, are deleted by the server when their session ends (sign-out), and are reassigned, with their state reset and pending deliveries deleted, when another person registers the same browser. Removing a device only mutes it, because the browser would register itself again on its next load; only an explicit enable unmutes. Delivery is a queue (`push_deliveries`: one row per notification and device, volatile like `notifications`, so not a reason for a backup copy). `RunPushDispatcher` runs a pass every 3 s (with nothing to do it only reads): (1) in one transaction every notification with `pushed_at = 0` becomes deliveries for the unmuted devices of its recipient, if that person may sign in (active, division not archived) (expired or already read ones are only marked); (2) deliveries that expired (72 h; a `*.reminder` at the end of its local day in `APP_TIMEZONE`; a `test` after 10 minutes), were read in the bell, belong to a muted device or to a device now owned by someone else are deleted; (3) what is due is sent by at most 8 workers, never inside a transaction, so a slow device holds up nobody. Right before sending, one transaction checks that the device still belongs to the notification's user, is not muted and the notification is unread, and leases the row for a minute (`next_at`), so overlapping passes never take it twice and a crash mid-send retries within about a minute: delivery is at-least-once, and the tag `legkyi-<id>` makes a repeat replace the first one. A 404/410 deletes the subscription; a network error, 408, 429 or 5xx retries after 30 s, 1, 2, 5, 15, 30 min, then hourly (or the push service's `Retry-After` when longer, at most 6 h); any other 4xx drops that delivery. Every failure raises `fails` and stores a short `last_error` (never the endpoint, keys or message text); a success resets them. `Urgency` is `high` for the kinds a module declares in `UrgentKinds` and for a test, else `normal`. The test message is a `test` notification already marked pushed plus one delivery for one device; its pushed link `/?push-ok=1` confirms the device when opened. Works in Chrome, Edge and Firefox (desktop and Android); on iPhone only for the app added to the Home Screen (iOS 16.4+). Needs HTTPS (the tunnel) and outbound internet to the push services.

First sign-in on a device: `DeviceSetup` (one dialog, never stacked with the biometric offer) asks to enable notifications and to install the app; each button calls the browser straight from its click, because browsers only show those prompts after a tap. "Later" asks again after a week. Installing always shows the browser's own confirmation.

Schema: `internal/store/schema/fresh.sql` holds the base tables and `goOwned` in `internal/store/schema.go` the tables added later; any missing table is created on start, and later columns (`goOwnedColumns`) are added once. Nothing is ever rebuilt or dropped, except the unused indexes in `droppedIndexes`. There is no compatibility with the Python releases.

Distribution: `scripts/build_go.sh` builds the Vite app, then one Go binary per OS with the UI and a pinned `cloudflared` embedded (`-tags bundle`). `.github/workflows/ci.yml` builds and tests the Linux binary on every pull request; green pushes to `main` are tagged `Soup.V<series>.<n>` and production deploys those tags (docs/deployment.md).

## Public access

`internal/system/tunnel.go` runs `cloudflared` as a child process of the app and reads its status from cloudflared's local metrics endpoint (`127.0.0.1:20241`). With a token (saved from the UI or `TUNNEL_TOKEN`) it runs a named tunnel; without one, a Quick Tunnel. The app trusts `X-Forwarded-For` only from `127.0.0.1` (`FORWARDED_ALLOW_IPS`), i.e. from its own cloudflared, so client addresses in the audit log and the sign-in rate limit cannot be spoofed.

## Verification commands

```bash
# backend
go vet ./cmd/... ./internal/... && go test ./cmd/... ./internal/...

# frontend
cd frontend && npm run lint && npm run typecheck && npm test && npm run build

# the real binary: smoke test, then the browser test (after UI or navigation changes)
bash scripts/build_go.sh && go run ./cmd/smoke -exe dist/legkyi -tunnel
CHROMIUM_PATH=/opt/pw-browsers/chromium LEGKYI_E2E_BINARY=dist/legkyi uv run scripts/e2e_test.py
```
