---
version: beta
name: EasyMourningReport
description: "A Ukrainian workspace for reporting, orders and dispatch."
colors:
  page: "#F4F7FA"
  surface: "#FFFFFF"
  surface-raised: "#EDF2F7"
  text: "#16293C"
  muted: "#53677B"
  border: "#D9E2EB"
  ink-rule: "#AFBFCD"
  primary: "#007768"
  primary-soft: "#DCF5EE"
  attention: "#925009"
  attention-soft: "#FFF1D9"
  destructive: "#B32F43"
typography:
  interface:
    fontFamily: "Manrope Variable, system-ui, sans-serif"
rounded:
  card: "20px"
  control: "12px"
components:
  button:
    minHeight: "44px"
    radius: "12px"
  navigation:
    desktopRailWidth: "clamp(240px, 17rem, 30vw)"
    mobileBottomBar: "enabled"
---

# EasyMourningReport design system

Staff enter quantities and save or submit a daily report, often on a phone. Reviewers check submissions and export figures. Dispatchers move between dates, orders and vehicles. Give the selected date, status and next action the highest visual priority.

Keep all UI copy in Ukrainian. Use the shared formatters in `frontend/src/platform/i18n.ts` for dates and amounts and each module’s `i18n.ts` for its terminology.

## Colour and depth

`frontend/src/app/index.css` owns the tokens for both themes. Its `@theme` blocks give the tokens their Tailwind 4 utility names (there is no `tailwind.config.js`); opacity modifiers work on all of them. A new non-colour name also goes into `frontend/src/ui/utils.ts`.

| Token | Light | Dark | Use |
| --- | --- | --- | --- |
| `page` | `#F4F7FA` | `#0B1420` | Workspace |
| `surface` | `#FFFFFF` | `#142232` | Panels, fields and menus |
| `surface-raised` | `#EDF2F7` | `#203246` | Table headings, hover and segmented controls |
| `text` / `muted` | `#16293C` / `#53677B` | `#EFF6FF` / `#AABED1` | Main copy and secondary detail |
| `border` | `#D9E2EB` | `#304459` | Hairlines |
| `ink-rule` | `#AFBFCD` | `#52687F` | Stronger dividers |
| `primary` | `#007768` | `#65E3C5` | Primary actions, selections and submitted reports |
| `attention` | `#925009` | `#FFCA78` | Missing reports, unsaved changes and warnings |
| `destructive` | `#B32F43` | `#FFA3AE` | Errors and destructive actions |

The sign-in panel and desktop rail use the fixed navy and mint palette in `.brand-surface`. The mark pairs a periwinkle with a diamond from woven ornament. The production artwork is evergreen and ivory. DEV uses burgundy and a permanent DEV label. Keep the application, browser, Apple touch, manifest and notification assets consistent. Keep the red development warning visible in development builds.

Use 20px corners for work areas and 12px corners for controls. Keep related rows in a single surface with thin dividers. Use the subtle `shadow-card` on panels and reserve stronger shadows for overlays. Keep the line illustration on the sign-in screen. Avoid funeral imagery and ambient motion.

## Type and controls

- Manrope Variable ships locally through Fontsource. The default body is 0.9375rem. Use heavier weights and tight spacing for headings. The maker mark and printed contracts retain a system serif.
- The «Вигляд» menu changes the root font size from 80% to 160%. Use rem for type, at least 44px for touch targets and a visible keyboard focus indicator. Respect reduced motion.
- `.figure`, `.font-mono` and tables request tabular numerals. Display money with `formatCurrency` (3 726,50 ₴) and use `formatMoney` (3726.50) in editable fields.
- Use `Button` and `buttonClass()` for consistent actions and downloads. Give icon-only actions an accessible name. Use `StatusPill` to pair a mark with a word and a tinted background. Always include text with an error or warning.
- `.view-tabs` groups related views. Keep arrow, Home and End navigation, URL state and permission checks intact. Allow the group to wrap on phones.

## Layout

