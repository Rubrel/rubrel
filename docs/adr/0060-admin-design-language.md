# 0060. Admin design language: one coherent finish on the existing tokens

- Status: Superseded by [0086](0086-admin-interface-on-shadcn-ui.md)
- Date: 2026-12-15
- Deciders: Olivier
- Target version: MVP
- Refines: [0028](0028-admin-react-inertia-shadcn-ui-lucide-icons.md), [0030](0030-rubrel-brand-paper-and-ink.md), [0046](0046-admin-sessions-and-admin-app.md), [0048](0048-editor-panels-icons-and-controls.md)

## Context

The owner finds the admin raw. An audit of every screen outside the editor canvas, at 1440, 768 and 390 px,
in light and dark, found these defects (screenshots of the audit are kept with the pull request):

- **Navigation.** No current page in the sidebar; links with no hover; two bordered buttons (search, help) that
  look like actions; on a phone the eight sections stack on top of the page and fill the first screen; the
  sidebar scrolls away on a long page, taking the account and "Sign out" with it.
- **Hierarchy.** Page titles in Bodoni at 36 px shout over a list; a primary action next to a secondary one with
  the same weight; row actions ("Delete") drawn as full buttons in every row.
- **Tables.** Cells do not share one baseline (a fixed `block-size` on `th` and a `display: block` data class on a
  `td` break the table layout); the date wraps on two lines; status badges are boxes with a border.
- **Empty, loading and error states.** "No entry yet" as grey text; "Loading…" as a bare line that makes the
  page jump; errors in coloured text only.
- **Forms.** Secondary forms (add an account, new token, new passkey, new global content) float on the page with no
  frame; buttons stretch to the width of the form; groups of fields are square boxes of another radius than
  the cards.
- **Dark mode.** The tokens have a dark theme, but nothing ever switched it on: a person whose system is dark got
  the light admin. The command palette's backdrop was a light grey wash in dark.
- **Dialogs and palette.** The palette's selected option had a ring and a fill; its input a box inside a box.
- **Wording.** Help texts that explain the mechanism before the action; "Online, with changes not published"
  under a badge that already says Published.
- **Density.** The role editor is 25 selects and a long tail of field rules on one page, with nothing to
  tell the groups apart.

The design system (`design/design-system/README.md`) already says how the admin should look: paper and ink, one
colour, rules rather than shadows, typography that carries the hierarchy. The screens did not apply it
consistently. This record does not replace it: it fixes the scales and the component contracts the screens
share, and decides how they are built.

## Decision

### One language, on the tokens that exist

No colour, radius or spacing value is written by hand: everything reads `theme/rubrel.css`, generated from
`tokens.json`.

- **Type.** A screen's title is Bodoni Moda at `title-2` (26/32), 500. It is not a banner: `title-1` (36) stays for
  the entry's own title. Section titles are Schibsted at `heading` (18/26), 600. Body is `body` (14/20); labels
  `label` (13/500); help `caption` (12) in `muted-foreground`; slugs, addresses, identifiers `data` (12, Plex Mono).
  Column headings are the `overline` style (11, capitals, 0.08 em), the one use the design system allows.
- **Spacing.** The 4 px scale only. Page padding `space-7` (32) on a desktop, `space-4` on a phone; 24 px
  (`space-5`) between the blocks of a page, 16 px inside a form, 4 px between a label and its field.
- **Radii.** Controls `radius-sm` (4); surfaces (tables, cards, groups of fields, grid cards) `radius-md` (6);
  dialogs and the palette `radius-lg` (8). A coloured left rule (current page, selected option) has no rounded
  corner, as the brand rules say.
- **Elevation.** None on the page. A surface is the paper `card` on the `background`, framed by a 1 px `border`.
  Only floating surfaces (dialogs, the palette, menus) carry `shadow-overlay`.
- **Colour roles.** `primary` (cinnabar) is the one primary action of a screen and the current-page rule; the
  quiet button (`card` fill, `border` frame) is everything else; a row action has no frame until it is
  hovered. `muted-foreground` for secondary text; `destructive` for refusals (an alert panel on
  `bordeaux-soft`). A status is a dot and a word: `success` published, `warning` in review, `info` scheduled,
  `rule-strong` draft and archived. Dark mode is the `.dark` class of the design system, switched on by the
  system's `prefers-color-scheme` (the admin only; the demo page keeps its light theme). Choosing Paper, Ink
  or System per person needs a profile setting and stays a later change.
- **Icons.** Lucide, stroke 1.5 (ADR 0028), 16 and 20 px, in the chunks that already carry the Lucide runtime
  (the editor's top bar and panels). The screens of the shell use words, not icons: a navigation of eight
  words is faster to scan than eight pictograms, and each icon would cost bytes in the first chunk. The status
  dot is CSS, which the design system allows for status dots.
- **Motion.** None in the shell, on purpose: no transition on hover, no animation of dialogs, nothing to switch
  off for `prefers-reduced-motion`. Feedback is a change of fill or frame. The editor keeps its own motion.
- **Empty states.** A calm dashed panel with the design system's drop cap on the first letter (CSS
  `::first-letter`, one per screen), saying what is missing; the action that fills it is the page's primary
  action, which is always visible.
