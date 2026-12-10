# Rubrel

**A carefully composed CMS.** Rubrel is an open-source CMS in Go, built for AI, backed by RuBee. Its identity comes from printing and publishing: paper, ink, a single color (the cinnabar of the rubricators, who once painted drop caps in red), and typography that carries the hierarchy.

This design system covers the brand and the admin interface. The admin is built on **shadcn/ui** (React, Radix): the tokens use the shadcn variable names directly, so `tokens.css` replaces the default theme with no adaptation.

## Principles

1. **Paper and ink.** Warm `surface-100` background, `ink` text, raised surfaces in `surface-0`, recessed areas in `surface-200`. No pure white, no pure black.
2. **A single color.** `cinabre` signs the brand, the drop caps, and the primary action. It takes up less than 10% of a screen. Status colors stay small and are always paired with an icon and a label.
3. **Typography carries the hierarchy.** Bodoni Moda for headings and drop caps, Schibsted Grotesk for everything else, IBM Plex Mono for data. Hierarchy comes from size and weight before color.
4. **Rules rather than shadows.** Surfaces are separated by 1 px `rule` lines. Only floating surfaces (menus, ⌘K palette, dialogs) carry `shadow-overlay`.
5. **Calm by default, dense on request.** Comfortable density by default, compact at each user's choice. Advanced settings are collapsed.

## What Rubrel forbids itself

To stay recognizable and avoid the déjà vu of AI products:

- no gradients, no glass or blur effects, no neon;
- no ✨ sparkles or magic wands to signal AI (see "AI in the interface");
- no emoji in the interface, no 3D illustrations, no characters;
- no cards with a colored left border, no purple;
- a colored left rule (active navigation item, quote, highlighted row) **never has a rounded corner**: rule and rounding do not combine;
- no "magic" vocabulary: say what the tool does ("Suggest alt text"), not "Let AI work its magic".

## Logo

> **To be redrawn.** The product is now called Rubrel (ADR 0035). The logo below belongs to the former name: the word "lettrine" is outlined in the SVGs and the icon is based on an L. It stays in place until the new version, which will follow the same rules (Schibsted Grotesk 700, geometric icon knocked out of the cinnabar square).

The logo combines an **icon** and the word **"lettrine"**.

- **Icon**: a cinnabar square with `radius-md` corners, in which a geometric **L** is knocked out in paper, alongside a square **block**. The L stands for the drop cap and the text; the block stands for the page builder. It works on its own from 16 px up to the app icon.
- **Word**: "lettrine" in lowercase, Schibsted Grotesk 700, tracking −0.03 em. The weight matches the stroke thickness of the icon; the baseline aligns with the foot of the L. The text is outlined: nothing to re-typeset.
- **Division of typographic roles**: the logo sits on the interface side (Schibsted); Bodoni Moda remains the editorial voice (headings, drop-cap signature in entries).

| File | Usage |
| --- | --- |
| `assets/Logos/lettrine-wordmark.svg` | Wordmark on a light background (cinnabar + ink) |
| `assets/Logos/lettrine-wordmark-sombre.svg` | Wordmark on a dark background (Ink theme cinnabar + paper) |
| `assets/Logos/lettrine-wordmark-encre.svg` | Single-color wordmark, ink `#1A1714`, for print and documents |
| `assets/Logos/lettrine-monogramme.svg` | Favicon, app icon, avatar |
| `assets/Logos/lettrine-monogramme-encre.svg` | Single-color icon |

- **Clear space**: half the width of the icon all around the wordmark.
- **Minimum size**: 120 px wide for the wordmark, 16 px for the icon alone.
- **Forbidden**: changing the colors, distorting, adding an effect, re-typesetting the word in another typeface, placing the logo on a busy photo.
- The word is outlined from Schibsted Grotesk (OFL license); the icon is purely geometric.

## Colors

Two themes: **Paper** (light, default) and **Ink** (dark). Each color carries a usage note in `tokens.json`.

