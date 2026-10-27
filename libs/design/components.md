# Components

> English | [简体中文](components.zh-CN.md)

The components of the console ([Web §4](../../docs/web.md#4-design-system)), implemented in React in `libs/ui` with the tokens of `gen/`; the gallery (`pnpm --dir libs/ui run dev`, port 3300) shows each one in its states, locales and themes. Names in `code` are tokens: `color.*` of the theme, `layout.*`, `typography.*`, `spacing.*`, `radius.*`, `elevation.*` and `motion.*`.

## Principles

* **Quiet chrome, loud data.** Surfaces are near-white (`color.background`, `color.surface`) or near-black in the dark theme, separated by hairlines (`color.divider`, `color.border`) rather than shadows; color is spent on status and on charts.
* **Ink and one accent.** The primary action is ink (`color.button`); jade (`color.accent`) is kept for the current destination's icon, progress, links and emphasis; everything else is gray.
* **Dense, aligned, tabular.** Amounts and counts use tabular figures in tables and axes; rows are `layout.row` high (`layout.rowCompact` in the compact density).
* **Every state designed.** Loading, empty, filtered-empty, error and forbidden are part of each screen, not afterthoughts.

## States

| State | Appearance |
| :--- | :--- |
| Hovered | Rows, menu items and quiet buttons lay `color.fill` over their background |
| Focused (keyboard) | A 2 px `color.focus` ring outside the control; never removed |
| Pressed | `color.fillStrong` |
| Selected | Destinations: raised on `color.surface` with `elevation.sm` and a `color.accent` icon; tabs: `color.fg` text over a 2 px `color.fg` indicator; table rows: `color.accentSubtle` |
| Loading | A `color.fill` skeleton of the final size that pulses, so that nothing moves when content arrives |
| Disabled | Content in `color.fgDisabled`, no hover |
| Invalid | `color.danger` border, the first error under the control in `color.dangerFg` |

## Shell

The frame of every page of an organization.

* **Sidebar** (`layout.sidebar`, `layout.sidebarCollapsed` collapsed; `color.sidebar`): the organization switcher at the top, the destinations in groups (billing, catalog, insights) with an icon each, developers, settings and docs at the bottom. Hidden behind a toggle on phones.
* **Top bar** (`layout.header`): the sidebar toggle, the search field opening the command palette (⌘K), and the member's menu (theme, language, density, sign out).
* **Main**: the page, at most `layout.content` wide and centered; wide pages (tables with many columns) use the full width.
* **Command palette**: destinations and actions, matched in the current language and by their path (`/plans`), with keyboard navigation.

## Page Header

* **Anatomy**: breadcrumbs (`typography.callout`, `color.fgMuted`), then a row of the avatar (customers), the title (`typography.title2`), status badges, and the actions at the end: one primary or secondary button and a "more" menu for the rest. Below the title a description line of key facts (an ID to copy, dates).
* **Tabs** under the header for the sections of an entity, as links, so that each tab has its own URL.

## Data Table

* **Anatomy**: a header row (`typography.caption`, `color.fgMuted`, `color.surface`), rows separated by `color.divider`; the first and last cells aligned with the page margin; numbers right-aligned.
* **Behavior**: sorting by a column where the API sorts, row selection with a checkbox column when actions apply to several rows, a row opens its entity on click, and a Load more button at the end fetches the next page.
* **States**: six skeleton rows while loading; an empty state with the primary action when there is nothing; a filtered-empty state saying nothing matches when a search or filter hides everything.
* **Toolbar** above: the search field (debounced, kept in the URL as `?q=`), filters, and actions.

## Forms

* **Layout**: a form page is sections of two columns, the section's title and hint on the left (14 rem) and its fields on the right, at most `layout.form` wide; a sticky bar at the bottom holds Cancel and the submit button.
* **Field**: label (`typography.callout`, medium), an "Optional" mark when optional, the control (`layout.control` high, `radius.md`), then either the description or the first error.
* **Controls**: input, textarea, select, combobox (searchable; server-side search for long lists), radio group, checkbox, switch, and segmented control for two to four exclusive options.
* **Validation**: client errors appear after the field is left or on submit; server field violations are mapped onto their fields and translated by reason; anything that maps nowhere becomes a toast.

## Figures

* **Stat**: a label (`typography.callout`, `color.fgMuted`), the value (`typography.title1`, proportional figures), a hint or a change — signed, with an arrow, `color.successFg` when it is good and `color.dangerFg` when it is bad (inverted for figures where down is good) — and an optional sparkline.
* **Description list**: label over value in one to three columns; a missing value is an em dash in `color.fgSubtle`.
* **Money** shows a decimal amount in its currency with the locale's format; **DateTime** shows a date with the full time in a tooltip, or the time from now.

## Charts

* **Forms**: columns (single, grouped or stacked) for amounts per period; lines and areas for trends; a sparkline in a stat. Never two value axes.
* **Color**: series take `color.chart1`…`color.chart6` in their order and keep it whatever is filtered; the order (jade, blue, amber, violet, red, gray) is validated to stay apart under color-vision deficiencies in both themes. Payment and invoice states use the status colors (`color.success`, `color.warning`, `color.danger`) instead, always with a legend.
* **Marks**: columns at most 24 px wide, rounded 4 px at the data end and square at the baseline, a 2 px gap between stacked segments and grouped columns; lines 2 px; areas at 10% opacity; gridlines are hairlines of `color.divider`, the zero line `color.borderStrong`.
* **Labels**: value ticks compact (`$1.2K`); category labels thinned so they never collide; a legend for two or more series. Text never wears a series color.
* **Interaction**: hovering a category shows every series' value in a tooltip, with a crosshair on lines and the other columns dimmed. A visually hidden table carries the same data for assistive technology.

## Status Badges

A badge is a short label on `color.*Subtle` with `color.*Fg` text, `radius.full`; with a dot it is a status. Tones: neutral (draft, inactive), accent, success (active, paid, succeeded), warning (pending, past due), danger (failed, terminated, voided), info (processing), violet (partner, special kinds). The same state always has the same tone across pages.

## Feedback

* **Callout**: a tinted block with an icon for page-level information, warnings and errors.
* **Toast**: bottom-right, for the outcome of an action, dismissed after a few seconds.
* **Dialog**: a centered `color.overlay` panel (`radius.lg`, `elevation.lg`) over `color.scrim` for short tasks; **Sheet** slides from the end (`layout.drawer`) for details and longer forms; **Confirm** states the consequence and names the destructive action on a danger button.
* **Empty state**: an icon in a small bordered tile, a title, one sentence, and the primary action.

## Motion

Popovers, menus and dialogs scale from 95% and fade in over `motion.duration.fast` with `motion.easing.enter`; nothing animates when the system asks for reduced motion.
