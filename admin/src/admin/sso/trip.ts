import { ApiError, request } from "../api";
import { KEPT, takeAnswer } from "./answer";
import { w } from "./sso-words";

// The trip to the sign-in provider and back (ADR 0097), to sign in or to link one's account. The handle stays
// in this tab, so that the answer of the provider serves no other browser.

const TRIPS = { "in.": "/auth/sso", "link.": "/admin/sso" } as const;

// Leaves for the provider. The page may ask first whether to give unsaved work up.
export async function depart(purpose: keyof typeof TRIPS) {
  const { url, handle } = await request<{ url: string; handle: string }>(
    "POST",
    `${TRIPS[purpose]}/start`,
    {},
  );
  sessionStorage.setItem(KEPT, JSON.stringify({ handle, hash: location.hash }));
  location.assign(url);
}

// Gives the server what the provider sent back, or returns nothing when nobody comes back. What the provider
// says of an error is not shown: anyone can write it in an address.
export function arrive(purpose: keyof typeof TRIPS) {
  const answer = takeAnswer(purpose);
  if (!answer) return;
  const { query, kept } = answer;
  const [state, code] = [query.get("state"), query.get("code")];
  if (!kept || !code) return Promise.reject(new ApiError(0, w(kept ? "back.cancelled" : "back.lost")));
  const back = { state, code, handle: kept.handle };
  return request<{ challenge: string } | undefined>("POST", TRIPS[purpose], back);
}