| Role | Token | Paper | Ink |
| --- | --- | --- | --- |
| Page background | `surface-100` | `#F7F3EC` | `#15130F` |
| Cards, fields | `surface-0` | `#FFFDF9` | `#1D1A16` |
| Recessed areas | `surface-200` | `#EFE9DE` | `#0F0D0B` |
| Text | `ink` | `#1A1714` | `#EFE8DC` |
| Secondary text | `ink-muted` | `#5E574E` | `#A89F92` |
| Rule | `rule` | `#DDD4C6` | `#36312A` |
| Control border | `rule-strong` | `#8C8274` | `#7A7166` |
| Brand | `cinabre` | `#B8361A` | `#F0643F` |
| Success / Published | `vert-imprimerie` | `#2D6A4C` | `#6CC096` |
| Warning / In review | `ocre` | `#8A5A00` | `#E2B254` |
| Error / Destructive | `bordeaux` | `#8C1D45` | `#F08AAE` |
| Information / AI / Scheduled | `bleu-prusse` | `#1F4E79` | `#86B6E6` |

**Rules**

- All text reaches at least 4.5:1 against its background, in both themes; control borders and the focus ring at least 3:1.
- `bordeaux` (error) differs from `cinabre` (brand) in lightness and hue: an error never looks like a primary button.
- A status is never conveyed by color alone: icon + label, always.
- `lettrine` stays cinnabar in all circumstances; only `primary` follows client customization.

## Typography

| Family | Role | Files |
| --- | --- | --- |
| **Bodoni Moda** (OFL) | Headings, drop caps, logo. Never below 24 px, never for a control. | `fonts/BodoniModa-*.woff2` |
| **Schibsted Grotesk** (OFL) | The whole interface: text, labels, buttons, tables. Designed for a press group. | `fonts/SchibstedGrotesk-*.woff2` |
| **IBM Plex Mono** (OFL) | Slugs, identifiers, keyboard shortcuts, numbers in columns. | `fonts/IBMPlexMono-*.woff2` |

- Default interface text: `body` (14/20). Long text: `body-lg` (16/24) limited to `reading-max` (720 px).
- Numbers in tables: fixed-width figures (`font-variant-numeric: tabular-nums`) or `data`.
- Capitals reserved for `overline`, always letter-spaced at 0.08 em.
- Fonts are self-hosted (Latin subset, French accents included): no call to a third-party service.

## The drop cap, signature of the interface

A large `lettrine` initial (Bodoni Moda Bold 96 px, `lettrine` color) opens the calm moments of the interface, **only one per screen**:

- empty states ("**N**o articles yet…");
- the login screen and the welcome screen of a new site;
- the first paragraph of help panel articles.

Never in a table, a dense form, or a notification.

## Admin layout

- **Structure**: `sidebar-width` sidebar (248 px, collapsible to icons), `topbar-height` top bar (56 px) with breadcrumb, ⌘K search, help, and account; content limited to `content-max` (1,200 px) on lists and settings.
- **Edit screen**: editor in the center (text limited to `reading-max`), `inspector-width` inspector on the right (320 px) for status, publishing, taxonomies, SEO; sticky action bar at the top (Save draft, Preview, Publish).
- **Grid**: multiples of 4 px (`space-1` to `space-9`), page margins `space-7` (32 px).
- **Density**: Comfortable (`control-height` 36 px, `row-height` 48 px) or Compact (30 px / 36 px), set per user; only heights and paddings change, never the text size.
- **Screens**: full admin from 1,024 px; below that, reading, review, and quick publishing.

## Components: shadcn/ui first

Rule: **take the shadcn/ui component, theme it with the tokens, do not redesign it.** A component is created only if it exists nowhere in the libraries already chosen.

