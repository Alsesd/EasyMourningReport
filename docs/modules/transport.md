# Transport module

**Backend:** `internal/transport/` · **Frontend:** `frontend/src/modules/transport/`

Order desks (organisation employees) order transport for the deceased and request products (coffins, baskets, crosses: the reports catalogue); dispatchers (platform staff) see every desk's orders and requests, reply with a status, assign cars from the fleet, load the requested goods onto a car that already goes to the desk or onto a goods run with a route over several desks.

| File | Owns |
|---|---|
| `module.go` | `core.Module`: permissions, audit actions, usage, demo seed, `Startup` (fleet backfill) |
| `orders.go`, `booking.go`, `claim.go`, `http.go`, `http_orders.go`, `order_input.go`, `dto.go` | Orders for the deceased (delivery, ritual, carriers), bookings of cars and places (`orderBookings`, conflicts), military bumping, statuses, bearers |
| `places.go`, `http_places.go` | The places registry (mourning houses, morgues, cemeteries) and how an order's places are resolved |
| `schedule.go` | The weekly time sheet (`GET /schedule`) |
| `http_override.go` | The manual override (`PUT /orders/{id}/override`) and its change list |
| `fleet.go`, `http_fleet.go` | Fleet registry and plate normalisation |
| `requests.go`, `http_requests.go` | Product requests and the catalogue endpoint (products and prices come from `reports` through `core.Services.Catalog`) |
| `cargo.go`, `http_assign.go` | Cargo lines, remaining quantities, dispatcher assignment (car, time, stops), cargo on orders |
| `runs.go`, `http_runs.go` | Goods runs, their stops, manifests and statuses, the day board |
| `reminder.go`, `dashboard.go` | The 14:30 reminder; blocks for the management dashboard |