- **Loading.** A fixed-height muted block (no layout jump) with the words for screen readers.

### Components: a class contract, not a library

The shared layer is a contract in `admin.css` (and `entry.css` for the entry screen), used by every screen:
page (`admin-main`, `admin-head`, `admin-title`), field (`admin-field`, `admin-input`, `admin-help`), form
(`admin-form`; with a heading of its own it is a card), button (`admin-button`, `admin-primary`), table
(`admin-table-scroll`, `admin-table`, `admin-data`), badge (`admin-status`), empty state (`admin-empty`), loading
(`admin-loading`), dialog (`admin-dialog`), problems (`admin-problem`). Per-screen sheets only add what a screen
alone needs.

### shadcn/ui and Radix: not now

ADR 0028 says shadcn/ui first; ADR 0046 notes it was never initialised. Measured on 2026-12-15, with the
production bundler, minified, brotli, each primitive on its own, React excluded:

| Primitive | Size |
| --- | --- |
| `@radix-ui/react-tabs` | 9.2 kB |
| `@radix-ui/react-dialog` | 14.5 kB |
| `@radix-ui/react-tooltip` | 18.9 kB |
| `@radix-ui/react-popover` | 23.9 kB |
| `@radix-ui/react-dropdown-menu` | 30.7 kB |

The dialog alone is larger than the whole shell chunk (6 kB), and every admin chunk budget is under 5 kB.
Meanwhile the native elements give what Radix would: `<dialog>` is modal, traps the focus, closes on Escape and
inerts the page; `<details>` discloses; `<select>` and `<input>` are accessible by construction; the
palette is a WAI-ARIA combobox in a native dialog (ADR 0056). So the admin **keeps native controls** on the
class contract above, and takes a Radix primitive (lazy, with its own budget) only where native HTML gives
nothing: a menu with arrow-key roving and typeahead, a popover anchored to a trigger, a tooltip with
a delay. None of those is needed by the screens covered here. The editor's own menus and tooltips are unchanged.
No new library is added; nothing of ADR 0028 is withdrawn, it is deferred to the first such need.

### Progressive disclosure

Advanced settings are collapsed (design system, principle 5): entry fields and search under `<details>`
in the entry; field settings behind each field's name; the history behind a disclosure. A screen offers one
primary action. The role editor's field rules stay visible: collapsing them would hide the selects the
tests and screen-reader users reach by label, so a later change should split them onto their own screen.

### Lists, headers, navigation and the landing screen

- **Page head.** Every list and the home screen share one head: the title, then one muted line (count, what the
  page is), then the screen's one primary action on the right.
- **Rows.** The row's title is the link and the whole row opens it. The address is a quiet `/slug` line in the
  face of the interface, not a code face; a date within a week is relative ("2 hours ago") with the full time
  in its tooltip; a status is a dot and a word. Secondary actions (Delete) sit behind a "more" button, a native
  popover, and a destructive one still goes through the existing confirmation dialog, which also says where the
  entry is used. A status line (`role="status"`) tells what was deleted; there is no Undo because the API
  has no restore call for it.
- **Header of a long list.** Sticky, no outer frame. A search field and the status tabs (All, Published,
  Drafts) appear once a list passes seven entries; they narrow the pages already loaded, because the API
  filters by field value only (they will ask the server when it can).
- **New entry.** One primary button opens a native `<dialog>` asking for the title; the address is derived and
  editable under "Advanced", which opens by itself if the derived address is empty.
- **Navigation.** Links are grouped (Content, Site, Access, Account) under small muted overlines, which a phone
  hides. The sidebar shows the person's initial next to the name. A menu for the account was not built: the
  profile is one link and Sign out one button, and a menu would hide both behind a Radix-sized dependency.
  Navigation icons were skipped: the shell script has no budget left for them.
- **Home.** `#/home`, and the address with no route, shows the latest entries across the first six
  collections, those in review, and the quick links. It is a lazy chunk with its words; an address that leads
  nowhere (or that the session may not open) still shows the collections.

## Consequences

- Budgets are the constraint: the stylesheet of the shell has 1.6 kB, so the contract is kept small and
  every addition pays for a removal. Motion was dropped from the shell for that reason as much as for
  restraint.
- The admin now follows the system's dark scheme. An undefined per-user choice and the `localStorage` of a
  preference are left to a profile setting.
- Text changes are limited to messages that explain a mechanism before an action or repeat the badge; tests
  that match on a text are unchanged.
- The editor's chrome (top bar, panels) shares the status dot and the quiet button; its panel stylesheets are
  otherwise untouched in this change.
