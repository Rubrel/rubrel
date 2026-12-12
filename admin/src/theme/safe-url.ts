// Links in block props come from editors and agents: only web, mail and relative URLs are
// rendered, so a "javascript:" or "data:" value can never become a live link.
// A path may not start with "//" or "/\": browsers read both as a link to another host.
const ALLOWED = /^(https?:\/\/|mailto:|\/(?![/\\])|#)/i;
// Browsers drop tabs and line breaks inside a URL, so "/<tab>/evil.test" would become "//evil.test".
// eslint-disable-next-line no-control-regex -- control characters are exactly what is refused
const CONTROL = /[\u0000-\u001f\u007f]/;

export function safeUrl(value: unknown): string | null {
  if (typeof value !== "string") return null;
  const url = value.trim();
  return url !== "" && ALLOWED.test(url) && !CONTROL.test(url) ? url : null;
}

// Absolute web links leave the site: the new page gets no handle on this one and no referrer.
// Relative, anchor and mail links stay plain. Computed when rendering, never stored, so a rel or a
// target pasted from another page cannot reach the front.
export function linkRel(href: string): string | null {
  return /^https?:\/\//i.test(href) ? "noopener noreferrer" : null;
}
