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
| Move up and down, drag and drop                            | Done    | Ids kept                                                |
| Select parent, breadcrumb                                  | Done    | Rail button and block path                              |
| Options menu: duplicate, insert before/after, copy, remove | Done    | Block action registry; lazy menu; container bounds kept |
| Group, ungroup                                             | Done    | Into a section; ungroup a section or a group            |
| Transform to (paragraph ↔ heading ↔ quote ↔ list ↔ code)   | Done    | Headings 1 to 3; text kept, id kept when one-to-one     |
| Gutenberg keyboard shortcuts and their help dialog         | Done    | Exact chords, Gutenberg's too (C1, C9); help lazy       |
| Block appender "+" and inserter panel with search          | Done    | Lazy panel, `Mod-Shift-Enter`; same items as `/`        |
| Patterns (compositions provided by the theme)              | Done    | `themes/*/patterns/*.json`, checked at registration     |
| Pattern previews, drag from the inserter                   | Later   | Previews need the React SSR rendering (ADR 0007)        |
| Synced patterns (reusable blocks)                          | Later   | Content storage (#20)                                   |
| List view (document tree)                                  | Done    | Lazy panel; keyboard and drag reordering, ids kept      |
| Multi-block selection and actions on several blocks        | Done    | Shift+click or arrows; count, move, group, remove (C2)  |
| Block locking                                              | Later   | Roles and permissions (ADR 0013)                        |
| Block styles and variations                                | Later   | Schema extension                                        |
| Copy styles, paste styles                                  | Later   |                                                         |
| Rename blocks in the list view                             | Later   | After D                                                 |

## Editor chrome

| Gutenberg feature                                              | Status | Notes                               |
| -------------------------------------------------------------- | ------ | ----------------------------------- |
| Undo and redo buttons                                          | Done   | Top bar; keys work everywhere (C22) |
| Settings sidebar (inspector)                                   | Done   | From the schema; closable (C4)      |
| Top toolbar mode, spotlight mode, distraction free, fullscreen | Later  | After A to D                        |
| Preview in device sizes                                        | Later  | React SSR rendering (ADR 0007)      |
| Revisions, autosave, publishing panel                          | Later  | Content storage (#20) and workflows |
| Collaborative editing                                          | Later  | Not in the MVP                      |
| Welcome guide                                                  | Later  | Guided tours (ADR 0029)             |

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
