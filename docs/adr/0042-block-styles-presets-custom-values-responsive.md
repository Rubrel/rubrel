# 0042. Block styles: supports, theme presets, guarded custom values, responsive values

- Status: Proposed
- Date: 2026-12-11
- Target version: MVP (presets, block styles, responsive spacing) / v1.0 (custom values, copy and paste)
- Source: owner request of 2026-12-11 ("plan the style settings Gutenberg adds to blocks, responsive from the start"); `docs/specs/Block-styles.md`
- Supersedes: the stance of the parity review (PR #32, entries C29 to C33) that colour, typography, spacing and border panels are "replaced by theme tokens and the schema form", and the "Theme tokens only (ADR 0030)" note of the parity matrix. ADR 0030 itself is unchanged: it covers the admin brand, not site themes.
- Amends: ADR 0013 (one new permission, `styles.manage`), on Olivier's approval (sensitive zone)

## Context

Editors coming from WordPress expect to set a block's spacing, colours, type size, border and shadow, give it a CSS class or an anchor, and pick a named look ("Outline", "Rounded"). Rubrel had chosen to offer none of this: each block exposed a few ad hoc enum props (`group.padding`, `columns.gap`, `section.background`, `button.variant`, `hero.tone`) and the theme decided the rest. The owner now wants the panels, and wants values that differ per screen size, which Gutenberg does not do natively.

Constraints that shape the answer:

- **CSP with nonces** (Technical.md, security). Nonces cover `<style>` elements, not `style=""` attributes. Inline styles, including inline custom properties, would need `'unsafe-inline'` for `style-src-attr`. `data-align` was chosen for the same reason.
- **Single schema** (AGENTS.md, ADR 0004). Allowed values must come from one place, so the inspector, Go validation, the API and the MCP tools agree.
- **Two engines, identical HTML** (ADR 0007, proposed ADR 0038). The #33 normalizer sorts class tokens but does not normalize CSS text.
- **Brand-locked theme blocks** (`Vision-and-functional.md`, Editing row). A theme must be able to keep editors inside its design.
- **Editor bundle.** The editor chunk is at 149.7 of 150 kB brotli.

## Decision

1. **Block supports.** A block schema declares which style features it takes in `x-rubrel.supports`: spacing, dimensions, typography, colour, border, shadow, alignment, text alignment, anchor, CSS classes. The theme's style configuration (ADR 0043) can narrow them per block, never widen them.
2. **Separate storage.** Style values never mix with a block's own props. Every block node carries four attributes, generated from its supports: `style` (an object grouped by feature), `variant` (the name of a block style), `className` and `anchor`. Text alignment keeps its existing `textAlign` attribute and its `data-align` output. These attributes have explicit parse and render functions: styles and classes from pasted HTML are dropped, never read into them.
3. **Presets first.** A style value is a token name from the theme's scales (`space-4`, `ink`, `lg`). Custom values are an escape hatch: off unless the theme enables them per feature, and limited to users with the `styles.manage` permission.
4. **Custom values are typed, never raw CSS.** A custom value is a length (a number and a unit from an allowlist) or a hex colour, matched by a strict grammar. The CSS is built from the parsed value, never by copying the stored string. Class names and anchors are checked token by token.
5. **Responsive values.** Where the theme allows it, a value can be an object keyed by breakpoint name, mobile first: `{"base": "space-4", "md": "space-8"}`. A plain value means `base` only.
6. **Output through classes, in a fixed precedence.**
   - Presets render as classes generated from the theme configuration (`rubrel-padding-top-space-4`, `rubrel-md-padding-top-space-8`). Their rules live in a theme stylesheet with a content hash, cached across pages.
   - Custom values render as one hashed class per declaration set (`rubrel-c-k3v9x2`). Their rules go into a single `<style nonce>` in the page head, deduplicated.
   - Nothing renders as a `style` attribute.
   - Generated rules sit in cascade layers, from lowest to highest: `rubrel.defaults` (theme defaults per block), `rubrel.variants`, `rubrel.presets`, `rubrel.custom`. Inside each layer, breakpoint rules come in ascending order. The theme's own CSS sits below these layers, and rules for additional classes are the theme's to place.
   - A block's value for a key replaces the whole value of the default or the variant for that key, breakpoints included. The two are never merged breakpoint by breakpoint.
7. **Go resolves, engines print.** The view builder (ADR 0038) turns each block's stored style into a class list and collects the page's custom rules into `Page.Head`. React and templ only print what they receive, so their HTML is identical by construction. The editor canvas uses a TypeScript twin of the resolver, cross-tested against Go on one shared case corpus, as `safeUrl` is.
8. **Validation in two layers.**
   - *Shape*: a core schema `urn:rubrel:schema:block-style`, resolved locally like `inline-rich` (ADR 0040), independent of the theme: names, nesting and the value grammar.
   - *Membership*: the token, the breakpoint and the support exist for the active theme, and custom values are allowed. This is checked on write, only for values the request changes. Content saved under an earlier theme therefore stays saveable.
   - Anchors must be unique in an entry. Duplicate, paste and pattern insertion clear the anchor of the copies, so that the existing block actions never produce a document that cannot be saved.
9. **Permissions and agents.**
   - Presets, block styles and anchors follow the entry's `update` permission.
   - Custom values and CSS classes need `styles.manage`. Without it, a user can keep, reset or remove them, but not add or change them.
   - Agent roles never get `styles.manage` (ADR 0016).

## Decided on 2026-12-11

The owner approved the plan's recommendations; the status stays Proposed until this ADR is merged.

- `styles.manage` is granted by default to the technical administrator and site administrator roles only. Custom values are off by default in every theme.
- Output uses logical CSS properties; the inspector keeps the words top, right, bottom and left.
- Resolved styles in the entry API use a new `resolve=styles` parameter in the ADR 0011 grammar.
- Hiding a block per breakpoint and styling several selected blocks at once come later.
- New size-limit entries (lazy inspector, style panels) and a larger theme setup budget are approved, each close to its measured size; the 150 kB editor budget does not change.

## Consequences

- The ad hoc style props of the core blocks and the demo hero become supports or block styles (mapping in the spec). Nothing is in production, so no data migration is needed.
- The inspector gets Settings and Styles tabs. The style panels are a lazy chunk with their own size budget. The inspector itself becomes lazy first, which a spike measured at 1.8 kB saved from the editor chunk.
- A cross-language resolver needs a shared corpus and a gate: `testdata/styles/` cases with the expected classes and CSS.
- The headless API returns the stored values. On request it also returns the resolved output: classes, page CSS and token values.
- The `Page` type of ADR 0038 gains a style slot in its head. Go adds the nonce at assembly, as it does for scripts.
- Markdown and plain-text exports ignore styles. Anchors are not exported.

## Alternatives considered

| Option | Why not |
| --- | --- |
| No panels, theme tokens through schema props only (previous stance) | Every block re-invents its own spacing and colour props; no shared UI, copy and paste or responsive model; overruled by the owner |
| Inline `style` attributes (Gutenberg's choice for custom values) | Blocked by a nonce CSP without `'unsafe-inline'`; cannot express media queries; style soup in the HTML |
| Inline custom properties (`style="--pad: …"`) with fixed utility rules | Still a `style` attribute: same CSP problem |
| Per-page stylesheet for everything, presets included | No caching across pages; larger pages; the preset rules are the same on every page |
| Each engine computes classes and CSS itself | Two implementations to keep equal, and CSS text inside `<style>` is not normalized by the cross-rendering test |
| Free values for everyone, as in Gutenberg | Breaks the brand-locked promise; values cannot be validated against a design; harder for agents |
| Tokens only, no custom values ever | Developers and site administrators need an escape hatch for one-off layouts; kept, but off by default and behind a permission |
| Style values stored among the block's props | Props are the block's content contract; mixing them would make copy and paste of styles, reset and validation per block type ad hoc |
