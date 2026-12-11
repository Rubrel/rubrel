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
| Text and background color, font size, font family  | Later   | Styles tab, theme presets (ADR 0042, 0043; note 4)  |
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
| Block styles and variations                                | Later   | Theme styles (ADR 0042, 0043); variations are patterns  |
| Copy styles, paste styles                                  | Later   | Block options menu (ADR 0042)                           |
| Spacing, dimensions, border, radius and shadow panels      | Later   | Styles tab, theme presets (ADR 0042, 0043)              |
| HTML anchor, additional CSS classes                        | Later   | Advanced section, validated (ADR 0042)                  |
| Per-breakpoint block styles (not in Gutenberg)             | Later   | Breakpoints from `styles.json` (ADR 0042, 0043)         |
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
