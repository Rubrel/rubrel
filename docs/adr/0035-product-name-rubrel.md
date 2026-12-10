# 0035. Product name: Rubrel

- Status: Accepted
- Date: 2026-12-10
- Target version: —
- Supersedes: [0034](0034-product-name-lettrine.md)
- Source: `docs/DECISIONS.md`, `Structure › Name`

## Context

The provisional name "Lettrine" (ADR 0034) is not kept. The name of the trademark, the repository and the Go module must be set before publishing the code.

## Decision

The product is called Rubrel. The GitHub organization is `github.com/Rubrel` and the Go module is `github.com/rubrel/rubrel`.

## Consequences

- The name is replaced in the documentation, the code, the admin theme (`admin/theme/rubrel.css`) and the mockups.
- The word "lettrine" is still used in its typographic sense (drop cap, an ornamented initial): color token `lettrine`, CSS variables `--lettrine` and `--text-lettrine`, the interface's signature. It is not the product name.
- The logo from ADR 0032 must be redrawn: the word "lettrine" is vectorized in the SVGs and the icon is based on an L. The current files stay in place until then.
- Trademark (INPI, EUIPO) and domain name checks to do, then registration in RuBee's name.
- The living design system published outside the repository still carries the old title.
