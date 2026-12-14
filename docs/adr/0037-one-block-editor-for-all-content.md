# 0037. One block editor for all content

- Status: Accepted
- Date: 2026-12-10
- Deciders: Olivier
- Target version: MVP (POC spike first)
- Supersedes: [0006](0006-plate-for-articles-puck-for-pages.md)
- Source: `docs/DECISIONS.md`, `Editing and rendering › Content editor`

## Context

Rubrel planned two editors: Plate for articles and Puck for pages, with a Plate "Rich text" block inside Puck (ADR 0006). This split has three problems:

- Editors have to pick a tool before they start writing.
- In Puck, text lives inside separate fields of each component. Selection, Enter, Markdown shortcuts and the `/` menu stop at the edge of every block. Plate, as configured, has no layout.
- Two document formats, two serializers and two renderers have to be maintained, which strains the single-schema rule.

The product goal is one editing experience equivalent to the WordPress block editor (Gutenberg) for every content type; feature by feature status in [the Gutenberg parity matrix](../specs/Editor-Gutenberg-parity.md). Gutenberg's own packages are GPL-2.0-or-later and are therefore excluded (ADR 0010). The experience has to cover:

- Fluid writing: Markdown shortcuts, pasted Markdown, the `/` menu, Enter creating the next block, and selection across blocks.
- Layout blocks in the same document: columns, groups, sections and theme-provided blocks, nested freely.
- Drag and drop with a block handle, a block toolbar, block selection and actions on several blocks at once.
- An inspector panel that edits the selected block's settings.
- A list view (document outline), and undo/redo across all of the above.

## Decision

Every content type uses one editor: Tiptap (MIT) on ProseMirror, extended with Rubrel layout blocks. Plate and Puck are removed from the stack.

- **Block registry generated from the schema.** Each block type is declared once in a block registry, with a JSON Schema for its props. The ProseMirror node spec, the inspector form, API validation, Markdown rules, help text and MCP tools all derive from it, as they do for fields (ADR 0004, ADR 0019).
- **Layout blocks.** Columns, group and section are Rubrel container nodes. Theme blocks are contributed by the active theme through the same registry.
- **Inspector.** A shadcn side panel renders the selected block's schema as a form, like Gutenberg's settings sidebar.
- **Block chrome.** The drag handle (`@tiptap/extension-drag-handle`, MIT), block toolbar, `/` menu, block selection and list view are built with shadcn/ui, following the Rubrel brand guidelines.
- **Templates per content type.** A content type can define a block template, restrict the allowed blocks and set a lock level, as Gutenberg templates do.
- **Stable ids and AI provenance.** Every block carries a stable id from the unique-id extension (MIT). AI provenance (model, capability, run id, accepted by) is stored against that id (ADR 0024). AI output arrives only as suggestions, through Rubrel's own AI gateway (ADR 0008).
- **MIT packages only.** The paid Tiptap Platform features (hosted AI, comments, version history) are not used. Collaboration, when it comes later, uses Yjs and Hocuspocus (MIT, self-hosted).
- **Isolation.** Tiptap stays behind our own editor interface, and its versions are pinned.

Long-term maintenance decided between the two options that passed. ProseMirror has been a stable 1.x for years, and Tiptap, BlockNote and Puck's own text editor all build on it. Plate, by contrast, runs on its own fork of Slate (still 0.x upstream), has a single npm maintainer and ships a new major version every few months.

## Consequences

- One document format (ProseMirror JSON), one serializer, one SSR renderer and one templ walker. Entries stay typed JSON, never stored HTML.
- Writing flow and layout live in the same document, as in Gutenberg.
- The editor rests on a stable 1.x foundation shared by a large ecosystem, with a slow-moving 3.x Tiptap API.
- Block props follow the single-schema rule.
- We build the whole editor UI ourselves: toolbars, menus, inspector and list view. Tiptap is not shadcn-native, unlike Plate UI.
- Each block rendered as a React node view mounts its own React component, which is costly in large documents. Layout blocks render their frame with plain DOM where possible, and editor performance is measured in the harness.
- Comments and the AI review interface are ours to build.
- The mockups `design/mockups/article-editor-plate.html` and `page-builder-puck.html` show the old split. They stay as visual references until the single editor screen is designed.

