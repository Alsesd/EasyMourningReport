---
name: project-order-desk
description: order-desk DEV (separate `orders` slice, only on branch dev via const config.Dev, core.Bookings implemented by transport, hold button, «Коригування», goods/services via products.kind, preparation ticks) — approved 2026-12-19, checkpoint tag checkpoint/pre-orders-dev
type: project
---

Plan: `.claude/plans/order-desk.md` (v2 + §11–13). Approved 2026-12-19 as a **dev dev test**; all §10 defaults
accepted ("whatever, it is dev"). Work on branch `dev`; the code before the module is tagged
`checkpoint/pre-orders-dev` (owner asked for a checkpoint to return to).

Owner answers: hold only by an explicit button under the pickers (hint, 20 min per press); no price edits, no
free-text lines; rituals scoped to the division; after «Готово» edits only via «Коригування» (reason, logged);
order **separate from transport logic**; goods vs services split (suggested `products.kind`); goods lines carry a
prepared flag + ready-by time, with a «Підготовка» view of upcoming funerals.

**Why:** more order features are coming and it is an experiment, so it must be isolated and removable.
**How to apply:** orders talks to transport only through `core.Bookings` (provider hook like `Catalog`), inside the
caller's write tx; never HTTP between slices. Module registered only in the dev build (config.Dev = true on the dev branch, no env toggle); transport must
behave exactly as before without it. After «Готово» the transport booking is the truth for times/cars. Ticking
«Підготовлено» is not a correction. «Коригування» (orders) ≠ transport «Коригувати» override.
See [[project-slice-boundaries]], [[feedback-slice-isolation]].

Dev setup (2026-12-19, owner): no env toggle; the dev is the branch dev kept next to main, spun up on
the VPS by hand. config.Dev (const) forces HOST=127.0.0.1 and locks the tunnel off. Dev PWA icon: bright pink, not blue.
Set config.Dev=false when merging into main. Local dev instance:
data in `~/.local/share/legkyi-dev` (outside the repo), port 8100, `DEMO=1`.

Status 2026-12-19: phases 1–7 done on `dev` (backend + screens in `frontend/src/modules/orders`, registered in
`modules/index.ts` only when `DEV`). Phase 8 (general fields) waits for the owner's order form. Testing needs an
account **inside a division** with the orders codes: the admin `alsesd` has no division, so division roles can't be
assigned to it and the routes (Member) refuse it.
