# 0049. Media library: uploads, renditions and serving

- Status: Proposed
- Date: 2026-12-14
- Deciders: Olivier
- Target version: MVP
- Refines: [0026](0026-media-imgproxy-tusd-and-uppy.md); amends "Files: … never served from the application" in
  `docs/specs/Technical.md`

## Context

ADR 0026 chose imgproxy, tusd and Uppy. The product must also run as one binary in development and on small
installs, without imgproxy or object storage (F-MED-01..06). Uploaded files are hostile input.

## Decision

### Upload

- tusd is mounted at `/api/v1/uploads/`, under the API: a request is authorised like any other (session cookie with
  its CSRF value, or token) and needs `assets.create`. An upload can only be resumed or cancelled by its creator.
- A finished upload is ingested before the last response: size, type sniffed from the content against an allowlist
  (JPEG, PNG, GIF, WebP, PDF, MP4, WebM), pixel limit. SVG stays refused until a sanitiser exists.
- Unfinished uploads are removed after 24 hours without a write.
- The admin has its own small tus client (chunks, retries, resume of the same file) and our own components. Uppy,
  named by ADR 0026, is not used: its tus client depends on `combine-errors`, which declares no license, and on a
  BlueOak-1.0.0 package, both refused by the license gate. The server side stays standard tus, so another client
  can replace it.

### Records

- Table `assets` (migration 0006). Every write appends an audit line in the same transaction.
- Permissions: `assets.read`, `assets.create`, `assets.update` (own or all) and `assets.delete`, checked by the
  service whatever the surface. Listing needs `assets.read` over all files. An agent never deletes. A public read token
  reads a file whose ID it knows, never the list or the usages.
- A file is **used** when its ID appears in the working copy, the published copy or the scheduled revision of an
  entry that is not in the trash. Older revisions and autosaves do not count: restoring one may bring back a
  reference to a deleted file, which renders as nothing.
- Deleting a used file answers 409; `force=true` deletes it anyway. Usages the caller may not read are only counted.

### Serving

- **The uploaded bytes of an image are never served.** Every public image is a rendition, decoded and encoded again,
  which drops EXIF data (GPS positions included) and anything hidden in the file.
- imgproxy renders them when configured (signed URLs, AVIF and WebP sources). Otherwise the application does, as
  JPEG or PNG, at most two decodes at a time, and keeps them on disk.
- Widths come from a fixed ladder (320 to 1920, never enlarged) and formats from a fixed list (whole, square, wide,
  portrait), so no visitor can ask for unbounded renditions. A format uses the asset's crop of that name, else the
  box of that ratio around the focal point.
- Other files are sent as uploaded, with the sniffed type, `Content-Disposition: attachment` (inline for video).
- Every media response carries `Content-Security-Policy: default-src 'none'; sandbox` and `nosniff`.
  `RUBREL_MEDIA_URL` moves public media to a separate origin, recommended in production.
- **Media addresses are public.** A file is reachable by whoever holds its address (a random UUID), whether or not
  an entry that shows it is published.

### In pages

- Core blocks `image`, `file` and `gallery` hold only the file's ID and their own words. Go's view builder resolves
  the addresses, sizes and formats under the node's `media` key (stripped from stored content first, like classes),
  and both engines only print them. Pages carry the tag `asset:<id>`, purged when the file changes.
- A missing file prints nothing. A library that cannot be read fails the page rather than caching it without its
  pictures.
- **An image needs an alternative text or the decorative mark to be published or scheduled.** Drafts are saved as
  they are.

### Storage

Originals and renditions live under `RUBREL_MEDIA_DIR` behind `media.Storage`. S3-compatible storage is a second
implementation, to write before multi-server hosting.

## Consequences

- One binary is enough to develop and run a small site. Without imgproxy there is no WebP or AVIF, a GIF shows its
  first frame, and a 50-megapixel image costs about 200 MB of memory while it is resized.
- The application serves files, against the letter of Technical.md; the re-encoding, the sandbox headers and the
  optional media origin are what replace that rule. imgproxy and a CDN remain the production setup.
- Sensitive zones: handling of uploaded files, permissions, a data migration.
