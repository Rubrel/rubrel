// Links in block props come from editors and agents: only web, mail and relative URLs are
// rendered, so a "javascript:" or "data:" value can never become a live link.
const ALLOWED = /^(https?:\/\/|mailto:|\/(?!\/)|#)/i;

export function safeUrl(value: unknown): string | null {
  if (typeof value !== "string") return null;
  const url = value.trim();
  return url !== "" && ALLOWED.test(url) ? url : null;
}
