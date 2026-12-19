---
name: project-order-desk
description: order-desk BETA (separate `orders` slice, only on branch beta/order-desk via const config.Beta, core.Bookings implemented by transport, hold button, «Коригування», goods/services via products.kind, preparation ticks) — approved 2026-12-19, checkpoint tag checkpoint/pre-orders-beta
type: project
---

Plan: `.claude/plans/order-desk.md` (v2 + §11–13). Approved 2026-12-19 as a **beta dev test**; all §10 defaults
accepted ("whatever, it is beta"). Work on branch `beta/order-desk`; the code before the module is tagged
`checkpoint/pre-orders-beta` (owner asked for a checkpoint to return to).

Owner answers: hold only by an explicit button under the pickers (hint, 20 min per press); no price edits, no
free-text lines; rituals scoped to the division; after «Готово» edits only via «Коригування» (reason, logged);
order **separate from transport logic**; goods vs services split (suggested `products.kind`); goods lines carry a
prepared flag + ready-by time, with a «Підготовка» view of upcoming funerals.

**Why:** more order features are coming and it is an experiment, so it must be isolated and removable.
**How to apply:** orders talks to transport only through `core.Bookings` (provider hook like `Catalog`), inside the
caller's write tx; never HTTP between slices. Module registered only in the beta build (config.Beta = true on the beta branch, no env toggle); transport must
behave exactly as before without it. After «Готово» the transport booking is the truth for times/cars. Ticking
«Підготовлено» is not a correction. «Коригування» (orders) ≠ transport «Коригувати» override.
See [[project-slice-boundaries]], [[feedback-slice-isolation]].

Beta setup (2026-12-19, owner): no env toggle; the beta is the branch beta/order-desk kept next to main, spun up on
the VPS by hand. config.Beta (const) forces HOST=127.0.0.1 and locks the tunnel off. Beta PWA icon: bright pink, not blue.
Set config.Beta=false when merging into main. Local dev instance:
data in `~/.local/share/legkyi-dev` (outside the repo), port 8100, `DEMO=1`.
