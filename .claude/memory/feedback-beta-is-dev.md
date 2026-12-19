---
name: feedback-beta-is-dev
description: "the beta branch" means origin/dev (the beta build was renamed dev); research and work go there when asked
type: feedback
---

When the owner says "the beta branch" / "beta", they mean `origin/dev`: commit 0028281 renamed the beta build to
dev; there is no branch named `beta` (only the tag `checkpoint/pre-orders-beta`).
**Why:** owner, 2026-12-19, during a whole-app review: "Use the beta branch" after research had started on main.
**How to apply:** base reviews/work on `origin/dev` when beta is mentioned; dev carries the orders slice and
`config.Dev = true`. Whole-app review notes: `.claude/notes/review-2026-12-19-userstories-ux-arch.md`.
