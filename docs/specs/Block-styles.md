# Block styles, block supports and responsive settings

Status: plan; decisions recorded in section 11. It implements proposed [ADR 0042](../adr/0042-block-styles-presets-custom-values-responsive.md) (style model) and [ADR 0043](../adr/0043-theme-style-configuration-and-breakpoints.md) (theme style file and breakpoints). It builds on ADR 0037 (one block editor) and on the rendering plan of PR #33 (`Rendering.md`, proposed ADRs 0038 to 0041). It covers F-EDIT-02 (theme blocks locked to the brand guidelines) and F-EDIT-06 (preview at screen sizes).

Gutenberg is the reference for ergonomics only. This document describes positions and behaviour in our own words, and nothing is copied from its code, styles, icons or text (ADR 0010).

## 1. Block supports

A block schema lists the style features it takes in `x-rubrel.supports`. The theme's `styles.json` can turn a feature off for a block, never on. An unknown key fails registration, as every `x-rubrel` keyword does (`core/blocks/schemas/README.md`).

```json
"x-rubrel": {
  "name": "group",
  "supports": {
    "spacing": { "padding": true, "margin": ["top", "bottom"], "blockGap": true },
    "dimensions": { "minHeight": true },
    "color": { "text": true, "background": true, "link": true },
    "border": true,
    "shadow": true,
    "align": ["wide", "full"],
    "anchor": true
  }
}
```

| Feature | Keys | Values | Responsive |
| --- | --- | --- | --- |
| `spacing` | `padding`, `margin` (per side or all sides), `blockGap` | Spacing scale; margins may also use negative steps if the theme declares them | Yes |
| `dimensions` | `minHeight`, `width` (leaf blocks: button, image later) | `minHeight`: spacing scale; `width`: 25, 50, 75 or 100 % | Yes |
| `typography` | `fontSize`, `lineHeight`, `fontFamily`, `letterCase` | Theme presets; `letterCase` is `none`, `upper`, `lower` or `capitalize` | `fontSize` only |
| `textAlign` | Existing `textAlign` attribute | `left`, `center`, `right`; rendered as `data-align` (unchanged) | No |
| `color` | `text`, `background`, `link` | Palette entries | No |
| `border` | `width`, `style`, `color`, `radius` | Border widths, `solid` / `dashed` / `dotted`, palette, radius scale | No |
| `shadow` | One value | Shadow presets | No |
| `align` | Block width | `content` (default), `wide`, `full`, from the theme's layout widths | No |
| `anchor` | HTML `id` | `^[a-z][a-z0-9-]{0,59}$`, unique in the entry | No |
| `className` | Additional CSS classes | Up to 4 tokens, `^[a-z][a-z0-9_-]{0,39}$`, never starting with `rubrel-` | No |

`className` is on by default for every block, and a block can set it to `false`. Every other feature is off unless declared. Which features are responsive is decided by the theme (section 3), within the "Responsive" column.

Core blocks:

| Block | spacing | dimensions | typography | color | border, shadow | align | anchor |
| --- | --- | --- | --- | --- | --- | --- | --- |
| paragraph | padding, margin top and bottom | — | size, line height, case | text, background, link | — | — | — |
| heading (every level) | padding, margin top and bottom | — | size, line height, family, case | text, background, link | — | — | yes |
| list, quote | margin, padding | — | size, line height | text, background, link | border | — | — |
| code | margin, padding | — | size | text, background | border | — | — |
| section | padding, margin top and bottom, gap | min height | — | text, background, link | border, shadow | wide, full | yes |
| group | padding, margin, gap | min height | size | text, background, link | border, shadow | wide, full | yes |
| columns | padding, margin, gap | min height | — | text, background | — | wide, full | yes |
| column | padding | — | — | text, background | border | — | — |
| buttons | margin, gap | — | — | — | — | — | — |
| button | padding | width | size, case | text, background | border, shadow | — | — |
| table, details | margin, padding | — | size | text, background | border | wide | yes |
| separator, spacer | margin top and bottom | — | — | `separator`: text | — | wide, full | — |

Paragraphs, headings, lists and quotes are the editor's own nodes, with no block schema. They declare their supports in `core/blocks/schemas/native/`, which Go and the editor both read. A split with Enter keeps the styles on both halves (never the anchor); a heading's Enter at its end starts a bare paragraph. A list or a quote split in two keeps its look on both halves; without `styles.manage`, the new half drops the custom values and classes. A transform between paragraph, heading, list and quote keeps what the target supports; a block style belongs to its block type and is dropped.

