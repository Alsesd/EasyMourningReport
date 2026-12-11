# Transport v3: places, ritual, one car booking, weekly time sheet, manual override

Owner request (2026-12-06): «add a time sheet showing what time this week is free and when transport / mourning houses
are booked. Rework the carriers ("shoulder") section: its time should match the car's time; the last point of the route
is a cemetery, or a morgue when there is cremation. The mourning house is on the route too; rituals take place at
morgues or in such a house, so it counts as a separate entity with bookings and free slots.»

Owner answers:
- **One car booking.** The car is booked as one block from pickup until it reaches the cemetery or morgue. Carrying out
  starts when the ritual ends (or, with no ritual, at a time inside that block). The carriers get no separate time that
  can drift from the car's.
- **Fixed lengths: a trip is 2 h, a ritual is 1 h.**
- **A separate permission that lets someone override time, transport etc. of orders manually, without restrictions,
  but with a log of every change.**
- **Places list kept by the dispatcher in a new «Місця» tab** (manage): mourning houses, morgues, cemeteries.

This file is the contract between the Go backend and the React frontend. Implement exactly this; where it is silent,
follow the existing transport code style. Record deviations at the end («Deviations»).

---

## 1. Data (Go-owned schema, `internal/store/schema.go`)

New table in `goOwned` (+ `GoOwnedTables`), test that `baseOnly` DB takes it:

```sql
CREATE TABLE IF NOT EXISTS transport_places (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  kind TEXT NOT NULL CHECK (kind IN ('mourning_house', 'morgue', 'cemetery')),
  name TEXT NOT NULL,
  name_key TEXT NOT NULL,            -- lower case, spaces collapsed: duplicate check per kind
  address TEXT NOT NULL DEFAULT '',
  note TEXT NOT NULL DEFAULT '',
  active INTEGER NOT NULL DEFAULT 1,
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL,
  UNIQUE (kind, name_key)
)
```

New columns on `transport_orders` in `goOwnedColumns` (idempotent ALTER; old rows get the defaults):

| column | type | meaning |
|---|---|---|
| `has_ritual` | `INTEGER NOT NULL DEFAULT 0` | the order has a farewell ritual |
| `ritual_place_id` | `INTEGER` | `transport_places.id` (mourning_house or morgue) |
| `ritual_place` | `TEXT NOT NULL DEFAULT ''` | name snapshot |
| `ritual_time` | `TEXT NOT NULL DEFAULT ''` | `HH:MM` start |
| `ritual_minutes` | `INTEGER NOT NULL DEFAULT 60` | length (only override changes it) |
| `trip_minutes` | `INTEGER NOT NULL DEFAULT 120` | car trip length (only override changes it) |
| `final_kind` | `TEXT NOT NULL DEFAULT ''` | `cemetery` / `cremation` / `''` (old rows: only `cemetery_number`) |
| `final_place_id` | `INTEGER` | cemetery place, or morgue place for cremation |
| `final_place` | `TEXT NOT NULL DEFAULT ''` | name snapshot |

`cemetery_number` stays (old rows); new orders write `''` there. Places are never deleted, only deactivated.

## 2. Rules (normal path: desk create/edit and dispatcher assignment)

Constants in `booking.go`: `TripLength = 2 * time.Hour` (keep `CarLock` as an alias or rename everywhere),
`RitualLength = time.Hour`. Stored per order as `trip_minutes`/`ritual_minutes` (always 120/60 on the normal path).

Parts of an order (at least one of delivery / carriers is required, as before; the ritual alone is not enough):

- **Delivery** (unchanged fields): car, departure, time `T_d`, destination, stops. `destination` may be omitted when the
  order has a ritual: it then defaults to the ritual place's name.
- **Ritual** (new, optional): `place_id` (required; an active place of kind `mourning_house` or `morgue`; an edit may
  keep the place the order already has even if it was deactivated since) and `time` `T_r`. Ends at `T_r + 60 min`;
  must end by 24:00 (422 at `ritual.time`: «Прощання має закінчитися до півночі»). With a delivery: `T_r >= T_d`
  (422 at `ritual.time`: «Прощання не може початися раніше, ніж авто забере померлого (ГГ:ХХ)»).
