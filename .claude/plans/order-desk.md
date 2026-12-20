# Order desk: client orders in their own slice, booking through a core contract

**Phases 4–7 done 2026-12-19 (screens: form with autosave, pickers, hold button, goods/services, drafts, Готово; «Коригування» and cancel; preparation ticks and «Підготовка»; «Обряди» scheme and event card). Phase 8 done 2026-12-19 (general fields from the owner's «Договір-замовлення» form in orders.details; printed contract at /print/order/:id). Phase 2 done 2026-12-19 (transport provider: holds, availability, confirm, amend, cancel, state; «Резерв» on «Графік»; desk form refuses client orders). Phase 1 done 2026-12-19 (contract, switch, products.kind, catalogue endpoint, productSearch in platform/search). Status: v2, approved as a DEV dev test on 2026-12-19 (defaults in §10 accepted: "whatever, it is dev"). Checkpoint tag `checkpoint/pre-orders-dev` marks the code before this module. Dev build = the branch itself (§11). Phase 3 done 2026-12-19 (orders backend).**
v1 (the order grown out of `transport_orders`) is replaced: the owner wants the order separated from the transport
logic, because more order features are coming ("and that's not all").

## 0. Owner's request and answers

Request (2026-12-19), unchanged: desk opens an order; general fields (form later, placeholder); pickers for ritual
place and cars showing free slots; goods and services with live search (3 closest, name + DB price); autosave; draft
until «Готово»; delete draft after confirmation; then a scheme of upcoming rituals with an event card (name, time,
places, cars, sum).

Answers (2026-12-19):
| v1 question | Answer |
|---|---|
| Hold a hall/car while the family is at the desk | Yes, but **only by pressing a button** placed directly under the pickers, with a hint; pressing reserves for **20 minutes**. |
| Desk changes a price / free-text line | **No.** Catalogue only, catalogue price. |
| "User's location" for the rituals scheme | **Division.** |
| Edit goods after «Готово» | **Yes, but only after pressing «Коригування»**; every correction is logged and shown in the order's history. |
| Separate from transport? | **Yes**: separate the order from transport and pass information through defined interfaces. |
| Slot step | not answered: default 30 min. |

## 1. Shape: a new `orders` slice; transport stays the owner of cars, places and the dispatcher

```
 orders slice (new)                         core (contract)                 transport slice
 ──────────────────                         ───────────────                 ───────────────
 client order: general fields,     ──►  core.Bookings interface  ◄──  implements it: busy rules,
 goods & services, drafts,              (types only, no logic)          holds, transport order for
 history, «Обряди», event card                                          the dispatcher, places, fleet
            │                                                                    ▲
            └── uses core.Services.Catalog (already exists, owned by reports) ──┘ (unchanged)
```

- **orders** owns: the client order and its status (draft → placed → closed / cancelled), general fields, goods and
  services lines, the order history, the drafts list, the «Обряди» scheme and the event card. It never reads a
  transport table.
- **transport** owns, as today: places, fleet, busy rules, the military bump, the dispatcher flow, «Графік», runs,
  cargo, the override. New: holds, and a `source_ref` on a transport order that came from a client order.
- They meet only in `core`: transport exports a booking provider the same way reports exports `Catalog` today
  (`core.Module.Bookings` → the shell hands it to every module as `core.Services.Bookings`). Remove transport and the
  orders module still runs (pickers show «Транспорт не встановлено», goods and drafts work).
- Enforced by the existing guards: add `orders -> core only` to `internal/registry/boundaries_test.go`;
  `src/modules/orders` is a module for `src/boundaries.test.ts` automatically.

### Why an in-process interface, not HTTP endpoints between the slices

It is one binary and one SQLite database. A call through `core.Bookings` runs **inside the caller's write
transaction**: «Готово» saves the order and books the car in one transaction, or does neither. An HTTP call from one
slice to another cannot share a transaction, so a crash between "booked" and "order saved" would leave a car held by
nothing. It would also need a second sign-in check and error mapping. The interface is the "endpoint" between the
slices: a fixed list of calls with plain types in `core`. If transport ever moves to its own service, only the
provider behind the interface changes; the orders code stays the same.

Endpoints are still the boundary **for the browser**: the orders page calls only `/orders/...`, and the orders slice
answers by calling the interface (for example `/orders/availability`).

## 2. The contract (`internal/core/bookings.go`)

```go
// BookingRef names the client order a booking belongs to: "orders:<id>". Transport stores it and never parses it.
type BookingRef string

type BookingRequest struct {
    Ref                 BookingRef
    OrgID, UserID       int64
    UserName            string
    ServiceDate         string // YYYY-MM-DD
    Deceased, Notes     string
    Military            bool
    Ritual   *RitualSlot   // place id + start "HH:MM"
    Delivery *TripSlot     // pickup place, time, car id
    Carriers *TripSlot     // final place, time, car id; SameCar uses the delivery's car
    SameCar  bool
}

type Bookings interface {
    // Availability: places and cars with busy stretches and free ritual starts for a date. exclude = this order's
    // own hold/booking. Other divisions' bookings come without names.
    Availability(ctx context.Context, q Querier, date string, exclude BookingRef, step int) (Availability, error)
    // Hold reserves the request's place and cars until now+20 min (replaces this ref's earlier hold).
    // A busy resource → *BookingConflict with the same texts as today; nothing is held then.
    Hold(ctx context.Context, tx *sql.Tx, req BookingRequest, now time.Time) (until time.Time, err error)
    Release(ctx context.Context, tx *sql.Tx, ref BookingRef) error
    // Confirm turns the request into a submitted transport order (full checks, military bump, notifications,
    // audit exactly as a desk create today) and drops the hold.
    Confirm(ctx context.Context, tx *sql.Tx, req BookingRequest, now time.Time) error
    // Amend changes a confirmed booking with the normal checks (not the override). reason goes to transport history.
    Amend(ctx context.Context, tx *sql.Tx, req BookingRequest, reason string, now time.Time) (changes []string, err error)
    Cancel(ctx context.Context, tx *sql.Tx, ref BookingRef, reason string, now time.Time) error
    // State reads the live booking per ref (status, ritual, cars as the dispatcher has them now) for cards and lists.
    State(ctx context.Context, q Querier, refs []BookingRef) (map[BookingRef]BookingState, error)
}
```

`BookingConflict` and `BookingState` are plain structs in `core` (field, message; status label, place names, car plates,
time blocks, `changed_by_dispatcher` lines). The direction is one way: orders calls transport, transport never calls
orders. Dispatcher changes (accepted, car swapped, bumped, override) are seen by orders through `State` when the card
or list is read. Notifications to the desk employee stay as transport sends them today.

## 3. Data

**orders** (new tables in `goOwned` + `GoOwnedTables`, `baseOnly` test):

```sql
CREATE TABLE IF NOT EXISTS orders (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  organisation_id INTEGER NOT NULL REFERENCES organisations (id),
  status TEXT NOT NULL,                     -- draft | placed | closed | cancelled
  service_date TEXT NOT NULL,
  deceased TEXT NOT NULL DEFAULT '',
  notes TEXT NOT NULL DEFAULT '',
  military INTEGER NOT NULL DEFAULT 0,
  booking TEXT NOT NULL DEFAULT '{}',       -- the request as chosen (JSON of core.BookingRequest parts)
  hold_until INTEGER,                       -- mirror of the last Hold answer, for the countdown only
  revision INTEGER NOT NULL DEFAULT 0,
  created_by_id INTEGER, created_by_name TEXT NOT NULL DEFAULT '',
  updated_by_id INTEGER, updated_by_name TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL, placed_at INTEGER
)
CREATE TABLE IF NOT EXISTS order_items (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  order_id INTEGER NOT NULL REFERENCES orders (id) ON DELETE CASCADE,
  position INTEGER NOT NULL,
  product_id INTEGER,                       -- catalogue id; no FK across slices
  name TEXT NOT NULL,
  unit_price_cents INTEGER NOT NULL,
  quantity INTEGER NOT NULL CHECK (quantity > 0)
)
CREATE TABLE IF NOT EXISTS order_events (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  order_id INTEGER NOT NULL REFERENCES orders (id) ON DELETE CASCADE,
  at INTEGER NOT NULL, user_id INTEGER, user_name TEXT NOT NULL DEFAULT '',
  kind TEXT NOT NULL,                       -- created | hold | hold_released | placed | correction | cancelled | closed
  note TEXT NOT NULL DEFAULT '',            -- correction: the reason
  lines TEXT NOT NULL DEFAULT '[]'          -- correction: «Вінок: ×1 → ×2», «Додано: Труна …», «Обряд: 10:00 → 11:00»
)
```
Order sum = Σ quantity × unit_price_cents, computed. Draft rows (and their items/events) are hard-deleted on delete.

**transport** (Go-owned additions):
- `transport_orders.source_ref TEXT NOT NULL DEFAULT ''` + index; an order with a `source_ref` is edited through the
  client order: the desk's transport edit form refuses it («Змініть через замовлення»); dispatcher actions and the
  override work as today.
- `transport_holds (ref TEXT, organisation_id, resource TEXT /* car:<plate> | place:<id> */, part, service_date,
  start_at, end_at, until INTEGER)`; `findConflicts` and `schedule` count a hold while `until > now` (shown as
  «Резерв» / «Резерв іншого столу»). Expired rows are deleted by `DayClose` and ignored before that.

## 4. The desk flow

1. «Замовлення» (orders module nav) → **«Нове замовлення»**: empty form; nothing stored until the first change.
2. Sections: **Загальні відомості** (placeholder: deceased, date, notes, military), **Обряд і місця**, **Транспорт**,
   **Товари та послуги**, then the sum and **«Готово»** in the sticky bar.
3. **Autosave** after every change (600 ms quiet for text, at once for pickers/lines; flush on blur/tab/pagehide),
   `revision` check with «Чернетку змінила Олена о 12:04», localStorage fallback (the daily-reports pattern).
   Autosave never books anything and never blocks on completeness; `problems[]` mark fields.
4. **Hold button** directly under the ritual and car pickers:
   - Idle: **«Забронювати на 20 хв»**, hint under it: «Місце і авто будуть закріплені за цим замовленням на 20 хвилин,
     поки родина обирає. Інші столи бачитимуть їх зайнятими.» Disabled with a reason while nothing is picked.
   - Pressed: `POST /orders/{id}/hold` → `Bookings.Hold`. Busy → the picker marks the clash, nothing held.
   - Held: «Заброньовано до 12:23» with a live countdown, **«Продовжити ще на 20 хв»** (presses again: until = now+20)
     and «Зняти бронь». The hint changes to «Бронь зникне о 12:23, якщо не оформити замовлення.»
   - Changing a held place, time or car **drops the hold** for the whole request (one call, `Release`) and the button
     comes back; the text says «Вибір змінено — бронь знято». No silent re-hold.
   - Expired: «Бронь закінчилась о 12:23»; if someone took the slot meanwhile, the picker shows it busy.
   - Each hold/extend/release is a line in the order history.
5. **«Готово»**: one write tx: completeness → `Bookings.Confirm` (full checks; a taken slot → 409 with today's
   texts, the order stays a draft) → `status = placed`, event `placed`. Works with or without a hold.
6. **«Видалити чернетку»**: `ui/ConfirmDialog` «Видалити чернетку? Це не можна скасувати.» → `Release` + hard delete,
   audit line.
7. **Чернетки** list above the orders (desk-shared, «Стара чернетка» after 7 days, never auto-deleted).

### After «Готово»: read-only until «Коригування»

- A placed order opens read-only. Button **«Коригування»** (desk of the order) → a dialog asks for the reason
  (required) → the form becomes editable, with a banner «Коригування · причина: …» and **«Зберегти коригування»** /
  «Скасувати». No autosave in this mode: a placed order changes in one step.
- Save, in one write tx: goods lines diffed; booking parts changed → `Bookings.Amend` (normal busy checks, not the
  override; refused when transport is already «В дорозі»/«Виконано»: «Авто вже в дорозі — змінити транспорт не можна»);
  then one `correction` event: reason + one line per change. Transport gets its own history line with the same reason.
- Allowed while the order is `placed`; `closed`/`cancelled` are final.
- This is not transport's «Коригувати» override (privileged, skips checks). The desk correction keeps every check.
  The labels differ on purpose: «Коригування» (orders) vs «Коригувати» (transport override).

## 5. Pickers, goods, scheme (as v1, moved to the orders slice)

- **Availability**: `GET /orders/availability?date=&order=` → `Bookings.Availability`. Ritual picker: a row per hall/
  morgue with free starts as chips (30 min step); busy stretches hatched, holds lighter. Car picker: free cars first,
  busy ones disabled with «Зайнято 09:00–13:00». A chosen car that became busy is flagged, never dropped.
- **Goods and services**: `GET /orders/catalog` (from `core.Services.Catalog`), `ui/Combobox`, **3 suggestions**,
  the existing ranking plus a one-typo stage. **No price edits, no free-text lines**: the price is read-only; a
  product without a price → «Ціни немає», blocks «Готово». A changed catalogue price shows «У каталозі тепер …» +
  «Оновити ціну» (on a placed order only inside «Коригування»).
  `productSearch.ts` is in `modules/transport`; a module cannot import another, so it **moves to `platform/`**
  (pure helper, used by both) in phase 1, with its tests.
- **«Обряди»** (orders module tab, default view for desks): `GET /orders/rituals?from=&days=7`: the division's placed
  orders with a ritual, times/places/cars from `Bookings.State`; other divisions' rituals in shared halls as
  «Зайнято» blocks without names. Desktop: day strip + time axis × hall columns; phone: agenda by place.
  Event card: deceased, date/time, route (pickup → ritual → final), cars and blocks, transport status, «5 позицій ·
  12 450,00 ₴», who placed it, last correction; «Відкрити замовлення».
- Transport's «Графік» stays the resource week grid for the dispatcher.

## 6. API (orders module routes; `docs/API.md`, `schema.d.ts`)

| Method | Path | Notes |
|---|---|---|
| GET / POST | `/orders/drafts` | list the desk's drafts / create (first change) |
| PUT | `/orders/{id}/draft` | autosave: full draft + `revision`; 409 conflict; `problems[]` |
| POST / DELETE | `/orders/{id}/hold` | press the button / release |
| POST | `/orders/{id}/complete` | «Готово» |
| DELETE | `/orders/{id}` | drafts only |
| GET | `/orders`, `/orders/{id}` | placed orders; card with `booking_state`, items, sum, history |
| POST | `/orders/{id}/correction` | `{reason, order, revision}`; one `correction` event |
| GET | `/orders/availability`, `/orders/catalog`, `/orders/rituals` | §5 |

Permissions: `orders.create` (desk), `orders.view` (division read), `orders.view_all` (platform). Default grants:
the roles that hold `transport.create` today get `orders.create`.

## 7. Tests

- Go, orders: draft/autosave/revision 409, problems, hold/extend/release/expiry (fake clock), «Готово» atomic (forced
  Confirm failure leaves a draft and no transport row), delete, correction diff lines + reason required + refused
  transport change when in progress, rituals scoping/anonymising. Uses a **fake `core.Bookings`** so orders tests do
  not need transport.
- Go, transport: the provider: holds counted by `findConflicts` and `schedule` until expiry, Confirm = desk create
  (same events/audit/notifications), Amend runs normal checks, `source_ref` blocks the desk edit, Availability equals
  what Confirm accepts (property test over a day).
- Boundaries: `orders -> core only`; a test that the binary starts and orders works with transport not registered.
- Frontend: hold button states and countdown, release on change, autosave queue, correction mode, search 3 + typo,
  pickers, Готово problem list, delete confirm, scheme and card. e2e as v1 plus: hold → second desk sees «Резерв» →
  expiry frees it; correction appears in history.
- Screenshots 390/1280, light/dark → `.claude/notes/shots-order-desk/`.

## 8. Phases (verify gate + e2e after each)

1. Contract + skeleton: `core/bookings.go`, `Module.Bookings` + `Services.Bookings` wiring, empty `orders` module
   registered in the dev build only, boundaries rule, `productSearch` to `platform/`, `products.kind` (§12).
2. Transport provider: holds table + busy/schedule counting, `source_ref`, Availability/Hold/Release/Confirm/State.
3. Orders backend: tables, drafts/autosave/hold/complete/delete, history.
4. Orders UI: form, pickers with the hold button, goods and services sections, drafts list, Готово.
5. «Коригування»: backend (`Amend`, diff, events) + UI, history view.
6. Preparation: ticks, card section, «Підготовка» tab (§13).
7. «Обряди» scheme + event card.
8. General fields from the owner's form.

Docs per phase: new `docs/modules/orders.md`, `docs/modules/transport.md` (holds, source_ref, provider),
`docs/API.md`, `docs/architecture.md` (the booking contract), uk manual page for the desk.

## 9. Risks

- Two places describe a ritual (the order's request, transport's booking). Rule: after «Готово» the **transport
  booking is the truth** for times/places/cars; the card reads `State`; the stored request is only what the desk asked
  for. If the dispatcher changed something, the card says «Диспетчер змінив: …».
- Holds must never outlive their meaning: always compared with `now`, deleted at day close, released on delete/Готово.
- Existing desk-created transport orders have no client order; they stay in transport only and do not appear in
  «Обряди» (Q below).

## 10. Questions (owner: "whatever, it is dev" → all defaults accepted 2026-12-19)

1. Ritual start step: 15 or 30 min? *Default 30.*
2. Are services in the same products table as goods? *Default: one list.*
3. Keep the old «Нове замовлення» form in the transport tab for desks (transport-only requests), or hide it once the
   order desk works? *Default: keep it until phase 6, then hide it for roles that have `orders.create`.*
4. Should «Обряди» also show transport orders made the old way (no goods, no sum)? *Default: no.*
5. May a hold be extended without limit, or at most N times? *Default: no limit; each extension is logged.*
6. «Коригування»: may it also cancel the order («Скасувати замовлення» with a reason)? *Default: yes, while placed;
   cancels the transport booking too.*
7. Does the order sum feed the daily report? *Default: no link.*

## 11. Dev build

The whole module is a dev test. Owner, 2026-12-19: no toggle; the dev is the `dev` branch kept next to
main and started on the VPS by hand. On that branch `config.Dev = true` (const): orders installed, 127.0.0.1 only,
tunnel locked off. The contract test runs against `registry.Main()` so main's API is still checked. In main: no orders routes, permissions or nav; the
tables exist empty; the transport provider is still built (holds table empty, `source_ref` always '') so transport
behaves exactly as before. Removing the dev = drop the module from the registry; transport keeps working.

## 12. Goods vs services (owner asked for a suggestion, 2026-12-19)

Today `products` (reports slice) is one flat list: name, price, active, archived; prices in the price history.

**Recommended: one table, a `kind` column.** `products.kind TEXT NOT NULL DEFAULT 'goods'` (`goods` | `service`)
via `goOwnedColumns`; every existing product stays `goods`.
- «Товари й ціни» (reports) gets a «Тип: Товар / Послуга» selector per product and a filter; the price history,
  archive and daily reports stay as they are (a store can still report a service it sold).
- `core.CatalogProduct` gains `Kind`; the order form shows two sections, **Товари** and **Послуги**, each with its
  own search box (3 suggestions from its kind only), and the sum per section + total.
- Only **goods** go to the preparation list (§13). Services show in the card as a plain list.
- Why not a separate `services` table: services would need their own price history, archive, catalogue screen and
  report lines, which duplicates the products code. Why not categories: heavier (a table, management screen), not
  needed for two kinds; `kind` can later become a category id with no change to orders.

## 13. Preparation list and the «Підготовка» view (owner, 2026-12-19)

Each **goods** line of a placed order is something to prepare, with a done flag and a time.

- `order_items` gains `ready_by TEXT NOT NULL DEFAULT ''` (HH:MM on the service date), `prepared_at INTEGER`,
  `prepared_by_id INTEGER`, `prepared_by_name TEXT NOT NULL DEFAULT ''`.
- `ready_by` default = the order's earliest booked time (delivery pickup, else ritual start, from `Bookings.State`),
  shown as «до 09:00»; the desk may set another time per line (draft: freely; placed: inside «Коригування»).
- **Ticking is not a correction**: holders of `orders.prepare` (warehouse/desk; default grant = desk roles) tick
  «Готово» / untick on a line at any time while the order is placed. Each tick writes an order event
  («Підготовлено: Вінок ×2 · 08:41 · Олена»; untick «Знято позначку: …»). One request per tick:
  `PUT /orders/{id}/items/{item}/prepared {prepared: bool}`.
- **Order card**: section «Підготовка 3/5» with each goods line: checkbox, name ×qty, «до 09:00», who/when ticked;
  a line past its time and not ticked is marked «Прострочено» (text + colour, not colour alone).
- **«Підготовка» tab** (orders module): upcoming placed orders (today + next 6 days; date filter), sorted by date and
  earliest `ready_by`. Each row: date, time, deceased, ritual place, «3/5 готово» progress, overdue count; expand →
  tick lines in place. Filters: «Лише неготові», division (platform users). Phone: the same as a list of cards.
  `GET /orders/preparation?from=&days=7` returns orders with their goods lines and the derived times.
- A correction that changes a ticked line's product or quantity clears its tick (event line says so); a new line
  starts unticked.
- Phase: after «Коригування» (new phase 6; «Обряди» becomes 7, general fields 8). The `kind` column is phase 1
  (reports + core) so the form can split sections from the start.
