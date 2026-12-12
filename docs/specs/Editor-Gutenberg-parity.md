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
| Text and background color, font size, font family  | Later   | Theme tokens only (ADR 0030), with the design tools |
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

## Blocks

| Gutenberg feature                                         | Status  | Notes                                                    |
| --------------------------------------------------------- | ------- | -------------------------------------------------------- |
| Paragraph, heading, list, quote, code, separator          | Done    |                                                          |
| Columns with count, layouts and widths                    | Done    | Schema `x-rubrel.layouts`                                |
| Group and section                                         | Done    | Core schemas                                             |
| Theme blocks from JSON Schema                             | Done    | Demo theme `hero`                                        |
| Table                                                     | Done    | Header row, caption, rows and columns; GFM in Markdown   |
| Buttons                                                   | Done    | Labels typed in place; link from the toolbar (C20)        |
| Spacer                                                    | Done    | Theme spacing tokens; left out of Markdown               |
| Details (accordion)                                       | Done    | Summary in the inspector; `<details>` server-side        |
| Table cell merging, column widths, pasted Markdown tables | Later   | prosemirror-tables costs about 11.5 kB: if editors ask   |
| Image, gallery, cover, media and text, video, audio, file | Later   | Media library (ADR 0026)                                 |
| Embeds (YouTube, Vimeo…)                                  | Later   | Provider allowlist and CSP decision first                |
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
| Pattern previews, drag from the inserter                   | Later   | Previews need the React SSR rendering (ADR 0007)        |
| Synced patterns (reusable blocks)                          | Later   | Content storage (#20)                                   |
| List view (document tree)                                  | Done    | Lazy panel; keyboard and drag reordering, ids kept      |
| Multi-block selection and actions on several blocks        | Done    | Shift+click or arrows; move, group, remove (C2); menu, duplicate, copy, cut, drag (K3) |
| Block locking                                              | Later   | Roles and permissions (ADR 0013)                        |
| Block styles and variations                                | Later   | Schema extension                                        |
| Copy styles, paste styles                                  | Later   |                                                         |
| Rename blocks in the list view                             | Later   | After D                                                 |
| Block menu from a right-click, list view rows, Shift+F10   | Done    | One lazy menu, at the pointer or the caret (K3, note 5) |
| Copy, cut, paste whole blocks (`Mod-c`, `Mod-x`, `Mod-v`)  | Done    | HTML for the editor, Markdown as plain text (K3)        |

Note 4 (K1): Gutenberg's chords added in K1. `Mod-g` groups the selected blocks. Access+0 to Access+6
(`⌃⌥` on macOS, `⇧⌥` elsewhere) turn a paragraph or heading into a heading of that level, or back
to a paragraph; StarterKit's `Mod-Alt-0`…`6` stay. `Mod-Shift-,` toggles the settings sidebar.
`Mod-Shift-k` removes a link. Access+X toggles inline code (Gutenberg's chord is the access one, not
`⌘⌥X` as the comparison said); `Mod-e` stays. `Alt-l` in the list view collapses the other branches.
`Mod-a` selects the block's text first, then all blocks. All of them are listed in the help.

Note 5 (K3): Shift+right-click keeps the browser's own menu (spelling, the browser's copy and paste).
Copying or cutting blocks announces "Copied 2 blocks" in a polite status line. Text selected inside
one block copies as text.

## Editor chrome

| Gutenberg feature                                                    | Status | Notes                                                            |
| -------------------------------------------------------------------- | ------ | ---------------------------------------------------------------- |
| Undo and redo buttons                                                | Done   | Top bar; keys work everywhere (C22)                              |
| Header layout: inserter, history, overview; title; settings, options | Done   | K2: Lucide icons, tooltips with the chord, title centred and cut |
| Options menu (⋮): shortcuts help, copy all blocks                    | Done   | K2: lazy chunk; view modes and preferences come with K9          |
| Save, preview and publish buttons                                    | Later  | Shown once content storage exists (#20)                          |
| Settings sidebar (inspector)                                         | Done   | From the schema; closable (C4)                                   |
| Top toolbar mode, spotlight mode, distraction free, fullscreen       | Later  | After A to D                                                     |
| Preview in device sizes                                              | Later  | React SSR rendering (ADR 0007)                                   |
| Revisions, autosave, publishing panel                                | Later  | Content storage (#20) and workflows                              |
| Collaborative editing                                                | Later  | Not in the MVP                                                   |
| Welcome guide                                                        | Later  | Guided tours (ADR 0029)                                          |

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
