# EasyMourningReport (Легкий звіт)

Internal platform for a burial-service business: organisations (stores) with multiple users, roles and permissions, and feature modules (daily reports summed into months; transport orders, product requests and goods runs; client orders with preparation; a management dashboard). One Go binary (stdlib `net/http`, SQLite via `modernc.org/sqlite`) serves the REST API and an embedded React 19 + Vite 8 + Tailwind SPA. UI language is Ukrainian (`uk-UA`). The backend was ported from Python in 2026 (see `docs/adr/0004-port-backend-to-go.md`); all Python compatibility was removed before the first production launch.

**Where things live.** Agent working material (this file, `.claude/memory`, `.claude/plans`, `.claude/notes/`, `.claude/rules`, `.claude/skills`) stays in `.claude/`. Human project documentation (API,
architecture, security, design, ADRs, module notes, the Ukrainian quick start and user manual in `docs/uk/`) stays in `docs/`. Do not
mix them: a plan or working note goes to `.claude/`, never to `docs/`.

## Commands

Run from the repository root unless noted.

```bash
cd frontend && npm ci && npm run build   # SPA -> internal/assets/static/app/ (embedded into the binary; gitignored)
go run ./cmd/server                      # dev server on 127.0.0.1:8000 (build the SPA first)
go vet ./cmd/... ./internal/... && go test ./cmd/... ./internal/...   # NOT ./... (it descends into node_modules)
bash scripts/build.sh                    # both parts for THIS machine -> dist/legkyi (UI + cloudflared embedded; Termux ok)
bash scripts/build_go.sh                 # release: dist/legkyi.exe, dist/legkyi, dist/legkyi-linux-arm64 (all bundled with cloudflared)

cd frontend && npm run lint && npm run typecheck && npm test && npm run build
npm run dev                              # app at :5173, proxies /api etc. to :8000 (BACKEND_URL overrides)
```

- `go build` fails if `internal/assets/static/` is missing; without `static/app/` (the Vite build) the binary starts but serves no UI. Web tests use a stub SPA and do not need the build.
- `bash scripts/build_go.sh && go run ./cmd/smoke -exe dist/legkyi -tunnel && CHROMIUM_PATH=/opt/pw-browsers/chromium LEGKYI_E2E_BINARY=dist/legkyi uv run scripts/e2e_test.py` drives the real binary in a browser (port 8888, `DEMO=1`, throwaway data dir). Run it after UI or navigation changes. `LEGKYI_E2E_BINARY` overrides the binary path.
- CI (`.github/workflows/ci.yml`) runs the gate on every pull request and push to `main` (parallel jobs `frontend`, `go`, `package`; `production-markers.sh` refuses DEV markers on `main`); still run the relevant commands before committing.

## Architecture (read docs/architecture.md before structural changes)