The demo theme's block styles for lists (Framed, Tinted) and quotes (Large, Tinted) are written with token values only, so the canvas, the published page and the thumbnails of the Styles section draw them the same way.

The ad hoc style props move to the new model. They are not in production, so no data migration is needed:

| Today | After |
| --- | --- |
| `group.padding` (none, small, large), `columns.gap` | `spacing.padding`, `spacing.blockGap` |
| `section.background` | `color.background` |
| `section.width` (content, wide, full) | `align` |
| `section.anchor` | `anchor` support, extended to other containers and headings |
| `button.variant`, demo `hero.tone` | Block styles (section 2), same stored key `variant` for the button |
| `spacer.height` | Stays a prop; its enum comes from the spacing scale through `"x-rubrel-token": "spacing"` |

The new prop keyword `x-rubrel-token` lets any prop take its enum from a theme scale (`spacing`, `color`, `fontSize`…). The scale has one source: `styles.json`.

## 2. Block styles (variants)

A theme offers named styles per block in `styles.json` (section 3). Each has a name, a title, optional style values, and optional rules in the theme's CSS under the class `rubrel-style-<name>`. One style is active per block, stored in `variant`. The default style is the one marked `"default": true`; without a mark, the block has no style class.

- **Styles section**: at the top of the Styles tab, a grid of thumbnails. Each thumbnail renders the selected block with that style, using the theme component and the scoped canvas CSS (ADR 0041). The thumbnails are lazy and reuse the pattern preview renderer.
- The style values of a variant are defaults. The block's own values override them, and "Reset" goes back to the variant.
- A variant that the theme removes is reported like a missing token (ADR 0043) and renders as the default.
- **Variations** in Gutenberg's other sense (insertable presets of one block type) are covered by patterns.

## 3. Theme style file: `styles.json`

One file per theme, referenced from the manifest of ADR 0038 (`"styles": "styles.json"`). Its JSON Schema, `urn:rubrel:schema:theme-styles`, ships in `core/styles/` with the core style value schema; `go run ./tools/stylesgen -theme <dir>` checks a theme and writes its stylesheet.

```json
{
  "$schema": "urn:rubrel:schema:theme-styles",
  "version": 1,
  "breakpoints": [
    { "name": "md", "title": "Tablet", "minWidth": "48rem" },
    { "name": "lg", "title": "Desktop", "minWidth": "64rem" }
  ],
  "layout": { "content": "42rem", "wide": "72rem" },
  "tokens": {
    "spacing": { "space-2": "0.5rem", "space-4": "1rem", "space-6": "1.5rem", "space-8": "2rem", "space-9": "3rem" },
    "fontSize": { "sm": "0.875rem", "md": "1rem", "lg": "clamp(1.25rem, 1rem + 1vw, 1.5rem)", "xl": "2rem" },
    "lineHeight": { "tight": "1.2", "normal": "1.5" },
    "fontFamily": { "display": "\"Bodoni Moda\", serif", "text": "\"Schibsted Grotesk\", sans-serif" },
    "color": {
      "paper": { "value": "#fbf8f1", "title": "Paper" },
      "ink": { "value": "#1c1a17", "title": "Ink" },
      "cinnabar": { "value": "#b8361a", "title": "Cinnabar" }
    },
    "radius": { "sm": "2px", "md": "6px" },
    "borderWidth": { "thin": "1px", "thick": "3px" },
    "shadow": { "sm": "0 1px 2px #1c1a1726" }
  },
  "custom": { "spacing": false, "dimensions": true, "color": false, "maxLength": "120rem" },
  "responsive": ["spacing", "dimensions", "typography.fontSize"],
  "panels": { "spacing": ["padding"], "color": ["text", "background"] },
  "blocks": {
    "button": {
      "supports": { "shadow": false },
      "styles": [
        { "name": "fill", "title": "Fill", "default": true },
        { "name": "outline", "title": "Outline", "style": { "border": { "width": "thin", "color": "ink" } } }
      ]
    },
    "section": { "style": { "spacing": { "padding": { "top": { "base": "space-6", "lg": "space-9" } } } } }
  },
  "renamed": { "breakpoints": {}, "tokens": {} }
}
```

Top-level keys of the schema (`additionalProperties: false` at every level):

