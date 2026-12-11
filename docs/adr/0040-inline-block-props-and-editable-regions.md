# 0040. Inline block props and editable regions

- Status: Proposed
- Date: 2026-12-11
- Target version: MVP
- Source: `docs/specs/Rendering.md`; editor parity review (PR #32, entry C3); ADR 0037

## Context

Theme blocks such as the demo hero are ProseMirror atoms (`x-rubrel.content: "none"`). The canvas shows a summary of the block in a dashed frame, and every text (headline, introduction, button label) is typed in the inspector. In the reference editor every visible text is typed in the canvas, where it looks like the published page. The parity review rates this gap as major (C3).

Two things are missing:

1. The schema does not say which props are text the reader sees, to be typed in place.
2. The block's component has no way to mark where that text appears, without shipping editor code to the public site.

Constraints:

- The single-schema rule (AGENTS.md): the editor, the inspector and validation derive from the block schema.
- Property keywords are flat and hyphenated (`x-rubrel-widget`, `x-rubrel-markdown`). `x-rubrel` is the block-level object. The parser rejects unknown keywords.
- Entries are typed JSON, read by the API, MCP and the Markdown export. A change of storage shape is a data migration.
- The editor chunk weighs about 138 kB brotli against a 150 kB budget, and input latency is gated at p95 50 ms.

## Decision

**Schema.** A string prop may carry `"x-rubrel-inline": true`. It is then typed in the canvas, in the block's rendering, and no longer appears in the inspector. The keyword is allowed only on `type: "string"` props without `enum` or `format`. Links and choices stay in the inspector. Inline text is plain: no marks, no line breaks, Enter moves to the next inline prop of the block, then out of it. `maxLength`, `minLength` and `required` apply while typing, from the same schema.

```json
"headline": { "type": "string", "title": "Headline", "maxLength": 120, "x-rubrel-inline": true }
```

**Editable regions.** A small theme kit (`@rubrel/theme`, MIT, a few hundred bytes) exports `EditableText`:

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

- On the server and on the public site, `EditableText` reads the prop from the block context set by the renderer. It renders the element with the escaped text, or nothing when the value is empty and the prop is optional.
- The editor wraps the block's node view in an editing context. Through it, `EditableText` renders the same element as a plain-text editable region (a textbox named after the prop's `title`, with its placeholder). Each change is a ProseMirror transaction on the node's props, so undo, redo, collaboration and AI provenance work as for any other edit.
- The editing implementation lives in the lazy editor chunk. The theme kit contains only the context, the static rendering and the types, so no editor code reaches the public site.

**Checks.**

- At registration, a block whose schema has inline props must have a component.
- A test renders each block in a probing context and fails if an inline prop has no region, or has two.
- If the component is missing or throws in the editor, the block falls back to today's summary and the inline props return to the inspector.

## Consequences

- Stored data does not change: an inline prop is still a string attribute. The API, MCP, validation and the Markdown export are untouched, so there is no migration.
- The hero's headline, introduction and button label are typed in place. The button link, tone and width stay in the inspector.
- A theme block now needs a React component to be editable in place. For a templ theme, that component is also the block's React rendering, kept equal to the templ one by the cross-rendering tests (ADR 0007).
- Rich text inside a theme block (bold in the hero introduction) is not covered. It would need the text as ProseMirror content (see the alternatives), and gets its own decision if editors ask.
- The cost is measured: the kit counts against the public bundle (budget 1 kB), the editing side against the editor chunk, and the latency gate runs with inline regions in the 200-block page.

## Alternatives considered

| Option | For | Against |
| --- | --- | --- |
| **`x-rubrel-inline` on the prop** (chosen) | Explicit, one keyword, no storage change, follows the flat hyphenated convention | One more keyword to learn |
| `x-rubrel.inline: ["headline", …]` in the block-level object (as the parity review sketched it) | Groups block behaviour in one place | Repeats prop names away from the props, so renaming a prop can leave a dangling entry; breaks the convention that per-prop keywords live on the prop |
| Infer inline props from `x-rubrel-markdown` roles (heading, paragraph, linkLabel) | No new keyword | Couples two concerns: a prop can be exported to Markdown and still be edited in the inspector (an SEO summary), and `linkUrl` is a role but must not be typed as visible text |
| Infer inline props from the component (every prop rendered through `EditableText`) | No schema change | The inspector would need to render the component to know its own form; the schema would stop being the single description of the editing form |
| Text as ProseMirror content: one child node per text slot, like the button's `content: "text"` on the editor branches | Native selection, IME, marks and collaboration on text | Changes the stored shape of every theme block (props become children), and with it the API, validation, Markdown roles and a migration; one content expression per block makes several slots awkward. Kept for rich-text slots later |
| Edit inline props in an overlay form drawn over the preview | No component changes | Text is typed in a box, not in the page; this is the inspector moved, not in-place editing |
