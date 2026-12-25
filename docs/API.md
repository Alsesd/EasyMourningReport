# REST API v1

The web UI for administration and store reports uses a versioned, same-origin JSON API. Authentication is a signed session cookie (server-side sessions bound to a device cookie, see `docs/security.md`) or a passkey sign-in; there are no bearer tokens.

## Contract

- Base path: `/api/v1`
- Requests and responses use JSON except binary exports.
- Prices and calculated amounts are integer **cents** in DTOs. A product with `free_price: true` has no fixed price: (the field is left out for every other product) the order desk types the amount per line, and in the reports its `price_cents` is 100, so its quantity is the amount in whole hryvnias (left out of the totals of pieces). Send editable price values as strings (for example `"12.50"`) so decimal parsing remains server-side and supports comma decimals.
- Product DTO `month_prices_cents` is the full in-month timeline: the price at the start of the month followed by every price change, including a return to an earlier amount. `price_history` contains every saved history event, in chronological/sequence order.
- Every resource response is a DTO, not a database row. Password hashes and persistence-only fields are never exposed.
- The browser uses the existing signed session cookie. Unauthenticated requests return `401`, missing permissions return `403`, missing resources return `404`, conflicting state returns `409`, and invalid payloads return `422`.
- Unsafe methods (POST, PUT, PATCH, DELETE) require a same-origin `Origin` or `Referer` header. Browser `fetch` supplies the origin automatically for these requests.
- Outside `/api/v1` the server only serves the SPA, PWA files (`/manifest.webmanifest`, `/sw.js`, `/offline`) and the container health probe `GET /healthz`.

## Access control

Every endpoint names the permission codes it needs; holding any one of them is enough. Permissions come from roles (see `docs/architecture.md`). *Platform* permissions belong to staff accounts without an organisation; *organisation* permissions belong to members of one organisation and only ever reach that organisation's data. `GET /permissions` lists every code with its module, scope and Ukrainian label.

## Platform endpoints

