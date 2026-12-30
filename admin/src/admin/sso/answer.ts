// What the sign-in provider sent back in the address (ADR 0097), read as the page loads: it leaves the address
// and the history at once, as its code must not stay there, and the screen one was on comes back.

export const KEPT = "rubrel:sso";

export type Kept = { handle: string; hash: string };

let answer: { query: URLSearchParams; kept?: Kept } | undefined;

// Called once, before the first screen reads the address.
export function readAnswer() {
  const query = new URLSearchParams(location.search);
  if (!/^(in|link)\./.test(query.get("state") ?? "")) return;
  answer = { query, kept: JSON.parse(sessionStorage.getItem(KEPT) ?? "null") ?? undefined };
  sessionStorage.removeItem(KEPT);
  history.replaceState(null, "", location.pathname + (answer.kept?.hash ?? ""));
}

type Purpose = "in." | "link.";

// Whether an answer to a sign-in ("in.") or to a link ("link.") waits.
export const isBack = (purpose: Purpose) => !!answer?.query.get("state")?.startsWith(purpose);

// That answer, once.
export function takeAnswer(purpose: Purpose) {
  if (!isBack(purpose)) return;
  const taken = answer;
  answer = undefined;
  return taken;
}