| Key | Type | Required | Constraints |
| --- | --- | --- | --- |
| `version` | integer | yes | `1` |
| `breakpoints` | array of `{name, title, minWidth}` | no (default `md`, `lg`) | At most 4; slug names, not reserved; increasing `px`, `rem` or `em` widths |
| `layout` | `{content, wide}` | yes | Lengths |
| `tokens` | object of scales: `spacing`, `fontSize`, `lineHeight`, `fontFamily`, `color`, `radius`, `borderWidth`, `shadow` | `spacing` and `color` | Slug token names, at most 24 per scale; values match the scale's grammar |
| `custom` | object of booleans per feature, `maxLength` | no | All `false` by default |
| `responsive` | array of feature paths | no | Only features marked responsive in section 1 |
| `panels` | object: feature to the controls shown by default | no | Known controls only |
| `blocks` | object: block name to `{supports, style, styles}` | no | Registered blocks; `supports` may only narrow; one `default` style at most |
| `renamed` | `{breakpoints, tokens}`: old name to new name | no | Targets exist; no chains |

- `tokens` are the presets. Each is a name and a CSS value written by the theme author. Theme code is trusted (ADR 0041), but values are still checked against a value grammar (lengths, `clamp`, `min`, `max` and `calc` of lengths, hex colours, font stacks, shadows), so a typo fails at startup instead of breaking the CSS.
- `custom` enables custom values per feature. All are `false` by default. `maxLength` caps custom lengths.
- `responsive` lists the features whose values may differ per breakpoint, within the limits of section 1.
- `panels` lists the controls shown by default in each panel. The others are offered in the panel's options menu (section 8).
- `blocks.<name>` narrows supports, sets the block's default style values (rendered as the theme's base rules for that block, not stored in content), and declares block styles.
- Versioning: `version` is the file format version, migrated by the core. The theme's own version, in the manifest, versions its content.
- Validation: Go compiles the schema, then checks cross-references (tokens used by block defaults and styles, increasing breakpoints, unique names, renames that point to existing names). An invalid file stops startup.
- Readers:
  - Go generates `styles.<hash>.css` with the token custom properties, the preset classes per breakpoint and the block style rules. It also serves the file resolved at `GET /api/v1/theme/styles` and offers the token names as enums to the inspector, OpenAPI and MCP descriptions. Request validation uses the shape schema and the membership check of section 4 instead, so content saved under an earlier theme stays saveable.
  - The editor imports the file at build time.
  - React and templ never read it: they receive classes in the view.

## 4. Stored shape and responsive values

Four attributes on every block node, generated from its supports: `style`, `variant`, `className` and `anchor`. Text alignment keeps `textAlign`.

```json
{
  "type": "group",
  "attrs": {
    "id": "b7",
    "variant": "card",
    "className": "promo",
    "anchor": "offer",
    "style": {
      "spacing": { "padding": { "top": { "base": "space-4", "md": "space-8" }, "bottom": "space-4" }, "blockGap": "space-6" },
      "color": { "background": "paper", "text": "ink" },
      "dimensions": { "minHeight": "24rem" }
    }
  }
}
```

- **Value grammar.** Each form is told apart by its first character:
  - a token name: `^[a-z][a-z0-9-]*$`;
  - a custom length: a number and a unit from `px`, `rem`, `em`, `%`, `vh`, `vw`, `svh` and `ch`, such as `24rem` or `-1rem` for margins;
  - a custom colour: `#rgb`, `#rrggbb` or `#rrggbbaa`.
  No CSS function, keyword or space is ever accepted in content.
- **Responsive.** An object keyed by breakpoint names, with `base` for no minimum width. A plain value is short for `{"base": value}`. The value at a width is the nearest key at or below it (mobile first). A missing `base` means "theme default below the first key".
- **Unset is absent.** Reset deletes the key; nothing ever stores a default value.
- **Precedence.** A block's value for a key replaces the whole value of the theme default or the variant for that key, breakpoints included. With a section default of `{"base": "space-6", "lg": "space-9"}` and a block value of `"space-4"`, the block has `space-4` at every width. In CSS, cascade layers enforce this order (section 5).
- **Attributes are explicit.** `style`, `className` and `anchor` have their own parse and render functions. Pasted HTML never brings its `style` or `class` in. Duplicate, paste and pattern insertion clear `anchor` on the copies.
- **Validation.** Shape is checked by the core schema `urn:rubrel:schema:block-style` (theme-independent, resolved locally). Membership is checked by a Go content rule on write, only for values the request changes:
  - the token exists;
  - the breakpoint exists and the feature is responsive;
  - the block supports the feature;
  - custom values are allowed by the theme and by the user's permission;
  - the anchor is unique in the entry.
