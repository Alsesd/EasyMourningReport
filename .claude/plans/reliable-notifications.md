# Reliable notifications and guided device setup

Status: approved by the owner on 2026-12-23. **Task 1 (server) is merged into `dev`; Task 2 (screens, service worker) is not
started.** Until it is, `POST /notifications/test` stays for the bell's button, `/?push-ok=1` just opens the start page and
nobody can confirm a device, so coverage lists everyone. Kept from `dev` at the merge: urgency by kind, idle passes only
read, no push to staff of an archived division.

## Intent

Nobody misses an order or a status change. A notification reaches every device a person uses, also with the app closed,
and a person with no technical knowledge can set a device up alone.

**Non-goals:** Telegram, e-mail or SMS as a backup channel; new kinds of notifications; a native app.

**Platform limits (the UI must not promise more):** iPhone needs the app on the Home Screen (iOS 16.4+); a computer needs
the browser running at least in the background; a device that is off receives later.

## Approaches considered

1. **Keep Web Push, add a per-device delivery queue and a guided setup (chosen).** No new service, uses what exists.
2. Telegram as the main channel: reliable, but sends personal data through a third party and needs linking accounts.
3. Native apps: best delivery, far too much for this need.

## Decisions

- **Sign-out stops notifications on that device**, enforced by the server (shared desk computers). Plain 7-day session
  expiry does not stop them (as before).
- At-least-once: a crash may repeat a push, never lose it. The tag `legkyi-<id>` makes a repeat replace the first one.
- Undelivered messages live 72 h. Kinds ending in `.reminder` live until the end of the local day; `test` 10 minutes.
- A message already read in the bell is not pushed any more.
- "Working" device = not muted, confirmed by a person (`confirmed_at > 0`) and `fails = 0`.
- Removing a device mutes its row, because a signed-in browser re-registers on every load. Only an explicit tap unmutes.

## Data (additive only)

`push_subscriptions` new columns through `goOwnedColumns`, with an old-database test:
`session_hash TEXT NOT NULL DEFAULT ''`, `user_agent TEXT NOT NULL DEFAULT ''`, `synced_at INTEGER NOT NULL DEFAULT 0`,
`confirmed_at INTEGER NOT NULL DEFAULT 0`, `last_ok_at INTEGER NOT NULL DEFAULT 0`, `fails INTEGER NOT NULL DEFAULT 0`,
`last_error TEXT NOT NULL DEFAULT ''`, `muted INTEGER NOT NULL DEFAULT 0`.

New table `push_deliveries` in `goOwned` + `GoOwnedTables`: `id` PK, `notification_id` and `subscription_id` (both
`ON DELETE CASCADE`), `attempts`, `next_at`, `expires_at`, `UNIQUE (notification_id, subscription_id)`, index on `next_at`.
Like `notifications`, it must not count as a data change for backups.

## API contract (all under `/api/v1`, signed-in user, own rows only)

```
PushDevice = { id: number, device: string, current: boolean, state: "ok"|"unconfirmed"|"failing"|"muted",
               last_ok_at: string|null, synced_at: string|null }

GET    /push/key                       -> { public_key }                          (unchanged)
POST   /push/subscriptions             body { endpoint, keys, enable?: bool, replaces?: string } -> PushDevice
DELETE /push/subscriptions?endpoint=   (unchanged: sign-out)
GET    /push/devices                   -> PushDevice[]   (muted ones left out)
DELETE /push/devices/{did}             -> message        (mutes; 404 when not mine)
POST   /push/devices/{did}/test        -> message        (that device only; 429 within 10 s of its last test; 404 muted/not mine)
POST   /push/devices/{did}/confirm     -> PushDevice
GET    /admin/push/coverage            platform.users.manage -> { push_configured: bool,
          users: [{ user_id, login, full_name, organisation: {id,name}|null, devices: number }] }
          = active users WITHOUT a working device; devices = their unmuted devices
```

`POST /notifications/test` is removed. `device` is `deviceLabel(user_agent)`; `current` compares `session_hash` with the caller's.
`replaces`: the caller's own old endpoint; its `confirmed_at` and `muted` move to the new row and the old row is deleted.
`enable: true` clears `muted`. Another user signing in on the same browser takes the row over with confirmed/muted/fails reset.

## Task 1: backend (Go)

Files: `internal/store/schema.go`, `internal/platform/push_store.go`, `internal/platform/webpush.go`, `internal/web/push.go`,
`internal/web/sessions.go`, `internal/web/admin_sessions.go`, `internal/web/notifications.go`, their tests, `docs/API.md`,
`docs/architecture.md`, `docs/security.md` where they describe push.

- `PushSender.Send(ctx, sub, payload, ttl time.Duration)`: `TTL` = seconds left, `Urgency: high`. Non-2xx returns
  `*PushError{Status int, RetryAfter time.Duration}` (Retry-After as seconds or HTTP date); 404/410 stay `ErrSubscriptionGone`.
- Pass, every 3 s: (1) in ONE transaction, turn each `pushed_at = 0` notification into deliveries for the active recipient's unmuted
  devices and set `pushed_at`; expired or read ones are retired without deliveries; (2) delete deliveries that expired or whose
  notification was read; (3) send what is due (`next_at <= now`), at most 8 at a time, never inside a transaction; no
  one slow device may hold up the others.