## Alternatives considered

Versions and licenses were read from the npm registry on 10 December 2026.

| Option | Latest stable, license | Writing flow | Layout in the same document | License verdict | Main drawback |
| --- | --- | --- | --- | --- | --- |
| **Tiptap / ProseMirror, extended** (chosen) | @tiptap/core 3.35.2, MIT; drag-handle, unique-id and markdown now MIT | Native, very mature | The strict ProseMirror schema allows nested containers; columns to build | Pass (comments, AI and version history are paid Platform features) | Not shadcn-native: we build the UI that Plate ships as shadcn components |
| Plate, extended (former article editor) | platejs 53.5.8, MIT; column, dnd, selection, markdown, ai and yjs plugins all MIT | Native: Markdown shortcuts, `/` menu, block selection, block menu | Column plugin and nested elements exist; groups, sections and theme blocks to build | Pass | v54 still in beta (beta.40 at the end of November 2026) with many breaking changes; fast release pace; own Slate fork; single maintainer |
| Puck, extended | @puckeditor/core 0.24.2, MIT | Rich text only inside a field of a component; no flow across blocks | Native: slots, drag and drop, inspector | Pass | A page builder, not a document editor |
| BlockNote | @blocknote/core 0.57.1, MPL-2.0 | Excellent, Notion-like | Multi-column is in `@blocknote/xl-multi-column`: GPL-3.0 or commercial | Fail for layout and AI (XL packages GPL-3.0 or $2,340/year) | The core alone does not meet the layout requirement |
| Lexical | lexical 0.54.0, MIT | Good | Possible with custom nodes; few ready-made blocks | Pass | Still 0.x, small block ecosystem, everything to build |
| Yoopta | @yoopta/editor 6.0.5, MIT | Good, Notion-like | Limited nesting | Pass | Last stable release in May 2026; small team |
| Editor.js | @editorjs/editorjs 2.31.7, Apache-2.0 | Weaker: blocks are isolated, no selection across them | Flat block list; nesting is not native | Pass | Flat model, weak Markdown, no Yjs story |
| Gutenberg packages | @wordpress/block-editor 20.2.0, GPL-2.0-or-later | The reference | The reference | Fail: GPL in the distributed product | Excluded by ADR 0010 |

How the two passing finalists compare on Rubrel's other criteria:

| Criterion | Tiptap, extended | Plate, extended |
| --- | --- | --- |
| JSON storage mapped to the single JSON Schema | ProseMirror JSON; each block type's props in JSON Schema | Plain JSON tree of elements; same |
| Markdown output (`Accept: text/markdown`) | `@tiptap/markdown` (MIT); layout blocks need our own rules | `@platejs/markdown`; same need for layout blocks |
| React SSR rendering | Static renderer available; custom node views written twice | `PlateStatic` and `serializeHtml` |
| templ rendering | Our Go walker over the JSON tree | Same |
| Collaboration later | Yjs + Hocuspocus (MIT), the most proven path | Yjs plugin today, `platejs/sync` in v54 |
| AI traceability per block | Unique-id extension (MIT); AI and suggestions to build ourselves | Permanent ids in v54, suggestion marks, AI plugin |
| shadcn/ui first | No; to be built | Plate UI is distributed as shadcn components |

## Validation: prototype spike

A two-to-three-day spike on Tiptap 3.x validates the approach before the POC editor screen. Pass criteria:

- [x] Typing, Markdown shortcuts, the `/` menu and Enter work inside a column inside a section (`admin/e2e/layout.spec.ts`).
- [x] A paragraph can be dragged into and out of a column; selection spans blocks across columns (`admin/e2e/layout.spec.ts`).
- [x] The inspector form and the node spec are generated from a block's JSON Schema, with no hand-written form (`admin/src/editor/nodes.ts`, `inspector-fields.ts`, `admin/e2e/inspector.spec.ts`).
- [x] One theme block (for example a hero) is registered from outside the editor package (`themes/demo/blocks/hero.schema.json`, `admin/src/demo-theme/`).
- [x] The same JSON renders server-side in React and exports to Markdown, layout blocks included (`admin/src/editor/server.test.tsx`).
- [x] Each block keeps a stable id through edits, copy and paste, and drag and drop (`admin/e2e/editor.spec.ts`, `layout.spec.ts`).
- [x] A 200-block page with nested columns stays fluid: input latency p95 16 ms locally, gate at 50 ms (`admin/e2e/latency.spec.ts`).

