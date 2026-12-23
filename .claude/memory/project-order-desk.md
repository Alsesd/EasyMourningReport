---
name: project-order-desk
description: order desk (separate `orders` slice, in every build since 2026-12-20; core.Bookings implemented by transport, hold button, «Коригування», goods/services via products.kind, preparation ticks, printed contract); what the owner decided and how to test it
type: project
---

Started as a dev-only experiment (approved 2026-12-19; the code before it is tagged `checkpoint/pre-orders-dev`), in
production since 2026-12-20 (#41, #42): installed in every build, `config.Dev` no longer decides it. All eight phases are
done, the general fields and the printed contract («Договір-замовлення») included. How it works: `docs/modules/orders.md`;
why the booking contract is an in-process interface: `docs/adr/0005-booking-contract-between-modules.md`; what is not
built: `.claude/plans/open-items.md`.

Owner answers: hold only by an explicit button under the pickers (hint, 20 min per press); no price edits, no
free-text lines; rituals scoped to the division; after «Готово» edits only via «Коригування» (reason, logged);
order **separate from transport logic**; goods vs services split (`products.kind`); goods lines carry a
prepared flag + ready-by time, with a «Підготовка» view of upcoming funerals.

**Why:** more order features are coming, so it must stay isolated and removable.
**How to apply:** orders talks to transport only through `core.Bookings` (provider hook like `Catalog`), inside the
caller's write tx; never HTTP between slices. Transport must behave the same without the module. After «Готово» the
transport booking is the truth for times/cars. Ticking «Підготовлено» is not a correction. «Коригування» (orders) ≠
transport «Змінити вручну» override (named «Коригувати» until 2026-12-23). See [[project-slice-boundaries]], [[feedback-slice-isolation]].

Dev build (branch dev next to main, started on the VPS by hand, no env toggle): `config.Dev` and the frontend's `DEV`
are true there, which forces HOST=127.0.0.1, locks the tunnel off and allows the test mode (`internal/devtest`). Both are
false on `main`; CI refuses DEV markers in anything that goes to `main`. Local dev instance: data in
`~/.local/share/legkyi-dev` (outside the repo), port 8100, `DEMO=1`.

Testing needs an account **inside a division** with the orders codes: the admin `alsesd` has no division, so division
roles can't be assigned to it and the desk's routes (`Member`) refuse it.

**Minimal contract, advance booking, numbers, providers (2026-12-23, owner request):** the desk worked from Excel files that differ
per case. One order ripens: booked (`reserved`) → draft → placed `short` (no hall or cars yet) → complete; never a second entity. An advance booking
holds the hall, not cars (a held car refuses even military orders). Four private ritual providers tag orders (name on top, on the
contract too); numbering per division is an assumption. The schedule is a sum of sources (`api.sources`). `incomplete(o)` lets
an order settled with gaps be corrected.
**Why:** private providers often need only a hall, goods and services and come with their own car.
The owner rejected a separate short form (2026-12-23): one form, and «Готово» needs exactly what their example contract has
filled in (number, customer, deceased, certificate, cemetery, burial time, п. 5 address, signer, one line).
**How to apply:** do not add a second form or mode; a new field is optional or `Later` unless the owner's paper needs it.
No cashier role or access level (owner, 2026-12-23): the desk records the payment, and an order with a payment is «Оплачено».
Order of the form (owner, 2026-12-23): who (certificate, issuer, cause of death, phone, reserve contact, address: desk only, never
printed) → date, time, carrying-out → services, then goods, usual ones first (`suggest.ts`) → optional transport.
Never commit the owner's example file: it has real names.
Research behind it: `.claude/notes/order-desk-research.md`.

**Lost transport (2026-12-23):** a rejected or bumped client order carries `needs_action` + `note` (`core.BookingState.Attention`),
is listed by `GET /orders?status=action` and in «Потрібна дія», and is sent again by a correction with `rebook` (a rejected one
becomes a NEW transport order, so an order can have several `source_ref` rows: always read the newest).
**Why:** before this a rejected booking could never be made again (404) and nobody was told.

Free-price position (owner, December 2026: «Доплата» without a fixed price): `products.free_price`; the desk types the amount on the order line, any other price still comes only from the catalogue. In the reports it is kept at 1 ₴, so its quantity is the amount in whole hryvnias.
