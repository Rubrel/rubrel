import { useLayoutEffect, type FocusEvent } from "react";

// Lot A: WAI-ARIA toolbar pattern. A toolbar is one tab stop: the button focused last (or the first
// one) has tabindex 0, the others -1, and the arrow keys, Home and End move between them.

// Buttons of the toolbar itself, not those of a menu it opened.
const ITEMS = "button:not([role=menuitem])";
const last = new WeakMap<HTMLElement, HTMLElement>();

export function toolbarItems(bar: HTMLElement): HTMLButtonElement[] {
  return [...bar.querySelectorAll<HTMLButtonElement>(ITEMS)].filter((button) => !button.disabled);
}

function updateTabStops(bar: HTMLElement) {
  const items = toolbarItems(bar);
  const remembered = last.get(bar);
  const stop = remembered && items.includes(remembered as HTMLButtonElement) ? remembered : items[0];
  bar.querySelectorAll<HTMLButtonElement>(ITEMS).forEach((button) => {
    button.tabIndex = button === stop ? 0 : -1;
  });
}

// Keeps one tab stop after every render: buttons come, go and get disabled as the block changes.
export function useRovingTabStops(bar: HTMLElement | null) {
  useLayoutEffect(() => {
    if (bar) updateTabStops(bar);
  });
}

// onFocus handler of the toolbar: the focused button becomes its tab stop.
export function rememberFocus(event: FocusEvent<HTMLElement>) {
  const bar = event.currentTarget;
  if (event.target instanceof HTMLButtonElement && toolbarItems(bar).includes(event.target)) {
    last.set(bar, event.target);
    updateTabStops(bar);
  }
}

// The item to focus for a key, in a list of items: previous and next (with wrapping when `wrap`),
// first and last. Undefined for any other key.
export function itemFor<T>(
  items: T[],
  current: number,
  key: string,
  previous: string,
  next: string,
  wrap = false,
) {
  const count = items.length;
  if (key === "Home") return items[0];
  if (key === "End") return items[count - 1];
  if (key !== previous && key !== next) return undefined;
  const index = current + (key === next ? 1 : -1);
  return wrap ? items[(index + count) % count] : items[index];
}