- **Carriers** («Винос», на плечах): crew 4/6, car (`same_car` = the delivery's car, as now), stops (now
  **optional**: church etc.), **final point required**: `final: {kind: "cemetery" | "cremation", place_id}`; cemetery →
  place of kind `cemetery`; cremation → place of kind `morgue` (422 at `carriers.final` otherwise; deactivated places
  refused unless the order already has that place).
  - **Time**: with a ritual the carrying time is computed: `T_carry = T_r + ritual_minutes` (an input `time` is
    ignored). Without a ritual `time` is required; with the same car as the delivery `T_carry >= T_d` (422 at
    `carriers.time`: «Винос тим самим авто не може бути раніше доставки (ГГ:ХХ)»).
  - **Departure**: with a ritual it is the ritual place's name (input ignored). Otherwise as now (same car → the
    delivery's destination; else required).
  - The carriers time stored in `carriers_time` is always the effective `T_carry`.

### Bookings (one pure function, used by conflicts and by the schedule)

`orderBookings(o Order) []Booking` — wall-clock times on `service_date` (may run past midnight):

- **Car, same car for delivery and carriers** (normalised plates equal): ONE block
  `[min(T_d, T_carry), max(T_d, T_carry) + trip)`, part `route`.
- Otherwise: delivery car `[T_d, T_d + trip)` part `delivery`; carriers car `[T_carry, T_carry + trip)` part `carry`.
- **Ritual place** `[T_r, T_r + ritual)` part `ritual`.
- **Goods run** car `[T, T + 2h)` part `run`.

Conflict: same resource (car by normalised plate; place by id), intervals overlap (`s1 < e2 && s2 < e1`; touching ends
are free, like «exactly 2 hours apart is free» today). Read the neighbouring days too (blocks cross midnight).

Who holds what:
- cars: orders `submitted`, `accepted`, `in_progress`; runs `planned`, `in_progress` (as today);
- places: orders `submitted`, `accepted`, `in_progress` **and `bumped`** (a military order takes the car, not the
  family's hall).

Claim on create/edit/assignment (same transaction as the write):
- place conflict → 409 for everyone (military too, checked before anything is bumped):
  «Зал «НАЗВА» уже зайнятий: 10:00–11:00. Оберіть інший час або місце.» (`Морг` places: «Місце «НАЗВА» …» is fine for
  both: use «Місце «НАЗВА» уже зайняте: …»).
- car conflict: as today (ordinary → 409; military bumps ordinary orders, refused for military / in_progress / runs),
  message now names the real busy block: «Авто АА 1234 ВВ уже зайняте: 09:00–13:00. Оберіть інший час або авто.»

### Dispatcher assignment `PATCH /transport/orders/{oid}/assignment`

Adds optional `ritual: {place_id?, time?}` (only for an order that has a ritual; 409 «У замовленні немає такої
частини.» otherwise). `carriers.time` is refused/ignored when the order has a ritual (the time follows the ritual): return
422 at `carriers.time` «Час виносу визначає прощання: змініть час прощання». Same sequence rules and claims as above.

## 3. Override permission

`transport.orders.override`, scope `platform`, label «Ручне коригування замовлень транспорту», description «Змінювати
будь-яке замовлення транспорту в будь-якому статусі — день, час, авто, місця, тривалість, носіїв, статус — без перевірок
зайнятості, порядку часу й статусу. Кожна зміна записується в історію замовлення та журнал дій.». Not in any default role
grant (the administrator gets everything at runtime as today). Update the contract fixtures / tests that list
permission codes, and say so in the commit.

Holders see every organisation's orders (add `Override` to `seesAll` and to every read route's codes `anyCode`).

`PUT /transport/orders/{oid}/override` (Codes `[Override]`), body = `TransportOrderInputDTO` +
- `status`: any of the 7 statuses (required),
- `ritual_minutes` (15–600, default 60), `trip_minutes` (15–720, default 120),
- `bearers?: string[]` (absent = keep; at most `count`),
- `reason`: required, 3–500 chars («Причина зміни»).

Validation is shape only: valid date and `HH:MM` times, crew 4/6, at least one of delivery/carriers, cars exist in the
fleet (active or not), places exist with the right kind (active or not), text lengths. NO conflict, sequence, status or
lock checks; nobody is bumped. `carriers.time`: if given it is used as is (even with a ritual); if empty and there is a
ritual → computed. Ritual/carriers departure defaults as in §2 only when not given.

Effects (one write tx): store everything; event kind `override`, note = reason + newline + one line per changed field in
Ukrainian (`Час доставки: 09:00 → 10:00`, `Авто доставки: АА 1234 ВВ → ВС 5678 АА`, `Статус: Надіслано → Прийнято`,
`Прощання: — → Зал №2, 10:00`, …); audit action «змінено замовлення транспорту вручну» with detail
`організація · померлий · день · reason`; notify the submitting employee («Замовлення змінено вручну», the reason).
Nothing changed → 422 «Нічого не змінено».
Response: `{ "order": TransportOrderDTO, "warnings": string[] }` — warnings are the conflicts the new content would
have (same wording as the 409s), computed but not enforced.

