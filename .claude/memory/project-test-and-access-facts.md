---
name: project-test-and-access-facts
description: facts from the 2026-12 whole-repo review - fast test hashing, access levels over permission codes, desk corrections merged with dispatcher changes, SQLite verdict
type: project
---

- `internal/web` tests hash passwords with few iterations through `platform.SetTestIterations` (panics outside a test binary);
  production stays at 600,000. **Why:** the suite took two minutes, all of it PBKDF2.
- The role editor shows areas and levels (`core.AccessArea`, `GET /access-areas`), not 19 codes (owner: one permission per
  action in the UI is not OK). Codes and server checks are unchanged. **How to apply:** a new permission code needs a place in an area.
- `orders` keeps the booking as the desk chose it, `transport_orders` as the dispatcher left it. A correction sends `Prev`
  and `transport/amend.go` keeps what the desk did not touch. **How to apply:** never write the desk's copy over the live order.
- `core.Module.ProductUse`: a module that stores product ids must report them, or the catalogue deletes a product in use.
- Database: SQLite stays; study and open decisions in `.claude/plans/open-items.md`.
