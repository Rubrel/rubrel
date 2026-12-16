# 0044. Publication workflow: a working copy, a published copy and revisions

- Status: Proposed
- Date: 2026-12-14
- Target version: MVP
- Source: F-EDIT-03 and F-EDIT-04 (`docs/specs/Vision-and-functional.md`); ADR 0012, 0013, 0014, 0016 and 0024

## Context

Entries are stored with a status that nothing changes, so the public site shows nothing. An entry is edited by overwriting its data. Once entries can be published, that would let every save change the live page, including a save by an AI agent, which must never happen (ADR 0016, `AGENTS.md`).

## Decision

### Two copies of an entry

- The **working copy** (slug, locale, data) is what every write changes.
- The **published copy** is what the public sees. Only a publish transition writes it. The public renderer, public read tokens and `PublishedEntries` read nothing else.
- Each save makes a numbered **revision** of the working copy, with its author (user, token or agent) and why it exists.

A published entry can therefore be edited, reviewed and scheduled again while its published copy stays online.

### Statuses

The status says where the working copy stands. Whether the entry is online is told by the published copy, not by the status: an entry is online when it has a `published_revision`, and it can then be `in_review`, `scheduled` or `draft`.

| Transition | From | To | Permission |
| --- | --- | --- | --- |
| submit | draft, or published with changes | in_review | update |
| return | in_review | draft | update |
| publish | any but archived | published | publish |
| schedule | any but archived | scheduled | publish |
| unpublish, or schedule it | online (or scheduled) | draft | publish |
| cancel schedule | something planned | published or draft | publish |
| archive | any but archived | archived | publish if online or scheduled, else update |
| unarchive | archived | draft | update |

- **Permissions** are the entry permissions of ADR 0013, checked by the content service on the principal of the request, own and all scopes included. An agent is refused publish and delete whatever it was granted.
- **What was approved is what goes online.** Publishing and scheduling over the API and the capability registry **require** the revision the caller read, and are refused with a conflict if the entry moved on, so an edit made meanwhile, by a person or an agent, never rides on an approval. Scheduling pins that revision: later edits wait for another publication. Other transitions can name a revision.
- **Planned ends are not lost.** Publishing or scheduling again keeps the planned unpublishing; only cancelling or unpublishing removes it.

### Surfaces

- Capability identifiers are `<camelCasedCollection>.<action>`, such as `pressReleases.publish`. Publish, schedule, unpublish, cancel schedule, archive, restore, return to draft and unarchive are exposed to the API and the palette only, autosave to the API only; submit and the revision reads also to MCP and agents.
- Public read tokens read published copies, without any planned date, and get no revisions and no preview link.

### What the service applies to every surface

The content service applies ADR 0013 to the principal of the request, so REST, the capabilities and MCP cannot differ:

- **Own scope.** An entry records its author. A grant limited to one's own entries reaches no other, and none of the entries written before this migration, which have no author.
- **Field rules.** A hidden field leaves no response (entries, revisions, comparisons, previews), is an unknown field in filters, sorts and fieldsets, and is left out of the collection schema, except for whoever manages the schema. A write that names it is refused whatever the value; a read-only field may be sent back unchanged. A write and a restore keep the stored value of what the caller may not write. A single collection also lists the fields the caller may only read (`read_only_fields`). A preview token carries keyed digests of the hidden fields, not their names.
- **Conditional writes.** `UpdateEntryIf` can require a status and a revision, checked in the statement that writes, such as "only while a draft" for a write by AI.

### Scheduling

- A scheduler in the server applies due publications and unpublishings every 10 seconds. It locks each entry and checks it again, so several instances can run it.
- It goes through the same path as a manual transition: audit line, then cache purge after commit (ADR 0012). The audit log names whoever planned it. Their permission was checked when they planned it, not again when it runs.
- Public reads hide an entry past its unpublish time even before the scheduler has run.
- A publication that cannot be applied (another entry is online at the slug) is dropped, audited as `entries.schedule.failed`, and does not hold back the others.

### Autosave and restore

- An **autosave** is kept aside as one revision per author, overwritten in place. It changes neither the entry nor the published copy, and is not validated against the schema, so half-written work is not lost.
- **Restoring** a revision writes it to the working copy as a new revision, validated like any write. It publishes nothing.

### Audit

Every write of an entry and every transition appends its line in the same transaction. A refused attempt to publish, schedule or unpublish, or to archive an entry that is online, is audited with the outcome `refused`. A write made by the server itself, or with the API open for local development, is audited as `user/system`; revisions back-filled by the migration are authored `user/migration`. Autosaves are audited when an author's autosave is first created, not on each overwrite.

## Rejected options

- **One copy, with edits of a published entry forbidden:** an editor would have to take a page offline to correct it.
- **A separate draft entry that replaces the published one:** two identities for one page, and references would have to move.
- **Publishing the latest revision at the scheduled time:** content nobody approved could go online unattended.

## Consequences

- Reading published content has its own projection and indexes; the query grammar of ADR 0011 is the same on both.
- A public read sorts and filters on the publication date as `updated_at`, so nothing of the working copy leaks.
- Revisions are never pruned yet. A retention setting is to be decided before v1.0.
- Purges reach the page cache of the instance that made the change. Several instances need the shared cache of ADR 0012.