- From 1024px the rail shows modules, nested administration links and the account footer. Smaller screens use a compact header and safe-area-aware bottom navigation. Mount each account and notification control once.
- `ui/PageHeader` presents the title, context and actions. Use `ui/LedgerSection` for a titled group of rows with optional actions.
- On `/report` keep the selected day in view, align per-price steppers and place the sticky daily total and actions above mobile navigation.
- On `/admin/reports` group the view and date selectors. Keep Excel export by the heading. Show submission progress with the register. On phones let each product expand into the same division breakdown and totals as the table.
- On `/admin/manage` the section picker sticks below the mobile header. On desktop the rail lists sections by group.

## Interaction details

- **Notices:** a coloured left edge on a soft fill, with text, announced to screen readers.
- **Inline editing:** the edit panel opens under its row with a spruce left edge.
- **Archived items:** a collapsed `<details>` at the end of the list.
- **Steppers** are named after what they count («Кількість: Свічка поминальна, 25,00 ₴»).
- **Dialogs** (`ui/Dialog`, Radix): a centred modal on wide screens and a **bottom sheet** with a grab handle on phones (below 640px). The panel is placed by `.dialog-panel` in `index.css` with `inset` and `margin: auto`, never by `transform`, so an animation cannot knock it off centre. `ui/ConfirmDialog` wraps it for yes/no questions. Never browser `alert`/`confirm`.
- **Anchored panel** (`ui/Popover`, `AnchoredPanel`): a panel anchored to its trigger on wide screens (the notification bell, quick lists) and the same content as a bottom sheet on phones. Callers write the content once.
- **Loading:** `ui/Skeleton` (a quiet block) and `SkeletonRows` (ruled placeholder rows announced once as busy); they pulse only without reduced motion. No spinners for lists.
- **Selects** (`ui/Select`): a native select in the look of `Input`. Give rem-sized controls a 44px floor in px (`min-h-[44px]`), because «Вигляд» can shrink a rem size to 80%.
- **Combobox** (`ui/Combobox`): an ARIA combobox with 44px rows, highlighted matches, a clear button and a «nothing found» line; the caller supplies the matching (transport's product search: any word, prefix of any word, numbers exact, a Latin layout falls back to Ukrainian).
- **Tabs** inside a page (`ui/ViewTabs`: reports, orders, transport): a row of `role="tab"` buttons with arrow-key movement, the selection in the URL (`?tab=`), only the tabs the person may use.
- **Day** (`ui/DayPicker`): a button that opens a month calendar (`ui/Calendar`: weeks from Monday, arrow keys, today and tomorrow in one press, or type «8.11»). `strip` shows the next two weeks in sight instead, with the calendar at its end: for a day that is usually near and whose weekday matters. `marks` puts a count under a day.
- **Time** (`ui/TimeField`): typed («9» → 09:00, «930» → 09:30) or picked from half hours behind the clock button. `ui/TimeGrid` shows times grouped by morning, day and evening; hours before 08:00 and from 17:00 are folded until needed. Use it wherever a fixed set of times is offered.
- **Plates:** transport's `PlateInput` formats as you type to `АА 1234 ВВ` and converts Latin lookalikes live; car pickers are selects over the fleet.
- **Maker mark.** No tile is shown. The app's logo and name (`ui/BrandLogo`) link to the start page. A long press on them (550 ms, held still) turns the logo over into the A. tile and goes nowhere. Three quick taps on the tile unfold «made by Alsesd»; three seconds later the credit folds away and the logo returns. An untouched tile turns back after six seconds; Escape or a press elsewhere turns it back at once. Scrolling, a cancelled gesture, a second finger, a right click and ordinary clicks reveal nothing. On the sign-in page the logo leads nowhere but hides the same credit. Respect reduced motion (no turning, the same timing).

## Motion

Short fades only where something appears in answer to a person (menus, dialogs, collapsible panels). No ambient motion, no entrance animations, no hover lifts. Everything respects `prefers-reduced-motion`.
