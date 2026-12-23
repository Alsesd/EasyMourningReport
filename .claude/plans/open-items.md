# Open items

What the implemented plans left unbuilt or undecided, and the still open findings of the whole-app review. The plans
(product orders, transport v2 cargo, transport v3 time sheet, order desk) were deleted on 2026-12-22 once built; their
text is in git history (`git show bb02731:.claude/plans/<name>.md`). How things work now: `docs/modules/*.md`.
Written 2026-12-22 against `bb02731`. Items listed as done were confirmed in the code; not every open one was, and
fixes are under way in parallel, so re-check an item before starting it.

## Questions for the owner

- **«Оформлено/оплачено»**: does a transport order or product request need a stored paid status?
- **Ordered goods and the daily report**: nothing links them now, so nobody counts a sale twice. Keep it so?
- **Two ways to book a car**: a desk with both `orders.create` and `transport.orders.create` can enter one funeral in
  «Транспорт» and in «Замовлення». The order-desk plan was to hide the transport form for roles with `orders.create`
  once the desk works; it is still shown.
- **Contract numbers** are per division (built 2026-12-23 on an assumption): one company-wide sequence instead?
- **«Неробочі дні»**: branch `feature/report-days-off` (2026-12-19) lets a reviewer mark days as not worked. Not merged on
  2026-12-23, because the owner's recorded rule is that there are no days off. Merge or drop?
- **Notifications, second half**: the guided set-up, «Мої пристрої» and the service worker part of
  `.claude/plans/reliable-notifications.md` (Task 2) are not started; the server half is in `dev`.
- **Slots booked ahead** hold the hall to the end of the day with no expiry and no limit; the names of the four private
  providers are to be entered by the administrator.
- **Holds** can be extended without limit (each press is logged). Accepted as a default for the dev test only.
- **Default grants**: no built-in role gets `transport.orders.create` or any `orders.*`; an administrator must edit roles
  on a fresh install. Document as intended or add grants?
- **Reminders**: nothing reminds about an order due today or nags the dispatcher about unanswered orders.
- **Real catalogue size**: unknown; search runs in the browser over the whole catalogue (fine for thousands of rows).

## Unbuilt from the plans

- **Assortment per division** (`organisation_products`; empty = every active product; must not change the report form).
  Open: who maintains it (administrator, division manager, the desk).
- **Product search**: order by how often the desk orders a product (no data for it yet); a one-typo stage; a copy of
  the catalogue in IndexedDB for an instant start offline.
- **`closed` status of a client order** when transport finishes the funeral (only draft, placed, cancelled exist).
- **Division filter** in «Підготовка» («Замовлення» has one since 2026-12-23) for `orders.view_all` (the API takes `organisation_id`).
- **Clearing a car** in the dispatcher's assignment: an absent or null `car_id` keeps the car.
- **A stored note on a goods run**: the note of a status change goes only into the desks' notification.
- **Products by category**: `products.kind` (goods, service) can become a category id later without changing orders.

## Rationale worth keeping

- **`products.kind`, not a services table**: services need the same price history, archive, catalogue screen and report
  lines; a second table would duplicate them.
- **Goods requests live in transport** because the same dispatcher carries them; no new permission codes for that reason.
- **Prices are snapshots** on request items and order lines: a mid-month price change must not rewrite an order.
- **The desk's car is required** on a transport order (owner), and there is **no 15:00 cutoff**: late orders are never blocked.
- **A military order never takes a goods run's car**: runs have no `bumped` state. It also never takes a hall.
- **«Коригування» (orders) keeps every check; «Змінити вручну» (transport override, «Коригувати» before) skips them.**
- **A hold is dropped when the choice changes**, never silently re-held, so the desk always knows what is reserved.
- Why modules talk through an interface and not HTTP: `docs/adr/0005-booking-contract-between-modules.md`.

## Still open from the review of 2026-12-19

Numbers refer to `.claude/notes/review-2026-12-19-userstories-ux-arch.md`, which has the details and file references.
Done since then: failed loads have an error and retry (UX 1), one business "today" (2), numbers kept after a revision
conflict (5), DEV bar offset (8c), dashboard month in the URL (15, in part),
no press motion on buttons (22, in part), a CI guard against DEV markers on `main` (architecture 1, in part), API and ADR docs (12).

Built on 2026-12-23 (workflow and forms; principle: whoever has to act next is told, taken to the right place and can finish it
there): UX 3, 4, 6, 7 (softer variant: the transport form points desks to «Замовлення»), 8, 8a, 8b, 9, 11, 12 (without export), 13, 16
(footer), 17, 18 (404 page), 19 (order filters) and the wording. A rejected client order could not be booked again at all before.

UX, second priority:
- 10 shorter transport form on phones; 12 audit log export; 14 a division manager's view of their staff's sessions; 15
  comparison with the previous month; 19 a stricter check before print.

UX, polish: 20 copy yesterday, favourites, import preview, effective-dated prices; 21 device setup in the account menu;
22 archive icon for divisions; 23 «Ще» in a full bottom bar; 24 a driver's day sheet, bearer double-booking warning.

New stories (owner's call): reminder before midnight; asking for an unlock; the dispatcher's morning digest; preview of
what a military order bumps; alerts for overdue backups or a failed integrity check; signing out all own devices.

Architecture:
- 1: one build flag for both `dev` switches and a test that they agree. 2: versioned migrations (`user_version`).
- 3: CI on pushes to `dev`. 4: a typed registry for capabilities that fails on duplicate providers.
- 5: generate or check `schema.d.ts` against the Go DTOs; contract fixtures for orders. 6: table tests in `reports`,
  `transport` and `orders` (most coverage comes from `internal/web`).
- 7: shared date helpers in `core`. 8: split the largest files. 9: query-key factories. 10: `slog`, request ids, a
  slow-transaction log. 11: smaller transport chunk. 13: default grants (question above).

## Open from the database study of 2026-12-23

Verdict: stay on SQLite (a remote Postgres such as Neon makes a day save about 6 s at 35 ms per round trip: 180 statements).
Reconsider with a second app server or over about 100 writes a second (ADR 0003). Fixed at once: a desk's correction undoing the
dispatcher's change, the board reading every delivered request, products in orders deleted for good, two dashboard queries.

- **Litestream**: dropped for encrypted restic copies every 5 minutes (owner, 2026-12-23): Litestream 0.5 has no client-side encryption.
- A desk's transport order edit has no stale-form check (product requests have one through `updated_at`).
- Month and day reads run several SELECTs without one read transaction: a total can differ from its days during a save.
- The hourly backup hashes every row to see whether anything changed (`fingerprint()`): 26 s on a 1 GB database.
- Permissions are checked before the write transaction, so a write already queued while its account is disabled still lands.

## Open from the frontend speed study of 2026-12-23

Cold load on a slow phone is network, not CPU. Cloudflare already serves the files as brotli (checked), so origin compression is
not needed. No server work is worth moving to the browser; no bootstrap endpoint, SSE or list virtualisation for now.

- Preload the shell and landing chunks (about 0.5 s sooner to data, first paint about 0.3 s later on a slow phone).
- Prefetch a section on `pointerdown` or hover (first visit to a section waits 0.8 to 1.4 s); needs a `preload` on `ModuleRoute`.
- Load the report's `days` and today's form in parallel (about 0.16 s).
- `BoardPanel` `NEXT_RUN` and the trip and ritual lengths in `timesheet.ts` repeat server rules: have the API return them.
