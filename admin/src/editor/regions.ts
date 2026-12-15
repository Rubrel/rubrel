import type { KeyboardEvent } from "react";
import { w, type WordKey } from "./words";

// Moving between the editor's regions from the keyboard (K4, G20, E16): the top bar, the open side
// panel, the page, the settings sidebar and the block path. Control+backquote goes to the next,
// with Shift to the previous; Control+Alt+N and Control+Alt+P do the same where the backquote is
// hard to type. The regions are the elements marked data-region, in the order of the page.
export const REGION_KEYS = ["Control+`", "Control+Shift+`", "Control+Alt+N", "Control+Alt+P"];

// A region is named for assistive technologies; the page's is "page", where typing goes.
export const regionAttributes = (name: WordKey, kind = "") => ({
  "data-region": kind,
  "aria-label": w(name),
  tabIndex: -1,
});

// +1 for the next region, -1 for the previous, 0 for any other key.
export function regionStep(event: KeyboardEvent): -1 | 0 | 1 {
  if (!event.ctrlKey || event.metaKey) return 0;
  if (event.code === "Backquote" && !event.altKey) return event.shiftKey ? -1 : 1;
  if (event.altKey && !event.shiftKey && event.code === "KeyN") return 1;
  if (event.altKey && !event.shiftKey && event.code === "KeyP") return -1;
  return 0;
}

const FOCUSABLE = "[tabindex='0'], button:not([tabindex='-1']), input, select, textarea, a[href]";

// Moves the focus to the region after (or before) the one holding it, wrapping around. The page
// takes the focus itself, to type at once; any other region its first control, or the region.
export function goToRegion(root: HTMLElement, step: 1 | -1, focusPage: () => void) {
  const regions = [...root.querySelectorAll<HTMLElement>("[data-region]")].filter((region) => !region.hidden);
  if (regions.length === 0) return;
  const current = regions.findIndex((region) => region.contains(document.activeElement));
  const next = regions[(current + step + regions.length) % regions.length];
  if (!next) return;
  if (next.dataset.region === "page") return focusPage();
  (next.querySelector<HTMLElement>(FOCUSABLE) ?? next).focus();
}