- **Packages** (`internal/`): `config` (env, data/backup paths), `store` (SQLite open, schema, backups), `core` (the `Module` contract), `platform` (accounts, roles, permissions rules, principal, bootstrap, audit), `reports` (feature module: catalogue, pricing, money, XLSX), `transport` (feature module: transport orders), `orders` (feature module: the order desk), `management` (feature module: dashboard, no data of its own), `devtest` (test data, dev builds only), `system` (cloudflared supervisor, health), `update` (self-update from GitHub Releases), `registry` (installed modules), `web` (HTTP: router, sessions, CSRF, handlers), `assets` (embedded static files + SPA). `cmd/server/main.go` wires it all.
- **Module contract:** Go `core.Module` (permissions, audit actions, default grants, organisation usage, seed, overview), listed in `internal/registry/registry.go`; frontend `src/platform/modules.ts` (`AppModule`: routes, nav, `admin` sections, landing), listed in `frontend/src/modules/index.ts`. Never hardcode a feature into the shell.
- **Boundaries:** a module package imports only `core` (shell services reach it as `core` interfaces: `Notifier`, `SeedTools`; the shell reaches it through `core.Module` hooks: `Seed`, `DailyReminder`, `DayClose`; "today" is `core.Services.Zone`, i.e. `APP_TIMEZONE`, never `time.Local`); `core`, `store`, `platform` never import a module package (only `registry` and `cmd/server` do; `internal/web` imports no module either, enforced by `internal/registry/boundaries_test.go`). A module's HTTP handlers live in the module and are exposed as `core.Module.Routes(core.Services) []core.Route`; the shell (`internal/web/modules.go`) wraps every route in `authed`/`member`. Frontend `platform/` and `ui/` never import `modules/` or `app/`; a module never imports another module (`frontend/src/boundaries.test.ts`). See `.claude/rules/slices.md`.
- **Access control:** every `/api/v1` route is registered through `a.authed(codes, h)` or `a.member(codes, h)` (`internal/web/app.go`). Organisation-scope permissions must only touch `p.User.Org`'s data. Platform users have no organisation. Frontend gates with `permissions` on routes/nav and `useAuth().can(...)`. Permission codes live in each Go module's `module.go` and are mirrored in the frontend module's `permissions.ts`.
- **Schema:** `internal/store/schema/fresh.sql` holds the base tables; tables added later live in `goOwned` in `internal/store/schema.go` (applied with `IF NOT EXISTS`, listed in `GoOwnedTables`), and columns added later in `goOwnedColumns` (an idempotent `ALTER`). Missing tables are created on start; nothing is ever rebuilt or dropped, except unused indexes listed in `droppedIndexes`. A new table or column goes into `goOwned`/`goOwnedColumns` with a test that an older database (`baseOnly` in `store_test.go`) takes it. Once production runs, never change a table in a way an existing database cannot take.
- **Writes:** one writer connection, all mutations inside `a.write(ctx, func(tx))`; use only the `*sql.Tx` inside (opening another transaction deadlocks).
- **Fixtures:** `testdata/contracts/*.json` (HTTP scenarios) and `testdata/reports/` (money, pricing, XLSX golden files) are the expected behaviour (originally recorded from the Python implementation). Change them only when behaviour changes on purpose, and say why. The contract runner normalises volatile values (times, the current month, dates of the current month, today inside text).
- Database: SQLite in-process by design (docs/adr/0003-keep-sqlite.md).
- **Self-update:** `internal/update` replaces the running program with the latest GitHub release (stamped builds only: `LEGKYI_VERSION=<tag> bash scripts/build_go.sh`; the checksum comes from the release's `SHA256SUMS.txt`; a `before-update` backup first; `AUTO_UPDATE=0` disables). Nothing publishes releases any more (production is deployed from tags by the server, see docs/deployment.md); with `AUTO_UPDATE=0` there is no periodic check at all. `go run ./cmd/smoke -exe dist/legkyi -update` exercises it against a fake GitHub. Details: docs/security.md.
- Public access is Cloudflare Tunnel only, supervised by the app (`internal/system/tunnel.go`). Bundled builds (`-tags bundle`, `internal/tunnelbin`) embed a pinned cloudflared, extract it to `<data>/tunnel/` and turn the tunnel on once at first start; plain builds (`go run`) use `CLOUDFLARED_PATH` or PATH. Pin the version and every SHA-256 in `scripts/cloudflared.env` (a test checks it matches `tunnelbin.Version`). Bundled targets: windows/amd64, linux/amd64, linux/arm64 (others fail to compile under the tag). On Termux the PATH `cloudflared` is preferred over the bundled one. Data, `.env`, backups and the tunnel state live next to the exe when it is writable. Backups run in-app.
- Use self-hosted Manrope for the interface and `.figure` / `font-mono` for tabular numerals. Compose pages with `ui/PageHeader` and `ui/LedgerSection` (see docs/design-system.md). Months use `ui/PeriodPicker` (Ukrainian), on/off settings `ui/Switch`, never native month/file controls (they render in the browser's language).
- Tailwind 4 is configured in CSS (`frontend/src/app/index.css`, no `tailwind.config.js`): colours are names for the CSS variables in `@theme inline`; a new token goes there, and a new non-colour name also into `ui/utils.ts` (tailwind-merge). Tailwind's layers are real cascade layers: a rule outside `@layer` beats every utility.
- Two TypeScripts are installed on purpose: `typescript-7` checks the types (`npm run typecheck`), and `typescript` is version 6 because typescript-eslint cannot use 7 yet. Do not run a bare `tsc`. Drop 6 once typescript-eslint supports 7.
- Browsers: the main stylesheet is for what Tailwind 4 needs (`cssTarget`: Chrome 111, Safari/iOS 16.4). Older ones, down to Chrome 88 and iOS 14.5 (`build.target`), get `*.legacy.css`, a flattened copy the build writes (`frontend/legacyCss.ts`) and `platform/device/legacyCss.ts` loads; below that, the note `.old-browser`. `:has()` does nothing before Chrome 105, so never let a layout depend on it alone.
- `frontend/src/platform/api/schema.d.ts` is maintained by hand (no OpenAPI export any more). Update it with every API shape change.

## UI and copy

- Read `docs/ux-contract.md` and `docs/design-system.md` before UI work. CSS custom properties in `frontend/src/app/index.css` are the token source; Tailwind consumes them. Reuse `frontend/src/ui/*` primitives.
- User-facing strings are Ukrainian: shared ones in `frontend/src/platform/i18n.ts`, module ones in the module's `i18n.ts` (which spreads `ukPlatform`). Use the shared number/date/money helpers.
- Target WCAG 2.2 AA: 44px touch targets, visible focus, labelled icon-only buttons, reduced-motion support, light/dark/system themes.

## Data safety

- Never delete, rename, or rewrite `data/`, `backups/`, `reports.db`, or `secret.key`. Don't read or print `.env`.
- Money is stored in integer cents (`*_cents`). Report periods are `YYYY-MM` strings.
- Release and deploy: merge to `main` through a pull request (`.github/workflows/ci.yml` must pass), CI tags the merge `Soup.V<series>.<n>`, deploy on the server with `legkyi-deploy --latest` (or 🚀 Deploy in the bot). See docs/deployment.md.
