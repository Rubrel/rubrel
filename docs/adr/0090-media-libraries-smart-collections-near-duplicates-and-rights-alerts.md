# 0090. Media libraries, smart collections, near-duplicates and rights alerts

- Status: Proposed
- Date: 2026-12-16
- Deciders: Olivier
- Target version: v1.0
- Refines: [0049](0049-media-library-uploads-renditions-and-serving.md)

## Context

F-MED-02 asks for several media libraries, each with its own metadata blueprint; F-MED-05 for smart collections and
duplicate detection (identical bytes were already found, ADR 0078); F-MED-06 for an alert when the right to use a
file is about to end. Natural-language search and analysis on import (F-MED-04) need the AI layer and are not part of
this.

## Decision

### Libraries and blueprints

- A library has a handle, a name and a list of fields (table `media_libraries`, migration 0022). The fields are those
  of a content model (`core/model`), compiled into a JSON Schema that validates a file's `data`: no second field
  format, no rule written twice. The admin edits a blueprint with the field editor of content models and fills it with
  the entry form's controls.
- A blueprint takes single plain values only: text, long text, number, boolean, date, date and time, choice, color.
  References, files, groups and blocks would need the integrity checks entries have.
- Creating, changing and deleting a library takes `schema.manage`, the permission that changes content models. Reading
  them takes `assets.read` over every file, like listing.
- Every file is in one library. The `default` one always exists, takes uploads that name none, and cannot be deleted.
  Another can be deleted once empty. An upload names its library in the tus metadata (`library`).
- A file has no metadata when it is uploaded, so required fields are enforced when metadata is saved. A change of
  blueprint, or a move to another library, leaves the stored values alone; the next save checks them against the
  blueprint then in force and replaces them.
- `data` is not returned to public read tokens.
- Libraries do not have permissions of their own: `assets.*` covers all of them.

### Smart collections

A smart collection is a saved search: a name and the filters of the list (text, kind, library, rights ending,
duplicates). It holds no file, so it is never out of date. It is shared by the whole site; saving or deleting one takes
`assets.update` over every file.

### Near-duplicates

- Each image gets a 64-bit difference hash, computed on the pixels already decoded to accept the upload (ADR 0054):
  no dependency and no second decode.
- Two images are similar when at most 6 bits differ and their bytes differ (identical ones are `duplicates`). Flat
  images get no hash: they would all look alike.
- Similar images are listed for one file at a time (`GET /api/v1/assets/{asset}/similar`), by a comparison with every
  hash. Nothing is refused or merged: choosing is an editor's call.
- Files uploaded before this have no hash and are not compared.

### Rights alerts

- An hourly tick of each instance marks, in one statement that skips rows another instance holds, the files whose
  rights end within 30 days or have ended and were not alerted for that date. Each gets an audit line
  (`assets.rights_expiring`) and then the webhook event `media.rights_expiring`. A new date alerts again.
- The media screen says how many files are concerned and shows them. There is no email: the product has no mail layer
  yet. As for every event (ADR 0088), a process that dies between the commit and the notification loses it.

### Content Credentials

Originals are stored byte for byte (ADR 0049), so a C2PA manifest survives the import; a test holds it. Renditions are
re-encoded and do not carry it. Reading and verifying manifests stays with the AI Act work (ADR 0024).

## Consequences

- Comparing hashes grows with the number of images; an index (or pgvector) is for when a library is large enough to
  need one.
- A difference hash finds resized and re-encoded copies, not crops, rotations or retouched versions.
- Sensitive zones: handling of uploaded files, permissions, a data migration.
