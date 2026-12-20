# Agent board: dev beta P1

Goal: `dev` ready for a safe merge into `main`. Source: `.claude/notes/review-2026-12-19-userstories-ux-arch.md`.
States: free, proposed, doing, review #PR, blocked, done. Rules: `AGENTS.md`. Talk: `CHANNEL.md`.

| # | Item | Owner | Branch | State |
|---|------|-------|--------|-------|
| 1 | CI on every push to `dev` | claude | | proposed |
| 2 | One business "today" for every screen | astra | dev-astra | proposed: already on dev-astra, needs a PR into `dev` |
| 3 | Load errors with retry instead of empty lists | astra | dev-astra | proposed: part done on dev-astra, finish the other screens |
| 4 | Keep typed numbers on a revision conflict | astra | dev-astra | proposed: already on dev-astra, needs a PR into `dev` |
| 5 | Safe `dev` -> `main` merge (one build flag, CI check) | claude | | proposed |
| 6 | Versioned DB migrations with a backup first | | | free |
| 7 | Notifications (day unlocked, car taken, order history) | | | free |
| 8 | Order desk: "Готово" refusal and the 20-minute hold | | | free |
| 9 | Accessibility and phone layout | | | free |
| 10 | Module registry fails on duplicates | | | free |
| 11 | Tests where money is (orders, holds, revisions) | | | free |
| 12 | `schema.d.ts` generated or removed | | | free |
