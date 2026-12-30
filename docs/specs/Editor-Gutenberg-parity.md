# Block editor: Gutenberg parity

Scope contract of the block editor (ADR 0037) against the WordPress block editor (Gutenberg). Each
feature is **Done**, **Now** (lot in progress, see the lot letter), **Later** (with what it waits
for) or **Won't** (with the reason). Update the row in the PR that changes it.

Lots of the current round, each one pull request on top of `feat/editor-workbench`:

- **A. Block actions:** options menu, transforms, shortcuts and their help.
- **B. Inline formatting:** selection toolbar, links, alignment.
- **C. Inserter and patterns:** block appender, inserter panel, patterns from the theme.
- **D. List view and multi-selection.**
- **E. More core blocks:** table, buttons, spacer, details.

## Writing and formatting

| Gutenberg feature                                  | Status  | Notes                                               |
| -------------------------------------------------- | ------- | --------------------------------------------------- |
| Markdown shortcuts (`#`, `-`, `>`, `1.`, ` ``` `)  | Done    | StarterKit input rules                              |
| Markdown paste                                     | Done    | `markdown-paste.ts`                                 |
| Bold, italic, strikethrough, inline code           | Done    | Selection toolbar and shortcuts (note 1)            |
| Links with a link popover (edit, open, remove)     | Done    | `Mod-k` or a click; URLs through `safeUrl` (note 2)  |
| Text alignment (paragraph, heading)                | Done    | `data-align`, dropped from Markdown (note 3)        |
| Highlight, subscript, superscript, keyboard input  | Later   | After B, if editors ask                             |
| Text and background color, font size, font family  | Done    | Styles tab, theme presets (ADR 0042, 0043; note 4)  |
| Drop cap                                           | Later   | Theme setting                                       |
| Placeholder "Type / to choose a block"             | Done    | Current empty paragraph only (`block-appender.ts`)  |
| Word count, character count, reading time, outline | Done    | Outline tab of the document overview, `Alt-Shift-o` |

Notes on inline formatting (lot B):

1. The formatting toolbar shows for a non-empty text selection, above it (below it when there is no
   room), so it never covers the selected text. It follows the selection, never the pointer, and
   waits for the end of a mouse drag. Alt+F10 reaches it when text is selected, and the block rail
   otherwise. Shortcuts are StarterKit's: `Mod-b`, `Mod-i`, `Mod-Shift-s`, `Mod-e`. Underline
   (`Mod-u`) has no button, as in Gutenberg; it renders as `<u>` and exports as `<u>` in Markdown.
2. Every link goes through `safeUrl`: typed, pasted (HTML, plain text, Markdown), rendered and
   exported. An unsafe link keeps its text and loses the link. Only `href` is stored: absolute
   http(s) links render with `rel="noopener noreferrer"`, and links never open in a new tab. The
   popover turns `example.com` into `https://example.com` and an email address into `mailto:`.
   It opens under the selected text, which stays marked while the field has focus; a caret placed
   in a link (a click, the arrows) shows the address with edit and remove (C5).
3. Alignment is presentation: a `data-align` attribute for the theme's CSS (no inline style, so a
   CSP with nonces keeps it), not exported to Markdown. No shortcut: `Ctrl+Shift+R` reloads the page.
4. Colour, typography, spacing and border settings come in the inspector's Styles tab, from the
   theme's presets, with custom values only where the theme allows them ([plan](Block-styles.md)).
   This replaces the earlier stance that theme tokens and the schema form were enough.

## Blocks

| Gutenberg feature                                         | Status  | Notes                                                    |
| --------------------------------------------------------- | ------- | -------------------------------------------------------- |
| Paragraph, heading, list, quote, code, separator          | Done    |                                                          |
| Columns with count, layouts and widths                    | Done    | Schema `x-rubrel.layouts`                                |
| Group and section                                         | Done    | Core schemas                                             |
| Theme blocks from JSON Schema                             | Done    | Demo theme `hero`, shown as the theme renders it (ADR 0041) |
| Theme block text typed in the page (C3)                   | Done    | `x-rubrel-inline: "text"` (ADR 0040): hero headline, introduction and button label; `"rich"` adds bold, italic, code and links |
| Table                                                     | Done    | Header row, caption, rows and columns; GFM in Markdown   |
| Buttons                                                   | Done    | Labels typed in place; link from the toolbar (C20)        |
| Spacer                                                    | Done    | Theme spacing tokens; left out of Markdown               |
| Details (accordion)                                       | Done    | Summary in the inspector; `<details>` server-side        |
| Callout                                                   | Done    | A note, a tip or a warning: `role="note"`, its title says what it is, never the color alone |
| Table cell merging, column widths, pasted Markdown tables | Later   | prosemirror-tables costs about 11.5 kB: if editors ask   |
| Image, gallery, file                                      | Done    | Media library (ADR 0049)                                 |
| Video, audio                                              | Done    | The browser's players, poster, WebVTT captions, never autoplay (ADR 0102) |
| Cover, media and text                                     | Later   | Sections and columns do most of it                       |
| Embeds (YouTube, Vimeo)                                   | Partial | On the site: allowlist, player after a click (ADR 0102). The editor has no block for them yet |
| Custom HTML block, code editor mode for HTML              | Won't   | Raw HTML is an XSS risk; Markdown and JSON views instead |
| Shortcode, legacy widgets, classic block                  | Won't   | WordPress-specific                                       |
| Query loop, post template, site blocks                    | Later   | Collections API and full-site editing                    |

## Block manipulation

