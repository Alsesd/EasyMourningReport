---
name: dev-markers
description: merging main into dev silently turns the dev build into a production build; restore four files afterwards
type: project
---

Main removed the DEV markers in a normal commit, so merging `main` into `dev` flips them without a conflict. After every
such merge check `git diff origin/dev HEAD` for these files and keep dev's lines: `internal/config/dev.go` (`Dev = true`),
`frontend/src/platform/dev/dev.ts` (`DEV = true`), the `[DEV]` title in `frontend/index.html`, and the name, description
and pink colour in `internal/assets/static/manifest.webmanifest`.

**Why:** with `Dev = false` a dev copy starts the production tunnel (its data holds the tunnel token). PR #51 nearly did this;
only the CI step "Smoke test (beta origin behind external tunnel)" caught it.
**How to apply:** on every main → dev merge, run `go run ./cmd/smoke -exe dist/legkyi -external-tunnel` before pushing. Merges
towards `main` are the other way round and are guarded by `production-markers.sh`.