- **When breakpoints or tokens change.** Renames declared in `renamed` are applied when content is read and when it is saved again. Unknown names stay in storage, are ignored when rendering, and are shown in the inspector as "Set for a size this theme no longer has" with a remove action. The site health page counts the entries affected.

### Editing per breakpoint

Gutenberg has no per-breakpoint block settings: it offers fluid type sizes and a "stack on mobile" toggle for columns. We keep fluid sizes (tokens may use `clamp`) and add:

- **A breakpoint switcher at the top of the Styles tab.** It is a segmented control with "All sizes" (`base`) and one entry per breakpoint, titled from `styles.json` ("Tablet, 768 px and up"). It is shown only when the block has a responsive feature.
- **Edits write to the selected breakpoint.** A control shows the value it inherits, greyed, with its origin ("from All sizes"). It also shows a small marker for each breakpoint where it has its own value. Resetting a control at a breakpoint removes only that breakpoint's key.
- **The canvas follows the switcher.** It narrows to the breakpoint's minimum width (and back to full width for "All sizes"). It shows block styles resolved for that breakpoint as flat rules, with no media query, because media queries in the admin document respond to the admin window (ADR 0041). The resolver gives the canvas base-form classes for the values in force at the active breakpoint, and the editor's copy of the generated stylesheet leaves out the breakpoint media blocks. The theme's own media queries do not react in the canvas.
- **The device preview of #33 is the faithful check.** With configurable breakpoints, it offers one width per breakpoint instead of a fixed three, and the switcher and the preview select the same breakpoint. Each width is the usual device width (390, 820 or 1280 px) that falls in the breakpoint's range, or else the start of the range.

## 5. Output

Nothing renders as a `style` attribute: a nonce CSP blocks them (ADR 0042).

| Value | HTML | CSS |
| --- | --- | --- |
| Token, `base` | `class="rubrel-padding-top-space-4"` | `styles.<hash>.css`: `.rubrel-padding-top-space-4{padding-block-start:var(--rubrel-spacing-space-4)}` |
| Token, breakpoint | `rubrel-md-padding-top-space-8` | Same file, inside `@media (min-width:48rem)` |
| Block style | `rubrel-style-outline` | Theme CSS and generated variant rules |
| Alignment | `rubrel-align-wide` | Generated from `layout` |
| Custom value | `rubrel-c-<hash>` | One `<style nonce>` in the page head, one rule per distinct hash |
| Anchor | `id="offer"` | — |
| Classes | appended as given | Theme CSS |

- **Cascade layers.** From lowest to highest: the theme's own CSS, then `rubrel.defaults` (block defaults from `styles.json`), `rubrel.variants`, `rubrel.presets`, `rubrel.custom`. Inside each layer, breakpoint rules come in ascending order, so the nearest breakpoint at or below the width wins. Rules for additional classes belong to the theme, which places them where it wants.
- **Logical properties.** The inspector says top, right, bottom and left. The CSS uses `padding-block-start`, `padding-inline-end` and so on, so right-to-left locales mirror.
- **Preset stylesheet.** It is generated from `styles.json` for every token, feature and breakpoint the theme allows, so its size is bounded by the configuration (a few kB brotli for the example above). It is measured, and a size budget is set in the theme kit.
- **Custom values.** Go parses each value into a number and a unit, or into a colour. It builds the declaration from the parsed parts, hashes the declarations and the breakpoint (FNV-1a, the same in Go and TypeScript) and emits each rule once per page. A stored string never reaches the CSS. Class names and anchors are checked against their patterns again at render; a bad one is dropped (the write guard already refuses them, so a drop at render only happens for content stored before the theme changed; it is not logged, to keep a hostile page from filling the log).
- **Who computes it.** The view builder (ADR 0038) resolves each block into `classes` and `id`, and collects the custom rules into `Page.Head.Styles`. Go adds the nonce when it assembles the page. React and templ print what they receive, so the cross-rendering test sees identical class lists. The Go resolver (`core/styles/resolve.go`) computes what both engines print; its TypeScript twin serves only the canvas. Both are tested on `testdata/styles/` (stored style, theme file, expected classes and CSS).
- **Caching.** The generated stylesheet URL carries a content hash and is immutable. The theme version is in the page cache key (ADR 0038), so a new `styles.json` never serves stale pages. Per-page custom rules live in the page, so they are covered by the entry's tags (ADR 0012).
- **Headless.** The entry API returns the stored attributes as they are. With an opt-in query parameter (`resolve=styles`, added to the ADR 0011 grammar, decision 9), the entry also gets a `resolved` object beside `data`: `blocks` lists each styled block in document order as `{ "path": "/body/content/0", "block": "group", "block_id": "…", "classes": [...], "html_id": "…", "values": { "padding-block-start": { "base": "1rem", "md": "2rem" } } }`, with the page `css` (custom rules, each once) and the `stylesheet` URL. The stored data is never altered. Without a theme, `resolve=styles` is a 404. `GET /api/v1/theme/styles` (permission `schema.read`) returns the breakpoints, the layout, the tokens of each scale, the responsive features, which features take custom values, and the stylesheet URL. A headless front end can therefore reuse Rubrel's CSS or map the values into its own.
- **Markdown and plain text.** Styles are dropped.

