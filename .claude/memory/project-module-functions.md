---
name: project-module-functions
description: What each slice and shell feature does (reports, transport, notifications, backups, sessions) and key rules
type: project
---

- **reports** (`reports.submit` org, `reports.review` platform, catalogue/settings perms): monthly store reports, product
  catalogue+prices, XLSX import/export, submit/lock/unlock with signatures. Submitting notifies `reports.review` holders.
  **Daily reports (2026-11-08, user request; user chose per-DAY submission over per-month):** each day saved/submitted/
  locked on its own (`report_days`, `report_day_items`, Go-owned); `report_items` = month aggregate rebuilt in the same tx;
  (undated bucket / months kept whole REMOVED 2026-11-08 with the legacy cleanup); month status derived (submitted when every day is); **owner 2026-11-08: only DAYS are lockable, the month is
  review-only** (month PATCH 409 for daily months, UI has no month lock); stores see days only, the month (sum) is a reviewer tab «За місяць» on
  /admin/reports (default tab «За день»); monthly PUT 409 on daily months;
  **Midnight close (2026-11-08, owner: "auto lock at midnight, notice for reviewer to punish the guilty"):**
  `core.Module.DayClose` (scheduler, every midnight in APP_TIMEZONE + at start, catch-up via `report_day_close`,
  first run closes NOTHING, only records yesterday; a restart mid-day closes/relocks nothing); draft/absent day -> locked (status submitted) + `missed=1` + `auto_locked_at`;
  reviewers notified; missed kept after late submission (`/admin/missed-days`, «Не надіслано вчасно» section);
  store cannot open a past day without a report (409 `closed`); reviewer-unlocked day relocks next midnight.
  **Owner: no days off** — every day is checked; **an empty day cannot be submitted** (422 + disabled button). **Only store-submitted days count** (`submittedByStore`: status
  submitted AND submitted_at>0) in revenue, «Лише надіслані», month status, register counts. `core.Services.Zone` = business zone; reports and
  transport `today()` use it (was time.Local = bug on UTC machines).
  **Removed 2026-11-08 (owner: "remove deprecated code" + one-time "clean all legacy"):** monthly `PUT` and `GET
  /store/reports/{period}` (available_periods now in the days DTO), month `PATCH /admin/reports/{id}`, `/admin/summary`
  redirect page, report_submissions/month signatures, undated bucket, Python migration check + snapshots, old password
  format, built-in org_admin role, migration notes, ADR 0002; contract fixture 02 now drives the day endpoints
  (runner normalises current-month dates and today inside text). Old monthly audit action names kept (old log rows).
  **Several employees per store:** shared server draft, `revision` check (409 names the colleague), «Востаннє
  зберіг(ла)», local draft restored only on the same revision; saves replace quantities (never add). submitted-only + dashboard revenue count submitted days (`statusItemsSQL`). Notification per submitted
  day. No daily reminder (not asked). Docs: `docs/modules/reports.md` «Daily reports».
- **transport** (`transport.orders.create` org, `.manage`/`.view_all` platform): orders per deceased with delivery and/or
  carriers part; statuses submitted->accepted->in_progress->done, rejected/cancelled, **bumped**. Car lock: same car
  (normalised number) within `CarLock`=2h of an active order -> 409 (crosses midnight). **Military** orders (`is_military`)
  bump ordinary orders (not other military ones, not in_progress); bumped order keeps data, desk edits -> back to submitted.
  **Dates & indication (2026-11-07, user request):** orders always had `service_date`, but the page showed one day only,
  so users thought dates were missing. Now: a 14-day strip (`DateStrip`, counts from `GET /transport/days`: total/open/
  attention, attention = submitted for `manage`, bumped for a desk), a red notice for open orders on past days (60 days
  back), «Попереду в роботі» chips for open orders up to 120 days ahead (paid now, buried in a week: must not get lost),
  timing badge per order (Терміново · сьогодні / Завтра / Післязавтра / Через N днів / Не закрито), groups «У роботі»
  (submitted, accepted, in_progress, bumped) vs «Закриті». Stored status codes unchanged; `in_progress` reads «В дорозі».
  Saving an order for another day jumps to that day. Open question for the user: a stored «оформлено/оплачено» status.
  Daily reminder (`DailyReminder`) to desks without an order for tomorrow. **Owner (2026-11-07): there is no 15:00 cutoff for orders**; `REMINDER_AT` (default 14:30) is just the reminder time. Never block late orders.
