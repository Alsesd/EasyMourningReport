# Deployment and releases

Production is one Linux server (NixOS) that builds the program from this repository and runs it as a systemd
service behind the Cloudflare Tunnel. Its configuration (service, sandbox, deploy commands, monitoring, Telegram bot,
off-site backups) lives in the owner's NixOS configuration, not in this repository. Nothing is published to GitHub
Releases any more: the self-update of the single-file program is for copies run by hand, and production has it off
(`AUTO_UPDATE=0`).

## The road to production

```
branch ──PR──▶ dev ──reviewed promotion──▶ main ──CI tags Soup.V7.0.N──▶ legkyi-deploy on the server
           CI must pass
```

1. **Work on a branch** (`fix/...`, `feat/...`). `main` changes only through a pull request and is always deployable.
2. **CI** (`.github/workflows/ci.yml`) runs on every pull request and every push to `dev` and `main`, in parallel jobs:
   *Frontend* (lint, typecheck, tests and build), *Go* (`go vet` and `go test`) and, with the UI the first job built,
   *Build and smoke* (the Linux binary built with `scripts/build.sh`, the bundled-build tests, local smoke checks and
   the browser end-to-end test). *Lint, test, build, smoke* succeeds only when all three did. The beta (`dev`) check also verifies that the local
   origin doesn't start an embedded tunnel: the VPS routes the separate beta hostname. Production CI still
   starts the bundled tunnel process and verifies that it shuts down with the app. Whatever goes to `main` must not carry the DEV build's markers
   (`.github/scripts/production-markers.sh`: the two `dev` switches, `[DEV]` in the page title and the manifest). Merge
   only when CI is green.
   Protect `main` on GitHub (Settings → Branches): require a pull request and the `Lint, test, build, smoke` check.
3. **Release = a Soup tag on `main`.** After a green push to `main` that changes the program, CI tags it
   `Soup.V<series>.<n>` (the next free number, e.g. `Soup.V7.0.0`; docs-only pushes get none). To start a new series,
   set `SERIES` (major.minor) and `PREVIOUS_TAG` in `ci.yml`. The first 7.0 comparison uses `Soup.V6.8`, then each change increments the patch number. Nothing is published as a GitHub release.
   `scripts/build.sh` stamps the tag, commit and build time into the program when `LEGKYI_VERSION` is set; the deploy
   does that, so the version shows in «Адміністрування → Система» and in the bot.
4. **Prepare a reviewed release.** Follow [the acceptance record](audit-roadmap.md) and the paired NixOS
   `EMR-OPERATIONS.md`. Review the actual dev merge and main promotion SHAs, compare the four allowed marker
   files, verify CI on both and record the exact tag and commit. Check the live version in Admin → System first.
   Require console recovery, confirmed off-site backup and an isolated restore rehearsal before changing a host.

## Controlled deployment

1. Install the reviewed NixOS installer guard under a separate change approval. Keep ingress closed through validation.
2. As the deploy user, run `legkyi-deploy --tag TAG` with the approved tag on `origin/main`. The tracked Git archive
   builds under an isolated UID. The first attempt caches the timestamped binary under `~/.cache/legkyi-candidates`
   and stops for independent approval. A bare command or arbitrary binary is refused.
3. A separate authorized operator verifies provenance and the exact SHA-256 digest. The host approval file
   `/run/legkyi-approvals/FULL_COMMIT` is root-managed. Never authorize a digest solely from the builder's output.
   A Telegram or panel confirmation cannot replace this step. Repeat the same pinned command.
4. The installer verifies the bytes and tests startup, health and data contract v1 with an empty database on private
   loopback. Rehearse migrations separately on synthetic legacy data. Confirm local integrity and successful off-site
   capture. The installer consumes the approval, swaps `app/current`, restarts and checks health.
5. Check the actual link, checksum, commit, service journal, local health, authenticated workflow, alerts and backup
   receipt. Stop on any mismatch. Reopen traffic only after the owner accepts the checks.

## Rollback and hotfixes

An older writer can silently discard unknown order fields even with an additive schema. The first v1 deployment
has no safe legacy fallback. Rehearse a second compatible build after new writes or agree on a forward-only plan.
Automatic reversal requires a verified compatible previous executable. For manual reversal use
`sudo legkyi-rollback VERIFIED_BUILD_ID` only after verifying the data contract and the target's checksum and
rehearsal. Confirm the running version and repeat the health checks. If the guard refuses, keep traffic closed,
preserve the database, WAL, sidecars and builds, and fix forward. Never bypass the guard or restore a stale
snapshot to reverse a software release. Recovery requires a separate lost-write decision and owner approval.

For a hotfix, branch from main, require a reviewed PR and green CI, then use the same pinned release procedure.
Reconcile the fix with dev before the next promotion.

## Before a larger release

CI covers the automated checks. For a release that brings over a lot (for example `dev` into `main`), also check:

- **The tree.** Only reviewed changes come over; production layout, motion and configuration stay. Both switches,
  `internal/config/dev.go` and `frontend/src/platform/dev/dev.ts`, are false. Production keeps its name, description,
  title, theme and icons in the HTML and the manifest (`favicon.svg`, `apple-touch-icon.png`, `icon-192.png`,
  `icon-512.png`, the notification badge); changed icons get a new query version in the HTML, the manifest and the
  service worker, and the worker's cache version is bumped. The app's origin, scope and start URL do not change.
- **Devices.** The installed app on a clean install and after an upgrade, on iOS and Android; the notification icon and
  the monochrome badge.
- **Signing in and appearance.** Two logins in one browser, signed-out defaults, interface scale and its reset, reload,
  light and dark themes, narrow screens, keyboard, reduced motion. A long press on the logo turns it into the A. tile;
  three taps unfold the credit, which folds back.
- **Reports.** Submit, unlock and a revision conflict; a reviewer clears one missed day (cancel, retry, permissions,
  audit); signatures, totals, lock state and registers after a reload.
- **Orders, transport, access.** Scheduling, status history, product loads, management totals, accounts and roles. Walk
  through the [Ukrainian manual](uk/posibnyk/00-zmist.md) and its
  [post-release check](uk/posibnyk/dodatok-perevirka.md).
- **Way back.** Confirm a fresh backup and the rehearsed compatible fallback or forward-only plan. Use synthetic data for every
  check, and write down what was not checked.

## Launch checklist (once)

- Administrator password changed; `DEMO` unset; test accounts removed.
- Tunnel and domain answer over HTTPS; the Cloudflare cache does not cache `/api`.
- A full restore from the off-site backup has been tested.
- On every iPhone the app is added to the Home Screen before notifications are turned on (iOS requires it).
- Record the exact authorized tag, commit, artifact digest, backup receipt and sign-off.
