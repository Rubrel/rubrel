// Spec: F-EDIT-03, F-MED-06 (RGAA 1.1): which images of an entry would be published without an
// alternative text of their own. The library's text stands in for an empty one (theme/blocks.tsx), so
// the files named here still have to be asked about.

type Node = { type?: unknown; attrs?: Record<string, unknown>; content?: unknown };

const written = (value: unknown) => typeof value === "string" && value.trim() !== "";

// The asset of every image block, anywhere in the data, that is neither decorative nor described; an
// asset shown twice is listed twice.
export function undescribedImages(value: unknown): string[] {
  if (!value || typeof value !== "object") return [];
  const { type, attrs } = value as Node;
  const asset = attrs?.asset;
  if (type === "image" && written(asset)) {
    return attrs?.decorative === true || written(attrs?.alt) ? [] : [asset as string];
  }
  return Object.values(value).flatMap(undescribedImages);
}
