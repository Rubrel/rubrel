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
| Pattern previews in the inserter                          | Done    | The theme's components and styles, in the browser (ADR 0041) |
| Drag from the inserter                                    | Later   |                                                         |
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
| Per-breakpoint block styles (not in Gutenberg)             | Later   | Breakpoints from `styles.json` (ADR 0042, 0043)         |
| Rename blocks in the list view                             | Later   | After D                                                 |
| Block menu from a right-click, list view rows, Shift+F10   | Done    | One lazy menu, at the pointer or the caret (K3, note 5) |
| Copy, cut, paste whole blocks (`Mod-c`, `Mod-x`, `Mod-v`)  | Done    | HTML for the editor, Markdown as plain text (K3)        |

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
