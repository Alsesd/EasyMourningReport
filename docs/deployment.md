# Deployment and releases

Production is one Linux server (NixOS) that builds the program from this repository and runs it as a systemd
service behind the Cloudflare Tunnel. Its configuration (service, sandbox, deploy commands, monitoring, Telegram bot,
off-site backups) lives in the owner's NixOS configuration, not in this repository. Nothing is published to GitHub
Releases any more: the self-update of the single-file program is for copies run by hand, and production has it off
(`AUTO_UPDATE=0`).

## The road to production

```
branch ──pull request──▶ main ──CI tags Soup.V7.0.N──▶ legkyi-deploy on the server
           CI must pass
```

1. **Work on a branch** (`fix/...`, `feat/...`). `main` changes only through a pull request and is always deployable.
2. **CI** (`.github/workflows/ci.yml`) runs on every pull request and every push to `main`: frontend lint, typecheck,
   tests and build; `go vet` and `go test`; the Linux binary built with `scripts/build.sh`; the bundled-build tests;
   local smoke checks and the browser end-to-end test. The beta (`dev`) check also verifies that the local
   origin doesn't start an embedded tunnel: the VPS routes the separate beta hostname. Production CI still
   starts the bundled tunnel process and verifies that it shuts down with the app. Merge only when CI is green.
   Protect `main` on GitHub (Settings → Branches): require a pull request and the `Lint, test, build, smoke` check.
3. **Release = a Soup tag on `main`.** After a green push to `main` that changes the program, CI tags it
   `Soup.V<series>.<n>` (the next free number, e.g. `Soup.V7.0.0`; docs-only pushes get none). To start a new series,
   set `SERIES` (major.minor) and `PREVIOUS_TAG` in `ci.yml`. The first 7.0 comparison uses `Soup.V6.8`, then each change increments the patch number. Nothing is published as a GitHub release.
   `scripts/build.sh` stamps the tag, commit and build time into the program when `LEGKYI_VERSION` is set; the deploy
   does that, so the version shows in «Адміністрування → Система» and in the bot.
4. **Deploy** on the server, as the owner's user (it uses `sudo` only to install):

   | Command | What it does |
   |---|---|
   | `legkyi-deploy --latest` | the newest `Soup.V*` tag on `main` |
   | `legkyi-deploy --tag Soup.V7.0.0` | that tag (refused unless it is on `origin/main`) |
   | `legkyi-deploy --emergency --ref BRANCH` | a commit not on `main`, for an emergency; Telegram reminds daily until it is merged |
   | `legkyi-deploy` | the checkout as it is (local work, marked `-dirty`) |
   | `legkyi-rollback [ID]` · `legkyi-builds` | back to the previous build (or ID) · list builds |

   The Telegram bot can do the same for the owner's chat: 🚀 Deploy shows the newest tag and what changed since the
   live version and waits for a confirmation; ↩️ Rollback the same.

## What a deploy does

1. Fetches the tag (read-only key: the server can read the repository, never change it) and checks it is on `main`.
2. Builds it in a clean worktree with `scripts/build.sh`, stamped with the tag.
3. **Staging check:** starts the new program on a spare local port, on a copy of the live database (`sqlite3 .backup`),
   with the tunnel and push off, and requires `/healthz` to answer. Schema changes are applied to that copy first, so
   a build that cannot open the real data never reaches production.
4. **Backups:** a verified local copy of the database and an off-site (R2) snapshot.
5. Installs the build as `app/<time>-<tag>-<commit>/`, swaps `app/current`, restarts, and checks `/healthz` for up to
   a minute; on failure the previous build is put back automatically. The newest five builds are kept.
6. Reports to Telegram: deployed, rolled back, or failed (with the step).

Going back is always safe because the database only ever gains tables and columns (see `docs/architecture.md`):
an older build simply ignores what it does not know. Never ship a change an older build cannot run on.

## Hotfix

Branch `hotfix/...` from `main` → pull request (CI) → merge (CI tags the next `Soup.V7.0.N`) → `legkyi-deploy --latest` or 🚀 Deploy.
When production is broken and CI cannot wait: `legkyi-deploy --emergency --ref hotfix/...`, then open the pull
request; the daily reminder stops once that commit is on `main`.

## Launch checklist (once)

- Administrator password changed; `DEMO` unset; test accounts removed.
- Tunnel and domain answer over HTTPS; the Cloudflare cache does not cache `/api`.
- A full restore from the off-site backup has been tested.
- On every iPhone the app is added to the Home Screen before notifications are turned on (iOS requires it).
- The first deploy goes through `legkyi-deploy --latest` (the newest Soup tag), so every later one can be traced.