## 4. API shapes (update `docs/API.md`, `frontend/src/platform/api/schema.d.ts`)

### Places
- `GET /transport/places` (anyCode + override) → `{ items: TransportPlaceDTO[] }`, ordered by kind
  (mourning_house, morgue, cemetery) then name; includes inactive (pickers filter).
- `POST /transport/places` (manage) body `{kind, name (2–200), address? (≤300), note? (≤300)}` → `TransportPlaceDTO`
  (status 200, like cars). Duplicate name within the kind → 409 «Таке місце вже є в списку.»
- `PATCH /transport/places/{pid}` (manage) body `{name?, address?, note?, active?}` (kind cannot change) → DTO.
- Audit actions «додано місце», «змінено місце» (add to `AuditActions`).

```ts
TransportPlaceDTO: { id: number; kind: "mourning_house" | "morgue" | "cemetery"; name: string; address: string; note: string; active: boolean };
```

### Order DTO additions
```ts
TransportRitualDTO: { place_id: number | null; place: string; place_kind: "mourning_house" | "morgue" | ""; time: string; end: string; minutes: number };
TransportFinalDTO: { kind: "cemetery" | "cremation"; place_id: number | null; place: string };
TransportCarriersDTO += { final: TransportFinalDTO | null /* null on old rows: show cemetery_number */; time_from_ritual: boolean };
TransportOrderDTO += {
  ritual: TransportRitualDTO | null;
  trip_minutes: number;
  /** The car blocks this order holds (server-computed, §2), times as "YYYY-MM-DDTHH:MM" */
  car_bookings: { car_number: string; car_id: number | null; start: string; end: string; part: "route" | "delivery" | "carry" }[];
  can_override: boolean;
};
TransportEventDTO.kind += "override";
```
### Order input additions
```ts
TransportOrderInputDTO += { ritual?: { place_id: number; time: string } | null };
carriers input: final: { kind: "cemetery" | "cremation"; place_id: number } (required); time required only without ritual;
  stops optional; cemetery_number no longer read.
TransportAssignmentDTO += { ritual?: { place_id?: number; time?: string } };
TransportOverrideInputDTO = TransportOrderInputDTO & { status: string; ritual_minutes?: number; trip_minutes?: number; bearers?: string[]; reason: string };
TransportOverrideResultDTO = { order: TransportOrderDTO; warnings: string[] };
```

### Schedule (the time sheet)
`GET /transport/schedule?from=YYYY-MM-DD&days=N` (anyCode + override). `days` 1–14, default 7; `from` default = Monday
of the current week in `core.Services.Zone`.

```ts
TransportScheduleDTO: {
  from: string; to: string;            // inclusive dates
  trip_minutes: number; ritual_minutes: number;   // the defaults (120, 60)
  resources: {
    key: string;                       // "car:12", "plate:АА1234ВВ" (old free text not in the fleet), "place:3"
    kind: "car" | "mourning_house" | "morgue";
    id: number | null; label: string; note: string; active: boolean;
  }[];
  bookings: {
    resource: string;                  // a resources[].key
    start: string; end: string;        // "YYYY-MM-DDTHH:MM", wall clock, end may be the next day
    part: "route" | "delivery" | "carry" | "ritual" | "run";
    source: "order" | "run"; id: number;
    status: string; military: boolean;
    mine: boolean;                     // the caller's own organisation (always true for seesAll? NO: staff see details, mine = false unless their org)
    organisation: string; title: string;   // "" for other organisations when the caller does not see all (desk sees «Зайнято»)
    holds: boolean;                    // true when it blocks new bookings (status holds the resource); done orders are shown with holds=false
  }[];
};
```
Resources: active cars, then active mourning houses, then active morgues (by name), plus any inactive car/place or
free-text plate that has a booking in the range. Bookings: orders in the range ± one day whose blocks intersect the range
(statuses submitted, accepted, in_progress, done, bumped — bumped contributes only its ritual), runs planned /
in_progress / done. Cancelled and rejected never appear. A desk (no seesAll) gets other organisations' bookings with
`organisation: ""`, `title: ""`; runs show `title: "Рейс продукції"` to staff and to desks with a stop on them,
otherwise "".

## 5. Frontend (module `frontend/src/modules/transport`)

Permissions mirror: `TP.override = "transport.orders.override"`; `ANY_TRANSPORT` includes it.

### Tabs
`orders`, `products`, `timesheet` (NEW, label «Графік», everyone with a transport permission incl. override),
`board`, `fleet`, `places` (NEW, label «Місця», manage). Order: Замовлення, Графік, Продукція, Рейси, Автопарк, Місця.

