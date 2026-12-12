# 0040. Inline block props, plain or rich, and editable regions

- Status: Proposed
- Date: 2026-12-11
- Target version: MVP
- Source: `docs/specs/Rendering.md`; editor parity review (PR #32, entry C3); ADR 0037; owner decision of 2026-12-11 (rich text in theme blocks from the start)

## Context

Theme blocks such as the demo hero are ProseMirror atoms (`x-rubrel.content: "none"`). The canvas shows a summary of the block in a dashed frame, and every text (headline, introduction, button label) is typed in the inspector. In the reference editor every visible text is typed in the canvas, where it looks like the published page. The parity review rates this gap as major (C3).

Three things are missing:

1. The schema does not say which props are text the reader sees, to be typed in place.
2. Some of that text needs formatting: bold or a link in a hero introduction. The owner wants rich text in theme blocks from the start. Nothing is in production yet, so the stored form can be chosen now, and no migration will be needed later.
3. The block's component has no way to mark where that text appears, without shipping editor code to the public site.

Constraints:

- The single-schema rule (AGENTS.md): the editor, the inspector, validation in Go, the API and MCP derive from the block schema.
- Entries are typed JSON, never stored HTML (ADR 0037).
- Property keywords are flat and hyphenated (`x-rubrel-widget`, `x-rubrel-markdown`). `x-rubrel` is the block-level object. The parser rejects unknown keywords.
- The editor chunk had a 150 kB brotli budget (about 138 kB at the ADR 0037 spike), and input latency is gated at p95 50 ms.

## Decision

### Schema

A prop typed in place carries `x-rubrel-inline`, with one of two values:

| Value | Prop type | Stored as | What the editor may type |
| --- | --- | --- | --- |
| `"text"` | `"type": "string"`, no `enum`, no `format` | A string | Plain text on one line, with no marks |
| `"rich"` | `"$ref": "urn:rubrel:schema:inline-rich"` | ProseMirror inline content (below) | Text with the marks bold, italic, code and link; no blocks, no line breaks |

```json
"headline": { "type": "string", "title": "Headline", "maxLength": 120, "x-rubrel-inline": "text" },
"intro": {
  "$ref": "urn:rubrel:schema:inline-rich",
  "title": "Introduction",
  "maxLength": 400,
  "x-rubrel-inline": "rich",
  "x-rubrel-markdown": "paragraph"
}
```

A prop with `x-rubrel-inline` is typed in the canvas, inside the block's rendering, and does not appear in the inspector. Links (`ctaUrl`), choices and numbers stay in the inspector.

### Stored form of rich text

A rich value is a JSON array of ProseMirror text nodes, the same shape as the text inside a paragraph of the document:

```json
[
  { "type": "text", "text": "Rubrel is " },
  { "type": "text", "text": "fast", "marks": [{ "type": "bold" }] },
  { "type": "text", "text": ", see " },
  { "type": "text", "text": "the docs", "marks": [{ "type": "link", "attrs": { "href": "/docs" } }] }
]
```

The core publishes `urn:rubrel:schema:inline-rich`, a JSON Schema for this array:

- only `text` nodes, each with a non-empty `text`;
- marks limited to `bold`, `italic`, `code` and `link`, each mark at most once per node;
- `link` has one attribute, `href`. Its pattern admits only web, mail and relative URLs, the `safeUrl` rules. No `target`, `rel` or other attribute is stored;
- `code` cannot be combined with another mark;
- no other key.

An empty value is `[]`. The editor normalises what it saves: adjacent nodes with the same marks are merged, and empty nodes are dropped. Equal content therefore has one stored form.

### Validation in Go

`core/validation` loads `urn:rubrel:schema:inline-rich` as a schema resource, so `$ref` resolves without network access. It also registers the `x-rubrel-inline` keyword as a custom keyword of santhosh-tekuri/jsonschema (ADR 0004). For a rich prop, the keyword checks:

- `maxLength` and `minLength` against the length of the plain text, counted in code points like JSON Schema does for strings. Standard JSON Schema ignores those keywords on arrays, so they do not conflict;
- `required`: the plain text must not be empty;
- `href` against the same URL rules as `safeUrl`, ported to Go and tested on the same cases as the TypeScript version.

For a `"text"` prop, it checks that the string holds no line break. The TypeScript block parser accepts the same keyword, values and `$ref`, and rejects any other.

### API, MCP and exports

- **API and MCP** read and write the stored JSON. The OpenAPI document and the MCP tool schemas include `inline-rich` by reference, so clients and agents get the exact shape. Agents write it as a draft, as for any other prop (ADR 0008).
- **Markdown** (ADR 0022): a rich prop is exported as inline Markdown (`**bold**`, `*italic*`, `` `code` ``, `[label](href)`), with Markdown's special characters escaped in the text. It uses the prop's `x-rubrel-markdown` role, as plain props do.
- **Plain text** (search vectors, summaries, meta descriptions, the inserter's labels): the concatenated `text` values, marks dropped.

The Go walker and the TypeScript serializer produce both forms, and are cross-tested on the same corpus.

### Rendering

`EditableText` (from the theme kit, below) renders a rich value as React elements:

- `strong`, `em` and `code`;
- links as `a` with the checked `href`, plus `rel="noopener"` when the link is external.

It never builds an HTML string and never uses `dangerouslySetInnerHTML`, so text is escaped by React and only the four marks can produce elements. The templ engine renders the same value with the inline walker it uses for paragraph text, and cross-rendering tests include rich props (ADR 0007).

### Editable regions

A small theme kit (`@rubrel/theme`, MIT) exports `EditableText`:

```tsx
export function Hero({ attrs }: BlockProps) {
  return (
    <section className="hero" data-tone={String(attrs.tone)}>
      <EditableText prop="headline" as="h2" />
      <EditableText prop="intro" as="p" />
    </section>
  );
}
```

- **On the server and on the public site**, `EditableText` reads the prop and its kind from the block context set by the renderer. It renders the element with the escaped text or the marked-up inline content. When the value is empty and the prop optional, it renders nothing.
- **In the editor**, the block's node view provides an editing context, and every change is a transaction on the outer document's node props. Undo, redo, collaboration and AI provenance (ADR 0024) therefore see an ordinary edit.
  - A `"text"` prop becomes a plain-text editable region.
  - A `"rich"` prop becomes a small nested ProseMirror view, with a schema limited to text and the four marks. It uses the same mark commands, shortcuts (`Mod-b`, `Mod-i`, `Mod-e`, `Mod-k`) and selection toolbar as the main editor. The nested view keeps no history of its own.
  - Both are named textboxes (the prop's `title`), with a placeholder. Enter moves to the next inline prop, then out of the block.
- **Code split.** The editing code lives in the lazy editor chunk. The theme kit holds only the context, the static rendering and the types, so no editor code reaches the public site.

### Checks

- At registration, a block whose schema has inline props must have a component.
- A test renders each block in a probing context and fails if an inline prop has no region, or has two.
- If the component is missing or throws in the editor, the block falls back to the summary, and its inline props are edited in the inspector: a single-line field for `"text"`, a small rich field for `"rich"`.

## Consequences

- The hero's headline, introduction and button label are typed in place, the introduction with bold, italic, code and links. The button link, tone and width stay in the inspector.
- Rich text in theme blocks exists from the first version, so there is no later migration from strings to rich values.
- A block is still "props validated by its JSON Schema": text does not become child nodes, and the API shape of a block is its schema.
- One inline format serves the whole product: paragraph text in the document and rich props share the node shape, the marks, the Markdown serializer and the templ walker.
- Plain `"text"` props stay strings, simple for API clients. A rich prop is an array, which clients render with the TypeScript SDK's helper or their own walker over four marks.
- A theme block needs a React component to be edited in place. For a templ theme, that component is also its React rendering, kept equal to templ by the cross-rendering tests.
- The cost is measured: the kit counts against the public bundle (budget 1 kB brotli), and the nested view counts against the editor chunk. The latency gate runs with inline regions in the 200-block page.

## Alternatives considered

| Option | For | Against |
| --- | --- | --- |
| **`x-rubrel-inline: "text" \| "rich"` on the prop, rich stored as ProseMirror inline JSON** (chosen) | Explicit; same inline format as the document; validated by JSON Schema; no stored HTML | Rich props are arrays, not strings, for API clients |
| Rich text as an HTML string, sanitized on save and on output | A string for clients | Stored HTML, contrary to ADR 0037; sanitizers in two languages that must agree; Markdown export would parse HTML |
| Rich text as a Markdown string | Readable, a string for clients | Parsed on every render in Go and TypeScript, by two parsers that must agree on edge cases; escaping is error-prone; the allowed subset is hard to enforce in a schema |
| Our own span format (`[{ "text": "…", "bold": true }]`) | Slightly simpler JSON | A second inline format next to the document's, with its own serializer, walker and editor mapping |
| Text as child nodes of the block (one slot node per text, like the button's `content: "text"` on the editor branches) | Cross-block selection and native editing inside the main editor | A block becomes props plus named child nodes. Validation in Go then needs ProseMirror content rules, the API shape differs from the schema, and several slots per block need generated node types |
| Boolean `x-rubrel-inline: true`, plain text only | Simplest | Rich text is wanted now; adding it later would change the stored type of existing props |
| `x-rubrel.inline: ["headline", …]` in the block-level object (as the parity review sketched it) | Groups block behaviour in one place | Repeats prop names away from the props; breaks the per-prop keyword convention |
| Infer inline props from `x-rubrel-markdown` roles, or from the component | No new keyword | Couples Markdown export to editing; or makes the inspector render the component to know its own form |
| Edit inline props in an overlay form drawn over the preview | No component changes | Text is typed in a box, not in the page |
