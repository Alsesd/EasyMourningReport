---
name: project-architecture
description: Structure and core principles of EasyMourningReport (Go + embedded React SPA): packages, data, access, schema rules
type: project
---

Internal platform of a burial-service business ("Легкий звіт"). One Go binary (stdlib net/http, SQLite via modernc) serves
`/api/v1` and an embedded React 19 + Vite 8 + Tailwind SPA; UI is Ukrainian, user chats in Russian. Backend was ported from
Python; ALL Python compatibility was removed 2026-11-08 before launch (owner: "prod is not launched, clean all legacy, only
this time") — from now on treat existing databases as production data again. Authoritative docs: `CLAUDE.md`, `docs/architecture.md`, `docs/modules/*.md`.

**Packages (`internal/`)**: `core` (contracts: Module, Notifier, SeedTools, text helpers), `store` (open, schema,
backups), `platform` (users, roles, permissions, principal, bootstrap, audit, notifications), `reports`, `transport`,
`orders`, `management` (feature slices), `devtest` (test data of the dev build only), `registry` (installed modules), `web` (router, sessions, CSRF, handlers, scheduler), `system`
(tunnel, health), `update` (self-update), `config`, `assets`, `tunnelbin`. `cmd/server` wires; `cmd/smoke` is the
binary smoke test.

**Principles**
- Access: every route via `a.authed(codes, h)` / `a.member(codes, h)`; org-scope permissions only touch the caller's org.
- Writes: single writer, all mutations in `a.write(ctx, func(tx))`, use only that tx inside. Notifications and audit rows
  are written in the SAME tx as the event.
- Money in integer cents; periods `YYYY-MM`; never touch `data/`, `backups/`, `reports.db`, `secret.key`, `.env`.
- Schema: `fresh.sql` = base tables; later tables in `goOwned` in `store/schema.go` (+ `GoOwnedTables`); columns added
  later via `goOwnedColumns` (idempotent ALTER), tested on an older DB via `baseOnly` in `store_test.go`.
- Frozen fixtures in `testdata/` change only on purpose, with the reason in the commit.
- Verify gate (CI runs it on pull requests and pushes to `main`; run it before committing too): `go vet`+`go test ./cmd/... ./internal/...` (never `./...`), frontend lint/typecheck/test/build,
  and for UI work `scripts/build_go.sh` + `go run ./cmd/smoke -exe dist/legkyi -tunnel` + `scripts/e2e_test.py`.
- Work style: work on a branch (`feat/...`, `fix/...`), `main` changes only through a pull request with green CI
  (docs/deployment.md); run the `verify` skill first; update `docs/API.md`, `schema.d.ts` (hand-maintained), module docs with every API change.