- **transport v2** (2026-11-08, plan `.claude/plans/transport-cargo.md` + its "Deviations / amendments"): tabs Замовлення/Продукція/Рейси/
  Автопарк. Fleet `transport_cars` (plate normalised: Latin lookalikes -> Cyrillic, standard `АА 1234 ВВ`, else `nonstandard`;
  `Startup` backfills plates from old orders insert-only). **Desk car REQUIRED on orders** (owner), picked from the fleet;
  carriers default «Той самий автомобіль»; dispatcher reassigns car/time/stops (`/assignment`); `car_required` 409 guard on
  accepted/in_progress. **Product requests**: catalogue from reports via `core.Module.Catalog`, **optional preferred car**,
  `unit_price_cents` snapshot of the latest price + totals; status derived (submitted/partial/planned/delivered, stored only
  submitted/cancelled/rejected); edit/cancel/reject only while nothing loaded. **Cargo** on an order (same org) or a goods-run
  stop; never above remaining (checked in the write tx); cancelled carriers free it. **Goods runs**: car required, multi-stop
  route, planned->in_progress->done|cancelled, editable while planned; car lock covers orders+runs; military never takes a
  run's car. Desk sees only its own stops/manifest of a run. No new permission codes; no 15:00 cutoff. Demo fleet: АА 1234 ВВ,
  ВС 5678 АА, КА 0101 КК, ЗСУ1234. Docs: `docs/modules/transport.md`, uk manual posibnyk/04, 05.
- **transport v3** (2026-12-06, owner request; contract `.claude/plans/transport-timesheet.md` + its Deviations): tabs
  Замовлення/Графік/Продукція/Рейси/Автопарк/Місця. **Places** `transport_places` (mourning_house/morgue/cemetery, unique
  name per kind, never deleted, only deactivated; «Місця» tab = manage; demo seeds 2 halls, 2 morgues, 3 cemeteries).
  **Ritual** (optional, between delivery and carriers): hall or morgue + start, **1 h** (`RitualLength`), must end by 24:00;
  with a delivery it cannot start before it. **Carriers** have NO own time with a ritual: carry = ritual end, departure =
  ritual place; final point REQUIRED (`cemetery` place or `cremation` = morgue place), stops optional, `cemetery_number`
  only on old rows. **Owner: one car booking** — same car for both parts = ONE block [delivery, carry + **2 h**) (`TripLength`),
  else 2 h per part; runs 2 h; touching ends free. Hall held by submitted/accepted/in_progress **and bumped**; a busy hall
  is 409 for everyone incl. military (checked before any bump). Order DTO: `ritual`, `carriers.final`, `time_from_ritual`,
  `trip_minutes`, `car_bookings`, `can_override`. **Schedule tab** `GET /transport/schedule?from=&days=` (default Monday in
  APP_TIMEZONE): resources (cars, halls, morgues) + bookings; desks see other divisions anonymised («Зайнято», hatched).
  **Override permission** `transport.orders.override` (platform, in no default role; sees all orders; «Коригувати»):
  `PUT /orders/{oid}/override` changes anything in any status incl. lengths/bearers/status, no busy/order/status checks,
  nobody bumped, reason required; logs event kind `override` (reason + one line per changed field), audit «змінено
  замовлення транспорту вручну», notifies the submitter; conflicts come back as `warnings`; no change = 422 «Нічого не
  змінено». `core.Module.Overview` got `now` (business zone). e2e covers ritual order, timesheet, hall refusal, places.
- **Notifications** (platform): `notifications` table, `platform.Notify/Recipients`, API list/read/read-all (own rows only);
  scheduler `web.RunScheduler` runs module reminders at `REMINDER_AT` (default 14:30) in `APP_TIMEZONE` (Europe/Kyiv),
  prunes old rows. Frontend bell polls every 20 s; device notifications go through the service worker (new Notification() throws on Android). **Web Push** (platform/webpush.go, web/push.go, sw.js): VAPID key in `<data>/vapid.key`, `push_subscriptions` table, dispatcher polls `pushed_at=0` every 3 s outside the write tx, stale rows (>10 min) retired unsent, allowlist of push hosts. `DeviceSetup` (first sign-in) asks notifications + install; shares a dialog slot with BiometricOffer. Real phone delivery was NOT tested in the sandbox. The permission is one shared store (`device/permission.ts`); a new interface = a new worker (server stamps sw.js with `LEGKYI_BUILD`), never `skipWaiting` on install: the page offers «Оновити». Taps reach the page as `legkyi:open` messages (`device/worker.ts`, `AppNotices`). Urgent push kinds: `core.Module.UrgentKinds`.
