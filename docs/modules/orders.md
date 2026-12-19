# Orders module (beta)

The order desk: the client's order with its general fields, goods and services, drafts with autosave, the order's
history, the preparation list of goods and the rituals scheme. **Beta**: it exists only on the `beta/order-desk` branch, kept next to main.
There is no switch: a build from that branch (`config.Beta = true`) installs it, listens on 127.0.0.1 only and never
starts the public tunnel. Main has no orders routes, permissions or menu entry. Set `config.Beta` to false when merging.

## How it relates to the other modules

- It owns no cars or places. It reserves them from transport through the booking contract (`core.Bookings`), never by
  reading transport's tables. Without transport the order still works; the pickers say transport is not installed.
- It reads products through the catalogue that the reports module provides (`core.Services.Catalog`).
- Products have a **kind**: `goods` (prepared for an order) or `service` (only listed). It is set in
  «Налаштування → Товари» per product; every existing product is goods.

## Permissions (no default role holds them during the beta)

| Code | Scope | Meaning |
|---|---|---|
| `orders.create` | organisation | take client orders for the division: drafts, holds, «Готово», «Коригування» |
| `orders.view` | organisation | read the division's orders, preparation list and rituals |
| `orders.view_all` | platform | the same for every division |
| `orders.prepare` | organisation | tick goods as prepared (each tick is logged in the order's history) |

## Status

Phase 1: the contract, the switch, product kinds and the catalogue endpoint. The desk flow, holds, corrections, the
preparation list and the rituals scheme come in the next phases.