| Gutenberg feature                                          | Status  | Notes                                                   |
| ---------------------------------------------------------- | ------- | ------------------------------------------------------- |
| Block toolbar next to the block                            | Done    | Horizontal, above the block; follows the selection      |
| Move up and down, drag and drop                            | Done    | Ids kept; the source dims, a chip follows the pointer (K7) |
| Select parent, breadcrumb                                  | Done    | Rail button; block path in a footer, Document first (K7) |
| Options menu: duplicate, insert before/after, copy, remove | Done    | Block action registry; lazy menu; container bounds kept; cut (K3) |
| Group, ungroup                                             | Done    | Into a section; ungroup a section or a group            |
| Transform to (paragraph ↔ heading ↔ quote ↔ list ↔ code)   | Done    | Headings 1 to 3; text kept, id kept when one-to-one     |
| Gutenberg keyboard shortcuts and their help dialog         | Done    | Exact chords, Gutenberg's too (C1, C9, K1, note 4); help lazy |
| Block appender "+" and inserter panel with search          | Done    | Lazy panel, `Mod-Shift-Enter`; same items as `/`; `/` at a block start only (K1) |
| Patterns (compositions provided by the theme)              | Done    | `themes/*/patterns/*.json`, checked at registration     |
| Pattern previews in the inserter                          | Done    | The theme's components and styles, in the browser (ADR 0041) |
| Drag from the inserter                                    | Done    | Blocks and patterns, the mouse only: ProseMirror's own drop with its cursor (K8, G44); the keyboard and touch choose an entry |
| "Most used" blocks first in the inserter                  | Done    | Counted in this browser, listed when nothing is searched (K8, G42) |
| Inserter preview card with a rendered schema example       | Later   | Icon, name and description are shown (K8); a rendered `examples` entry waits for a block example convention |
| Synced patterns (reusable blocks)                          | Later   | Content storage (#20)                                   |
| List view (document tree)                                  | Done    | Lazy panel; keyboard and drag reordering, ids kept      |
| Multi-block selection and actions on several blocks        | Done    | Shift+click or arrows; move, group, remove (C2); menu, duplicate, copy, cut, drag (K3) |
| Block locking                                              | Later   | Roles and permissions (ADR 0013)                        |
| Block styles and variations                                | Done    | Styles tab grid (ADR 0042, 0043); variations are patterns |
| Copy styles, paste styles                                  | Done    | Block options menu, with reset styles (ADR 0042)        |
| Spacing and dimensions panel (Dimensions)                  | Done    | Styles tab, theme presets (ADR 0042, 0043)              |
| Values per screen size (breakpoint switcher)               | Done    | Styles tab, canvas follows the breakpoint (ADR 0042)    |
| Border, radius and shadow panels                           | Done    | Styles tab, theme presets (ADR 0042, 0043)              |
| HTML anchor, additional CSS classes                        | Done    | Advanced section, validated (ADR 0042)                  |
| Block card, heading level, enum titles, folded groups      | Done    | Card with icon, name and description (C10); level of a heading under Settings; `x-rubrel-titles` names an enum's values, `x-rubrel-group` folds props into a section (K5, C11) |
| Per-breakpoint block styles (not in Gutenberg)             | Later   | Breakpoints from `styles.json` (ADR 0042, 0043)         |
| Rename blocks in the list view                             | Later   | After D                                                 |
| Block menu from a right-click, list view rows, Shift+F10   | Done    | One lazy menu, at the pointer or the caret (K3, note 5) |
| Copy, cut, paste whole blocks (`Mod-c`, `Mod-x`, `Mod-v`)  | Done    | HTML for the editor, Markdown as plain text (K3)        |
| Escape selects the block, again clears it; arrows between blocks | Done | `block-select.ts` (K4, C8); Up and Down move, Enter goes back into the text, typing never replaces the block |
| Regions: labelled, `Ctrl+backquote` and `Ctrl+Alt+N` / `P` walk them | Done | `regions.ts` (K4): top bar, side panel, page, settings, block path |
| Heading level picker, list type and indent, table menu in the toolbar | Done | `BlockControls.tsx`, lazy with the other controls (K6, G28, C13, C19); outdent only from a nested list |
| Movers of blocks in a row go left and right                | Done    | Columns, and buttons side by side (K6, C14); the chords are the same |
| Compact stacked movers (G31), column vertical alignment, column count picker on insert | Later | Stacked movers need two 24 px targets in a 40 px bar; alignment needs a block prop and its rendering on the public page |

Note 4 (K1): Gutenberg's chords added in K1. `Mod-g` groups the selected blocks. Access+0 to Access+6
(`⌃⌥` on macOS, `⇧⌥` elsewhere) turn a paragraph or heading into a heading of that level, or back
to a paragraph; StarterKit's `Mod-Alt-0`…`6` stay. `Mod-Shift-,` toggles the settings sidebar.
`Mod-Shift-k` removes a link. Access+X (`⌃⌥X` on macOS, `⇧⌥X` elsewhere) toggles inline code
(Gutenberg's chord is the access one, not `⌘⌥X` as the comparison said); `Mod-e` stays. `Alt-l` in the list view collapses the other branches.
`Mod-a` selects the block's text first, then all blocks. All of them are listed in the help.

Note 5 (K3): Shift+right-click keeps the browser's own menu (spelling, the browser's copy and paste).
Copying or cutting blocks announces "Copied 2 blocks" in a polite status line. Text selected inside
one block copies as text.

## Editor chrome

| Gutenberg feature                                                    | Status | Notes                                                            |
| -------------------------------------------------------------------- | ------ | ---------------------------------------------------------------- |
| Undo and redo buttons                                                | Done   | Top bar; keys work everywhere (C22)                              |
| Header layout: inserter, history, overview; title; settings, options | Done   | K2: Lucide icons, tooltips with the chord, title centred and cut |
| Options menu (⋮): modes, views, preferences, shortcuts help, copy all | Done   | K2 and K9: lazy chunks                                            |
| Save, preview and publish buttons                                    | Done   | Entry screen: autosave, preview, workflow and publish (`EntryEditor.tsx`, `e2e/admin-workflow.spec.ts`, ADR 0044) |
| Settings sidebar (inspector)                                         | Done   | From the schema; closable (C4). An Entry tab holds the fields, search and sharing, languages and templates, beside the Block tab (`use-side.ts`, `e2e/admin-entry-tabs.spec.ts`) |
| Top toolbar mode, spotlight mode, distraction free                   | Done   | Options menu, View (K9): attributes of the workspace set from `preferences.ts`; fullscreen stays the browser's |
| Markdown and JSON views of the entry                                 | Done   | Options menu, Editor (K9): read-only text; editing raw text would need parsing and validation again (Later) |
| Preferences dialog: block path, list view, names on the top bar, hidden blocks | Done | K9 (G6, G7, G9 to G11), kept in this browser; the caret-in-block preference (G8) is Later |
| Preview in device sizes                                              | Done   | Sandboxed iframe, one width per breakpoint, a new link after each edit (`PreviewPanel.tsx`, `e2e/device-preview.spec.ts`, ADR 0041) |
| Revisions, autosave, publishing panel                                | Done   | `autosave.ts`, `History.tsx`, `Comparison.tsx`, `PublishDialog.tsx` (`e2e/admin-workflow.spec.ts`, ADR 0044) |
| Collaborative editing                                                | Later  | Not in the MVP. A warning says when someone else has the entry open (F-EDIT-05, ADR 0080) |
| Welcome guide                                                        | Later  | A tour of the first article exists (`admin/src/admin/help/Tour.tsx`, `e2e/admin-help.spec.ts`, ADR 0079); none presents the editor itself |

Note 7 (K7): the Document item of the block path leaves no block current (no outline, toolbar or
block settings) until the text takes focus again or a block is chosen, as Gutenberg's "clear
selection". The "+" under the current block sits in the gap before the next block: a 16 px disc in
a 24 px target, since blocks are 8 px apart in the editor. The page has no card or ring; the canvas
is the page. Container frames and their labels are unchanged.

Note 6 (K2): the top bar shows only what works today. The back link shows when the host gives one
(`back`), the title when it gives one (`title`). Undo and redo stay focusable when there is nothing
to undo (`aria-disabled`), as Gutenberg's. Tooltips show on hover after a short delay and at once on
keyboard focus; Escape hides them.

## Comparison with Gutenberg, 2026-12-11

A side-by-side review of the Rubrel demo (`feat/editor-canvas`, commit 653afe2) and a standalone build of
the Gutenberg block editor packages, driven with Playwright at 1440×900, 1280×720 and 390×844. Only
behaviour was observed: no Gutenberg code, style, icon or wording is to be copied (ADR 0010); every fix
below is described in our own words.

The reference build has no WordPress server and no post editor shell, so the following could not be
compared and are left out: post title, publishing, media library, patterns tab, link suggestions,
`Mod-z` (not bound there), the shortcuts help, the in-between "+" shown on hover (did not appear),
click-below-the-last-block to append (did not append) and the responsive sidebar of the post editor.

Severity: **blocker** stops a common task; **major** makes a common task slow, confusing or risky;
**minor** is a gap with a workaround; **cosmetic** is visual only. Size: S (a day or less), M (a few
days), L (a week or more). No blocker was found.

### Index

Since this review, the design pass on the panels (ADR 0048) has delivered C10, C11, C12 (icons), C16,
C17 (icons; still no heading 1), E8, E12, E14, G30, G41 (icon and description; no example) and G51,
with category filters and larger previews for patterns.

| ID  | Journey           | Difference                                                   | Severity | Size | Intentional        |
| --- | ----------------- | ------------------------------------------------------------ | -------- | ---- | ------------------ |
| C1  | 5. Shortcuts      | Extra modifiers are ignored: a move chord inserts a block    | major    | S    |                    |
| C2  | 5. Multi-select   | Several blocks selected, toolbar and inspector show one      | major    | M    |                    |
| C3  | 3. Theme blocks   | Hero shown as a summary, edited only in the inspector        | major    | L    | Partly (ADR 0007)  |
| C4  | 1. Layout         | Inspector cannot be closed; unusable at 390 px               | major    | M    |                    |
| C5  | 3. Links          | No preview on an existing link; popover far from the text    | major    | M    |                    |
| C6  | 1. Chrome         | Container frames and labels always shown                     | major    | M    | Yes (ADR 0037)     |
| C7  | 1. First load     | First block selected and toolbar shown before any focus      | minor    | S    |                    |
| C8  | 9. Escape         | Escape does not leave text editing to select the block       | minor    | M    |                    |
| C9  | 5. Shortcuts      | Move and remove chords differ from Gutenberg                 | minor    | S    |                    |
| C10 | 8. Inspector      | No block card; "no settings" dead end; heading level absent  | minor    | S    |                    |
| C11 | 8. Inspector      | Enum values shown raw (`space-4`, `paper`, `auto`)           | minor    | S    |                    |
| C12 | 7. List view      | No row menu, no icons, all expanded                          | minor    | M    |                    |
| C13 | 3. List           | No indent and outdent buttons                                | minor    | S    |                    |
| C14 | 3. / 6. Columns   | Horizontal blocks move up and down; no add-column button     | minor    | S    |                    |
| C15 | 4. Inserting      | Columns inserted without a layout choice                     | minor    | M    |                    |
| C16 | 4. Inserter panel | No icons, no close button, no search hint                    | minor    | S    |                    |
| C17 | 2. Slash menu     | No icons, no heading 1, fixed order                          | minor    | S    |                    |
| C18 | 3. Options menu   | No cut, no group                                             | minor    | S    |                    |
| C19 | 3. Table          | Row and column actions only in the inspector                 | minor    | S    |                    |
| C20 | 3. Buttons        | Toolbar link button does nothing; URL only in inspector      | minor    | S    |                    |
| C21 | 4. Appenders      | Sibling "+" overlaps text; container "+" hidden from AT      | minor    | S    |                    |
| C22 | 9. Undo           | `Mod-z` does nothing while focus is in the inspector         | minor    | S    |                    |
| C23 | 10. Accessibility | Unlabelled landmarks; tooltips only through `title`          | minor    | S    |                    |
| C24 | 2. Empty page     | Clicking the blank canvas does not focus the editor          | minor    | S    |                    |
| C25 | 3. Quote          | No citation                                                  | minor    | M    | Later              |
| C26 | 5. Drag and drop  | Source not dimmed, no drag preview                           | cosmetic | S    |                    |
| C27 | 1. Chrome         | Text glyphs in the top bar; focus ring around the whole page | cosmetic | S    |                    |
| C28 | 1. Breadcrumb     | No root item; sits inside the page card                      | cosmetic | S    |                    |
| C29 | 3. Formatting     | Short "more formatting" menu, no colour                      | minor    | -    | Yes (matrix Later) |
| C30 | 8. Inspector      | No colour, typography, spacing or border panels              | minor    | -    | Yes (ADR 0030)     |
| C31 | 6. Columns        | Widths are fractions, not free lengths                       | minor    | -    | Yes (theme tokens) |
| C32 | 6. Columns        | Removing one of two columns is refused                       | minor    | -    | Yes (schema min)   |
| C33 | 3. Heading        | Levels 1 to 3 only                                           | minor    | -    | Yes (matrix)       |

### Details

**C1. Extra modifiers are ignored by block shortcuts.** Gutenberg matches a chord exactly: `⌘⇧⌥T` moves
the block up and `⌘⌥T` adds a block before. In Rubrel `⌘⇧⌥T` and `⌘⇧⌥Y` run "add block before" and
"add block after". The block actions are bound through the ProseMirror keymap, which retries a
character key without Shift when no binding has Shift (`prosemirror-keymap`, `keydownHandler`);
`matchesShortcut`, used for the panels, is exact. A user with Gutenberg habits changes the document
when they meant to move a block. Fix: bind the Gutenberg move chords (C9), or register block actions
with a handler that requires the exact modifier set; add a test per declared shortcut with one extra
modifier.

**C2. Multi-selection shows single-block tools.** In Gutenberg a range of blocks gets its own toolbar
(a multi-block switcher, drag, movers, wrap-in-container choices, inline formatting, options) and the
inspector shows how many blocks are selected. In Rubrel the toolbar keeps the first block's name and
type switcher ("Paragraph: change block type") with one extra "Remove selected blocks" button, and the
inspector shows the first block's settings. Fix: a multi-selection toolbar labelled with the count
(drag, move, group, duplicate, remove, options), and an inspector that says "N blocks selected"; hide
actions that only make sense for one block. This contradicts the "Done" status of "Multi-block
selection and actions on several blocks".

**C3. Theme blocks are not edited in place.** In Gutenberg every block text observed was typed in the
canvas, where it looks like the front end: button labels, table cells and caption, quote citation.
(The cover block, the closest to our hero, needs an image first, which the reference build cannot
provide.) Rubrel's hero is an atom: the canvas shows its headline in a dashed frame, and headline,
introduction and call to action are typed in the inspector. Fix: let a block schema mark string props as inline (for example an
`x-rubrel.inline` keyword) and render those as editable fields in the canvas, keeping other props in
the inspector; a visual preview of the rest waits on the React SSR rendering (ADR 0007).

**C4. The inspector cannot be closed, and small screens break.** Gutenberg has a settings toggle in
the top bar that hides the sidebar and gives the canvas the width. Rubrel's inspector is always
present: at 390 px it takes about three quarters of the width and the canvas is about 70 px wide, so
the first heading wraps one letter per line. (The reference shell breaks too at that width, so the
post editor's own small-screen behaviour could not be checked.) Fix: a settings toggle with a pressed
state, remembered per user; under a breakpoint, open the inspector, inserter and document overview as
overlays closed by default.

**C5. Links: no preview, popover far from the text.** In Gutenberg a click in an existing link opens a
small preview under it (address, edit, remove, copy); `Mod-k` opens an input under the selection with
a placeholder hint and the selected text stays highlighted. In Rubrel a click in a link shows nothing,
`Mod-k` is the only way in, and the popover opens at the top of the block over the block toolbar, with
an empty input and no hint; the selection highlight disappears while typing. Fix: show a link preview
when the caret enters a link (open, edit, remove, copy address), anchor the popover to the selection,
keep a visible selection mark while the input has focus, and add a hint in our own words.

**C6. Container frames and labels are always visible.** Gutenberg draws nothing around blocks at rest:
an outline appears on hover and on selection, and the page looks like the published one. Rubrel draws
a dashed frame and a label (Hero, Columns, Column, Group, Table, Buttons, Details, Spacer) around
every container at all times. ADR 0037 makes "click the frame or label" the way to select a container,
so this is intentional. Question for the ADR rather than a direct fix: show frames on hover and on
selection only (or behind a "show outlines" toggle), keeping container selection through the parent
button, the breadcrumb, the list view and a click in the container's padding.

**C7. First load selects the first block.** Gutenberg opens with nothing selected: no toolbar, and
the inspector says no block is selected. Rubrel opens with the first heading selected, its toolbar and
"+" visible and its settings in the inspector, although focus is still on the page body. Fix: start
with no selection; show the toolbar once the editor has focus.

**C8. Escape does not leave text editing.** In Gutenberg, Escape in a text block takes the caret out
of the text and keeps the block selected (arrow navigation between blocks from there was not reliable
in the reference build). In Rubrel, Escape with a caret does nothing; it only clears a multi-block
selection. Fix: Escape selects the current block as a node (the state containers already use), arrows
move the block selection, Enter returns to the text, Delete removes the block.

**C9. Shortcut chords differ from Gutenberg.** Gutenberg moves a block with `⌘⇧⌥T` / `⌘⇧⌥Y` and removes
it with `⌃⌥Z` on macOS (its access modifier is `⌃⌥` on macOS and `⇧⌥` elsewhere). Rubrel moves with
`⌥⇧↑` / `⌥⇧↓` and removes with `⇧⌥Z` on every platform; the document overview has the same pattern
(`⌥⇧O`). Fix: add Gutenberg's chords as aliases (after C1), keep ours, and show both in the help.

**C10. The inspector has no block card.** Gutenberg's sidebar always starts with the block's icon,
name and one-line description, then its settings (the heading shows a level picker there). Rubrel
shows "Paragraph settings" and "Paragraph has no settings", and the heading level is only in the type
switcher. Fix: a block card from the registry (icon, title, the description the inserter already
has); for a block without props, the card and the parent shortcut instead of a dead end; a level
control for headings derived from the schema.

**C11. Enum values are shown raw.** Gutenberg uses labelled controls (segmented buttons, unit inputs).
Rubrel's selects show schema values: `space-4`, `start`, `space-between`, `paper`, `auto`, `medium`.
Fix: titles for enum values in the schema (`oneOf` with `const` and `title`, translated) and a
segmented control for short enums.

**C12. List view.** Gutenberg's tree has one line per block with an icon, containers collapsed and
opened up to the selected block, an options menu on each row, and selection kept in sync both ways.
Rubrel's tree has type and excerpt on each row, every container open, no icon and no row menu (drag
and keyboard reordering work, selection sync works). Fix: icons, collapse with auto-expand to the
selection, a row menu reusing the block action registry.

**C13. Lists have no indent buttons.** Gutenberg's list item toolbar has outdent and indent; Tab does
not nest there. Rubrel nests with Tab and Shift+Tab (works) but has no button, so the feature is
hidden. Fix: indent and outdent in the list toolbar, with their shortcuts in the help.

**C14. Horizontal blocks and the column toolbar.** Gutenberg shows left and right movers for a column
or a button and puts an add-column action and vertical alignment in the column toolbar. Rubrel shows
up and down arrows for columns and buttons (they do reorder them), and adds a column through the "+"
under the column. Fix: movers that follow the container's orientation, with matching labels and
shortcuts; an add-column action in the column toolbar.

**C15. Inserting columns.** Gutenberg asks for a layout first (one column, the halves, thirds and the
wide-centre split) and then selects the first empty column. Rubrel inserts two equal columns at once,
caret in the first; layouts are chosen afterwards in the inspector. Fix: offer the schema's
`x-rubrel.layouts` as a one-click choice when a columns block is inserted, defaulting to the first.

**C16. Inserter panel.** Gutenberg shows a grid of icon tiles grouped by category, a search field with
a hint, a close button in the panel, and its top-bar button turns into a close button while open.
Rubrel shows a text list with categories, a search field without hint, and no close button in the
panel. Fix: icons from the registry, a hint, a close button, a pressed state on the top-bar button.

**C17. Slash menu.** Gutenberg's menu shows icons and puts recently used blocks first; searching for
headings offers every level. Rubrel's menu has no icons, a fixed order, and offers headings 2 and 3
only. Fix: icons, most recently used first (per user), heading 1 when the template allows it.

**C18. Options menu.** Gutenberg's menu also has cut, group, and (later for us) lock, rename and hide.
Rubrel's has copy, duplicate, add before, add after and delete; grouping is in the type switcher. Fix:
add cut and group to the menu through the action registry.

**C19. Table editing.** Gutenberg's table toolbar has a menu to add or remove rows and columns, column
alignment and a caption toggle. Rubrel has these in the inspector only. Fix: put the existing table
actions in the toolbar as well.

**C20. Button links.** Gutenberg's button toolbar has a link button that sets the button's address.
Rubrel's button toolbar shows the text formatting link button, but applying an address from it
changes nothing: no link in the label and the button's `url` unchanged. The address can only be set
in the inspector. Fix: in a button, the toolbar link and `Mod-k` edit the button's
`url` prop through the link popover.

**C21. Appenders.** Rubrel always shows a filled "+" centred on the bottom edge of the selected block;
it covers letters of the block and of the next one (for example the first heading). The "+" in an
empty container is an `aria-hidden` widget, not a button. Fix: place the sibling "+" in the gap or
show it on hover and focus only; make the container appender a real button or document the keyboard
path (Enter, `/`).

**C22. Undo while the inspector has focus.** After changing the column count in the inspector, `⌘Z`
does nothing until focus returns to the canvas (the Undo button works and undoes the change in one
step). Fix: bind undo and redo for the whole editor screen, not only the canvas. (Not comparable: the
reference build does not bind `⌘Z`.)

**C23. Landmarks and tooltips.** Gutenberg labels its top bar and settings sidebar as regions and shows
a tooltip on hover and on keyboard focus; its disabled Undo and Redo stay focusable. Rubrel has an
unlabelled `aside`, no top-bar region, tooltips through `title` only (not shown on focus) and
disabled Undo and Redo leave the tab order. Fix: label the regions, use the shadcn tooltip on hover
and focus, use `aria-disabled` for Undo and Redo.

**C24. Clicking the blank canvas.** On the empty demo the page card is about 190 px tall and a click in
the blank area under it does nothing. Fix: a click below the last block puts the caret at the end, or
adds a paragraph when the last block is not text. (Not observed in the reference build either.)

**C25. Quote citation.** Gutenberg's quote has a citation line. Rubrel's quote has none. Fix: an
optional citation in the quote schema, exported to Markdown as a final line. Matrix: Later.

**C26. Drag feedback.** Gutenberg dims the dragged block and shows a small chip with its icon under
the pointer, with an insertion line. Rubrel shows the insertion line only (drops by halves are
correct, into columns too). Fix: dim the source and show a chip with the block's name.

**C27. Top bar and canvas chrome.** Gutenberg uses drawn icons and a highlighted inserter button.
Rubrel's top bar uses text glyphs (`+`, `☰`, `↶`, `↷`, `?`) and draws a focus ring around the whole
page card whenever anything inside has focus, on top of the block outline. Fix: icons from the design
system; focus shown on the block and controls only.

**C28. Breadcrumb.** Gutenberg's block path starts with a root item that clears the selection and
spans the bottom of the window. Rubrel's path has no root item and sits inside the page card. Fix: add
a root "Document" item; place the path in the editor footer.

**C29 to C33. Intentional differences.** Colour, highlight, sub- and superscript and the rest of the
"more formatting" menu are Later in this matrix. Colour, typography, spacing and border panels are
replaced by theme tokens (ADR 0030) and the schema form, which is the decision, not a gap. Column
widths are fractions from the schema instead of free lengths. Rubrel refuses to remove one of two
columns (the schema minimum) where Gutenberg allows a single column. Headings stop at level 3.

### What Rubrel does better

- Inserter search: arrow keys and Enter insert the first match from the search field. In the
  reference build, ArrowDown and Enter from the search field inserted nothing, Tab went to the
  reset-search button, and no keyboard path to a result was found (the result was clicked).
- Columns: count (2 to 4) and ready-made layouts in the inspector; removing columns moves their
  content into the last column kept, and the Undo button restores it in one step.
- Document overview has an Outline tab (headings, words, characters, blocks, reading time); the
  reference build has no outline.
- Content rules are enforced: a selected container ignores typing, and invalid actions (deleting one
  of two columns) are shown disabled.
- The shortcuts help lists Markdown shortcuts alongside the block shortcuts.
- The list view explains its keys in one line and moves focus into the tree when it opens.
- Text alignment is in the paragraph and heading toolbar; the reference build had no alignment
  control in the paragraph toolbar.

### Matrix corrections

These rows no longer match what was observed; update them in the PRs that fix the differences:

- "Block toolbar next to the block: Rail in the gutter": the tools are now a horizontal toolbar above
  the block (commit 67d9465).
- "Gutenberg keyboard shortcuts and their help dialog: Done": the move and remove chords differ (C9)
  and extra modifiers are not rejected (C1).
- "Multi-block selection and actions on several blocks: Done": the toolbar and inspector still show
  the first block (C2).

## Second comparison, 2026-12-11

Second pass, on the build of `feat/editor-parity-fixes` (PR #34, commit f931b37), which already fixes
C1, C2, C4, C5, C7, C9, C20 and C22 of the first comparison (PR #32; the `C` numbers below refer to it).
Goal: list what Gutenberg offers that Rubrel does not yet, map where each control sits on screen, and
review Rubrel's ergonomics, then turn it into a backlog. Behaviour only: no Gutenberg code, style,
icon or wording is copied (ADR 0010); placements are described so that we can follow them with our
own components and Lucide icons (ADR 0028).

Sources, marked in the tables: **O** observed in the standalone Gutenberg build (block editor packages
only, Playwright, 1440×900); **D** read in the wordpress.org user documentation on 2026-12-11 (post
editor features the standalone build does not mount: options menu, preferences, modes, command
palette, region navigation, synced patterns, zoom out); **R** observed in Rubrel's build. Block
styles, block supports (spacing, colour, class) and responsive settings are designed elsewhere and
only their place in the interface is noted here.

### 1. What Gutenberg offers that Rubrel does not yet

Value: **high** (used on most pages), **medium**, **low**. Scope names the ADR or matrix row that
defers or excludes the item.

#### Top bar and editor modes

| ID  | Feature                                                           | Src | Where in Gutenberg                     | Value  | Size | Scope                        |
| --- | ----------------------------------------------------------------- | --- | -------------------------------------- | ------ | ---- | ---------------------------- |
| G1  | Editor options menu (view modes, editor mode, tools, preferences) | D   | Top bar, far right, three dots         | high   | M    |                              |
| G2  | Top toolbar mode: block toolbar docked under the top bar          | D   | Options menu, View                     | medium | M    | Matrix: Later                |
| G3  | Spotlight: other blocks dimmed                                    | D   | Options menu, View                     | low    | S    | Matrix: Later                |
| G4  | Distraction free: chrome hidden, comes back on hover or focus     | D   | Options menu, View                     | medium | M    | Matrix: Later                |
| G5  | Code editor view                                                  | D   | Options menu, Editor; `⌘⇧⌥M`           | medium | M    | Won't for HTML; Markdown and JSON views instead (matrix) |
| G6  | Preferences dialog                                                | D   | Options menu, last item                | medium | M    |                              |
| G7  | Preference: icon buttons shown with text labels                   | D   | Preferences, Accessibility             | medium | S    |                              |
| G8  | Preference: keep the caret inside the block                       | D   | Preferences, Accessibility             | low    | S    |                              |
| G9  | Preference: show or hide the block path                           | D   | Preferences, General                   | low    | S    |                              |
| G10 | Preference: list view always open                                 | D   | Preferences, General                   | low    | S    |                              |
| G11 | Preference: hide chosen blocks from the inserter                  | D   | Preferences, Blocks                    | medium | S    | Overlaps content type rules (ADR 0037 templates) |
| G12 | Command palette                                                   | D   | Title in the top bar centre; `⌘K`      | high   | M    | Capability registry (ADR 0014) |
| G13 | Zoom out: whole page as small sections                            | D   | Top bar right; `⌘⇧0`                   | medium | L    | Needs SSR previews (ADR 0007) |
| G14 | Document title, save state, preview, publish                      | D   | Top bar centre and right               | high   | L    | Content storage (#20), workflows |
| G15 | Copy all content                                                  | D   | Options menu, Tools                    | low    | S    | As Markdown for Rubrel       |
| G16 | Welcome guide                                                     | D   | Options menu, Tools                    | low    | M    | Guided tours (ADR 0029)      |

#### Keyboard

| ID  | Feature                                                     | Src | Gutenberg chord (macOS)                 | Rubrel (R)                     | Size |
| --- | ----------------------------------------------------------- | --- | --------------------------------------- | ------------------------------ | ---- |
| G17 | Group selected blocks                                       | O   | `⌘G`                                    | none (no change)               | S    |
| G18 | Turn a block into a heading of level n, or back to text     | O   | `⌃⌥1`…`⌃⌥6`, `⌃⌥0`                      | `⌘⌥0`…`⌘⌥3` only               | S    |
| G19 | Settings sidebar on and off                                 | D   | `⌘⇧,`                                   | none                           | S    |
| G20 | Next and previous screen region                             | D   | `⌃` + backquote, `⌃⌥N` / `⌃⌥P`          | none                           | S    |
| G21 | Escape leaves the text and selects the block; twice clears  | D   | `Esc`, `Esc Esc`                        | no effect (C8)                 | M    |
| G22 | Select all grows by steps: block text, then all blocks      | D   | `⌘A`, `⌘A`                              | first `⌘A` selects every block | S    |
| G23 | Remove a link                                               | D   | `⌘⇧K`                                   | not bound                      | S    |
| G24 | Inline code                                                 | D   | `⌘⌥X`                                   | `⌘E` only                      | S    |
| G25 | Copy, cut, paste whole blocks when blocks are selected      | O   | `⌘C`, `⌘X`, `⌘V` (shown in the menu)    | menu "Copy block", no chord    | S    |
| G26 | Save                                                        | D   | `⌘S`                                    | none (no storage yet)          | S    |
| G27 | List view: collapse all other branches                      | D   | `⌥L`                                    | none                           | S    |

#### Block toolbar and block menu

| ID  | Feature                                                         | Src | Where in Gutenberg                       | Value  | Size | Scope                         |
| --- | --------------------------------------------------------------- | --- | ---------------------------------------- | ------ | ---- | ----------------------------- |
| G28 | Heading level picker as its own toolbar button                  | O   | Heading toolbar, after the type switcher | high   | S    |                               |
| G29 | Toolbar groups with dividers in a fixed order                   | O   | All blocks (see the layout map)          | medium | S    |                               |
| G30 | Block icon instead of a text label on the type switcher         | O   | First toolbar button                     | medium | S    |                               |
| G31 | Compact movers: up and down stacked in one slot                 | O   | After the drag handle                    | low    | S    |                               |
| G32 | Right-click on a block opens the block menu                     | D   | Canvas and list view (a preference)      | medium | S    |                               |
| G33 | Rename a block (custom name shown in the list view and path)    | O   | Block menu; `⌥⌘R`                        | medium | M    | Matrix: Later                 |
| G34 | Lock a block (move, remove, or both; apply to children)         | O   | Block menu, list view row                | medium | M    | Roles (ADR 0013)              |
| G35 | Hide a block                                                    | O   | Block menu; `⇧⌘H`                        | low    | S    | Block supports (other work)   |
| G36 | Copy styles, paste styles                                       | O   | Block menu; `⌘⌥V`                        | low    | S    | Block styles (other work)     |
| G37 | Create a pattern from the selection, synced or not              | D   | Block menu                               | medium | L    | Content storage (#20)         |
| G38 | Add a note (comment) on a block                                 | D   | Block menu, list view row                | medium | L    | Ours to build (ADR 0037)      |
| G39 | A block menu for a multi-selection                              | O   | Multi-selection toolbar, last button     | high   | S    |                               |
| G40 | Drag handle active for a multi-selection                        | O   | Multi-selection toolbar                  | medium | M    |                               |

#### Inserter, slash menu, list view, inspector

| ID  | Feature                                                         | Src | Where in Gutenberg                       | Value  | Size | Scope                         |
| --- | --------------------------------------------------------------- | --- | ---------------------------------------- | ------ | ---- | ----------------------------- |
| G41 | Hover or focus preview card (icon, name, description, example)  | O   | Beside the inserter panel                | high   | M    | Pattern previews: ADR 0007    |
| G42 | "Most used" section at the top of the block list                | O   | Inserter, first section                  | medium | S    |                               |
| G43 | Media tab                                                       | D   | Inserter, third tab                      | medium | L    | Media library (ADR 0026)      |
| G44 | Drag a block or pattern from the inserter onto the canvas       | D   | Inserter tiles                           | medium | M    | Matrix: Later                 |
| G45 | Slash menu only at the start of a block                         | O   | Canvas; Rubrel opens it after any space  | medium | S    |                               |
| G46 | `[[` to link to another entry                                   | D   | Canvas autocompleter                     | medium | M    | Needs the content API         |
| G47 | List view row menu, same items as the block menu                | O   | Three dots on each row                   | high   | S    | C12                           |
| G48 | List view: lock, hidden and synced markers on rows              | D   | Row end                                  | low    | S    | With G33 to G37               |
| G49 | Inspector tabs: settings, styles, and child blocks for containers | O | Under the block card                     | medium | M    | Styles tab: other work        |
| G50 | Advanced panel: anchor (id for in-page links)                   | O   | Last inspector panel                     | medium | S    | CSS class: other work         |
| G51 | Collapsible inspector panels with a title row                   | O   | Every inspector group                    | medium | S    |                               |
| G52 | Document tab (entry fields: status, excerpt, image, terms)      | D   | Sidebar header, first tab                | high   | L    | Content types and storage     |
| G53 | Block bindings (a block prop fed by an entry field)             | D   | Block inspector, attributes panel        | medium | L    | Later, schema extension       |
| G54 | Starter patterns offered on a new empty page                    | D   | Dialog on creation                       | medium | M    | Templates per content type    |

Gutenberg features already at parity in the build were left out (Markdown shortcuts, list view drag
and keyboard, Outline tab, multi-selection count, link preview, undo from panels, overlay panels on
small screens, sticky block toolbar on scroll).

### 2. Layout map

Gutenberg's post editor (D, and O for the block editor parts) compared with Rubrel (R), region by
region, with the proposal. Icons are Lucide names; every icon-only button gets a tooltip on hover
**and** keyboard focus that reads "Label" plus the chord in the platform's notation, and switches to a
text label when the G7 preference is on.

#### Top bar, left (in this order)

| #  | Gutenberg                         | Rubrel today                  | Proposal                                                                 |
| -- | --------------------------------- | ----------------------------- | ------------------------------------------------------------------------ |
| 1  | Back to the list (site icon)      | none                          | Back to the content list (Rubrel mark); admin screens only               |
| 2  | Inserter, primary button, turns into a close button while open | `+` glyph, 32 px | `Plus`, primary fill; `X` while open; `aria-expanded`; `⌘⇧Enter`         |
| 3  | Undo                              | `↶` glyph, third              | `Undo2`, after the inserter; `aria-disabled` instead of `disabled`       |
| 4  | Redo                              | `↷` glyph, fourth             | `Redo2`                                                                  |
| 5  | Document overview                 | `☰` glyph, second             | `ListTree`, after Redo; `aria-expanded`; `⇧⌥O` / `⌃⌥O`                    |
| -  | (shortcuts are in the options menu) | `?` button, fifth           | Move into the options menu (Tools); keep `⇧⌥H` and `⌘/`                  |
| -  | (settings toggle is on the right) | Settings, sixth               | Move to the right group                                                  |

#### Top bar, centre and right

| Place  | Gutenberg                                           | Rubrel today | Proposal                                                              |
| ------ | --------------------------------------------------- | ------------ | --------------------------------------------------------------------- |
| Centre | Document title; opens the command palette (`⌘K`)    | empty        | Entry title and type; a search button that opens the palette (G12)    |
| Right 1 | Save state ("saved", "save draft")                  | none         | Save state text, `⌘S` (with storage)                                  |
| Right 2 | Preview                                             | none         | Preview (with SSR, ADR 0007)                                          |
| Right 3 | Zoom out                                            | none         | Later (G13)                                                           |
| Right 4 | Settings toggle, pressed while the sidebar is open  | left group   | `PanelRight`, pressed state, `⌘⇧,`                                    |
| Right 5 | Publish, primary                                    | none         | Publish or Submit for review (workflows)                              |
| Right 6 | Options menu (three dots)                           | none         | `EllipsisVertical`, lazy menu (below)                            |

Options menu, in this order: **View** (Top toolbar, Spotlight, Distraction free), **Editor** (Visual,
Markdown, JSON), **Tools** (Keyboard shortcuts, Copy all as Markdown, Tour), **Preferences**.

#### Left panel

| Gutenberg                                                                   | Rubrel today                          | Proposal                                                           |
| --------------------------------------------------------------------------- | ------------------------------------- | ------------------------------------------------------------------ |
| Inserter: search, tabs (blocks, patterns, media), icon tiles by category, "most used" first, preview beside the panel, close button | Text list, two tabs, no icons, no close, no preview | Header with title and `X`; search with a hint; tabs; tiles, 3 per row at 350 px; preview on hover and focus |
| Document overview: tabs List view and Outline; header close button          | Same tabs; close button               | Keep; add icons and row menus (G47)                                |
| Panel width about 350 px                                                    | about 288 px                          | 350 px, so three tiles fit                                         |

#### Canvas

| Element            | Gutenberg                                                               | Rubrel today                                      | Proposal                                                     |
| ------------------ | ----------------------------------------------------------------------- | ------------------------------------------------- | ------------------------------------------------------------ |
| Page               | White area filling the space between panels; theme content width        | Bordered card on a tinted background; ring when focused | Theme background, no card, no ring (C27)                 |
| Block outline      | Thin outline on hover, thicker on selection; none at rest               | Dashed frames and labels always (C6)              | Hover and selection only (ADR question)                      |
| Block toolbar      | Floating above the block, sticky at the top; or docked (G2)             | Floating above, sticky (R)                        | Keep; add the docked mode                                    |
| Block toolbar order | [select parent] \| [type icon, drag, movers] \| [block controls: level, alignment, list type, indent…] \| [text formatting] \| [options] | [parent] [type label ▾, drag, up, down] [align] [B, I, link, more ▾] [options] | Gutenberg's order; type switcher shows the block icon (name in its tooltip); level picker as a block control for headings (G28); stacked movers (G31) |
| Sibling "+"        | Between blocks on hover (D; not shown in the build)                     | Filled 24 px "+" on the selected block's lower edge | In the gap between blocks, on hover and focus (C21)       |
| Drag               | Source dimmed, chip under the pointer, insertion line                  | Insertion line only                               | Dim and chip (C26)                                           |

#### Right sidebar

| Order | Gutenberg                                                              | Rubrel today                              | Proposal                                                          |
| ----- | ---------------------------------------------------------------------- | ----------------------------------------- | ----------------------------------------------------------------- |
| 1     | Header tabs: Document, Block; close button                             | Title "Block settings"; no close in panel | Tabs Entry and Block; `X` in the header                           |
| 2     | Block card: icon, name, one-line description                           | Title "Paragraph settings"                | Card from the registry (C10)                                      |
| 3     | Tabs: Settings, Styles, and child blocks for containers                | One form                                  | Settings (schema form); Styles (reserved for the design work); Blocks list for containers (G49) |
| 4     | Collapsible panels with a title row and a menu                         | Flat form                                 | Panels from schema groups, open state remembered (G51)            |
| 5     | Advanced, last, closed by default                                      | none                                      | Anchor; class and other supports from the design work (G50)       |

#### Footer and popovers

| Element          | Gutenberg                                                    | Rubrel today                         | Proposal                                                |
| ---------------- | ------------------------------------------------------------ | ------------------------------------ | ------------------------------------------------------- |
| Block path       | Bottom of the window under the canvas, root item first      | Inside the card; "No block" at rest  | Footer bar under the canvas; root "Document" item that clears the selection (C28); hide with G9 |
| Link             | Under the selected text; preview on a link                   | Same since C5                        | Keep                                                    |
| Slash menu       | Under the caret, at a block start only                       | Under the caret, after any space     | Block start only (G45)                                  |
| Block menu       | From the toolbar's last button, from list view rows, from a right-click | From the toolbar only      | All three places, one lazy menu (G32, G47)              |
| Quick inserter   | From a "+" appender: search and six blocks, then "browse all" | Lazy quick inserter (R)            | Keep; add "browse all" opening the panel                |

### 3. Ergonomics review of the current build

| ID  | Friction (R)                                                                                   | Fix                                                                                  |
| --- | ---------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------ |
| E1  | Top-bar buttons are look-alike text glyphs, 32 px, with tooltips only through `title` (slow, never on focus) | Lucide icons, tooltip on hover and focus with the chord, G7 labels                    |
| E2  | The type switcher shows a text label (98 px for "Paragraph"), so the toolbar is about 440 px and covers more of the block above than needed | Icon switcher, name in tooltip and menu header                                        |
| E3  | After Shift+click, text stays highlighted inside the first and last blocks while whole blocks are selected, so it is unclear what an action applies to | Clear the text highlight once the selection spans blocks; tint the blocks only        |
| E4  | The multi-selection toolbar has its drag handle disabled and no block menu: duplicating or copying several blocks is impossible | Block menu for the selection (G39), drag enabled (G40)                                |
| E5  | The first `⌘A` selects every block, so the usual "select this paragraph" gesture is lost       | Select the block's text first, then all blocks (G22)                                  |
| E6  | `Esc` does nothing in text; there is no keyboard way to act on the block as a whole except the toolbar | G21                                                                                   |
| E7  | Typing "and /or" or " /" mid-sentence opens the slash menu                                     | Slash menu at a block start only (G45)                                                |
| E8  | "Paragraph has no settings" and an empty sidebar for most text blocks                          | Block card with the description, and the parent's settings shortcut (C10)            |
| E9  | Copy block has no chord and no confirmation                                                    | `⌘C` / `⌘X` on selected blocks; a short "Copied" status in a live region             |
| E10 | No right-click menu, no list view row menu: every block action needs the toolbar first        | G32, G47                                                                              |
| E11 | The sibling "+" (24 px) sits on the block's lower edge and covers text                         | C21                                                                                   |
| E12 | Inspector enum values are raw (`space-4`, `start`)                                             | C11                                                                                   |
| E13 | Hero text can only be typed in the inspector                                                   | C3                                                                                    |
| E14 | Inserter: a text list with no icons and no preview, so blocks are hard to tell apart          | Tiles and the preview card (G41)                                                      |
| E15 | Shortcuts help is a top-bar button although it is rarely used                                  | Move into the options menu (layout map)                                               |
| E16 | No way to move between top bar, canvas, sidebar and footer except Tab through everything      | Labelled regions and `⌃`+backquote (G20)                                              |

Checked and fine in this build: 390 px layout (panels overlay, canvas full width), block toolbar
sticky on scroll, target sizes at or above 24 px (WCAG 2.5.8), list view Shift+arrows, link preview.

### 4. Backlog

Batches ordered by user value per effort; each fits one PR. The editor's main chunk is at about
149.7 of 150 kB, so every batch states its cost: **lazy** means the new code must live in a chunk
loaded on use (like the block menu, inserter, panels and shortcuts help today).

| Batch | Content                                                                                                  | Items                                 | Size | Budget                                                                 |
| ----- | -------------------------------------------------------------------------------------------------------- | ------------------------------------- | ---- | ---------------------------------------------------------------------- |
| K1    | Keyboard parity: `⌘G`, heading chords, `⌘⇧,`, `⌘⇧K`, `⌘⌥X`, `⌥L`, `⌘A` by steps, slash at block start, help updated | G17–G19, G22–G24, G27, G45, E5, E7     | S    | Under 1 kB in the main chunk (keymap entries); help is already lazy    |
| K2    | Top bar re-layout: order, Lucide icons, right group, tooltips on hover and focus, `aria-expanded`, `aria-disabled`, options menu with shortcuts help inside | Layout map top bar, E1, E15, C23, C27   | M    | Icons tree-shaken (~0.3 kB each); tooltip as one small component or CSS; **options menu lazy** |
| K3    | Block menu everywhere: cut, group, `⌘C`/`⌘X`/`⌘V` on blocks, right-click, list view row menu, multi-selection menu and drag, "Copied" status | G25, G32, G39, G40, G47, C18, E4, E9, E10 | M    | Menu already lazy; key handling under 1 kB in main                     |
| K4    | Escape and regions: `Esc` selects the block, `Esc Esc` clears, arrows move between selected blocks, labelled regions and `⌃`+backquote | G20, G21, E6, E16, C8                 | M    | About 1–2 kB in main: **move something out first** (see K0)            |
| K5    | Inspector structure: header tabs and close, block card, collapsible panels from schema groups, Advanced with anchor, heading level, enum titles | G49–G51, C10, C11, E8, E12             | M    | **Load the inspector form lazily** (it renders after a selection)      |
| K6    | Toolbar order and controls: icon switcher, level picker, list type and indent, orientation-aware stacked movers, column add and alignment, table menu | G28–G31, C13, C14, C19, E2             | M    | **Per-block controls lazy** by block type; the frame stays in main     |
| K7    | Canvas chrome: frames on hover and selection (after the ADR 0037 amendment), no card or ring, footer block path with root, sibling "+" in the gap, drag dim and chip | C6, C21, C26–C28, E3, E11              | M    | CSS mostly; no new JS chunk                                            |
| K8    | Inserter: tiles with icons, "most used", preview card (icon, description, schema `examples`), close button, 350 px panels, drag onto the canvas | G41, G42, G44, C16, C17, E14           | M    | Inserter is lazy: no main cost                                         |
| K9    | Editor modes and preferences: top toolbar mode, spotlight, distraction free, Markdown and JSON views, preferences dialog (labels, block path, caret, list view open, hidden blocks) | G1–G11, G15                            | L    | **Dialog and views lazy**; modes are CSS classes and a stored setting  |
| K10   | Command palette through the capability registry                                                         | G12                                   | M    | **Lazy** (cmdk, ADR 0028); `⌘K` stays the link chord inside text, as in Gutenberg |
| Later | Rename, lock, hide; notes; synced patterns and create-pattern; zoom out; media tab; `[[` links; bindings; document tab; save, preview, publish; welcome tour; starter patterns | G13, G14, G16, G26, G33–G38, G43, G46, G48, G52–G54 | L | Each with its ADR or dependency (ADR 0007, 0013, 0026, 0029, #20)    |

**K0, before K4 to K6:** the main chunk has no room left. Move the inspector form, the per-block
toolbar controls and the table and link popovers into lazy chunks first, measure, and record the new
size in ADR 0037's findings.