The page has six tabs (URL `?tab=`), each shown only to whom it applies: «Замовлення» (everyone with a transport permission, `override` included), «Графік» (the weekly time sheet: everyone with a transport permission), «Продукція» (`create`, `view_all`, `manage`), «Рейси» (the dispatcher's day board: `manage`, `view_all`), «Автопарк» (`manage`), «Місця» (`manage`).

## What an order is

One order per deceased, with two optional transport parts (at least one is required) and an optional farewell ritual between them. Delivery, ritual and carriers of the same deceased live in the same order, so they are always listed together.

| Level | Fields (all required unless marked) |
|---|---|
| Order | service day (`YYYY-MM-DD`), deceased, note (optional), organisation, **submitting employee** (id and a name snapshot: full name, else login) |
| Delivery (optional part) | **car from the fleet**, departure place, time `T_d`, final destination (with a ritual it may be left out: it becomes the ritual's place), transit stops (optional) |
| Ritual («Прощання», optional; not an order on its own) | **place**: an active mourning house or morgue from the places list (an edit may keep its own place after it was deactivated), start time `T_r`; it lasts **1 hour** (`RitualLength`), must end by 24:00 and may not start before the delivery (`T_r >= T_d`) |
| Carriers («винос»: bearers; optional part) | **car from the fleet** («Той самий автомобіль» by default: the delivery's car), crew size (**4 or 6**), time, transit stops (optional: a church), **final point** (required): a cemetery, or a morgue for a cremation (`final: {kind: cemetery|cremation, place_id}`); the **dispatcher assigns the bearers by name** (at most the crew size). With a ritual the carrying starts when it ends (`T_carry = T_r + 60 min`, the input time is ignored) and leaves from its place; without one the time is required, with the same car not earlier than the delivery, and the departure defaults to the delivery's destination. `carriers_time` always stores the effective time. Old rows keep their `cemetery_number` text and have no final point |

**The car is required on every present part** and is picked from the fleet (`car_id`). An old client may still send a typed `car_number`; it is accepted only when it names a fleet car or is a standard plate (otherwise `422` at `delivery.car_number` / `carriers.car_number`). The text columns `delivery_car` / `carriers_car` keep the canonical display form as a snapshot, so old rows keep working. A dispatcher may change the car, time and stops of any open order and the ritual's place and time («Змінити авто й час», `PATCH /orders/{id}/assignment`; with a ritual the carrying time follows it and cannot be set; the same time-order rules and bookings apply; a bumped order that gets a car goes back to `submitted`, its «Авто знято…» reply note cleared). Moving an order to accepted or in progress while a present part has no car is refused (`409`, code `car_required`).

One car may do both parts, or one car delivers while another carries the coffin. When it is the same car (`same_car` in the API) both parts are one run: they are in the same row of the day list, so nothing lands between a car's delivery and its carrying.

At least one of delivery and carriers is required. The last point of the carrying route (cemetery or morgue) is mandatory; stops are optional.

The day list is ordered by the earliest time of each order (then by id). Times are 24-hour `HH:MM`.

## Permissions

| Permission | Scope | Use |
|---|---|---|
| `transport.orders.create` | organisation | «Замовлення транспорту й продукції»: create orders and product requests for your organisation, edit or cancel them while nothing has happened yet, see their status, the dispatcher's reply, the runs that carry your products (your own stops only) and the list of cars. Only your own organisation's records are visible (others answer 404). |
| `transport.schedule.view` | organisation | «Перегляд графіка транспорту»: read-only «Графік» (busy stretches of cars and halls; other divisions appear as occupied). No right to create or see orders; for the cashier. |
| `transport.orders.manage` | platform | «Обробка замовлень транспорту й продукції»: see everything of every organisation, set statuses, assign cars, load products onto orders and runs, create runs, reject requests, keep the fleet. |
| `transport.orders.view_all` | platform | «Перегляд усіх…»: read-only everything, including the day board, runs, cargo and the fleet list. |
| `transport.orders.override` | platform | «Ручне коригування замовлень транспорту»: see every organisation's orders and rewrite any of them in any status (day, times, cars, places, lengths, bearers, status) without the occupancy, time-order and status checks. In no default role (the administrator has every permission). |

A role is a plain set of permissions and the user's division is the scope of what they see: nobody sees other divisions' orders unless a role they hold grants `manage`, `view_all` or `override`. A dispatcher may belong to a division or to none, and one person may hold both `create` and `manage`. The built-in desk role «Підрозділ» (`store`) does not get `create` by default; make or edit a role for the desks in the role editor (the demo role gets it). There are no separate permission codes for products, runs or the fleet.

## Bearers and the printed schedule

The desk orders a crew of 4 or 6. A dispatcher (`manage`) names the men for each carrying order (`PUT /orders/{id}/bearers`, not for rejected or cancelled orders; a desk edit keeps the names but cuts them to a smaller crew). «Схема виносу» on the day view opens a page for printing: carrying orders only, earliest carrying time first, with deceased, organisation, departure place and stops, the ritual, the final point (old rows: the cemetery number), and who carries (a missing crew is flagged). The menu and sidebar are hidden when printing.

## Car occupancy and military orders

**Fixed lengths:** a car trip is 2 hours (`TripLength`), a ritual 1 hour (`RitualLength`); each order stores its own `trip_minutes` / `ritual_minutes`, which only a manual override changes. One pure function, `orderBookings`, lists what an order holds (the conflict check and the time sheet both use it; wall-clock times on the service day, they may run past midnight):

| Block | Resource | Interval | Part |
|---|---|---|---|
| One car for delivery and carrying (normalised plates equal) | the car | `[min(T_d, T_carry), max(T_d, T_carry) + trip)`: from the pickup until the car reaches the cemetery or morgue | `route` |
| Otherwise, the delivery's car / the carriers' car | each car | `[T_d, T_d + trip)` / `[T_carry, T_carry + trip)` | `delivery` / `carry` |
| The ritual | its place | `[T_r, T_r + ritual)` | `ritual` |
| A goods run | its car | `[T, T + 2 h)` | `run` |

Two blocks clash when they hold the same resource (a car by normalised plate, which also matches old free-text rows; a place by id) and overlap (touching ends are free: a car is free again exactly at the end of a block). The neighbouring days are read, so blocks cross midnight. Cars are held by `submitted`, `accepted`, `in_progress` orders and `planned`, `in_progress` goods runs; places also by `bumped` orders (a military order takes the car, not the family's hall). The parts of one order never clash with each other, and an edit never clashes with the order's own old content. The check runs in the same transaction as the write (one writer), on create, edit and assignment. A busy place refuses everybody, a military order too, before anything is bumped: `409` «Зал «…» уже зайнятий: 10:00–11:00. Оберіть інший час або місце.» (a hall already named «Зал …» is not wrapped again: «Зал прощання «Світлиця» уже зайнятий: …»; a morgue: «Місце «…» уже зайняте: …»). A busy time on the neighbouring day is marked in every such message: «00:30 (наступного дня)–02:30 (наступного дня)», «23:30 (напередодні)–01:30». A busy car: `409` «Авто АА 1234 ВВ уже зайняте: 09:00–13:00. Оберіть інший час або авто.» (a goods run: «… уже зайняте рейсом з доставки продукції: …»).

**Military order** (`military: true`, the «Військове замовлення» switch in the form; shown with a badge): it has priority. If the car is taken by an ordinary order, that order is **bumped**: its status becomes `bumped` («Авто знято»; it keeps its ritual place), the reply note says why, the history gets a `bumped` event and the audit log «знято авто із замовлення транспорту». The desk keeps the order, can edit it (another car or time: it goes back to `submitted` and the «Авто знято…» reply note is cleared; the `bumped` history event keeps it) or cancel it. A military order is refused (`409`, nothing is bumped) when the car is already taken by **another military order** or the order on it is **`in_progress`** (the car is out). The flag is stored with the order, audited («· військове») and visible to everyone who sees the order. Any desk with `create` may set it.

## Places

The dispatcher keeps the list of places (`transport_places`, tab «Місця», `manage`): mourning houses («Зали прощання»), morgues and cemeteries, each with a name (unique within its kind, case and spaces ignored: `409` «Таке місце вже є в списку.»), an address and a note. Places are never deleted, only deactivated («Вивести з роботи»: they disappear from the pickers, orders keep the id and a name snapshot). Audit «додано місце», «змінено місце». A ritual takes place in a mourning house or a morgue; the carrying-out ends at a cemetery, or at a morgue for a cremation.

## Time sheet («Графік»)

`GET /schedule?from=&days=` (everyone with a transport permission) lists the resources (active cars, then inactive cars and old free-text plates with a booking, then active mourning houses and morgues) and every booking of the range (orders ± one day whose blocks reach into it; bumped orders only their ritual (an order card's `car_bookings` follows the same rule: none for bumped, rejected or cancelled orders); done orders and runs with `holds: false`; cancelled and rejected never). The default range is the week from Monday in `APP_TIMEZONE`, 1–14 days. A desk sees other divisions' bookings as busy only (no organisation, no deceased); runs are titled «Рейс продукції» for staff and for desks with a stop on them.

## Manual override

Holders of `transport.orders.override` get «Змінити вручну» on every order (`can_override`): `PUT /orders/{id}/override` takes the whole order plus status, ritual and trip length (minutes), bearers and a required reason. Only the shape is checked (dates, times, crew, at least one part, cars in the fleet active or not, places of the right kind active or not); no occupancy, time-order, status or lock checks, nobody is bumped. The change is stored with a history event `override` whose note is the reason and one line per changed field («Час доставки: 09:00 → 10:00», «Статус: Надіслано → Прийнято»; a part added or removed gets a summary line, «Прощання: — → Зал №2, 10:00», then the fields it leaves out: stops, ritual length, the carriers' departure, bearers; a ritual moved to a same-named place of another kind: «Місце прощання: Морг №1 (зал прощання) → Морг №1 (морг)»), the audit line «змінено замовлення транспорту вручну» and a notification to the submitting employee («Замовлення змінено вручну»). The answer carries `warnings`: the clashes the new content has, worded like the refusals. Nothing changed → `422` «Нічого не змінено».

## Statuses

`submitted` (Надіслано) → `accepted` (Прийнято, action «Прийняти») → `in_progress` (В дорозі, action «Виїхали») → `done` (Виконано). A dispatcher may also set `rejected` (Відхилено, a reason is required) from any open status, including `bumped`. `bumped` (Авто знято) is set only by a military order; the desk may edit or cancel it. A desk may `cancel` (Скасовано) only while the order is `submitted` or `bumped`; once the dispatcher has replied, the desk can neither edit nor cancel. `done`, `rejected` and `cancelled` are final. Every change is stored in the order's history (who, when, status, note) and in the audit log. A desk reads the history of its own division's orders; whoever took its car stays unnamed.

The list refreshes every 15 seconds and shows the status and the reply note. On top of that, the bell (see `docs/architecture.md`, Notifications) tells people:

| Event | Who is told |
|---|---|
| New order; order sent again after being bumped; a desk cancels | dispatchers (`manage`), except the person who did it |
| Dispatcher sets accepted / in progress / done / rejected | the employee who submitted the order |
| Car taken by a military order (`bumped`): the order's day and the hours the car is taken | the employee who submitted the bumped order; the dispatchers when it was already accepted |
| Any of the above about a client order made in «Замовлення» | the same people; the desk's link opens the client order |
| Order changed by a manual override | the employee who submitted the order (unless they made the change) |
| New product request; a desk cancels a request | dispatchers (`manage`) |
| Products loaded onto an order («Продукцію додано до замовлення транспорту»), planned into a run («Продукцію заплановано в рейс»), a run with the desk's products changed, a run's status changes («Рейс з продукцією: …», the dispatcher's note is only in this message), a request rejected | employees of that organisation with `create` |
| 14:30 (`REMINDER_AT`, in `APP_TIMEZONE`): the organisation has no order for tomorrow that holds or has done a car (cancelled, rejected and bumped ones do not count) | every employee of that organisation with `create`; once per person and day |

The 14:30 time is only a default for the reminder (`REMINDER_AT`). There is no cutoff for orders: the server accepts an order for any day at any time.

## Fleet and plates

The fleet (`transport_cars`, tab «Автопарк», `manage`) is the list of cars that desks and dispatchers pick from. A car has a plate, an optional note (make, driver), a «нестандартний номер» flag and an active flag («Вивести з роботи» / «Повернути в роботу»: an inactive car disappears from the pickers, old orders keep it). Plates are normalised: trimmed, upper case, spaces, dashes and dots dropped, Latin lookalikes (A B C E H I K M O P T X) turned into Cyrillic. A standard plate is two letters, four digits, two letters (`АА1234ВВ`) and is displayed `АА 1234 ВВ`; the input formats it as you type. Anything else (military, transit, foreign) needs «Нестандартний номер» and 3 to 20 characters. Duplicates are refused (`409`). At start-up `Startup` inserts (insert-only, idempotent) the distinct car strings of existing orders that normalise to a standard plate; a car a dispatcher deactivated stays inactive.

## Product requests

A desk (`create`) requests products for a need date (tab «Продукція», «Нова заявка»): rows of a product (searchable combobox over the active, not archived catalogue: any word, a prefix of any word, numbers exact, a Latin keyboard layout falls back to Ukrainian) and a quantity, optional «Для кого» (deceased), note and **«Бажане авто»** (optional: a preference for the dispatcher, it creates no cargo). Each item **snapshots the product's latest actual price** from the catalogue (`unit_price_cents`, null when the product has no price) when it is created or edited; the request shows line sums and «Разом». The same product twice becomes one line.

The desk may edit a request while nothing is loaded (`submitted`) and cancel it while nothing is loaded. A dispatcher may reject it with a required reason while nothing is loaded.

**Status is derived, not typed:** `submitted` («Надіслано», nothing loaded), `partial` («Частково завантажено»), `planned` («Заплановано», all quantities loaded), `delivered` («Доставлено»: all loaded and every carrier `done`), `cancelled`, `rejected`. Only submitted / cancelled / rejected are stored. Cargo on a cancelled or rejected order or a cancelled run does not count as loaded, so the quantity becomes free again.

## Cargo and goods runs

A cargo line is (request item, quantity) placed either on a **transport order** (the destination is the order's organisation) or on a **goods run stop** (the destination is the stop's organisation). The server refuses a line whose item belongs to another organisation than the destination (`422`), a request that is cancelled or rejected (`409`), and a quantity above what is still not loaded (`422`; computed inside the write transaction, the carrier's own earlier lines excluded). Replacing a carrier's cargo deletes its old lines first in the same transaction.

Dispatcher flows:

- **«Додати до рейсу»** on an open request: a dialog lists the orders and runs of that day that already go to the desk (car, time), the dispatcher picks one and enters quantities (at most what remains). For an order this is `PUT /orders/{id}/cargo`, for a run `PATCH /runs/{id}`. If nothing goes there that day, «Створити рейс».
- **«Новий рейс»**: car (required), time, departure (default «Склад»), note, and a route of stops (a desk and a place, default the desk's name; reorder up and down). Each stop's lines are picked only from that desk's open request items. At least one stop. A run is editable while `planned`; its status goes planned → in progress («Виїхали») → done («Виконано»), or cancelled («Скасувати рейс») from planned or in progress.

Every order and run that carries goods shows its **manifest** («Вантаж»): per destination, in route order, product, quantity and the snapshotted price and sum. A desk sees only its own stops and manifest lines of a run.

The **«Рейси» tab** (`GET /board`) shows the day per car, in time order: orders and runs in lanes, a lane «Авто не призначено», «Вільні авто», and the panel «Незаплановані заявки» (open requests needed up to 120 days ahead, older first). The date strip also counts open product requests and runs per day.

## API

All under `/api/v1/transport`; see `docs/API.md`. `GET /orders` takes `date` (default today) or `from`/`to` (at most 400 days), plus `status` and, for staff, `organisation_id`.

## Data

Go-owned tables (`internal/store/schema.go`, `goOwned`): `transport_orders` (plus `delivery_car_id` / `carriers_car_id`; transport v3: `has_ritual`, `ritual_place_id`, `ritual_place`, `ritual_time`, `ritual_minutes` (60), `trip_minutes` (120), `final_kind`, `final_place_id`, `final_place`), `transport_places`, `transport_order_stops` (ordered, per part), `transport_order_events` (the history), `transport_cars`, `product_requests` (with an optional `car_id` and `car_plate` snapshot), `product_request_items` (with `unit_price_cents`), `transport_runs`, `transport_run_stops` and `transport_cargo`. An organisation that has orders, product requests or run stops is archived instead of deleted.

## Demo

`DEMO=1` seeds the fleet (АА 1234 ВВ «Катафалк Mercedes», ВС 5678 АА «Катафалк Ford», КА 0101 КК «Вантажний Renault», nonstandard ЗСУ1234 «Військовий (демо)»), the places (mourning houses «Зал прощання «Світлиця»», «Зал прощання на Лук’янівці»; morgues «Морг №1 (вул. Оранжерейна)», «Морг №2 (вул. Пирогова)»; cemeteries «Байкове кладовище», «Берковецьке кладовище», «Лісове кладовище»), two orders for today linked to those cars (one with both parts, a ritual in «Світлиця» and the final point «Байкове кладовище») for the demo divisions, and lets the demo desk role place orders and requests. The catalogue is the reports module's demo products, which carry prices.

## Bookings for the order desk

Transport provides `core.Bookings` to the orders module (`internal/transport/provider.go`); the order desk never reads
transport's tables.

- **Hold** («Забронювати на 20 хв»): a draft's ritual place and chosen cars are written to `transport_holds` until
  now + 20 min (pressing again extends it). A live hold is busy for everybody else: desks' orders, goods runs, other
  drafts and military orders (a reservation has nothing to bump) get «… зарезервоване іншим замовленням до 12:23».
  «Графік» shows it as «Резерв». Expired holds are ignored at once and deleted after midnight.
- **Confirm** («Готово»): the same checks, bump, audit line and dispatcher notification as a desk's own order; the
  order keeps `source_ref` = the client order. The desk's transport form refuses to edit or cancel such an order
  («змініть … через «Замовлення»»); dispatcher actions and the override work as usual.
- **Amend keeps the dispatcher's changes.** The order desk sends what the order held before (`Prev`); a part or field it did
  not change keeps the transport order's current value (`internal/transport/amend.go`). With no change to the day, the ritual
  or a trip, the schedule is not checked or claimed again.
- **Amend** («Коригування»): normal checks (not the override), refused once the car is on the road or the order is
  done; history event `correction` with the reason and the change lines; the dispatcher is notified when the order
  was already accepted. **Cancel** likewise.
- **Availability**: per active hall/morgue the busy stretches and the free ritual starts (06:00–23:00, every 30 min);
  per active car its busy stretches; other divisions' bookings without names.
- **State**: the booking as it is now (status, ritual, cars and blocks) and the dispatcher's later changes.
