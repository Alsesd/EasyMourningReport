# ADR 0005: Modules book each other's resources through an in-process contract

- Status: Accepted and implemented
- Date: 2026-12-19

## Context

The order desk (`orders`) takes a client's order: goods, services, a farewell hall and cars. Halls, cars, the
dispatcher's work and the rules for what is busy belong to `transport`. A module may not import another module or read
its tables ([architecture](../architecture.md)), yet «Готово» must save the order and book the car together, and a
family at the desk needs a hall held while it decides.

The first plan grew the client's order out of `transport_orders`. The owner asked for the order to be separate from the
transport logic, because more order features are coming.

## Decision

- `internal/core/bookings.go` defines the interface `core.Bookings` with plain types: `Availability`, `Hold`, `Release`,
  `Confirm`, `Amend`, `Cancel`, `State`, and since 2026-12-23 `Reserve` (a hall to the end of the day) and `Rituals` (every
  use of a hall in a range, whoever made it). Transport implements it (`internal/transport/provider.go`) and offers it as
  `core.Module.Bookings`; the shell hands the first provider to every module as `core.Services.Bookings`, the way
  `Catalog` already works for products.
- Calls that change something take the **caller's write transaction** (`*sql.Tx`).
- The direction is one way: orders calls transport, transport never calls orders. Transport stores the order's name
  (`BookingRef`, `orders:<id>`) and never parses it. What the dispatcher changes later is read with `State`.
- After «Готово» the transport booking is the truth for times, places and cars. The order keeps only what the desk
  asked for, and its card says what the dispatcher changed.
- A taken resource is a `*core.BookingConflict` with the text users read.

## Alternatives

- **HTTP endpoints between the modules.** This is one binary with one SQLite database. An HTTP call cannot share the
  caller's transaction, so a crash between "booked" and "order saved" would leave a car held by nothing. It would also
  need a second sign-in check and error mapping. Endpoints stay the boundary for the browser only: the orders page
  calls `/orders/...`, and the orders module answers through the interface.
- **The client's order as part of `transport_orders`.** One table and one card, but every order feature would then grow
  inside the dispatcher's module.

## Consequences

- An order and its booking commit together or not at all. A provider must use only the transaction it is given: opening
  another one deadlocks on the single writer.
- Without transport, orders still works: `Services.Bookings` is nil, the pickers say so, goods and drafts work.
- Transport's own behaviour does not depend on orders. A booking made for an order is edited through the order; the
  desk's transport form refuses it.
- If transport ever becomes its own service, the provider behind the interface changes, but the shared transaction is
  lost and `Confirm` needs a new answer to a half-finished booking.
- The first provider wins silently. A second module that books resources needs an explicit choice first.
