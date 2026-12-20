# Orders module (dev)

The order desk: the client's order with its general fields, goods and services, drafts with autosave, the order's
history, the preparation list of goods and the rituals scheme. **Dev**: it exists only on the `dev` branch, kept next to main.
There is no switch: a build from that branch (`config.Dev = true`) installs it, listens on 127.0.0.1 only and never
starts the public tunnel. Main has no orders routes, permissions or menu entry. Set `config.Dev` to false when merging.

## How it relates to the other modules

- It owns no cars or places. It reserves them from transport through the booking contract (`core.Bookings`), never by
  reading transport's tables. Without transport the order still works; the pickers say transport is not installed.
- It reads products through the catalogue that the reports module provides (`core.Services.Catalog`).
- Products have a **kind**: `goods` (prepared for an order) or `service` (only listed). It is set in
  «Налаштування → Товари» per product; every existing product is goods.

## Permissions (no default role holds them during the dev)

| Code | Scope | Meaning |
|---|---|---|
| `orders.create` | organisation | take client orders for the division: drafts, holds, «Готово», «Коригування» |
| `orders.view` | organisation | read the division's orders, preparation list and rituals |
| `orders.view_all` | platform | the same for every division |
| `orders.prepare` | organisation | tick goods as prepared (each tick is logged in the order's history) |

`orders.create` also lets its holder reserve and book halls and cars through the order (transport checks every booking
exactly as for its own desk form). Give it only to desk roles that may book transport.

The order routes need a division (`Member`): a platform account without a division cannot take orders. To try the desk,
use an account inside a division. The dev build creates the role «Стіл замовлень (dev)» at start (`orders.create`, `orders.view`, `orders.prepare`; no division, so it can be given to a user of any division).

## Screens (`frontend/src/modules/orders`, dev build only: `DEV` in `platform/dev/dev.ts`)

«Замовлення» in the menu, three tabs:

- **«Обряди»** (default): the division's placed rituals for a week as transport holds them now. Wide screens: the chosen
  day as a time axis with a row per hall; phones: a list by place. Other divisions' rituals in the same halls are
  «Зайнято» blocks without names. A ritual opens its event card (route, cars, transport status, «N позицій · сума»,
  preparation, «Відкрити замовлення»).
- **«Замовлення»**: «Нове замовлення», the desk's drafts (shared by the division; «Стара чернетка» after 7 days, a live
  hold is shown) and the placed orders of 7 days from a chosen day (optionally with cancelled ones).
- **«Підготовка»**: placed orders of 7 days with goods, by date and first time; progress, overdue count; a row opens
  the goods with their ticks («Лише неготові» by default).

The order page (`/admin/orders/:id`, `new` for an empty form):

- **Draft**, top to bottom: customer and deceased (with the death certificate, date, military, notes), «Обряд і
  транспорт», «Товари», «Послуги», then the contract's paperwork: the grave (a registered cemetery chosen from
  transport's places — the server checks it and keeps its name and address on the order; choosing it also fills the
  carrying-out's cemetery while that is empty —, street, row, sector, plot, burial time), пп. 3–5 (folded away: the
  booking fills them on print), marker text, wreath ribbons, other obligations, payment (cash with the receipt number
  and date, or cashless). The contract fields live in `orders.details` (JSON); a customer is required for «Готово».
  In more detail, «Обряд і транспорт» (hall with its free
  starts; delivery with pickup place or free text, time and car; carrying-out with 4/6 men, cemetery or cremation,
  same car; car lists mark cars busy at that time), the hold button right under them, «Товари» and «Послуги» (search
  with the 3 closest, catalogue price only, «Оновити ціну» when the catalogue changed, «Готово до» per goods line).
  Autosave: text after 600 ms, pickers and lines at once, flushed when the tab is hidden; the first change creates
  the draft; a revision conflict shows the colleague's version; a failed save keeps a copy on the device and retries.
  The sticky bar shows the sums, the save state, «Видалити чернетку» (asks first) and «Готово» (lists what is missing).
- **Placed**: read-only card (summary, transport as the dispatcher holds it, «Диспетчер змінив», «Підготовка N/M»
  with ticks, services, history). «Коригування» asks for a reason, opens the form without autosave and saves every
  change in one step; «Скасувати замовлення» asks for a reason too.
- **Print** (`/print/order/:id`, no menu; «Друкувати договір» on the card, «Переглянути договір» on a draft, which
  prints with a «ЧЕРНЕТКА» mark): the owner's form «Договір-замовлення на організацію та проведення поховання» filled
  from the order, every line in the services table (ПДВ «—»), the total in words, blanks left to fill by hand. Empty
  addresses and times of пп. 4–5 come from the booking (the delivery's pickup, the ritual hall), the cemetery from the
  carrying-out. The «пеня» amount stays a blank.

## Status

Phases 1–7 done on `dev` (contract, transport provider, backend, screens, «Коригування», preparation, «Обряди»).
Phase 8 done: the contract's general fields and the printed contract.

## Dev test mode (`internal/devtest`, dev branch only)

The dev instance never sees live data. It runs on its own test database: a dev build started with
`LEGKYI_TEST_DATA=1` turns an **empty** database into a test one (it creates the `dev_test_data` marker table, which no
other code creates). Test mode is on only when the build is a dev build, the variable is set **and** the database
carries the marker, so a live database can never run in test mode.

On the first start the database is filled with:

- users (all sign in without a password): `test-admin` (administrator), `test-boss` (reports, dashboard, all orders),
  `test-dispatcher` (transport), `test-sklad` (Тест Підрозділ 1: sees orders, ticks preparation), `test1`
  (Тест Підрозділ 1) and `test2` (Тест Підрозділ 2): order desk, reports, transport orders;
- the transport demo places (halls, morgues, cemeteries with addresses), cars and transport orders, funeral goods and
  services;
- orders through the program's own API: a full order today with part of its goods prepared, tomorrow a corrected one
  and a military one, one without transport, a cancelled one, two drafts, and another division's ritual in the same
  hall («Зайнято»).

In test mode the sign-in page lists the users (one tap signs in, `POST /api/v1/auth/test-login`), and a user may be
created without a password. Neither route exists outside test mode.

## DEV limitations to check before enabling the desk

- The failed first save writes `orders.draft.new`. Opening a new form starts empty. Recovery needs to account for a request that reached the server but lost its reply, so an automatic retry cannot create a duplicate.
- The local copy uses device time compared with the server's whole-second update time. A stale copy can be retried at the current server revision. Recovery must check account, organisation, order and base revision before offering to restore.
- Editor cleanup calls `saveOnce` directly. A second edit followed by navigation can start another write while a save is still in flight. Use one save queue, including on unmount.
- A correction can call transport's `Amend` with the original desk booking even if only quantities changed. Compare the requested booking fields before amendment. A goods change must leave a dispatcher's later assignment intact.
- Keep the existing production-branch safeguards for conflicts during completion and for fresh hold countdowns when reconciling the branches. Recheck both in DEV with two staff accounts.
