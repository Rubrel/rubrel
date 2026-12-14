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
