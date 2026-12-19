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

- **Draft**: «Загальні відомості» (placeholder until the owner's form), «Обряд і транспорт» (hall with its free
  starts; delivery with pickup place or free text, time and car; carrying-out with 4/6 men, cemetery or cremation,
  same car; car lists mark cars busy at that time), the hold button right under them, «Товари» and «Послуги» (search
  with the 3 closest, catalogue price only, «Оновити ціну» when the catalogue changed, «Готово до» per goods line).
  Autosave: text after 600 ms, pickers and lines at once, flushed when the tab is hidden; the first change creates
  the draft; a revision conflict shows the colleague's version; a failed save keeps a copy on the device and retries.
  The sticky bar shows the sums, the save state, «Видалити чернетку» (asks first) and «Готово» (lists what is missing).
- **Placed**: read-only card (summary, transport as the dispatcher holds it, «Диспетчер змінив», «Підготовка N/M»
  with ticks, services, history). «Коригування» asks for a reason, opens the form without autosave and saves every
  change in one step; «Скасувати замовлення» asks for a reason too.

## Status

Phases 1–7 done on `dev` (contract, transport provider, backend, screens, «Коригування», preparation, «Обряди»).
Phase 8 (the general fields from the owner's order form) waits for the form.
