# Release gates and product roadmap • December 2026

This branch targets dev. It grants no production approval. Keep the previous release and all backup generations until recovery has been rehearsed.

## Gate 1 • Data owner and release engineer

1. Compare the running version in Admin → System and the existing Telegram card with the reviewed tag. Verify the last acknowledged backup and drill. A 502 on dev can mean expiry. Inspect its unit journal before acting.
2. On an authorized isolated copy, inventory unresolved units after migration. Use counts first, never paste customer rows in issues.

   ```sql
   SELECT product_id, count(*) FROM report_day_items WHERE price_mode=-1 GROUP BY product_id;
   SELECT product_id, count(*) FROM report_items WHERE price_mode=-1 GROUP BY product_id;
   SELECT product_id, count(*) FROM order_items WHERE price_mode=-1 GROUP BY product_id;
   ```

   Mode 0 means fixed and 1 means amount. Unknown order lines retain their price until explicit refresh or replacement. Unknown report units retain money, stay out of piece totals and block day edits. Prove units from dated price changes, original signed reports or independent audit evidence. A current catalogue flag alone proves nothing. Require two-person approval of a separate correction plan by line, recalculate month totals from verified days, compare cents and counts before and after and retain the original and decision log. Where one product and price would mean two units, archive and create a distinct product. Keep unresolved rows flagged.
3. Decide whether reports need kopecks, whether the 100,000 per-day limit is sufficient, how corrections affect numbering and cancelled contracts, who may mark cash/cashless or refund and how simultaneous hall/car reservations are settled. Keep current limits until approved.
4. Data contract v1 requires both reader and writer v1. Increment minima before introducing incompatible writes. Never run a pre-contract executable against upgraded data, including desktop copies. Install the Nix guard before the first upgrade. Prepare a second compatible build first. A legacy payment edit can discard eight newer fields. Preserve all files after a failed release, fix forward or select a verified compatible writer. Point-in-time recovery requires explicit owner approval and reconciliation of newer writes.

## Gate 2 • Synthetic acceptance on dev

- Desk, dispatcher, reviewer, manager and admin each create, correct and cancel where allowed. Test cross-division denial, schedule-only access, revoked sessions and roles, locked reports and permission grid parity.
- Exercise private provider, unique division numbers, overlapping time and hall, missing car, rebooking, every transport state, mixed fixed and free lines, cash/cashless changes with unchanged stock and transport, print and XLSX redaction. Compare daily, monthly, dashboard and export money and piece totals across two months, price edits and same-price conflicts.
- A opens a draft, B presses «Готово», A corrects. Confirm B remains on the printed contract and XLSX «Договір» E82. Include legacy placed orders and two- and three-word names.
- Test desktop keyboard, 390 px touch, minimum browsers, reduced motion, Kyiv midnight and DST, PWA offline and upgrades from stale lazy chunks. Next deliver a single retry with a draft-preserving reload prompt and retain previous assets for one release.
- On consenting iPhone and Android devices test enrolment, shared-browser reassignment, logout, expiry, airplane mode and retries. An accepted push cannot be recalled. Next expose per-device test, confirmation, mute, removal and delivery failure in settings and coverage to authorized administrators. Require fresh registration for old unbound devices.

## Gate 3 • Review and promotion

Run CI on the actual dev merge SHA, then prepare a separate main promotion from the approved tree. Include automatic signer behavior, docs, tests and contract checks. Diff both trees and explicitly allow only dev/test configuration, branding and synthetic fixtures. Require owner review of every other difference and green package/browser smoke before tagging. Do not merge or deploy as part of this audit.
