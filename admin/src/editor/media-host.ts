import type { Editor } from "@tiptap/core";
import type { PropertySchema } from "./schema";
import type { MediaFile, MediaHost, MediaKind } from "./types";

// What the media extension, its node views and the inspector share (ADR 0049).

// What an asset prop takes, by its schema.
export const mediaKind = (property?: PropertySchema): MediaKind => property?.["x-rubrel-accept"] ?? "file";

// The host's library, kept by the media extension; undefined without one.
export const mediaHost = (editor: Editor): MediaHost | undefined =>
  (editor.storage as { rubrelMedia?: { host?: MediaHost } }).rubrelMedia?.host;

// The props a chosen file sets: an image without an alternative of its own takes the file's.
export const chosen = (kind: MediaKind, attrs: Record<string, unknown>, file: MediaFile) => ({
  asset: file.id,
  ...(kind === "image" && !attrs.alt && file.alt ? { alt: file.alt } : {}),
});
