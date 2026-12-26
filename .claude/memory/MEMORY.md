# Memory index

- [feedback-slice-isolation](feedback-slice-isolation.md) - slices talk to core only; track and fix interference immediately (user directive)
- [project-slice-boundaries](project-slice-boundaries.md) - dependency rules, enforcing tests (both verified to fail on planted violations), module HTTP via core.Routes, fixed leaks
- [project-architecture](project-architecture.md) - packages, principles, gates, work style
- [project-module-functions](project-module-functions.md) - what reports (daily: per-day submit, month = sum)/transport (v2: fleet, product requests, cargo, runs; v3: places, ritual, one car block, Графік, override)/notifications/backups do, key rules
- [project-frontend-structure](project-frontend-structure.md) - frontend folders and UI conventions
- [feedback-ui-scale](feedback-ui-scale.md) - adjustable interface scale per device; font sizes in rem, never px
- [feedback-docs-separation](feedback-docs-separation.md) - agent material in .claude/, human docs only in docs/ (user directive)
- [feedback-no-ai-attribution](feedback-no-ai-attribution.md) - no AI attribution in commits or human docs; fixed commit author; enforced by blank `attribution` in .claude/settings.json (owner directive)
- [project-biometric-login](project-biometric-login.md): root causes of the missing auto biometric prompt; conditional mediation on the login page
- [project-order-desk](project-order-desk.md) - the `orders` slice: in every build since 2026-12-20, all phases done; minimal valid contract (no separate short form), advance booking, contract numbers, private providers (2026-12-23); owner's decisions, dev build, how to test; open items in .claude/plans/open-items.md
- [feedback-beta-is-dev](feedback-beta-is-dev.md) - "beta branch" = origin/dev; review of 2026-12-19 in .claude/notes/
- [dev-markers](feedback-dev-markers.md) - merging main into dev drops the DEV markers without a conflict; what to restore and how to check
- [project-test-and-access-facts](project-test-and-access-facts.md) - fast test hashing, access levels in the role editor, corrections keep dispatcher changes, ProductUse hook, SQLite verdict
- [feedback-telegram-bot](feedback-telegram-bot.md) - one bot, one pinned message edited in place; only trouble makes a message (user directive)
