# Orders module

The order desk: the client's order with its general fields, goods and services, drafts with autosave, the order's
history, the preparation list of goods and the rituals scheme. It is installed in every build (backend
`internal/registry`, frontend `src/modules/index.ts`); `config.Dev` no longer decides it. Its tables and columns are
created on start on any existing database (`goOwned`/`goOwnedColumns`; nothing is rebuilt or dropped).

## How it relates to the other modules

- It owns no cars or places. It reserves them from transport through the booking contract (`core.Bookings`), never by
  reading transport's tables. Without transport the order still works; the pickers say transport is not installed.
- It reads products through the catalogue that the reports module provides (`core.Services.Catalog`).
- Products have a **kind**: `goods` (prepared for an order) or `service` (only listed). It is set in
  «Адміністрування → Товари й ціни» per product; every existing product is goods.

## Permissions (no built-in role holds them)

| Code | Scope | Meaning |
|---|---|---|
| `orders.create` | organisation | take client orders for the division: drafts, holds, «Готово», «Коригування» |
| `orders.view` | organisation | read the division's orders, preparation list and rituals |
| `orders.view_all` | platform | the same for every division |
| `orders.prepare` | organisation | tick goods as prepared (each tick is logged in the order's history) |
| `orders.payment` | organisation | the cashier: record the payment of a placed order (how it was paid, cheque number and date) in any transport status; changes nothing else, logged in the history |

`orders.create` also lets its holder reserve and book halls and cars through the order (transport checks every booking
exactly as for its own desk form). Give it only to desk roles that may book transport.

Installing the module grants nothing: an administrator gives the codes to roles in «Ролі». The platform administrator
holds `orders.view_all` through the platform rule that it has every platform-scope code. The order routes need a
division (`Member`): a platform account without a division cannot take orders.

## Screens (`frontend/src/modules/orders`)

«Замовлення» in the menu, three tabs:

- **«Обряди»** (default): the division's placed rituals for a week as transport holds them now. Wide screens: the chosen
  day as a time axis with a row per hall; phones: a list by place. Other divisions' rituals in the same halls are
  «Зайнято» blocks without names. A ritual opens its event card (route, cars, transport status, «N позицій · сума»,
  preparation, «Відкрити замовлення»).
- **«Замовлення»**: «Потрібна дія» first (shown only when there is any: every coming order whose transport the dispatcher
  rejected or whose car a military order took, re-read every minute), then the desk's drafts (shared by the division, a
  live hold is shown), the placed orders of 7 days from a chosen day with their transport status (search by deceased or
  customer, a division filter for `orders.view_all`, optionally with cancelled ones), and last «Старі чернетки» (not
  changed for 7 days).
- **«Підготовка»**: placed orders of 7 days with goods, by date and first time; progress, overdue count; a row opens
  the goods with their ticks («Лише неготові» by default).

The order page (`/admin/orders/:id`, `new` for an empty form):

- **Draft**, top to bottom: the contract's number on the paper form, customer and deceased (with the death certificate, date, military, notes), «Обряд і
  транспорт», «Товари», «Послуги», then the contract's paperwork: the grave (a registered cemetery chosen from
  transport's places — the server checks it and keeps its name and address on the order; choosing it also fills the
  carrying-out's cemetery while that is empty —, street, row, sector, plot, burial time, grave size and kind of burial — empty prints the form's «стандартний» and
  «закопування в могилі труни з тілом померлого»), пп. 3–5 (folded away: the
  booking fills them on print), marker text, wreath ribbons, other obligations, payment (cash with the receipt number
  and date, or cashless) and who signs for the executor (names typed before on the same device are offered). The contract fields live in `orders.details` (JSON); a customer is required for «Готово».
  In more detail, «Обряд і транспорт» (hall with its free
  starts; delivery with pickup place or free text, time and car; carrying-out with 4/6 men, cemetery or cremation,
  same car; car lists mark cars busy at that time), the hold button right under them, «Товари» and «Послуги» (search
  with the 3 closest, catalogue price only, «Оновити ціну» when the catalogue changed, «Підготувати до» per goods line).
  Autosave: text after 600 ms, pickers and lines at once, flushed when the tab is hidden; one save at a time, leaving
  the page included; the first change creates the draft under a key the device chooses (`client_key`), so a retried
  create returns the same draft; a revision conflict shows the colleague's version; a failed save of a draft keeps a
  copy on the device (account, division, order, base revision) and retries; the copy is offered again only to the same
  account and division while the server still holds its base revision.
  The sticky bar shows the sums, the save state, «Видалити чернетку» (asks first) and «Готово» (lists what is missing; each item leads to its field).
  Nothing is marked as wrong before «Готово». A refused hall or car (`busy_*`) is an error on its field, and the form offers
  what is free: the nearest starts, other halls at that time, other cars. A hold warns two minutes before it ends.
- **Placed**: read-only card (summary, transport as the dispatcher holds it, «Диспетчер змінив», «Підготовка N/M»
  with ticks, services, history). «Коригування» asks for a reason, opens the form without autosave and saves every
  change in one step. When the transport was refused or lost its car, a notice says why and «Забронювати знову» opens the
  same form with the reason filled in and sends the transport again even unchanged (`rebook`). «Скасувати замовлення» asks for a reason.
- **Print** (`/print/order/:id`, no menu; «Друкувати договір» on the card, «Переглянути договір» on a draft, which
  prints with a «ЧЕРНЕТКА» mark): the owner's form «Договір-замовлення на організацію та проведення поховання» filled
  from the order: its number, every line in the services table (ПДВ «—») then numbered empty lines up to five, «Всього:»,
  the total in words, the executor's signer, blanks left to fill by hand. «Завантажити Excel» gives the same contract
  as an `.xlsx` in the grid of the owner's own workbook (20 numbered lines, more when the order has more; dates as
  «17 числа 10 місяця»). Empty
  addresses and times of пп. 4–5 come from the booking (the delivery's pickup, the ritual hall), the cemetery from the
  carrying-out. The «пеня» amount stays a blank.

## Status

Phases 1–7 done (contract, transport provider, backend, screens, «Коригування», preparation, «Обряди»).
Phase 8 done: the contract's general fields and the printed contract.

## Dev test mode (`internal/devtest`, dev branch only)

This is dev tooling and stays on the dev branch: a production build (`config.Dev = false`) never enters test mode.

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

## Checks done before enabling the desk

- A retried first save cannot create a second draft: `POST /orders/drafts` takes `client_key`; the same user's same key
  returns the draft already made (with the retry's content while nobody has saved it since). The never-read local
  copy of a new form is no longer written.
- A local copy of a draft is restored only for the same account and division, the same order and the revision it was
  based on; it then saves at that revision. A copy made stale by a colleague's save is dropped with a notice. The
  device clock is not compared with the server's.
- Leaving the editor sends the last change through the same save queue, after any save still running; no retry runs
  after the page is gone and a new draft created after leaving does not navigate back to it.
- «Коригування» asks transport to amend only when the booking, the date, the deceased, the notes or the military mark
  change. A goods, services or contract correction leaves a dispatcher's later changes alone and works while the car
  is «В дорозі»/«Виконано». A transport change then is still refused («Авто вже в дорозі або замовлення виконано»).
- Kept: a revision conflict during «Готово» stops the completion (two staff of one division: the stale side is
  refused with the colleague's name and nothing is booked), and a new hold counts down from the current clock.

Known, not changed: when the transport part of a correction does change, transport receives the desk's whole
booking, so a car or time the dispatcher changed earlier is replaced by the desk's choice for that order.
