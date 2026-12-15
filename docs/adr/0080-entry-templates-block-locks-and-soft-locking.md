# 0080. Entry templates, block locks and soft locking

- Status: Proposed
- Date: 2026-12-15
- Deciders: Olivier
- Target version: MVP
- Source: `docs/ROADMAP-STATUS.md` (lanes G and K), `docs/specs/Editor-Gutenberg-parity.md`, F-EDIT-02, F-EDIT-05, F-CONT-02
- Refines: [0013](0013-permission-and-token-model.md), [0037](0037-one-block-editor-for-all-content.md), [0044](0044-publication-workflow-working-and-published-copies.md), [0046](0046-admin-sessions-and-admin-app.md)

## Context

An entry always starts blank, and nothing tells a person that a colleague has the same entry open: the revision
check of ADR 0044 catches the second save, after the work is done. F-CONT-02 (blueprints) is built and is not
touched here. Two things were missing: starting from something (an article layout, a landing page, a FAQ, or a
page a colleague saved), with parts of it that editors may not change, and a warning, before the typing, that
someone else is on the entry.

This ADR is **sensitive** (AGENTS.md, "permissions and roles"): it adds a permission and a rule that refuses a write.

## Decision

### Templates

- A template is the data of an entry kept to start others from: field values and a block document. It is applied
  by the editor, which fills a new entry's own fields from it, and the entry is created and validated like any other.
  Nothing on the server knows how a template maps to a collection's model, so the single schema rule holds.
- **Shipped**: `core/templates/shipped/*.json` (article, landing page, FAQ), embedded in the binary and served by the
  API. The document sits under the key `$document`, which the editor puts in the collection's own block field; a
  collection with no block field is not offered them.
- **Saved**: a table `entry_templates`, per collection, named, unique by name within the collection, created from an
  entry by a person holding `templates.manage`. The entry is read with the caller's own permissions and field
  rules, so a template never carries what its author could not read. It stores no schema version: a field the
  collection no longer has is left out when the template is applied, as are fields the applying person may not
  write (read-only fields).
- Why a table and not a `template` on each blueprint, as the roadmap sketched: a template saved from an entry would
  have to write the collection's model, which needs `schema.manage` and makes a new schema revision for every save;
  and a collection wants several of them, by name, not one per blueprint. A collection **starting from** a template
  (a new collection pre-filled with blueprints) is not built: it needs the model editor, which has no budget left.
- Routes (admin session only, like webhooks): `GET /api/v1/admin/collections/{c}/templates` (needs
  `entries:{c}.create`), `POST` the same path with `{entry, name, description}` and `DELETE /api/v1/admin/templates/{id}`
  (both need `templates.manage`). Saves and deletions are in the audit log with their author, in the same
  transaction; a refusal is logged too.

### Block locks

- A block is locked by `attrs.locked: true`. What is inside a locked block is part of it (one level: the outermost
  locked block counts). The flag travels in the document, so a template, a copy of an entry and a revision all keep it.
- **Rule, in Go** (`core/content/blocklocks.go`, called by every update, which includes restoring a revision): for a
  caller without `templates.manage`, the locked blocks of the stored entry must be, in document order and as they say it,
  the locked blocks of the new data. So a locked block cannot be changed, removed, moved past another locked block,
  unlocked, and no block can be locked. Blocks are matched by what they say, not by an id or by how they were
  written: the id of a block, and every attribute that holds nothing (null, false, an empty text, object or list),
  are left out of the comparison. The editor writes every attribute of every node (with nulls) and gives a block
  an id the first time it opens it; hand-written JSON, such as a shipped template, does neither, and the two must
  be the same block. A default that is neither empty nor false, left out of hand-written JSON, would still
  differ: the shipped files are written in the editor's form, and a test (`locked-blocks.test.ts`) writes each
  of them through the editor's schema to hold them to it; a Go test saves them back as the editor writes them.
  Only top-level fields that are block documents are read (a document inside a repeater is not).
