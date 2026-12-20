# Soup v7.0.0 release checklist

This is a proposed release. The product name displayed to staff remains «Легкий звіт».

## Integration

- [ ] Verify the exact release tree against current main. Bring over only reviewed changes. Preserve production layout, motion and configuration. Check that a long press on the logo turns it into the A. tile and three taps unfold and fold the credit and that the first eligible main push selects Soup.V7.0.0.
- [ ] Keep both `internal/config/dev.go` and `frontend/src/platform/dev/dev.ts` false on main. Check the module registry, permissions, navigation and production-only test cases. [Orders](modules/orders.md) is installed in every build since its checks were fixed and tested (see «Checks done before enabling the desk» there).
- [ ] Retain production names, description, title and theme in the HTML and manifest. Point production HTML, manifest and worker at `favicon.svg`, `apple-touch-icon.png`, `icon-192.png`, `icon-512.png` and the notification badge, with the new query version. Bump the production worker cache separately. DEV keeps its labelled artwork, title and warning bar.
- [ ] Match the production logo to the new periwinkle assets. Verify the standalone launcher on a clean install and after an upgrade on iOS and Android. Check notification icon and monochrome badge. Preserve existing app origin, scope, start URL and user data.

## Verification on the integrated candidate

- [ ] Run frontend lint, tests, type check and build, Go vet and tests, the packaged build, bundled tests, local smoke and the applicable CI browser and update checks. Use synthetic data. Record commit, tree, version and artifact checksums.
- [ ] Exercise two logins in one browser, signed-out defaults, explicit reset, reload, light and dark themes, narrow screens, keyboard and reduced motion.
- [ ] Confirm a reviewer can clear one late or unsubmitted day. Check cancel, retry, permissions, audit, signatures, totals, lock state, registers, notification history and persistence after reload. Exercise ordinary submit, unlock and conflict handling.
- [ ] Recheck transport scheduling, status history, product loads, management totals, account and role access. Walk through the [Ukrainian manual](uk/posibnyk/00-zmist.md).
- [ ] Verify backup and rollback readiness. Require successful checks and explicit integration approval before publishing an artifact or tag. Record any unverified device checks and service failures.
