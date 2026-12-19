# Whole-app review: user stories, UI/UX and architecture (branch `dev`, ddd95f0, 2026-12-19)

Method: parallel research agents (inventories on a fast model; per-module user-story walks, an architecture
review and a live browser walk on a stronger one), first on `main`, then re-run / rechecked on `dev` (the beta
build). Key claims were spot-checked by hand in the code. Nothing here is implemented yet: these are proposals
for the owner to pick from. Items marked **[verified]** were re-read in code after the agents reported.

Gate on dev: `go vet` clean; `go test -cover ./cmd/... ./internal/...` all ok; frontend typecheck clean,
vitest 61 files / 336 tests pass, `vite build` ok (lint not run).

---

## 1. Personas and their stories (summary)

| Persona | Permissions | Main stories | Verdict |
|---|---|---|---|
| Store employee (several per store) | `reports.submit` (+ `transport.orders.create`, `orders.*` on dev) | fill & submit the day; shared draft; offline draft; order transport; arrange a funeral in «Замовлення» | works; friction in conflicts, long forms, error states |
| Reviewer / accountant | `reports.review` | morning check of who reported; lock/unlock a day; month sum; Excel | works; reviewer clock, no prev/next day, no unlock notice |
| Catalogue manager | `reports.catalog.manage` | products, monthly prices, XLSX import | works; no import preview, no effective date |
| Dispatcher | `transport.orders.manage` | accept/assign/bearers; Графік; fleet; places; runs; print «Схема виносу» | works; crowded cards, print page error = "empty" |
| Override holder | `transport.orders.override` | fix anything with a reason | works |
| Prep / warehouse (dev) | `orders.prepare` | tick goods prepared for upcoming funerals | works |
| Division user manager | `org.users.manage` | add/disable staff, reset passwords | works; cannot see sessions; no password generator |
| Platform admin | all platform codes | divisions, roles, users, audit, health, backups, update | works; loading/error states inconsistent, audit weak |
| Management | `management.dashboard.view` | monthly figures | works; period not in URL, no retry, no comparison |

---

## 2. UI/UX improvements

### P1 — correctness, trust, accessibility

1. **Failed loads look like "nothing there".** [verified]
   - Transport orders tab: error only in the section description, body still says "no orders"
     (`transport/components/OrdersPanel.tsx:274-290`).
   - «Схема виносу» print page has no `isError` at all and also prints `bumped` orders
     (`transport/pages/TransportSchedulePage.tsx:19-30`). A failed fetch prints as "no carrying today".
   - `platform/admin/AdminOverview.tsx:19` `isLoading || !data` → endless skeleton on error.
   - `HealthSection` and management `DashboardPage` show an error with no retry.
   - Fix: one rule, use `ui/QueryError` (role=alert + retry) everywhere; never render the empty text when `isError`.
2. **"Today" disagrees between modules** [verified, reproduced in the browser]. The reviewer pages
   (`ReportsMonthPage.tsx:27-30`) and the whole order desk (`orders/components/OrdersPanel.tsx:58`,
   `RitualsPanel.tsx:118`, `DraftEditor.tsx:45`, `PreparationPanel.tsx:94`) use the browser clock
   (`platform/i18n.ts:511 todayIso`); reports store page and transport use the server's `APP_TIMEZONE`. Seen live: the
   store submitted the 20th, the reviewer opened on the 19th («день не заповнено») and the orders desk called the 19th
   «сьогодні». Fix: the session (or `/healthz`) returns the business `today`; one `useToday()` hook; reviewer opens on
   the latest day with data.
3. **Store is never told its day was unlocked** (`reports/http_days.go:551-600` audit only; the only notifications are
   missed-day and submitted). [verified] Notify the store («День відкрито до 00:00»), add an optional reason.
4. **Bumped transport orders are under-communicated** (`transport/http.go:~860-882`). [verified] Only the submitter is
   notified, the link is bare `/admin/transport`, the desk cannot open history (`seesHistory = seesAll`), and the
   dispatcher is not told an *accepted* order lost its car. Fix: link to the day, include car + interval, notify
   dispatchers, read-only history for the owning desk.
5. **Typed numbers lost on a revision conflict** (reports, `StoreReportPage.tsx:111-139`): «Оновити дані» replaces
   the user's unsaved quantities. Keep them as a local draft and highlight lines that differ.
6. **Order-desk refusals at «Готово»** show a generic notice (`orders/components/DraftEditor.tsx:120-123`) [verified];
   jump to the clashing step/picker and show the free alternatives. Warn 2 min before a 20-min hold expires and
   recompute the countdown on `visibilitychange`.