| Admin need | Chosen component | Already in the project |
| --- | --- | --- |
| Buttons, fields, selects, checkboxes, tabs, dialogs, menus, tooltips | shadcn/ui (Radix) | Yes (admin foundation) |
| ⌘K palette | shadcn `Command` (cmdk) | Yes |
| Content editor (all content types) | Tiptap on ProseMirror (ADR 0037); toolbars, `/` menu, inspector and list view built with shadcn/ui | No, to build |
| Entry tables | shadcn `Data Table` (TanStack Table) | Included with shadcn |
| Forms generated from the schema | shadcn `Form` (react-hook-form) | Included with shadcn |
| Dates and calendar | shadcn `Calendar` (react-day-picker) | Included with shadcn |
| Notifications | shadcn `Sonner` | Included with shadcn |
| Dashboard charts | shadcn `Chart` (Recharts) | Included with shadcn |
| Guided tours | driver.js, themed with the tokens | Yes |
| File uploads | shadcn drop zone + tus client | tusd on the server side; the Uppy dashboard is dropped so as not to add a second style |
| Icons | Lucide (ISC license), shadcn's default icons | Included with shadcn |

**Rubrel-specific components** (absent from the libraries): `HelpHint` and the contextual help panel, `StatusBadge`, `AiSuggestion` (AI annotations), the drop-cap empty state, the editor inspector. They are built with shadcn primitives (Popover, Badge, Sheet).

## AI in the interface

AI does not sparkle: it **annotates, like a proofreader on a proof**.

- **Mark**: the asterism **⁂** (typographic note sign), in `assist`, in front of every AI action or suggestion. Never a sparkle or a robot.
- **Suggestions**: presented as proof corrections: proposed text underlined in `assist`, removed text struck through, margin note on an `assist-soft` background, with **Accept** / **Reject**. Nothing is applied without approval.
- **Labels**: concrete verbs ("Suggest alt text", "Translate to English"), and mention of the model used in the suggestion details.

## Contextual help

Every field, screen, and action can carry help, at four levels: hint (`caption`, `ink-muted`) below the field; **?** button opening a bubble (`popover`, `shadow-overlay`); side help panel; guided tour (driver.js in the system's colors). Modules provide their own help; the agency can override it per site. The bubble cites its source ("SEO module help").

## Iconography

Lucide, 1.5 px stroke (instead of the default 2, closer to the fineness of Bodoni), sizes 16 and 20 px, color of the neighboring text. An icon on its own always has an accessible label. No filled icons, except status dots.

## Voice and tone

- **English and French from v1**: English is the source language (ADR 0036), French a faithful translation, not a free adaptation.
- **Formal "vous"** in French, short sentences, action verbs on buttons ("Publish", "Save draft"), never "OK".
- **Error messages**: what happened, then what to do ("The title is required. Add one to save."). No exclamation marks.
- **Translation**: allow 30% more length, no text in images, plurals handled by the translation tool, dates and numbers in the language's format ("12 décembre 2026", "1 240").

## Client customization

A light white-label, without damaging the identity:

- client logo at the top of the sidebar;
- `primary` and `primary-foreground` replaceable by the client's color, **rejected if contrast falls below 4.5:1** (the admin then suggests a darker variant);
- never modifiable: `surface-*`, `ink*`, status colors, `lettrine`, typefaces;
- "Powered by Rubrel" mention and monogram at the foot of the sidebar.

## Dark mode

The **Ink** theme does not simply invert the colors: the paper becomes a warm ink (`#15130F`), the cinnabar lightens (`#F0643F`) to keep its contrast, and the status colors switch to light tones. Per-user choice: Paper, Ink, or System.

## Accessibility

Target RGAA 4 / WCAG 2.2 AA: contrasts above, visible focus (`ring`, 2 px, offset by 2 px), full keyboard navigation (inherited from Radix), targets of at least 24 px, reduced motion respected, no information conveyed by color alone.

## Implementation

- `tokens.css` (generated from `tokens.json`) defines the CSS variables; the shadcn names (`background`, `primary`, `ring`, `sidebar`…) are already there. The Ink theme is enabled with `data-theme="dark"` on `<html>`; for shadcn, also apply the `.dark` class.
- Tailwind 4: expose the variables in `@theme inline` (`--color-primary: var(--primary)`, etc.).
- shadcn's `--radius` = `radius-sm` (4 px): components stay crisp, almost square-cornered.
- Density: `data-density="compact"` attribute on `<html>`, which replaces `--control-height` and `--row-height` with their compact values.
- All the libraries cited are under the MIT, ISC, or OFL (fonts) license, compatible with Rubrel's MIT license.
