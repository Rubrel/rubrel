# 0036. English as the repository language

- Status: Accepted
- Date: 2026-12-10
- Target version: —
- Source: owner decision (2026-12-10)

## Context

The project is open source and aims for an international contributor base. Documentation, specs and commits were written in French.

## Decision

Everything in the repository is in English: documentation, ADRs, specs, code and comments, commit messages, PR titles and descriptions, CI messages. The product UI is English by default; French becomes an i18n translation. Conversations with the owner may stay in French.

## Consequences

- The existing documentation was translated on 2026-12-10.
- The specs in `docs/specs` are English translations of the owner's living documents on claude.ai, which remain in French: later exports must be translated before being committed.
- Commits already on `main` before this change keep their French messages: `main` is protected and history is not rewritten.
- Token and CSS identifiers in French (`cinabre`, `encre`, `papier`, `lettrine`) are left as they are for now and may be renamed by a later ADR.