If the spike fails on a blocking criterion, this decision is reopened before the POC goes further, with Plate, extended, as the fallback.

Outcome (December 2026): all seven criteria pass, so the decision stands. Findings for the POC:

- The editor loads as a lazy chunk of about 138 kB brotli (budget 150 kB). With the lots of December 2026 it reached 149.7 kB; the controls that only show after a selection (inspector form, text controls, toolbar menus, link popover) then moved into a lazy chunk preloaded while the editor is idle (3.9 kB), which brought the editor chunk back to 147.2 kB.
- Block controls follow the selection, never the pointer. A first version showed Tiptap's drag handle on hover: tested in the browser, it vanished or jumped to the parent container while the pointer travelled to it, and it bundled Yjs (about 30 kB). A second version docked a toolbar at the top of the editor: it was always reachable, but far from the block on a long page. The kept design is a rail of block tools (drag, move up, move down, select parent) in the editor's left gutter, level with the current block, so it never covers text. On a block taller than the screen it slides down with the page until the block's end. The current block is outlined in the document, and Alt+F10 reaches the rail from the keyboard.
- Containers (section, columns, column) are selected by clicking their frame or label, by the parent button, or by the block path (Section › Columns › Column › Paragraph) stuck to the bottom of the editor. A selected container ignores typing, so a keystroke cannot replace a whole column; Enter puts the cursor inside it.
- A container's number of children and its ready-made layouts (`x-rubrel.layouts`: 50 / 50, 33 / 67, 25 / 50 / 25…) are inspector controls derived from its schema. Removing columns moves their content into the last column kept; each choice is one undo step. Column widths render as `data-width` for the front.
- The inspector edits the same block the toolbar shows. For a block without settings, it offers the settings of the registered block around it.
- Block links are filtered by `safeUrl` (web, mail and relative URLs only) in both React rendering and Markdown export.
- Block actions (lot A of the parity matrix) are declared once in the block action registry: the rail, its "Options" menu, the keyboard shortcuts and the shortcuts help all read it. Every action checks its change against the content rules derived from the schema, so duplicating a fifth column or removing one of two columns is refused. New blocks get new ids; group, ungroup and one-to-one transforms keep the existing ones. The rail and the block path are one tab stop each (WAI-ARIA toolbar pattern). The menu and the shortcuts help are lazy chunks.

## Sources

- npm registry, read on 10 December 2026: [platejs](https://www.npmjs.com/package/platejs), [@puckeditor/core](https://www.npmjs.com/package/@puckeditor/core), [@blocknote/xl-multi-column](https://www.npmjs.com/package/@blocknote/xl-multi-column), [@tiptap/extension-drag-handle](https://www.npmjs.com/package/@tiptap/extension-drag-handle), [lexical](https://www.npmjs.com/package/lexical), [@yoopta/editor](https://www.npmjs.com/package/@yoopta/editor), [@editorjs/editorjs](https://www.npmjs.com/package/@editorjs/editorjs), [@wordpress/block-editor](https://www.npmjs.com/package/@wordpress/block-editor)
- [Plate plugins](https://platejs.org/docs/plugins) and [Plate static rendering](https://platejs.org/docs/static)
- [Plate v54.0.0-beta.9 release notes](https://newreleases.io/project/github/udecode/plate/release/v54.0.0-beta.9)
- [BlockNote pricing and XL license](https://www.blocknotejs.org/pricing)
- [Tiptap open source and Platform](https://tiptap.dev/open-source-to-platform)
- [Puck 0.21 release notes](https://puckeditor.com/blog/puck-021)
