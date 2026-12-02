# Components

> English | [简体中文](components.zh-CN.md)

The components of the console ([Web §4](../../docs/web.md#4-design-system)), implemented in React in `libs/ui` with the tokens of `gen/`; the gallery (`pnpm --dir libs/ui run dev`, port 3300) shows each one in its states, locales and themes. Names in `code` are tokens: `color.*` of the theme, `layout.*`, `typography.*`, `spacing.*`, `radius.*`, `elevation.*` and `motion.*`.

## Principles

* **Layered surfaces, loud data.** The page is white (`color.background`) beside a gray sidebar (`color.sidebar`); cards, inputs and secondary buttons are raised on it (`color.surfaceRaised`, a `color.border` edge and `elevation.sm`), popovers and dialogs float higher (`elevation.md`, `elevation.lg`). Shadows are layered, a contact shadow under a wider ambient one, and each theme has its own. `color.surface` is kept for quiet insets: table headers, code. Color is spent on status and on charts.
* **Ink and one accent.** The primary action is ink (`color.button`); jade (`color.accent`) marks focus (the accent border and `color.focusRing` halo of inputs), the current destination's icon, progress, links and emphasis; everything else is slate gray.
* **Dense, aligned, tabular.** Amounts and counts use tabular figures in tables and axes; rows are `layout.row` high (`layout.rowCompact` in the compact density).
* **Every state designed.** Loading, empty, filtered-empty, error and forbidden are part of each screen, not afterthoughts.

## States

| State | Appearance |
| :--- | :--- |
| Hovered | Rows, menu items and quiet buttons lay `color.fill` over their background |
| Focused | Keyboard focus: a 2 px `color.focus` ring outside the control, never removed. Text controls, on any focus: a `color.accent` border and a 4 px `color.focusRing` halo |
| Pressed | `color.fillStrong`; buttons also shrink to 98% |
| Selected | Destinations: raised on `color.surfaceRaised` with `elevation.sm` and a `color.accent` icon; tabs: `color.fg` text over a 2 px `color.fg` indicator; table rows: `color.accentSubtle` |
| Loading | `Loader`: the blueprint of the mark, an accent-hatched T whose bars rise among dashed construction circles that turn, over "Loading" and three dots appearing in turn, centered in the space the content will take; `LoadingValue`: the dots alone, in the place of a single value. Both appear only after 300 ms, fading in, so that content arriving sooner never shows them |
| Disabled | Content in `color.fgDisabled`, no hover |
| Invalid | `color.danger` border, the first error under the control in `color.dangerFg` |

## Shell

The frame of every page of an organization.

* **Sidebar** (`layout.sidebar`, `layout.sidebarCollapsed` collapsed; `color.sidebar`): the organization switcher at the top, the destinations in groups (billing, catalog, insights) with an icon each, developers, settings and docs at the bottom. The toggle collapses it to a rail of icons; on phones the sidebar is a drawer the toggle slides in over `color.scrim`, closed by the backdrop, Escape or a navigation. While a settings page is open the sidebar shows the settings' sections in its place (organization, billing, connections), under a Back button returning to the console page open before them, or home; the rail and the drawer work the same.
* **Developers panel**: the developers area (API keys, MCP tokens, webhooks, events, activity and API logs) opens in a panel under the page, as an inspector beside the work: its sections are tabs, its top edge drags its height (20–88% of the window, arrow keys too), it can fill the window, and a link reopens it where it is (`?devtools=`). Navigating the page leaves it open. It rises from the bottom edge when it opens and sinks back when it closes (200 ms, none with reduced motion). On phones it fills the screen, sliding up from below.
* **Assistant panel**: the top bar's Assistant button (⌘J) opens the billing assistant in a panel at the end of the page, beside it rather than over it: a conversation, the list of past ones, a new one, and a link to the assistant's full page. Each message carries the page in view as context, so "this invoice" means the one open. The panel stays open across pages and slides in from the end (200 ms; none with reduced motion); on phones it fills the screen.
* **Top bar** (`layout.header`): the sidebar toggle, the search field opening the command palette (⌘K), the Assistant button (⌘J), and the member's menu (theme, language, density, sign out).
* **Main**: the page, at most `layout.content` wide and centered; wide pages (tables with many columns) use the full width.
* **Command palette**: destinations and actions, matched in the current language and by their path (`/plans`), with keyboard navigation.

## Page Header

* **Anatomy**: breadcrumbs (`typography.callout`, `color.fgMuted`), then a row of the avatar (customers), the title (`typography.title1`), status badges, and the actions at the end: one primary or secondary button and a "more" menu for the rest. Below the title a description line of key facts (an ID to copy, dates).
* **Tabs** under the header for the sections of an entity, as links, so that each tab has its own URL.

## Data Table

* **Anatomy**: a header row (`typography.caption`, `color.fgMuted`, `color.surface`), rows separated by `color.divider`; the first and last cells aligned with the page margin; numbers right-aligned.
* **Behavior**: sorting by a column where the API sorts, row selection with a checkbox column when actions apply to several rows, a row opens its entity on click, and a Load more button at the end fetches the next page. The last column holds a quiet "more" button opening the row's actions — the main ones first (edit, record a payment), then the same entries as the entity page's menu — without opening the row; it is left out when no action applies.
* **States**: a `Loader` in place of the rows while the first page loads; after a change of search, filter or sorting the rows shown stay, dimmed if the new ones take longer than a moment; an empty state with the primary action when there is nothing; a filtered-empty state saying nothing matches when a search or filter hides everything.
* **Toolbar** above: the search field (debounced, kept in the URL as `?q=`), the views as a segmented control, a **Filters** button with the count of active filters, and actions. The button opens a popover of the list's filters — selects, yes-or-no fields, typed text applied on Enter, date and amount ranges, pickers searching customers or plans — whose values are kept in the URL; each active filter shows as a chip after it (its name and value, with a button removing it), followed by "Clear filters" when there are several.

## Forms

* **Layout**: a form page is sections of two columns, the section's title and hint on the left (14 rem) and its fields on the right, at most `layout.form` wide; a sticky bar at the bottom holds Cancel and the submit button.
* **Focus mode**: creating or editing an object takes the whole window: the console's sidebar and top bar give way to the form's own bar, with a close button and the breadcrumbs. On an edit page the submit button stays disabled until something changed.
* **Leaving with changes**: closing, cancelling or navigating away from a form with changes not saved asks first ("Discard changes?", with Keep editing and a red Discard); closing the browser tab asks the browser's own question. Inline settings forms do the same.
* **Field**: label (`typography.callout`, medium), an "Optional" mark when optional, the control (`layout.control` high, `radius.md`), then either the description or the first error.
* **Controls**: input, textarea, select, combobox (searchable; server-side search for long lists), radio group, checkbox, switch, and segmented control for two to four exclusive options.
* **Validation**: client errors appear after the field is left or on submit; server field violations are mapped onto their fields and translated by reason; anything that maps nowhere becomes a toast.

## Figures

* **Stat**: a label (`typography.callout`, medium, `color.fgMuted`), the value (`typography.display`, tabular figures), a hint or a change — signed, with an arrow, `color.successFg` when it is good and `color.dangerFg` when it is bad (inverted for figures where down is good) — and an optional sparkline.
* **Description list**: label over value in one to three columns; a missing value is an em dash in `color.fgSubtle`.
* **Money** shows a decimal amount in its currency with the locale's format; **DateTime** shows a date with the full time in a tooltip, or the time from now.

## Charts

* **Forms**: columns (single, grouped or stacked) for amounts per period; lines and areas for trends; a sparkline in a stat. Never two value axes.
* **Color**: series take `color.chart1`…`color.chart6` in their order and keep it whatever is filtered; the order (jade, blue, amber, violet, red, gray) is validated to stay apart under color-vision deficiencies in both themes. Payment and invoice states use the status colors (`color.success`, `color.warning`, `color.danger`) instead, always with a legend.
* **Marks**: columns at most 24 px wide, rounded 4 px at the data end and square at the baseline, a 2 px gap between stacked segments and grouped columns; lines 2 px; areas at 10% opacity; gridlines are hairlines of `color.divider`, the zero line `color.borderStrong`.
* **Labels**: value ticks compact (`$1.2K`); category labels thinned so they never collide; a legend for two or more series. Text never wears a series color.
* **Interaction**: hovering a category shows every series' value in a tooltip, with a crosshair on lines and the other columns dimmed. A visually hidden table carries the same data for assistive technology.

## Status Badges

A badge is a short label on `color.*Subtle` with `color.*Fg` text and a 1 px inset ring of that text color at 15%, `radius.sm`; with a dot it is a status. Tones: neutral (draft, inactive), accent, success (active, paid, succeeded), warning (pending, past due), danger (failed, terminated, voided), info (processing), violet (partner, special kinds). The same state always has the same tone across pages.

## Feedback

* **Callout**: a tinted block with an icon for page-level information, warnings and errors.
* **Tooltips**: dark (`color.button`) labels after a short hover or on keyboard focus. Every icon-only button shows its name in one; a disabled button says why it is disabled ("No changes to save"); text cut with an ellipsis — truncated table cells, page titles, IDs, filter chips — shows its whole when cut. Tooltips only repeat or explain: nothing is reachable only through one.
* **Toast**: bottom-right, for the outcome of an action, dismissed after a few seconds.
* **Dialog**: a centered `color.overlay` panel (`radius.xl`, `elevation.lg`) over `color.scrim` for short tasks; **Sheet** slides from the end (`layout.drawer`) for details and longer forms; **Confirm** states the consequence and names the destructive action on a danger button.
* **Empty state**: an icon in the accent color on a raised tile over a faint `color.accentSubtle` disc, a title (`typography.title3`), one sentence, and the primary action, centered; inside a card it is compact, without the disc. A chart without data keeps its frame: dashed gridlines and faint ghost columns, the message on a raised tile over them.
* **Avatar**: initials on one of six pastel colors (`color.avatar1`…`color.avatar6`, with their `Fg`) picked from the name; the current organization in the sidebar is in the accent color.

## Motion

Popovers, menus and dialogs scale from 95% and fade in over `motion.duration.fast` with `motion.easing.enter`; nothing animates when the system asks for reduced motion.