## 6. Permissions and agents

- **Presets, block styles, alignment and anchors.** Anyone who may update the entry.
- **Custom values and CSS classes.** These need the new permission `styles.manage` (an amendment to ADR 0013, sensitive zone). Proposed defaults: technical administrator and site administrator. Not the managing editor, the editor or the AI agent.
  - The check runs on write, comparing old and new values. A user without the permission can still edit a block that carries custom values, and can reset them, but cannot add or change them.
  - In the inspector, custom inputs are hidden for that user. A value set by someone else shows read-only, with a reset button.
- **Theme first.** When `styles.json` turns custom values off for a feature, nobody can set them, whatever their permission.
- **Agents (ADR 0016).** Agents may apply presets and block styles, through the same entry capabilities, as drafts. The MCP tool schemas list the presets as enums, so an agent cannot invent a value. Agent roles never get `styles.manage`. A style change made by AI is logged with its run. It does not mark the block's text as AI generated (ADR 0024 concerns content).

## 7. Copy and paste styles, reset, indicators

- **Copy styles** and **Paste styles** are actions in the block action registry: options menu and shortcuts, one undo step.
  - Copy takes `style`, `variant` and `className`. It never takes `anchor`, which must stay unique.
  - The copied styles go to the clipboard as JSON with a type marker, and an in-memory copy serves when the clipboard is not readable.
  - Paste keeps only what the target supports and allows, and says what it skipped ("Shadow not available for Paragraph").
  - Paste works on a multi-selection, block by block.
- **Reset.**
  - Each control has a reset button, and each panel resets all its controls from its options menu.
  - "Reset styles" in the block's options menu clears `style` and `variant` (not the classes or the anchor).
- **Indicators.**
  - The list view shows a small mark on blocks that carry styles or classes. It is announced as "Styled" to screen readers.
  - The Styles tab label shows a dot when the block has a value at the current breakpoint.
  - The block toolbar does not change.

## 8. Inspector layout

The inspector keeps its place and its block header (title, description). For a block with supports, two tabs follow:

1. **Settings.** Layout and table controls, then the schema form. Only for a block with settings of its own.
2. **Styles.** From top to bottom:
   - the breakpoint switcher (sticky);
   - Styles (variants);
   - Colour, with a contrast warning when text and background fall under 4.5:1;
   - Typography;
   - Dimensions (padding, margin, gap, minimum height, width);
   - Border and radius;
   - Shadow.

The tabs appear only when there is a choice to make (ADR 0048). A block with no settings of its own (a paragraph, a heading, a list, a group, a section) shows the style panels directly; a block with no styles shows its settings directly. In every case the sidebar ends, whatever the tab, with the button to the parent block and then a collapsed **Advanced** section with the HTML anchor and the additional CSS classes, each with its rule shown as help text.

Each panel is a titled group with an options button ("⋮") in its header. The menu lists the panel's optional controls as checkable items, and ends with "Reset all". The controls listed in `panels` are always shown. The others appear when checked, or when the block already has a value for them. Spacing controls offer linked or per-side editing, and the scale's steps as joined buttons (a slider past seven steps), with the chosen step's name and value (ADR 0048). The "Custom" input appears only when allowed. All controls are shadcn/ui components (ToggleGroup, DropdownMenu, Slider, Popover) or small controls of the same patterns (ADR 0048), keyboard operable, with labels.

## 9. Bundle