- Creating an entry is not an update: it may carry locks, because that is how a template is applied. Whoever
  can create entries can therefore lock blocks of their own new entry; that locks nobody out of anything they could do.
- A call with no principal (a migration, the scheduler) is the server's own and may. Tokens never hold the permission
  (`ForbiddenToTokens`), so an agent is bound by the locks, as it is by every other rule.
- **In the editor**: the lock is a global attribute of the block types and a ProseMirror `filterTransaction` that
  refuses any transaction that changes the locked blocks, says so in the status line (a polite live region) and marks
  the block (`aria-description`, a dotted outline). Someone with `templates.manage` sees the same marks, may change
  locked blocks and has a "Lock block" / "Unlock block" action in the block menu. The editor chunk grows by about 400 B.

### The permission

`templates.manage`, a resource without a qualifier like `webhooks`, held by the site administrator (migration 0013)
and the technical administrator, never by tokens. It saves and deletes templates **and** is what changes locked
blocks. The roadmap named `entries.template`, a new action on a collection; it is not used because a lock is meant
to bind everyone on a page template, whatever collection grants they have, and one site-wide permission is simpler
to explain and to grant than a per-collection action whose scope (own, all) means nothing for a template. The role
editor lists it. **Owner decision**: confirm this name and that the site administrator holds it by default.

### Soft locking

- One row per entry in `entry_locks` (migration 0013): the user, a random name for the window (`tab`), their display
  name, when the lock was taken and when it was last confirmed. It is in the database, not in memory, so any number of
  server instances agree; no cache or Valkey is needed, which lane M may still replace.
- **Claim and heartbeat are one call**: `POST /api/v1/admin/collections/{c}/entries/{id}/lock {tab}`. One SQL statement
  takes the lock when it is free, expired, or this window's own, and returns the lock either way with whether it is
  held. The editor repeats it every 15 s (the response says how often) and when the window becomes visible again. A
  lock expires 45 s after the last beat; **the database's `now()` decides**, so the instances' clocks never do.
  Nothing deletes expired rows: the next claim replaces them, and closing the editor deletes its own (`DELETE`).
- **Take over**: `POST .../lock/take` gives the lock to the caller whoever holds it. The previous holder learns it
  at its next beat and is told who took over. It is audited by nothing beyond the request log: it is a courtesy
  between people who could both save anyway.
- **Never blocking**: nothing on the save path reads the lock. A save, an autosave, a publish go on whatever the lock
  says, and the revision check still protects against overwriting. A failed claim (server out of reach) is retried
  quietly.
- **Two windows of one person warn each other** ("you have this entry open in another window"): it is the commonest
  way to overwrite oneself, and the window name makes it free.
- **Who may ask**: whoever holds `entries:{c}.update`. Anyone else gets the answer for a missing entry, so who is
  editing is not told to a person who could not edit it either. A token has no window and gets none of this.
- **Accessibility**: the notice is a `role="status"` region that stays in the page, so a screen reader announces a
  change of its text and not each heartbeat; the take-over is a real button; the text says what may happen ("you may
  overwrite each other") and never blocks. It wraps at 390 px and uses the tokens, so light and dark follow.

## Consequences

- Migration 0013 (`entry_locks`, `entry_templates`, the permission). Down removes all three.
- Admin budgets: `NewEntry` shrinks (795 to 445 B) because its dialog became a chunk of its own (1.2 kB), the entry's
  tools (lock notice, save as template) are a chunk of 1.3 kB, and `Details`, `EntryEditor`, `AdminApp`, the entry
  bundle and the editor chunk grow by 49, 16, 39, about 30 and about 390 B.
- A lock that nobody beats for 45 s is simply gone, so a crashed browser holds an entry for under a minute.
- With several instances behind a load balancer nothing is shared but the database: tested with concurrent claims
  against one PostgreSQL (`core/entrylock/postgres`).
- Not built: collections that start from a template, locks inside block documents nested in repeaters, a list of who
  has what open, per-block rather than per-entry presence, and templates for entries of a global collection.