- **Backups** (store): UTC names `reports-YYYYMMDD-HHMMSSZ[-tag].db`, ordered by time in name; change detection by content
  fingerprint excluding volatile tables (sessions, devices, passkeys, notifications); snapshots (downloads) capped at 10
  outside `BACKUP_KEEP`; per-copy download endpoint validates names against the list.
- **Sessions/auth**: server-side sessions (hashed token), device tokens, passkeys, login rate limit, CSRF/same-origin guard.
  **Hardening 2026-12-06 (whole-app review, verified findings):** own password change needs `current_password` (login limiter,
  422 «Поточний пароль неправильний.», deletes the user's passkeys); adding a passkey >5 min after sign-in needs the current
  password (403 `password_required`, the form then asks for it; BiometricOffer right after sign-in unaffected); forced sign-outs
  (reset, own change, disable, end-all, end one session, revoked token) drop the user's push subscriptions (plain expiry does
  not); a division user manager cannot edit a stronger colleague (403); day quantities capped at 100 000; session period,
  management dashboard and transport overview use the business zone. Frontend: 401 after sign-in returns to /login, a failed
  session request shows a retry screen (not /login), network errors are Ukrainian, shared `ui/QueryError`.
- **system/update**: Cloudflare tunnel supervisor, health, self-update from GitHub Releases.
- **Technical health page** (2026-11-07): hub section «Стан програми» (`/admin/manage/health`, `platform.system.manage`),
  `GET /admin/system/metrics` (build/uptime/runtime/DB/disk/backups/jobs/push/sessions/HTTP counters; integrity verdict
  cached 10 min, `POST /admin/system/integrity-check` forces it). Backup health = the job's own `last_run_at`/`last_error`
  (`store.Backups.RunStatus`), NOT the newest file's age (copies are skipped when nothing changed). Background jobs record
  runs in `web.jobs`. 4xx are refusals (never red), 5xx are program faults. `system.FreeDisk` has unix and windows files.
  Business metrics belong on the separate management dashboard, not here.
- Overdue-orders banner is dispatcher-only (`transport.orders.manage`); military orders have their own dark shield pill.
- **Management dashboard** (2026-11-07): separate slice `internal/management` + `frontend/src/modules/management` (user asked for a
  separate module with its own view permission). Permission `management.dashboard.view` (platform scope, view-only; the
  administrator gets it at runtime from the registry, so no migration). `GET /dashboard?period=` is the only gate: reports.review
  or transport.manage do NOT open it. The module has no data; other modules supply blocks through `core.Module.Dashboard`
  (shell collects via `core.Services.Dashboard`). Generic renderer in the module: tiles, CSS bars, ranked lists, every value
  also as text. Money = submitted reports only, equals the summary grand total (tested against `/admin/summary`); drafts are a
  separate tile. Transport: orders belong to a month by service date; reply time = first `accepted`/`rejected` event (a desk
  cancel is not a reply); «зараз» tiles ignore the month. Contracts changed on purpose: `modules` of the session gained
  `management`, the administrator's permissions and the catalogue gained the new code. To use: create a «Керівництво» role with
  this one permission, platform scope, user without a division.
- **Error log** (2026-11-07): `system.LogRing` is the writer behind the standard `log` (installed first thing in `main`), keeps warnings/
  errors (classified by the words «failed»/«error»/«warning»: heuristic), merges repeats, redacts URLs, and mirrors to
  `<data>/logs/legkyi.log` (JSON lines, 0600, ~1 MB, one rotation, reloaded at start). `web.done(w, r, err)` logs every 5xx as
  `server error: METHOD /path: cause` and hands the cause to the `counted` middleware (health page «Останній збій»); panics are
  recovered into a logged 500. Page: health section «Журнал помилок і попереджень» (`GET /admin/system/logs`). Log lines stay
  informational; only a 5xx of the last 24 h and failed jobs turn the summary red. Cloudflared writes to its own file, not into this log.
- **Push check + versions** (2026-11-07): `POST /notifications/test` (bell button «Надіслати тестове сповіщення») lets each person check
  their own device with the app closed; the reply says whether the server pushes and how many of their devices subscribed. Dispatcher
  counters (`pushCounts`: sent/gone/failed + last failure) are on the health page. Delivery on a real phone was still NEVER verified
  in the sandbox. Only reminder that exists: «no order for tomorrow» at 14:30 plus order-event notifications; nothing reminds about
  an order due today or nags the dispatcher about unclosed orders (ask the user). Health page shows the release tag, or «без тега
  релізу» + git revision for local builds (never stamp `update.Tag` on dev builds: it switches self-update on), and the stack
  (Go, SQLite engine+driver, React, Vite, Tailwind; front-end versions injected by `vite.config.ts` as `__APP_STACK__`).