### «Графік» (TimesheetPanel)
- Week navigation: «Попередній тиждень», range label («7–13 грудня 2026»), «Цей тиждень», «Наступний тиждень».
  Filter (segmented, `aria-pressed`): «Усе» / «Авто» / «Зали й морги». Polls like the other panels (15–30 s).
- md and up: a grid — first column the resource (sticky; car plate + note, or place name + «Зал прощання» / «Морг»),
  seven day columns (today highlighted, weekday + date header). Each cell is a button with a horizontal track over the
  visible window 06:00–22:00 (extended to cover bookings outside it), booked segments coloured: own organisation /
  staff view = primary, others = muted «Зайнято», military = the military dark tone, `holds=false` (done) = faded.
  An hour scale (06, 10, 14, 18, 22) above the columns. Each cell's `aria-label` reads the whole day: «АА 1234 ВВ,
  понеділок 7 грудня: зайнято 09:00–13:00 (Іваненко І. І., Підрозділ 1); вільно 06:00–09:00, 13:00–22:00».
- Below md: seven day chips (with a busy count) and, for the chosen day, one row per resource with a full-width track
  and the free windows as text.
- Choosing a cell/row opens a detail section (resource + day): list of bookings (time span, what: «Доставка», «Винос»,
  «Доставка й винос», «Прощання», «Рейс продукції», deceased + organisation when visible, status pill) and the free
  windows («Вільно: 06:00–09:00, 13:00–22:00»). For a desk with `create`: a button «Нове замовлення на цей день»
  that opens the orders tab on that day (`?tab=orders&date=…` or whatever the orders panel already supports).
- Legend explaining the colours, and a one-line hint: «Авто зайняте від виїзду до кладовища чи моргу (поїздка 2 год),
  зал — на час прощання (1 год).»
- Pure helpers in `timesheet.ts` with vitest: split bookings per day (clip at midnight), free windows inside the visible
  window, week range from a date (Monday start), labels.

### «Місця» (PlacesPanel, manage) — like FleetPanel
Grouped sections «Зали прощання», «Морги», «Кладовища»; add form (kind select, name, address, note); edit; «Вивести з
роботи» / «Повернути в роботу».