7. **Two ways to book a car on dev**: a desk with both `orders.create` and `transport.orders.create` can enter the
   same funeral in transport and in «Замовлення». Pick one entry point for desks (hide transport create for order-desk
   roles, or a banner pointing to «Замовлення»).
8. **Live regions and field errors**: `ui/Notice.tsx:24` is always `role="status"` (errors should be `alert`);
   reports success banners are `role="alert"` (should be `status`). Server validation errors are shown only as a
   top notice: wire `aria-invalid`/`aria-describedby` to the field and scroll to the first one. Transport
   `draftProblem` returns one problem at a time (`OrderForm.tsx:165`): return the list.

8a. **Order desk (browser walk on dev)**: errors shown before the user did anything (step 2 «Оберіть місце
   прощання» right after adding a block; show after «Далі» or touch); abandoned drafts (each holding a car) push
   finished orders off-screen (put placed orders first, «Чернетки (N)» collapsed with age + delete); 13×13 px payment
   radios and 20–28 px preparation checkboxes (enlarge the hit area to 44 px).
8b. **«Схема виносу» on a phone** is a 6-column table with the last columns off-screen: one card per funeral on
   phones, table for print/desktop.
8c. **Dev build only**: the red DEV bar and the phone header are both `sticky top-0` (`platform/dev/DevBar.tsx:20`,
   `app/layouts/AdminLayout.tsx:108`), so the bar clips the logo and bell; on desktop the 100vh rail is pushed 26 px
   down and its bottom controls go off-screen. Offset the header/rail by the bar height (CSS variable).

### P2 — workflow and consistency

- From the browser walk: a placed order shows «Статус: Надіслано» next to «Оформлене» (say «Транспорт: надіслано
  диспетчеру»); transport «Коригувати» vs orders «Коригування» are confusingly close; transport tabs clip «Автопарк»
  / «Місця» on phones with no scroll hint; transport opens on an empty today while the strip shows work tomorrow
  (open on the next day with orders); keep the hold countdown in the sticky bar on every step; delivery/burial times
  are typed «ГГ:ХХ» while the ritual uses chips (one time picker); car select truncates and offers the military car
  first for a delivery; the step bar takes ~90 px and stays above the keyboard; after sending a day two redundant
  «надіслано й заблоковано» messages and the user is left mid-list; one-item bottom bar for the warehouse role.
- Copy: «Готово до» next to the «Готово» button (→ «Підготувати до»); bell shows ISO dates next to Ukrainian ones.

9. Reviewer: «‹ Попередній день / Наступний ›» next to the day picker (native `<select>` today,
   `ReportsMonthPage.tsx:85-96`) and a «без звіту» filter; allow opening/unlocking a day with no row
   (`AdminReportDetailPage.tsx:113`).
10. Order form length on phones (transport `OrderForm.tsx` 739 lines): collapse ritual/carriers into summarised
    sections, keep the car next to each part. (dev already did 4 phone steps for «Замовлення»; mirror that.)
11. Dispatcher card: up to 8 buttons wrap on phones; primary action by the status, the rest in «Ще».
12. Audit log: move hard-coded strings into `i18n.ts`, human labels instead of raw action codes, date range,
    «Показати ще» instead of the 200 cap, CSV export (`platform/audit/AuditLogSection.tsx`).
13. Users: password generator + show on create/reset (the manual 09 §9.2 promises it; only
    `NewOrganisationForm` has one) [verified]; search; "active only"; warn that a reset removes passkeys.
14. Division managers: a scoped view of their staff's sessions (sessions need `platform.users.manage` today).
15. Dashboard: period in the URL (`DashboardPage.tsx:17` useState) [verified], previous-month comparison, chart
    labels ≥ 0.75rem.
16. Store day: persistent «Збережено о HH:MM» in the sticky footer; dirty-guard when switching day/month; submit
    dialog shows filled-line count and warns when the total is 0; text legend for day-strip glyphs.
17. Per-section `document.title` in the admin hub (all hub sections share one title today).
18. Loading pattern: `SkeletonRows` everywhere instead of plain «Завантаження…»; use the unused `ui/EmptyState`
    for empty lists; add a real 404 page instead of silently redirecting `*`.
19. Orders (dev): a «closed» status when transport marks the funeral done (only draft/placed/cancelled exist,
    `orders/model.go:18-22`) [verified]; filters on the orders list; stricter contract check before print.

### P3 — polish

