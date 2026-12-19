# Beta on the VPS next to production (proposal, waiting for the owner's approval)

Status: **approved 2026-12-19; Cloudflare hostname beta.<domain> added by the owner; NixOS module written
(`~/.config/nixos` 3801f3d: `legkyi-beta.nix`, own folder `/var/lib/legkyi-beta` with app/ + data/, bot buttons
🧪 Beta up / 🛑 Beta down); waiting for the owner's push + `nixos-rebuild switch`. Warning bar + pink icon built (267e75f).** The beta is the `beta/order-desk` branch kept next to main (owner,
2026-12-19: no env toggle); `legkyi-beta-up` builds that branch. Owner's request: the beta runs on the production VPS next to prod,
on an isolated copy of the live database taken into a temporary folder, reachable over HTTPS at «mourning report /beta»
with a huge warning that it is not the real app, started and stopped by hand only (never permanent).

## 1. Address: `beta.<domain>` instead of `<domain>/beta` (recommended)

`/beta` on the production host shares the **origin** with production: the session cookie (same name, path `/`),
`localStorage` (offline drafts of daily reports), the service worker and its cache, push subscriptions and passkeys.
A beta tab could overwrite a real user's session or offline draft. Making `/beta` safe needs a base path in the Go
router, the SPA (`vite base`, `BrowserRouter basename`, API prefix), a separate cookie name, a separate service
worker scope and storage namespace: a lot of change to production code paths for a test toy.

A subdomain is a separate origin: none of that is shared and the app needs no change. In Cloudflare: Zero Trust →
Networks → Tunnels → the production tunnel → Public Hostname → add `beta.<domain>` → `http://127.0.0.1:8200`.
(If the owner still wants the path: same screen, hostname `<domain>`, path `^/beta(/|$)`, plus the app work above.)
Optional: a Cloudflare Access policy on `beta.<domain>` (only the owner's e-mails).

## 2. Isolation

| Concern | How |
|---|---|
| Database | `sqlite3 /var/lib/legkyi/reports.db ".backup"` into a fresh `mktemp -d /var/lib/legkyi-beta.XXXX` (0700); the beta never sees `/var/lib/legkyi` |
| OS user | its own system user `legkyi-beta` (cannot read prod's 0700 folder); systemd sandbox like staging: `ProtectSystem=strict`, `ReadWritePaths=<temp>` only, `ProtectHome`, `PrivateTmp`, `MemoryMax=1G` |
| Network | the beta build itself (`config.Beta`, the beta branch; no env switch): listens on 127.0.0.1:8200 only, its own tunnel locked off; reached only through prod's tunnel route |
| Keys | no copy of `secret.key` / `vapid.key`: new ones, so prod sessions do not work there and push cannot reach anyone |
| Side effects on real people | in the copy: `DELETE FROM push_subscriptions` and `user_sessions`; no Telegram variables; `AUTO_UPDATE=0`; backups only inside the temp folder; reminders/day close only touch the copy |
| Personal data | the copy lives only while the beta runs; `legkyi-beta-down` deletes the folder |

## 3. On and off by hand only

Two commands in the NixOS module (`modules/features/services/legkyi-beta.nix`, new), nothing `wantedBy` anything:

- `legkyi-beta-up [--ref beta/order-desk]` (as the owner): builds the ref in its own worktree
  (`~/.cache/legkyi-build/beta-worktree`, never prod's), then as root: fresh temp folder, DB copy, scrub, starts the
  transient unit `legkyi-beta` via `systemd-run` (like the existing staging check), waits for `/healthz`, prints the
  URL, Telegram «🧪 Beta up: <ref> on a copy taken at HH:MM».
- `legkyi-beta-down`: stops the unit, deletes the temp folder, Telegram «🧪 Beta down».
- A reboot stops it for good (transient unit, temp folder removed by the next `up`/`down`).
- Optional safety: auto-stop after N hours (`RuntimeMaxSec=8h`).

Prod's deploy, rollback, monitor and backups are untouched; the beta port (8200) is not the staging port (18000).

## 4. The warning in the app (app change, built with the beta)

In the beta build: a fixed red bar on every screen, the sign-in page included, that cannot be closed:
«⚠ БЕТА — ТЕСТОВА КОПІЯ. Це не справжня програма: дані скопійовано з робочої бази <дата/час>, усі зміни буде
видалено, у робочу програму нічого не потрапляє.» Plus the tab title «[БЕТА] …» and a different theme colour; the installed PWA icon is bright pink instead of blue (owner, 2026-12-19).
The server tells the page through `/healthz`/`/api/v1/meta` (`beta: true`, copy time from an env var).

## 5. What needs the owner

1. Approve this proposal (subdomain vs path).
2. Add the public hostname in the Cloudflare dashboard (the tunnel is remotely managed by its token).
3. `nixos-rebuild switch` on the VPS after the module is added (I prepare the module in the NixOS config repo).