### Order form
- New section «Прощання» between «Доставка померлого» and «Винос» with a Switch. Place picker (a `<select>` with
  optgroups «Зали прощання» / «Морги», active places plus the order's current one), time field, read-only line
  «Триває 1 год: до 11:00». When a ritual place is chosen and the delivery destination is empty, fill it with the place
  name.
- Busy hints from `GET /transport/schedule?from=<service_date>&days=1`: under the car picker «Того дня авто зайняте:
  09:00–13:00, 15:00–17:00» or «Того дня авто вільне»; same under the ritual place picker. Excludes the order being
  edited (filter by `source=order && id=order.id`).
- A summary line in the car section: «Авто буде зайняте 09:00–13:00» computed client-side with the same rule as §2
  (pure helper `carBlock(draft)` in `timesheet.ts` or `booking.ts`, tested).
- «Винос»: with a ritual there is no time input: read-only «Винос о 11:00 — одразу після прощання» and departure
  «Звідки: <ritual place>». Without a ritual: time input labelled «Час виносу (час авто)» plus the hint that with the
  same car it cannot be earlier than the delivery. Stops: «Зупинки дорогою (за потреби)». Final point: radio group
  «Кладовище» / «Кремація (морг)» + select of the matching places (required). Remove the «Кладовище №» text input.
- `draftProblem` mirrors the new rules (final required, ritual place+time, sequence).

### Card, board, print schedule
- Card: ritual line «Прощання: Зал №2 · 10:00–11:00»; carriers final «Кладовище: Байкове» / «Кремація: Морг №1»
  (old rows: «Кладовище № 12»); «Авто зайняте 09:00–13:00» from `car_bookings`.
- «Схема виносу» print page: add «Прощання» and «Кінцевий пункт» columns (replace «Кладовище»).
- Board lanes: show the ritual place on order items when present.

### Override (for `can_override`)
Card action «Коригувати» → dialog with the full order form fields plus status select, ritual length and trip length
(minutes), bearers (comma or one per line), required «Причина зміни»; a warning text «Перевірки зайнятості й порядку
часу не застосовуються. Зміна буде записана в історію й журнал дій.». After saving show the server warnings
(«Збережено, але є накладки: …»). History label for kind `override`: «Змінено вручну».

## 6. Demo seed, docs, tests

- Seed (DEMO=1): places — mourning houses «Зал прощання «Світлиця»», «Зал прощання на Лук’янівці»; morgues «Морг №1
  (вул. Оранжерейна)», «Морг №2 (вул. Пирогова)»; cemeteries «Байкове кладовище», «Берковецьке кладовище», «Лісове
  кладовище». Make the demo order with both parts use a ritual and a final place.
- Go tests (new file(s) in `internal/web/`): places CRUD + permissions; order with ritual + final; computed carry time;
  sequence 422s; one-block car conflict (a second order inside the block of a same-car order is refused, outside it is
  fine); place conflict 409 (also for military, nothing bumped); bumped order keeps its hall; schedule content and desk
  anonymisation; override (manage alone gets 403; bypasses conflicts with warnings; status change; event + audit +
  notification; «Нічого не змінено»). Update existing tests that sent `cemetery_number` / required stops.
- Frontend tests: helpers, form rules, timesheet panel render, places panel, override dialog basics; update existing.
- Docs: `docs/modules/transport.md`, `docs/API.md`, Ukrainian onboarding in `docs/uk/onboarding/` where transport orders
  are described; memory `.claude/memory/project-module-functions.md`.
- Fix on the way: `overview()` in `internal/transport/module.go` uses `time.Local` for "today" — must use the business
  zone (`core.Services.Zone` / what the module has access to).

## Deviations
(implementers: list here anything you did differently and why)
- [frontend] Carriers input has its own type `TransportCarriersInputDTO` in `schema.d.ts` (`final: {kind, place_id}`, no
  `cemetery_number`); the output `TransportCarriersDTO` keeps `cemetery_number` and adds `final` / `time_from_ritual`.
- [frontend] The «Замовлення» tab (and the print «Схема виносу» route) is also offered to holders of `override` alone,
  otherwise they could not reach «Коригувати». «Продукція»/«Рейси» unchanged.
- [frontend] Override with a ritual and an empty carrying time sends `carriers.time: ""` (the server computes it with
  `ritual_minutes`); the desk form sends the computed `T_r + 60`. The override still requires the final point.
- [frontend] `ui/Notice` got a `warn` kind (amber) for «Збережено, але є накладки: …».
- [frontend] «Нове замовлення на цей день» opens `?tab=orders&date=YYYY-MM-DD&new=1`; the orders panel reads and then
  drops `date`/`new`. Free windows count only bookings with `holds=true`; the time sheet queries
  `["transport","timesheet",from,days]` (the print page already uses `["transport","schedule",day]` for orders).
- [frontend] The dispatcher's assignment form shows the ritual's place and time for an order with a ritual and then
  leaves out `carriers.time`; carriers' stops are optional there too.
- [backend] A ritual may end exactly at 24:00 (the frontend allows it; `ritual.end` is then `"24:00"`). With a carriers
  part that leaves no time to carry the same day: `422` at `ritual.time` «Винос починається після прощання і має бути до
  півночі: перенесіть прощання на раніше» (create, edit, assignment). Override with an empty `carriers.time` and a ritual
  that ends at or after midnight: `422` at `carriers.time` (type the time).
- [backend] `core.Module.Overview` gets a fourth argument `now time.Time` (the current time in `APP_TIMEZONE`, passed by
  `internal/web/system.go`): the transport overview had no other way to reach the business zone. The reports overview
  ignores it.
- [backend] Override: `carriers.final` may be left out (the order keeps its own final point, an old row its
  `cemetery_number`); `ritual_minutes`/`trip_minutes` default to the order's stored lengths (60/120 for normal orders).
  `warnings` list only the clashes that the new status still holds (a car while submitted/accepted/in_progress, a place
  also while bumped), so a `done` override warns about nothing.
- [backend] Override change list: a ritual reads «Зал №1, 10:00»; when a whole part appears or disappears the line is
  «Доставка: — → 09:00 · АА 1234 ВВ · звідки → куди» / «Винос: …» (time, car, crew, final point).
- [backend] Schedule: an invalid `from` is `400` «Дата має мати вигляд 2026-10-31» (like the other transport date
  params); `days` outside 1–14 is the query validator's `422`. A place resource's `note` is its address (else its note).
  `plate:` keys use the normalised plate.
- [backend] `internal/web/contract_test.go` normaliser also maps the current month inside text and the price keys
  `YYYY-MM_N` of the current month (fixture 02 had a hard-coded `2026-11_1` that failed once the month changed);
  fixtures 01/02 gained `transport.orders.override` and the three new audit actions.
- [backend] Not done here (outside the backend's files): `docs/uk/onboarding/` and `.claude/memory/project-module-functions.md`.
