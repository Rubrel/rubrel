# 0074. Media library and classifications for MCP and agents

- Status: Proposed
- Date: 2026-12-27
- Deciders: Olivier
- Target version: v1.0
- Source: F-IA-03, F-CONT-06, F-MED-05, F-MED-06; ADR 0008, 0013, 0014, 0045, 0049, 0082, 0090
- Amends: [0045](0045-mcp-server-surface.md) (surface)
- Migration: none

## Context

F-IA-03 asks for MCP tools on media and classifications. ADR 0045 built entries only: an AI client could neither
find the ID of a file to put in a draft, nor tell which collections hold terms, nor see what a term is used for.

A write by AI is a draft (ADR 0008). An entry has a draft; a file of the media library has none. Its alternative
text is the default of the blocks that show it, its focal point and crops decide the picture, and a change purges
the published pages: describing a file is publishing.

## Decision

**The media library is read-only for MCP and agents.** Four capabilities, all under `assets.read`, declared in
`core/entrycapability` like the others, so that the token's permissions, the rate limits and the audit line of
ADR 0045 apply unchanged:

| Capability | Returns |
| --- | --- |
| `site.listMedia` | Files, searched and narrowed by library and kind, 30 a page (50 at most) |
| `site.getMedia` | One file, with its library's metadata and its duplicates |
| `site.listMediaUsages` | The entries that use a file; those the caller may not read are only counted |
| `site.listMediaLibraries` | The libraries and the JSON Schema of their metadata |

- They are in the `site` domain, not `media`, because a collection may be called "media" and own `media.list`.
- They answer what the REST API answers to the same permission, less what a model has no use for: no address, no
  storage key, no hash, no uploader. A call without a caller is refused before the media service, which takes one
  for the process itself.
- A grant over the caller's own files (`own` scope) does not list the library, as in the REST API.
- No upload: a 1 MiB JSON request is the wrong transport for files, and accepting an address to fetch would need
  the outgoing request guard and its own decision.

**A classification has no tools of its own for writing.** Terms are entries (ADR 0082): `createDraft` and
`updateDraft` already draft them under the permissions of their collection, and a term is attached by writing its
ID in a reference field of a draft. What was missing is added:

- `site.listCollections` marks a classification;
- the list of a collection sorted as a tree gives the `parent` of each entry, unless a field rule hides it;
- `<classification>.listUsages` lists the entries that point to a term (F-CONT-08), only for classifications, so
  that the number of tools does not grow with every collection.

Agents still never place entries (ADR 0082).

## Consequences

- An AI client can illustrate and classify a draft. To propose an alternative text, it writes it on the image in
  the draft, where a person reviews it.
- Improving the library's own descriptions with AI waits for the suggestion record of F-IA-02.
- **Owner decision**: keep files read-only until suggestions exist (this ADR), or let a token with
  `assets.update` describe files at once, live on published pages.