| Method | Path | Permission | Purpose |
|---|---|---|---|
| POST | `/auth/login`, `/auth/logout` | — | Sign in / out |
| POST | `/auth/passkey/options`, `/auth/passkey` | — | Biometric (WebAuthn) sign-in: get a challenge, post the signed assertion |
| GET, POST, DELETE | `/passkeys`, `/passkeys/options`, `/passkeys/{id}` | any signed-in user | List, register (two steps) and remove your own passkeys. `POST /passkeys/options` `{current_password?}`: outside the 5 minutes after a sign-in the current password is required (`403` code `password_required` «Підтвердьте поточний пароль, щоб додати ключ доступу.»; a wrong one: `422` «Поточний пароль неправильний.», rate limited like the sign-in, `429`) |
| GET | `/session` | signed in | Identity, organisation, roles, effective `permissions`, installed `modules`, current period, configured IANA `time_zone` for the business calendar and `home_pages` (start pages of the user's roles, earliest-created role first; left out when none is set) |
| PUT | `/me/password` | signed in | Change own password: `{current_password, password}`. A wrong current password: `422` «Поточний пароль неправильний.» (rate limited like the sign-in: `429` with `Retry-After`; audited «невдале підтвердження пароля»). Ends every session (this browser gets a new one), deletes the user's passkeys and push subscriptions: «Ваш пароль змінено.» or, when keys were deleted, «Ваш пароль змінено. Ключі доступу видалено, додайте їх знову.» |
| GET | `/permissions` | `platform.roles.manage`, `platform.users.manage` or `org.users.manage` | Permission catalogue from all modules |
| GET | `/access-areas` | as `GET /permissions` | How the role editor groups the codes: `[{key, label, description, module, module_title, levels: [{key, label, description, codes, covers}]}]`. Presentation only: `/roles` still reads and writes plain codes |
| GET | `/organisations` | `platform.organisations.manage`, `platform.users.manage` or `platform.roles.manage` | Organisations with user counts and per-module `usage` |
| POST | `/organisations` | `platform.organisations.manage` | Create; optional `first_user` gets the built-in desk role «Підрозділ» (key `store`; created with the modules' default grants when a fresh database lacks it; the interface itself creates employees through `/users`; also needs `platform.users.manage`) |
| PUT | `/organisations/{id}` | `platform.organisations.manage` | Rename |
| DELETE | `/organisations/{id}` | `platform.organisations.manage` | Archive if any module holds data for it; otherwise delete it with its users and roles |
| POST | `/organisations/{id}/restore` | `platform.organisations.manage` | Restore |
| GET | `/users?organisation_id=&platform=` | `platform.users.manage` or `org.users.manage` | Accounts; organisation managers always get only their own organisation |
| POST | `/users` | same | Create; organisation managers can only create in their organisation and assign roles whose permissions they hold |
| PUT | `/users/{id}` | same | Login, name, organisation, roles, active flag. The last active administrator cannot be disabled or demoted; nobody can disable themselves |
| PUT | `/users/{id}/password` | same | Reset a password |
| DELETE | `/users/{id}` | same | Delete an account (audit-log rows keep the login) |
| GET | `/roles?organisation_id=` | `platform.roles.manage`, `platform.users.manage` or `org.users.manage` | All roles for platform managers; assignable roles otherwise |
| POST / PUT / DELETE | `/roles`, `/roles/{id}` | `platform.roles.manage` | Custom roles. Built-in roles cannot be deleted; «Адміністратор» always holds every platform-scope permission. Any role takes an optional `home_page` (an app path such as `/admin/reports`; `""` = automatic; omitted on PUT = unchanged) |
| GET | `/admin/log-actions`, `/admin/logs?login=&action=&from=&to=&before=&limit=200` | `platform.audit.view` | Audit-log filter values and entries, newest first. `from`/`to` are whole days (`YYYY-MM-DD` in `APP_TIMEZONE`, both included; malformed → `422`); `before` is the last id shown, for the next page; `limit` 1–500 |
| GET | `/admin/overview` | signed in | «Адміністрування» overview: account counts, tunnel, database health, recent activity, module figures. Each part is present only when the caller may see it |
| GET | `/dashboard` | `management.dashboard.view` | Management dashboard for `period` (`YYYY-MM`, default current month): `{period, blocks: [{key, title, description, tiles, series, lists}]}`. The `management` module serves it; the blocks are supplied by the other modules (reports: revenue, drafts, submission rate, 12-month series, divisions, top products; transport: month figures and the present). The permission is view-only and is the only gate: holding `reports.review` or `transport.orders.manage` does not open it. Figures carry a unit (`count`, `money_cents`, `percent`, `minutes`). Revenue counts submitted reports only and equals the summary's grand total; drafts are a separate tile. A transport order belongs to the month of its service date |
| GET | `/admin/tunnel` | `platform.system.manage` | Tunnel status: `state` is disabled, stopped, starting, running or error; `public_url`; `has_token` (the token itself is never returned) |
| POST | `/admin/tunnel` | `platform.system.manage` | `{confirm_public: true, token?, autostart}`. Starts cloudflared; a token is saved for later starts. `503` with `detail` if it cannot start |
| PUT | `/admin/tunnel/autostart` | `platform.system.manage` | `{enabled}`: start the tunnel with the app |
| GET | `/admin/sessions` | `platform.users.manage` | Every signed-in device of every employee: user, organisation, device (browser · system), address, sign-in time, last activity (refreshed about every 10 minutes), `current` for the caller's own |
| DELETE | `/admin/sessions/{id}` | `platform.users.manage` | End one session (audit: «завершено сеанс користувача») |
| DELETE | `/admin/sessions?user_id=N` | `platform.users.manage` | Sign a user out of every device |
| GET | `/admin/update` | `platform.system.manage` | Update status: `enabled` (stamped release build), `auto`, `current`/`latest` tags, `available`, `state` (idle, checking, downloading, restarting, error), `last_checked`, `error`, `writable` |
| POST | `/admin/update/check` | `platform.system.manage` | Ask GitHub for the latest release now; `409` when this is not a release build |
| POST | `/admin/update/apply` | `platform.system.manage` | Start installing the newest release in the background and restart; returns at once with `state: downloading`; `409` when there is nothing newer or an install is running |
| DELETE | `/admin/tunnel` | `platform.system.manage` | Disconnect now (autostart preference unchanged) |
| GET | `/admin/backups?limit=20` | `platform.system.manage` | Newest backups: name, size, time |
| GET | `/push/key` | any signed-in user | The server's VAPID public key (base64url); `""` when Web Push is not configured |
| POST | `/push/subscriptions` | any signed-in user | A browser `PushSubscription` (`{endpoint, keys: {p256dh, auth}, enable?, replaces?}`) → a `PushDevice` `{id, device, current, state, last_ok_at, synced_at}` (`state`: `ok`, `unconfirmed`, `failing`, `muted`; `current` = registered from the caller's own session). The endpoint must be https on port 443 at a known push service (Google, Mozilla, Apple, Windows), never an IP address; `422` for a bad subscription, `404` when push is off. A browser registered by someone else moves to the caller with confirmation, mute and failures reset and its pending deliveries deleted. A muted device stays muted on a plain sync; `enable: true` unmutes it. `replaces`: the caller's own previous endpoint of this browser; its confirmation and mute move to the new row and the old row goes (another user's endpoint is ignored). At most 20 devices per user, the least recently synced go first |
| DELETE | `/push/subscriptions?endpoint=` | any signed-in user | Remove the caller's own subscription (idempotent; the page does it before signing out; signing out also deletes it on the server) |
| GET | `/push/devices` | any signed-in user | The caller's devices as `PushDevice[]`, muted ones left out |
| DELETE | `/push/devices/{did}` | any signed-in user | Remove a device from the list by muting it (the browser registers itself on every load, so the row stays); its pending deliveries are deleted. `404` when it is not the caller's |
| POST | `/push/devices/{did}/test` | any signed-in user | Send a test notification to that one device (bell row plus one delivery that lives 10 minutes; the pushed link is `/?push-ok=1`). `429` with `Retry-After` within 10 s of that device's previous test, `404` when it is muted, not the caller's or push is off |
| POST | `/push/devices/{did}/confirm` | any signed-in user | A person saw a message arrive on the device: sets its confirmation → `PushDevice` (`404` muted or not the caller's) |
| GET | `/admin/push/coverage` | `platform.users.manage` | `{push_configured, users: [{user_id, login, full_name, organisation: {id, name}\|null, devices}]}`: active users without a working device (not muted, confirmed, no failed sends); `devices` = their unmuted devices |
| GET | `/notifications?limit=30` | any signed-in user | The caller's own notifications, newest first, with the unread count across all |
| POST | `/notifications/{id}/read` | any signed-in user | Mark one of the caller's notifications read (someone else's id changes nothing); answers with the refreshed list |
| POST | `/notifications/test` | signed in | Sends the caller a test notification (bell and, where this device subscribed, Web Push), once a minute at most: `{push_configured, devices}`. For checking that a phone receives messages with the app closed |
| POST | `/notifications/read-all` | any signed-in user | Mark all of the caller's notifications read; answers with the refreshed list |
| GET | `/admin/system/health` | `platform.system.manage` | Integrity check result, journal mode, database size, backup count and time, schedule |
| GET | `/admin/system/metrics` | `platform.system.manage` | Technical health for the «Стан програми» page: build (release tag, or for a build without a tag the git revision the compiler recorded and whether the tree was modified; Go and SQLite engine and driver versions) and uptime, runtime, database (file/WAL size, pages, free pages, row counts of the main tables), disk, backups (`last_run_at`/`last_error`/`run_overdue`: the job's own record, because a copy is skipped when nothing changed), background jobs, push (subscriptions, backlog = notifications not yet fanned out plus deliveries still to send or retry, browsers reached / failed / cancelled since start, last failure), live sessions, HTTP counters since start (`client_errors` = 4xx refusals, `server_errors` = 5xx faults). The integrity verdict is cached for 10 minutes, so the page can poll |
| POST | `/admin/system/integrity-check` | `platform.system.manage` | Runs `quick_check` now: `{verdict, ok, checked_at}` |
| GET | `/admin/system/logs` | `platform.system.manage` | Recent warnings and errors of the program's own log (`level=error` or `warning`, `limit` up to 300): `{entries: [{at, level, message, count}], errors_24h, warnings_24h, persisted}`. Identical consecutive lines are merged (`count`), URLs are reduced to their host. Entries are also kept in `<data>/logs/legkyi.log` (0600, about 1 MB, one rotation) and reloaded at start. Every 500 response is logged as `server error: METHOD /path: cause` (no query string) and its cause is `last_server_error.message` in the metrics; a panic in a handler becomes a logged 500. Level comes from the words of the message («failed», «error», «warning»): a heuristic, because the standard log has no levels |
| GET | `/admin/backups/{name}/download` | `platform.system.manage` | Download one listed copy (`404` for a name that is not in the list) |
| GET | `/admin/backup/download` | `platform.system.manage` | Take a fresh verified snapshot and download it (`500` if it cannot be made; the live file is never streamed) |

## Reports module endpoints

| Method | Path | Permission | Purpose |
|---|---|---|---|
| GET | `/admin/reports?period=YYYY-MM` | `reports.review` | Reports of all visible organisations for a month, including missing submissions |
| GET | `/admin/reports/{id}` | `reports.review` | Report detail |
| GET | `/store/reports/{period}/days` | `reports.submit` (organisation member) | The month's days (`{day, status, total_cents, item_count, missed, auto_locked_at?, submission?, locked?}`), month status and total, `first_day`/`last_day`/`today`, and `available_periods` (the months the store can open) |
| GET | `/store/reports/{period}/days/{day}` | `reports.submit` (organisation member) | One day's form (`day` is `YYYY-MM-DD` inside the month and not in the future) |
| PUT | `/store/reports/{period}/days/{day}` | `reports.submit` (organisation member) | Save the day as a draft or submit it (`{action, quantities, revision?}`). With `revision` (the day's `revision` as loaded) a save over a colleague's newer change answers `409` naming who saved; the response's `saved` names the last employee who saved. `409` also when the day is submitted or locked, when it is a past day without a report (closed at midnight) or when products or prices changed meanwhile; `422` for a submit without a single quantity or for a future day; `403` for a month the store cannot open. The month's `report_items` become the sum of its days |
| GET | `/admin/reports/{id}/days` | `reports.review` | The report's days (same shape as the store's) |
| GET | `/admin/reports/{id}/days/{day}` | `reports.review` | One day of the report |
| PATCH | `/admin/reports/{id}/days/{day}` | `reports.review` | Lock/unlock one day (`{status, reason?}`, `reason` up to 300 characters, kept in the audit log). Unlocking notifies the division's `reports.submit` holders with the reason and a link to the day; The month itself has no write endpoint: it is review-only |
| GET | `/admin/daily-reports?day=YYYY-MM-DD` | `reports.review` | Every organisation's state and total for one day |
| POST | `/admin/reports/{id}/days/{day}/clear-missed` | `reports.review` | No body. Returns the day. Clears only its missed flag, once, in the same transaction as the audit entry. Missing day returns 404. Repeat calls return the unchanged day. |
| GET | `/admin/missed-days?period=YYYY-MM` | `reports.review` | Per store, the outstanding missed days of the month (`days`) and which of them were submitted later (`late`). Day responses carry `missed`, `auto_locked_at` (when closed at midnight) and, for a store's past day without a report, `closed` |
| GET | `/admin/summary?period=YYYY-MM&submitted_only=false` | `reports.review` | Summary DTO and totals; `?day=YYYY-MM-DD` instead of `period` gives one day (`day` in the response) |
| GET | `/admin/summary.xlsx?period=YYYY-MM&submitted_only=false` | `reports.review` | Summary as an Excel workbook; also takes `?day=` |
| GET | `/admin/products?period=YYYY-MM` | `reports.catalog.manage` | Product DTOs, usage counts, the current-month price timeline, and full price history |
| POST | `/admin/products` | `reports.catalog.manage` | Create product; optional `kind`: `goods` (default) or `service`; `free_price: true` makes a product without a fixed price (`price` is then not needed) |
| POST | `/admin/products/import` | `reports.catalog.manage` | Bounded `.xlsx` import (multipart) with a message DTO |
| PUT | `/admin/products/{id}`, `/admin/products/{id}/price` | `reports.catalog.manage` | Update name/active state and optional `kind` (left out = unchanged; a change is named in the audit line) and `free_price` (likewise); change price (`409` for a free-price product) |
| DELETE | `/admin/products/{id}` | `reports.catalog.manage` | Archive products with report history; otherwise delete |
| POST | `/admin/products/{id}/restore` | `reports.catalog.manage` | Restore an archived product |
| GET | `/reports/settings` | `reports.settings.manage` | Per-organisation report options and report counts |
| PUT | `/reports/settings/{organisation_id}` | `reports.settings.manage` | Turn the «По розрахунку» calculation quantity on or off |

## Transport module endpoints

Permissions: `transport.orders.create` (organisation: a desk's own orders and product requests, the fleet list),
`transport.orders.manage` (platform: everything, including the fleet, places, cargo, runs and assignment),
`transport.orders.view_all` (platform: read-only everything) and `transport.orders.override` (platform: sees every
order and rewrites any of them through `PUT /transport/orders/{id}/override`, without the occupancy, time-order and
status checks; in no default role). "any transport permission" below means create, view_all, manage or override.
Shapes used below:

```
Car        {id, plate, display, nonstandard, label, active}       // plate normalised (АА1234ВВ), display «АА 1234 ВВ»
CargoLine  {id, item_id, request_id, organisation_id, organisation_name, product_name, quantity,
            unit_price_cents|null, total_cents|null}
Manifest   [{organisation_id, organisation_name, place, lines: CargoLine[]}]   // per destination, route order
Request    {id, organisation_id, organisation_name, need_date, deceased, notes, status, reply_note,
            submitted_by_name, created_at, updated_at, car: Car|null, total_cents,
            items: [{id, product_id, product_name, quantity, loaded, remaining, unit_price_cents|null, total_cents|null,
                     carriers: [{kind: "order"|"run", id, car_display, time, status, quantity}]}]}
Place      {id, kind: "mourning_house"|"morgue"|"cemetery", name, address, note, active}
Order      {id, kind: "deceased", organisation: {id, name}, service_date, deceased, notes, same_car, military, status,
            reply_note, sort_time, submitted_by, created_at, updated_at, can_edit, next_statuses, events, cargo: Manifest,
            delivery: {car_number, car_id|null, departure, time, destination, stops}|null,
            ritual: {place_id|null, place, place_kind: "mourning_house"|"morgue"|"", time, end, minutes}|null,
            carriers: {car_number, car_id|null, departure, count, time, cemetery_number, stops, bearers,
                       final: {kind: "cemetery"|"cremation", place_id|null, place}|null, time_from_ritual}|null,
            trip_minutes, can_override,
            car_bookings: [{car_number, car_id|null, start, end, part: "route"|"delivery"|"carry"}]}
            // car_bookings times "YYYY-MM-DDTHH:MM" (wall clock, may be the next day); ritual.end may be "24:00";
            // carriers.final is null on old rows (they show cemetery_number); car_bookings is empty unless the
            // order holds its car (submitted, accepted, in_progress) or is done
Run        {id, kind: "goods", service_date, car: Car, time, departure, notes, status, created_by_name, created_at,
            updated_at, stops: [{id, position, organisation_id, organisation_name, place}], manifest: Manifest}
```

Plates are normalised (trimmed, upper case, no spaces/dashes/dots, Latin lookalikes A B C E H I K M O P T X turned into
Cyrillic). A standard plate is `^[АВЕІКМНОРСТХ]{2}\d{4}[АВЕІКМНОРСТХ]{2}$`; others need `nonstandard: true`.

Bookings (docs/modules/transport.md): a car trip is 2 h, a ritual 1 h. One car for the delivery and the carrying is
booked as ONE block from the pickup until 2 h after the carrying starts (`route`); two cars get `delivery`
`[T_d, T_d+2h)` and `carry` `[T_carry, T_carry+2h)`; a goods run `[T, T+2h)`; the ritual's place `[T_r, T_r+1h)`.
Touching ends are free; the neighbouring days are read (blocks cross midnight). Cars are compared by normalised plate
and held by submitted / accepted / in_progress orders and planned / in_progress runs; places by id, held by bumped
orders too. A busy car: `409` «Авто АА 1234 ВВ уже зайняте: 09:00–13:00. Оберіть інший час або авто.»; a busy place
(for everybody, a military order too, checked before anything is bumped): `409` «Зал «…» уже зайнятий: 10:00–11:00. …»
(a mourning house; a name that already starts with «Зал» is not wrapped: «Зал прощання «Світлиця» уже зайнятий: …») or
«Місце «…» уже зайняте: …» (a morgue). A time on the neighbouring day is marked: «00:30 (наступного дня)–02:30
(наступного дня)», «23:30 (напередодні)–01:30».

| Method | Path | Permission | Purpose |
|---|---|---|---|
| GET | `/transport/status` | any transport permission | `{ready, message}` |
| GET | `/transport/orders` | any transport permission | The day's orders (`date`, default today) or a range (`from`, `to`), chronological; `status`; staff may add `organisation_id`. A desk sees only its organisation. Order JSON: `kind: "deceased"`, `delivery.car_id`/`carriers.car_id` (fleet car or `null`), `cargo: Manifest` (one entry, the order's organisation) |
| GET | `/transport/days` | same | Counts per day for the date strip (`date`, or `from` and `to`, same scoping as the list): `{date, total, open, attention, military_open, by_status, requests_open, runs}`. `open` = submitted, accepted, in_progress, bumped; `attention` = submitted for a dispatcher, bumped for a desk; `military_open` = open military orders; `requests_open` = product requests needed that day that are not fully planned; `runs` = goods runs of the day that are not cancelled (a desk counts runs with its stop). Days with only requests or runs are listed too |
| GET | `/transport/orders/{id}` | same | One order; `events` (history) for staff and for the desk's own orders; in a `bumped` event a desk gets no `user_name` |
| POST | `/transport/orders` | `transport.orders.create` (organisation member) | `{service_date, deceased, notes?, military?: bool, delivery?: {car_id?, car_number?, departure, time, destination?, stops?}, ritual?: {place_id, time}|null, carriers?: {car_id?, car_number?, departure?, count: 4 or 6, time?, stops?, final: {kind: "cemetery"|"cremation", place_id}, same_car?}}`; at least one of delivery / carriers (a ritual alone: `422`); signed with the submitting employee. Each part needs a car: `car_id` from the fleet (wins), or a legacy `car_number` that names a fleet car or is a standard plate; missing or invalid → `422` at `delivery.car_number`/`carriers.car_number`. `carriers.same_car: true` copies the delivery's car. **Ritual**: an active mourning house or morgue (`422` at `ritual.place_id`; an edit may keep its own deactivated place), ends by 24:00 (`422` at `ritual.time` «Прощання має закінчитися до півночі»), not before the delivery (`422` at `ritual.time` «Прощання не може початися раніше, ніж авто забере померлого (ГГ:ХХ)»). `delivery.destination` defaults to the ritual place. **Carriers**: `final` is required (`422` at `carriers.final`: cemetery → a cemetery place, cremation → a morgue place, active unless the order already has it); `stops` optional; `cemetery_number` is no longer read. With a ritual the carrying time is its end and the departure its place (inputs ignored; a ritual ending at 24:00 leaves no time to carry: `422` at `ritual.time`). Without a ritual `time` is required, and with the same car not before the delivery (`422` at `carriers.time` «Винос тим самим авто не може бути раніше доставки (ГГ:ХХ)»); `departure` defaults to the delivery's destination. `409` when a car or place is busy (see Bookings above); `military: true` takes the car from an ordinary order, which becomes `bumped` and keeps its place (never from a goods run, a military or an in-progress order: `409`) |
| PUT | `/transport/orders/{id}` | `transport.orders.create` | Same body and rules; replace the content while the status is `submitted` or `bumped` (`409` after the reply, or when a car or place is busy; a bumped order goes back to `submitted` and its reply note is cleared) |
| POST | `/transport/orders/{id}/cancel` | `transport.orders.create` | Cancel while `submitted` or `bumped` |
| POST | `/transport/orders/{id}/status` | `transport.orders.manage` | `{status: accepted, in_progress, done or rejected; note?}`; `409` for a transition that is not allowed, `409 {"detail", "code": "car_required"}` when moving to accepted/in_progress while a present part has no car, `422` when rejecting without a note |
| PUT | `/transport/orders/{id}/bearers` | `transport.orders.manage` | `{names: [..]}`: the men assigned to the carriers part (at most the ordered crew of 4 or 6); `409` without carriers or for a rejected/cancelled order |
| PATCH | `/transport/orders/{id}/assignment` | `transport.orders.manage` | Open orders only: `{delivery?: {car_id?, time?, stops?}, ritual?: {place_id?, time?}, carriers?: {car_id?, time?, stops?, same_car?}}`; absent fields keep their value; a part the order does not have → `409` «У замовленні немає такої частини.». With a ritual `carriers.time` → `422` at `carriers.time` «Час виносу визначає прощання: змініть час прощання» (the carrying follows the ritual's end and place). The same time-order rules and bookings as for the desk apply (`422`, `409`). A bumped order that gets a car goes back to `submitted` (reply note cleared). History kind `assignment` |
| PUT | `/transport/orders/{id}/override` | `transport.orders.override` | The order body plus `status` (any of the 7, required), `ritual_minutes?` (15–600; default the order's, 60), `trip_minutes?` (15–720; default the order's, 120), `bearers?: string[]` (absent = keep; at most `count`), `reason` (3–500, required). Shape checks only: valid date and times, crew 4/6, at least one of delivery/carriers, cars in the fleet (active or not) or a free-text number, places of the right kind (active or not). No occupancy, time-order, status or lock checks; nobody is bumped. `carriers.time` is used as given (even with a ritual); empty with a ritual → computed. `carriers.final` may be left out (the order keeps its own). Stores everything in one transaction; history kind `override` with the note «reason» + one line per changed field («Час доставки: 09:00 → 10:00», «Статус: Надіслано → Прийнято», «Прощання: — → Зал №2, 10:00»); audit «змінено замовлення транспорту вручну» (`організація · померлий · день · reason`); the submitting employee is notified («Замовлення змінено вручну»). Nothing changed → `422` «Нічого не змінено». → `{order: Order, warnings: string[]}`: the conflicts the new content has for what its status holds (worded like the `409`s), not enforced |
| PUT | `/transport/orders/{id}/cargo` | `transport.orders.manage` | `{lines: [{item_id, quantity}]}` replaces the order's cargo (open orders; `[]` clears). Items must belong to the order's organisation (`422`), their request must not be cancelled/rejected (`409`), quantity ≤ remaining (`422`, computed in the write transaction, the order's own earlier lines excluded). The desk is notified |
| GET | `/transport/cars` | any transport permission | `{items: Car[]}` active cars by plate; `all=1` includes inactive ones (manage only) |
| POST | `/transport/cars` | `transport.orders.manage` | `{plate, nonstandard?, label?}` → Car; `422` at `plate` when invalid; `409` for a duplicate |
| PATCH | `/transport/cars/{id}` | `transport.orders.manage` | `{label?, active?}` → Car |
| GET | `/transport/places` | any transport permission | `{items: Place[]}`: mourning houses, morgues, cemeteries (in that order), then by name; inactive included (pickers filter) |
| POST | `/transport/places` | `transport.orders.manage` | `{kind, name (2–200, spaces collapsed), address? (≤300), note? (≤300)}` → Place; a duplicate name within the kind (case and spaces ignored) → `409` «Таке місце вже є в списку.». Audit «додано місце» |
| PATCH | `/transport/places/{id}` | `transport.orders.manage` | `{name?, address?, note?, active?}` → Place (the kind cannot change; places are never deleted). Audit «змінено місце» |
| GET | `/transport/schedule` | any transport permission | The time sheet: `from` (YYYY-MM-DD, default the Monday of this week in `APP_TIMEZONE`), `days` (1–14, default 7) → `{from, to (inclusive), trip_minutes: 120, ritual_minutes: 60, resources: [{key: "car:12"|"plate:АА1234ВВ"|"place:3", kind: "car"|"mourning_house"|"morgue", id|null, label, note, active}], bookings: [{resource, start, end, part: "route"|"delivery"|"carry"|"ritual"|"run", source: "order"|"run", id, status, military, mine, organisation, title, holds}]}`. Resources: active cars, then inactive cars and free-text plates with a booking in the range, active mourning houses, active morgues (plus inactive ones with a booking). Bookings: orders of the range ± one day whose blocks intersect it (submitted, accepted, in_progress, done; bumped only its ritual), runs planned / in_progress / done; cancelled and rejected never. `holds` = blocks new bookings (false for done). A desk sees other organisations' bookings with `organisation: ""`, `title: ""`; `mine` = the caller's organisation (false for staff); runs show «Рейс продукції» to staff and to desks with a stop on them |
| GET | `/transport/catalog` | any transport permission | `{items: [{id, name, price_cents|null}]}`: active, not archived products by name with the latest actual price (from the reports module through `core`); `ETag`, `If-None-Match` → `304` |
| GET | `/transport/product-requests` | any transport permission | `{items: Request[]}`. `date` (default today) = need date; `open=1` = requests still `submitted` or `partial` needed up to 120 days after `date`. A desk sees its organisation; staff may add `organisation_id` |
| POST | `/transport/product-requests` | `transport.orders.create` (member) | `{need_date, deceased?, notes?, car_id?: number|null, items: [{product_id, quantity}]}` → Request. Products must be in the catalogue; the same product twice is one line; `unit_price_cents` is snapshotted from the catalogue. `car_id` is only a preference and creates no cargo. Dispatchers are notified |
| PATCH | `/transport/product-requests/{id}` | `transport.orders.create` (own organisation) | Same body; only while `submitted` (nothing loaded), else `409`. Optional `updated_at` (as the form was opened): `409` when the request changed since. Prices are snapshotted again |
| POST | `/transport/product-requests/{id}/cancel` | `transport.orders.create` (own organisation) | Only while nothing is loaded (`409`) |
| POST | `/transport/product-requests/{id}/reject` | `transport.orders.manage` | `{note}` (required, `422`); only while nothing is loaded (`409`). The desk is notified |
| GET | `/transport/runs` | any transport permission | `{items: Run[]}` of `date` (default today). A desk sees runs with a stop of its organisation, and only its own stops and manifest |
| POST | `/transport/runs` | `transport.orders.manage` | `{service_date, car_id, time, departure? (default «Склад»), notes?, stops: [{organisation_id, place? (default the organisation's name), lines?: [{item_id, quantity}]}]}` → Run (`planned`). At least one stop; items only at their own organisation's stop; car lock applies. Desks with cargo are notified |
| PATCH | `/transport/runs/{id}` | `transport.orders.manage` | Same body, while `planned` (`409` otherwise); replaces stops and cargo |
| POST | `/transport/runs/{id}/status` | `transport.orders.manage` | `{status, note?}`: planned → in_progress or cancelled, in_progress → done or cancelled (`409` otherwise). The note goes only into the desks' notification |
| GET | `/transport/board` | view_all, manage or override | `{orders: Order[], runs: Run[], open_requests: Request[], cars: Car[]}` for `date` (default today) |

Request status is derived: `submitted` (nothing loaded), `partial`, `planned` (all quantities loaded), `delivered`
(all loaded and every carrier `done`), `cancelled`, `rejected`. Cargo on a rejected/cancelled order or a cancelled run
does not count as loaded. Money is integer cents; a request's `total_cents` sums the priced items.

## Orders module endpoints

Installed in every build. Codes: `orders.create`, `orders.view`, `orders.prepare` (organisation),
`orders.view_all` and `orders.settings.manage` (platform); behaviour in [modules/orders.md](modules/orders.md). "Desk" below means `orders.create` and
membership of a division; a desk reaches only its own division's orders, anything else answers `404`.

```
Body       {revision, service_date, deceased, notes, military, booking: Booking, details: Details,
            items: [{id?, product_id, quantity, ready_by?, refresh_price?, unit_price_cents?}]}
            // the whole content: a field left out is cleared, a line left out is removed. id = an existing line;
            // name, kind and price come from the catalogue (kept as they were unless refresh_price: true);
            // unit_price_cents is taken only for a free_price product, ignored for any other
Booking    {ritual: {place_id, start}|null, delivery: Trip|null, carriers: Trip|null, same_car}
Trip       {place_id, departure, destination, final_kind: "cemetery"|"cremation"|"", time, car_id, count: 4|6|0}
Details    {contract_no, provider_id (0: the division's own order), customer, certificate, certificate_issuer,
            death_cause, contact, contact_reserve, address, cemetery_id, street, row, sector, plot, burial_time, grave_size,
            burial_kind, goods_address, goods_time, body_address, body_time, service_address, service_time, marker,
            ribbons: string[] (up to 10), other, payment: "cash"|"cashless"|"", receipt_no, receipt_date, signer}
            // contract_no ≤ 20, grave_size ≤ 100, burial_kind ≤ 200 characters; signer is the server's: whatever the body
            // sends is ignored, «Готово» sets it to the placing employee's name as initials («Т.П.Люлько») and it never changes after; an empty grave_size or
            // burial_kind prints the form's own wording («стандартний», «закопування в могилі труни з тілом померлого»)
            // death_cause, contact, contact_reserve and address are for the desk: no contract prints them; answers add cemetery, cemetery_address and provider: the server's snapshot of the
            // chosen place and private provider, kept when they are renamed or archived later
Order      {id, status: "draft"|"placed"|"cancelled", organisation_id, organisation_name, service_date, deceased, notes,
            military, booking, details, items: Item[], goods_sum_cents, services_sum_cents, sum_cents, goods_count,
            prepared_count, first_time, revision, created_by, updated_by, updated_at, placed_at, hold_until|null,
            reserved (the slot is booked ahead, hold_until is the end of the service date), reservation: {place_id, name,
            start, end}|null (the hall really kept; null: a slot without a hall), reserve_note? (why a changed choice did not
            move it), short (placed, its hall or cars not chosen yet), stale (a draft untouched for 7 days),
            problems: [{field, message, later}] (what keeps a draft from «Готово»; later: the order is placed without it
            and reminded of; on a short order: what is still to choose),
            transport: {status, status_label, ritual, delivery, carriers, changes: string[],
             needs_action, note}|null (the live booking; `needs_action`: rejected or lost its car, `note` says why),
            history?: [{at, user_name, kind, note, lines}], hold_dropped?, mine}
Item       {id, kind: "goods"|"service", product_id, name, unit_price_cents, quantity, ready_by, prepared_at, prepared_by,
            sum_cents, catalog_price_cents|null, free_price?, due, overdue}
```

Times of events (`updated_at`, `placed_at`, `hold_until`, `prepared_at`, history `at`) are Unix seconds, `0` = never.
Common errors: malformed content → `422` with field paths (`body.booking.delivery.time`, `body.items.0.quantity`);
`revision` missing → `422`; `revision` older than the order's → `409` code `revision_conflict` naming the colleague; an
order in the wrong status → `409`; a taken hall or car → `409` with transport's text and
code `busy`, or `busy_ritual` / `busy_delivery` / `busy_carriers` when the clashing part is known; no module that books cars → `409` «Модуль транспорту не встановлено…».
Lists take `from` (default today in `APP_TIMEZONE`; malformed → `400`) and `days` (1–31, default 7) and answer
`{from, to, items}`. They cover the caller's division; `orders.view_all` sees every division, or one with `organisation_id`.

| Method | Path | Access | Purpose |
|---|---|---|---|
| GET | `/orders` | any `orders.*` code | Placed orders of the range (`status=all` adds cancelled ones), by date and first booked time. `status=action`: every order from today on (a year ahead, `from`/`days` ignored) whose transport was refused or lost its car, or that is still `short` |
| GET | `/orders/{id}` | any `orders.*` code | One order with its history. Someone else's division (without `orders.view_all`) and a draft for anyone but its own desk → `404` |
| GET | `/orders/{id}/contract.xlsx` | any `orders.*` code | The contract as an Excel file in the grid of the owner's paper form (same values as the printed contract, a draft marked «ЧЕРНЕТКА»), `dogovir-<contract_no or id>.xlsx`; who may download it is who may read the order (`404` otherwise) |
| GET | `/orders/catalog` | any `orders.*` code | `{goods: [...], services: [...], bookings, providers: [{id, name, archived}] (active private providers), next_number (the contract number the division's next order gets; "" while typed by hand)}`: the active catalogue split by product `kind` (`id`, `name`, `price_cents` or null); `bookings` says whether a module that books cars and places is installed |
| GET | `/orders/preparation` | any `orders.*` code | Placed orders of the range that have goods, by date and first booked time; `unready=1` leaves out the fully prepared ones |
| GET | `/orders/rituals` | any `orders.*` code | The schedule: everything that takes a hall or a time in the range. `kind`: `order` (placed), `reservation` (booked ahead, `place_id: 0` without a hall), `hold` (a draft's 20 minutes), `transport` (made in the transport form; `order_id: 0`), `busy` (another division's). `{kind, provider, contact, order_id, date, start, end, place_id, place, deceased, organisation, status, status_label, route, cars, sum_cents, items_count, prepared: "2/5", mine, hidden}`. Another division's ritual comes with `hidden: true` and only its time and place |
| GET | `/orders/availability` | desk | `date` (required, else `400`), `order?` (its own hold counts as `mine`): `{date, step_minutes, ritual_minutes, trip_minutes, places: [{id, kind, name, address, busy, free_starts}], cars: [{id, plate, label, busy}]}`, `busy: [{start, end, hold, mine, label}]` (`label` is empty for other divisions) |
| GET | `/orders/drafts` | desk | `{items: Order[]}`: the division's drafts, last changed first, without history |
| POST | `/orders/drafts` | desk | A new draft from `Body` without `revision` (`service_date` defaults to today) → `201`. `client_key?` (8–64 of `A-Z a-z 0-9 _ -`, chosen by the device): when the same user already made a draft with that key it is returned (`200`, the body saved over it while its revision is 1) instead of a second one; a malformed key → `422` |
| PUT | `/orders/{id}/draft` | desk | Autosave: `Body`. Incomplete content is accepted and listed in `problems`. Changing the date or the booking releases a live 20-minute hold (`hold_dropped: true`). A slot booked ahead moves with the choice; when the new one is taken the old one stays and `reserve_note` says so |
| POST | `/orders/{id}/hold` | desk | No body. Reserves the draft's saved hall and cars for 20 minutes, or extends the hold to 20 minutes from now; nothing chosen to reserve → `422`; a slot booked ahead → `409` |
| POST | `/orders/{id}/reserve` | desk | No body. Books the draft's slot ahead: needs a start time and a name or contact (`422`). A chosen hall is kept to the end of the service date (never a car); without a hall the slot only stands in the schedule. A past date → `422`, a taken hall → `409`. `POST /orders/drafts` with `reserve: true` does both at once |
| POST | `/orders/{id}/settle` | desk | An order without a hall or cars needs nothing more: ends its reminders. A chosen delivery or carrying-out that is not booked → `409` |
| DELETE | `/orders/{id}/hold` | desk | Releases the hold; harmless when there is none |
| POST | `/orders/{id}/complete` | desk | «Готово»: `{revision}`. Needs what makes the contract valid to sign: `contract_no` (unless given automatically), `customer`, `deceased`, `certificate`, `cemetery_id` and `burial_time` (not for a cremation), `service_address` (or a chosen hall), at least one priced line. `details.signer` becomes the caller's name as initials (full name, else login: three words read as surname, name, patronymic → «Т.П.Люлько», two as name, surname → «І.Коваль», anything else as it is) and stays. Transport is booked if its choice is complete; else a chosen hall is kept and the order is `short`. An empty `contract_no` is numbered when the division's numbers are automatic; a number the division already uses → `422`. The order becomes `placed` and its cars and hall are booked in one transaction; anything missing → `422` with the field paths, nothing is booked |
| DELETE | `/orders/{id}` | desk | Deletes a draft and its hold → `{message}`; a placed order → `409` |
| POST | `/orders/{id}/correction` | desk | `Body` with `reason` (3–500; not needed while the order is `short` and the change only adds the hall, cars, notes or empty contract fields; the history kind is then `filled`) and `rebook?`: a placed order changed in one step. `rebook: true` sends a rejected or bumped transport again even when nothing in it changed (a rejected one becomes a new transport order). Transport is amended only when the booking, date, deceased, notes or military mark change; otherwise it is not asked (a goods-only correction works while the car is on the road). A transport change while it is `in_progress`/`done` → `409`; nothing changed or something missing → `422` |
| POST | `/orders/{id}/payment` | desk | Records the payment of a placed order; a non-empty `payment` means it is paid: `payment` (`""`, `cash`, `cashless`), `receipt_no`, `receipt_date`. Touches no other field, works in any transport status, adds a `payment` history event; no change → `422` |
| POST | `/orders/{id}/cancel` | desk | `{reason}` (3–500): cancels a placed order together with its transport booking; `409` once the car is on the road or the transport is done |
| PUT | `/orders/{id}/items/{item_id}/prepared` | `orders.prepare` (organisation member) | `{prepared: bool}` ticks or unticks a goods line of a placed order (logged in its history; repeating it changes nothing). A service or an unknown line → `404` |
| GET | `/order-settings` | `orders.settings.manage` | `{providers: [{id, name, archived}], numbering: [{organisation_id, organisation_name, auto, prefix, next}]}`; every change below answers the same |
| PUT | `/order-settings/numbering/{organisation_id}` | `orders.settings.manage` | `{auto, prefix (≤ 10), next (1–99 999 999)}`: the division's contract numbers |
| POST | `/order-settings/providers` | `orders.settings.manage` | `{name}` (2–60, unique whatever the case, else `409`): a private ritual provider |
| PUT | `/order-settings/providers/{id}` | `orders.settings.manage` | `{name, archived}`: rename, take off the list or put back |

## Example requests

Create a product:

```http
POST /api/v1/admin/products
Content-Type: application/json

{"name":"Хліб","price":"25.50"}
```

Update a product:

```http
PUT /api/v1/admin/products/12
Content-Type: application/json

{"name":"Хліб","price":"26,00","active":true}
```

Repeat the same update endpoint when the price changes again during the same month. Each distinct change is appended to the history using period keys `YYYY-MM`, `YYYY-MM_1`, `YYYY-MM_2`, and so on; previous values are not overwritten. A no-op (the price is already current) is ignored. Returning to an earlier amount is still recorded as a history event.

The admin UI timeline shows each event, including repeated amounts. Report DTOs deliberately offer one input per **unique price amount**, because quantities are stored by product and unit price. For example, price changes `10.00 → 12.00 → 15.00 → 12.00` keep all four events in history but offer the report price choices `10.00, 12.00, 15.00`. Previously saved report quantities are not recalculated.

Save the full set of editable quantities of one day (it replaces the day's quantities; it never adds to them). The server revalidates every product/price pair against its own history, preserves quantities for inactive or archived products, blocks further edits after submission or the midnight close, and refuses a save sent with an older `revision` than the day has (a colleague saved meanwhile). Each line may also include an independent `quantity_calc` integer for an organisation where `calculation_enabled` is on (`/reports/settings`). That quantity is visible separately in the store report, combined report, and combined XLSX export; it never contributes to monetary totals. Older clients may omit `quantity_calc`, in which case an existing calculation quantity is preserved:

```http
PUT /api/v1/store/reports/2026-10/days/2026-10-14
Content-Type: application/json

{"action":"draft","revision":3,"quantities":[{"product_id":12,"price_cents":2600,"quantity":4}]}
```

## Client rendering

The browser UI is a React single-page application built with Vite and TypeScript, embedded in the Go binary (`internal/assets`). Route-level pages use TanStack Query for loading, caching, polling and mutations. Each module owns its API functions and localization; the shared platform API client (`frontend/src/platform/api/client.ts`) handles same-origin cookies and structured errors, and `frontend/src/platform/api/schema.d.ts` (types, maintained by hand) must change with every API shape. Excel downloads are server-generated binary responses.

## Local development and runtime secrets

See the README for running the server and the frontend. `secret.key` in the data folder is the random secret that signs the session cookie: keep it private, never commit it, back it up with `reports.db`. Losing or changing it signs everyone out; it does not reset passwords. `SECRET_KEY` in the environment sets a stable secret instead. The VAPID key for Web Push is a separate file, `vapid.key` (see `docs/security.md`).