- **The inspector becomes lazy** (milestone 1). Spike on a copy of this branch, Vite build with the inspector moved behind `React.lazy`: the editor chunk goes from 149.71 to 147.9 kB brotli, and the new `Inspector` chunk is about 2.9 kB. New size-limit entry: `Inspector-*.js`, 4 kB.
- **The style panels are a second lazy chunk**, `StylesPanel-*.js`, loaded the first time the Styles tab opens and prefetched when the browser is idle after the inspector opens. Budget to set from the first measurement, around 8 kB.
- **What stays in the editor chunk.** The generated node attributes, which come from the existing schema-to-node code, and the canvas style applier. The applier is a small CSSOM writer (`CSSStyleSheet.insertRule`, allowed by the admin CSP) driven by the resolver. The resolver and the theme's style configuration load with the theme setup chunk (`DemoEditor-*.js` today), whose budget grows accordingly.
- **Preset CSS** ships in the theme's stylesheet, not in the admin bundle.
- **Headroom.** The in-place editing of PR #33 needs room in the same chunk. Making the inspector lazy serves both plans.

## 10. Milestones

One pull request each, in order. Each cites ADR 0042 or 0043 and adds its corpus cases.

| # | Pull request | What becomes visible |
| --- | --- | --- |
| 1 | Lazy inspector, Settings and Styles tab shell, size-limit entries | Nothing changes for editors; the editor chunk has about 2 kB of headroom |
| 2 | `styles.json`: schema, Go validation at theme registration, generated stylesheet, demo theme file; `x-rubrel.supports` and `x-rubrel-token` in the TypeScript parser and the Go schema check; core `block-style` schema | The demo site gets token custom properties; registration errors name the bad key |
| 3 | Style attributes, TypeScript resolver, classes in `server.tsx`, Dimensions panel with presets; `group.padding`, `columns.gap` and `section.width` moved to supports | Padding, margin, gap and width in the Styles tab, in every core container |
| 4 | Responsive values: breakpoint switcher, inherited values, canvas narrowed and resolved per breakpoint, media rules in the stylesheet, renames | Padding set per screen size, visible as the switcher changes |
| 5 | Colour and typography panels, contrast warning; `section.background` moved | Text, background, link colour, font size, line height and case from the palette and scales |
| 6 | Border, radius and shadow panels | Borders, rounded corners and shadows from presets |
| 7 | Block styles: `blocks.<name>.styles`, Styles section with thumbnails; `button.variant` and `hero.tone` moved | A "Styles" grid with previews on the button and the hero |
| 8 | Advanced section: anchor and additional classes, validation and uniqueness in Go | Anchor and CSS classes on any block |
| 9 | Custom values: `styles.manage` (sensitive zone review), custom inputs, value grammar in Go and TypeScript, page `<style nonce>` rules, fuzz tests | Administrators can type `24rem` or `#0a5c7a` where the theme allows it |
| 10 | Copy, paste and reset styles; list view mark | Styles copied from one block to others in two clicks |
| 11 | Go resolver in the view builder (`core/styles/resolve.go`, `core/render/styles.go`), styled cases in the cross-rendering corpus, `?resolve=styles` and `/api/v1/theme/styles`. Done in the integration of the two stacks, with the theme loaded at server startup | Same classes from React and templ; headless clients receive resolved styles |

## 11. Decisions

Decided on 2026-12-11 (the owner approved every recommendation of the first version of this plan):

1. **`styles.json` is a separate file**, referenced from the `theme.json` manifest (ADR 0043).
2. **Default breakpoints** are `md` 48rem and `lg` 64rem besides `base`, at most four. The device preview offers one width per breakpoint.
3. **Custom values and CSS classes need `styles.manage`**, granted by default to the technical administrator and site administrator roles only. Custom values are off by default in every theme.
4. **No admin overrides of breakpoints or tokens in v1**, because production is immutable. Later, a site setting merged over `styles.json`.
5. **Hiding a block per breakpoint comes later**, as a `visibility` support, after an accessibility review.
6. **Logical CSS properties**, with top, right, bottom and left as the words in the inspector.
7. **Styling several selected blocks at once comes later.** Paste styles covers the common case from milestone 10.
8. **Our own token format.** A DTCG importer for scales may come later.
9. **`resolve=styles`** joins the ADR 0011 query grammar for resolved styles in the entry API; `include` stays for relations.
10. **Size budgets.** New size-limit entries for the lazy `Inspector` and `StylesPanel` chunks and a larger theme setup budget are approved, each set close to its measured size. The 150 kB editor budget does not change.