20. Product search / favourites and «copy yesterday» on the store form; import preview and effective-dated prices.
21. Bell higher in the desktop rail; «Налаштування пристрою» entry in the account menu to reopen device setup.
22. Remove `active:translate-y-px` from `ui/Button` (design system: no press motion); move the Users/Roles «new»
    `Card` panels to ruled `LedgerSection`s; Archive icon instead of Trash for divisions.
23. Bottom bar overflow («Ще») when more than 5 destinations.
24. Per-car day sheet for drivers (delivery + carrying), bearer autocomplete with double-booking warning.

### Proposed new stories (owner's call; several were explicitly "not asked" before)
- Store reminder before midnight if the day is not submitted. — One-tap «попросити розблокувати» with a reason.
- Dispatcher morning digest of unanswered/unassigned orders for today and tomorrow.
- Military order: preview «зніме авто з N замовлень» and confirm; response lists what was bumped.
- Operator alerting: backup overdue / integrity failure pushed to the admin; health badge in the nav.
- Lost device: sign out all my own devices from the account menu.

---

## 3. Architecture improvements

### P1
1. **Merging dev → main.** `config.Dev` is a hand-flipped `const` (`internal/config/dev.go:8`) mirrored by `DEV` in
   `frontend/src/platform/dev/dev.ts`; the orders schema (`store/schema.go`, `products.kind`) is applied on every
   start regardless of the module. Proposal: one build flag (`-tags dev` + Vite `define` from the same env), a test
   that Go and TS agree, a CI check that fails a PR to `main` with Dev on, and an explicit decision that the orders
   tables are an accepted additive migration (or module-owned schema). Put `internal/devtest` behind the tag. (M)
2. **Versioned migrations.** Only `goOwned` + idempotent `ALTER`; no `user_version`/`schema_migrations`
   [verified]. Add an ordered migration list with a pre-migration backup and an "old DB upgrades" test each. (M)
3. **CI does not run on pushes to `dev`** (`.github/workflows/ci.yml`: `pull_request` + `push: main`) [verified].
   Add `dev` (without the tag job). (S)
4. **`core.Module` is a 15-field struct**; `Catalog`, `Bookings`, `Dashboard` are "first provider wins",
   order-dependent and silent on duplicates. Move capabilities to a typed registry that fails at start on a
   duplicate/missing provider. (M, before the next hook)

### P2
5. `schema.d.ts` (3505 lines, 63 paths, nothing for orders/reports/management) [verified] is mostly dead and the
   CLAUDE.md rule is not kept. Generate TS types from Go DTOs (checked in CI) or delete it; add orders contract
   fixtures under `testdata/contracts`. (M)
6. Tests where the money is: package coverage reports 17.9 %, transport 12.8 %, orders/management 0 % (most testing
   goes through `web`, 83.5 %). Add package table tests for the order state machine, holds, revision conflicts,
   org scoping. (M)
7. Shared helpers into `core`: `Today/Period/HHMM/MondayOf` (repeated in reports, transport, orders); `App.zone()`
   should use `core.ZoneOf` instead of its own `time.Local` fallback; one `runHook` instead of the twin
   `runDayClose`/`runDailyReminders` loops (`web/notifications.go:214-250`). (S)
8. Split big files mechanically: `web/accounts.go` 1276, `orders/http.go` 1085, `transport/http.go` 950,
   `reports/http.go` 931; TSX `OrderForm` 739, `TimesheetPanel` 676, `ProductsSection` 646, `StoreReportPage` 604
   (extract `useStoreDay`, typed quantities instead of `${id}_${price}_calc` string keys). (M)
9. React-query keys: 104 literal keys; add a `keys.ts` factory per module with invalidation helpers. (S)
10. Observability: `slog` + request ID + JSON option (45 `log.Printf`, 0 slog); write-wait metric and slow-tx log
    on the single writer. (S–M)

### P3
11. Bundle: lazy-load OrderForm/Timesheet out of the 109 kB TransportPage chunk; check why HubNav is 56 kB.
12. Docs drift: `docs/API.md:41` names a non-existent «Адміністратор організації»; no `/orders` section; no ADR for
    the order desk / `core.Bookings` / dev-main split; `docs/modules/reports.md` mentions `submissions.go`.
13. Built-in «Підрозділ» role grants only `reports.submit`: a fresh install cannot order transport until an admin
    edits the role. Decide and document (or add a default grant).

---

## 4. What dev already improved (do not re-propose)
Home-first phone navigation and start screen by role (`app/routing/landing.ts:17-21`); bottom bar hidden on pages
with their own bar (`platform/shell/bottomNav.tsx`); compact phone sign-in; device setup deferred (second page or
3 min); audit section got a retry; order desk with 4 phone steps, autosave, revision check, hold countdown.