- Result: success deletes the delivery, sets `last_ok_at`, `fails = 0`, `last_error = ''`. Gone deletes the subscription. Network
  errors, 408, 429 and 5xx retry after 30 s, 1, 2, 5, 15, 30 min, then hourly, or Retry-After if longer (max 6 h). Any other
  4xx drops this delivery. Every failure raises `fails` and stores a short `last_error` without the endpoint.
- Test push: a `test` notification with `pushed_at` already set plus one delivery. Bell link `/`; the pushed payload's link is
  `/?push-ok=1`, so tapping it confirms the device and the bell row does not.
- Saving stores `session_hash`, `user_agent`, `synced_at`. Limit 20 per user, the least recently synced go first.
- `endSession` deletes that session's subscriptions. An administrator ending one session, and `revokeSession`, delete the subscriptions of
  that session AND those of the user not tied to a live session (a lost phone whose session expired); the user's
  other signed-in devices keep theirs.

Tests to name and pin: 429/5xx retried and later delivered; Retry-After honoured; a restart (new `App`) between fan-out and
send still delivers; one failing device does not block another; read and expired are not sent; a reminder expires at the end of the day;
logout without the client's DELETE stops push; ending one session keeps the other devices; a muted device stays muted
after a plain sync and returns with `enable`; `replaces` carries the confirmation and ignores another user's endpoint; test goes to one
device only; no access to another user's device id; coverage permissions; an old database takes the columns.

## Task 2: frontend and service worker

Files: `internal/assets/static/sw.js`, `frontend/src/platform/device/*`, `frontend/src/platform/notifications/NotificationBell.tsx`,
`frontend/src/platform/account/AccountMenu.tsx`, new `frontend/src/platform/account/DevicesForm.tsx`,
`frontend/src/platform/access/SessionsSection.tsx`, `frontend/src/platform/i18n.ts`, `api/schema.d.ts`, `api/types.ts`, layouts that hold the
banner, their tests, `docs/uk/posibnyk/02-vkhid-i-prystroi.md`, `07-spovishchennia.md`, `10-pytannia.md`.

- `device/environment.ts`: pure detection from UA/navigator: platform (ios, android, desktop), browser, in-app browser (Telegram, Instagram,
  Facebook, Viber, Android `; wv)`, iOS WebView without `Safari/`), iOS version, phone maker when known (modern Chrome hides it).
- `device/setupSteps.ts`: a pure function from environment + permission + subscription + answers to ONE step:
  - `inapp`: open in Safari/Chrome; «Скопіювати посилання» button;
  - `ios-update`: iOS older than 16.4;
  - `install-ios`: Share, «На екран Додому», open from the new icon, **sign in once more there** (its storage is separate);
  - `allow`: one button that calls the browser from the click, with what the browser will ask;
  - `blocked`: steps to unblock for this browser; re-check on focus/visibility and through `navigator.permissions` change, and go on by itself;
  - `install`: optional, only when the browser offers it, can be skipped;
  - `battery`: Android only; pick Samsung / Xiaomi, Redmi, POCO / Інший (preselected when known), steps for each;
  - `test`: «Надіслати перевірку», then "lock the screen", then «Чи прийшло?» «Так» / «Ні»; «Ні» lists likely fixes for this device and sends again;
  - `done`.
- The wizard shows «Крок N з M», one action per screen, simple drawn pictures (inline SVG, theme colours), progress kept in
  localStorage so it survives the app being closed for the test. Never blame the person; no words like push, service worker, endpoint.
- It opens by itself once per device (existing settled-in and dialog-slot rules). After that a small banner stays in the layout until the
  device is confirmed; «Пізніше» hides both for a day. No banner when muted, when the server has no push, or on print pages.
- `/?push-ok=1` confirms this device, thanks the person and cleans the address.
- `push.ts`: returns a result instead of swallowing errors; re-subscribes when the server key differs; sends `replaces` when the endpoint
  changed; repeats on `online` and when the page becomes visible (at most every 10 min). Failure shows in the banner.
- Bell: the switch turns this device on AND off; "Перевірити сповіщення" opens the wizard at `test`; the open page raises a device
  notification only when this browser has no active push, and never for kind `test` (it would fake a successful check).
- «Мої пристрої» in the account menu: list with state in plain words, test, remove (asks first), "this device" marked.
- Sessions admin page: «Не отримують сповіщень» with names and why (no device / not checked or failing).
- `sw.js`: cache version bump; `pushsubscriptionchange` re-subscribes and posts with `replaces`; a click asks an open window through a
  `MessageChannel` to open the link and falls back to `openWindow` after 1 s, never `navigate()`; `/print/` windows are not used.
  The page goes straight to the link unless something was typed since the last page change or a dialog is open; then it shows a
  «Перейти» bar instead.
- UI rules: `docs/ux-contract.md`, `docs/design-system.md`, 44 px targets, rem sizes, light and dark, WCAG 2.2 AA.

## Review focus

1. A check that says "works" when it does not (open page, bell row tap, another device's test).
2. Notifications of one person reaching the next person on a shared computer.
3. iPhone: storage and sign-in are separate in the Home Screen app.
4. Upgrade: existing subscriptions have empty new columns and must keep receiving.
5. An unfinished form lost by tapping a notification.

## Verification

`go vet` + `go test` on `./cmd/... ./internal/...`; frontend lint, typecheck, test, build; `scripts/e2e_test.py`; the wizard looked at in a phone and a
desktop viewport, light and dark. **Real iPhone and Android checks with the owner are required before production.**
