import { useEffect, useLayoutEffect, useRef, type RefObject } from "react";

// One placement behaviour for every floating surface (menus, popovers, the quick inserter): beside
// its anchor on the preferred side, on the other one when there is no room, shifted to stay in the
// window, its height capped with a scroll of its own, and following the anchor through scrolls and
// resizes. It is shown in the browser's top layer (a manual popover), so no scrolling panel clips it
// and no transformed ancestor moves it; it stays where it is in the DOM, for focus and keys.

export type Box = { top: number; left: number; bottom: number; right: number };
export type Anchor = () => Box | null | undefined;
export type Placing = {
  // "bottom" flips above the anchor and "top" below it; "right" (a menu beside its button) flips to
  // its left.
  side?: "top" | "bottom" | "right";
  // Which edges line up, under or above the anchor.
  align?: "start" | "end";
  gap?: number;
};
type Size = { width: number; height: number };

const MARGIN = 8;
// The least height worth opening in: under it the surface covers its anchor instead.
const LEAST = 160;

const within = (value: number, size: number, room: number) =>
  Math.max(MARGIN, Math.min(value, room - size - MARGIN));

// A menu beside its button: after it, or before it without room.
function beside(anchor: Box, size: Size, view: Size, gap: number) {
  const after = anchor.right + gap;
  const before = anchor.left - gap - size.width;
  return {
    left: within(
      after + size.width <= view.width - MARGIN || before < MARGIN ? after : before,
      size.width,
      view.width,
    ),
    top: within(anchor.top, size.height, view.height),
    height: size.height,
  };
}

export function place(anchor: Box, size: Size, view: Size, options: Placing = {}) {
  const { side = "bottom", align = "start", gap = 4 } = options;
  const width = Math.min(size.width, view.width - 2 * MARGIN);
  const most = view.height - 2 * MARGIN;
  if (side === "right") return beside(anchor, { width, height: Math.min(size.height, most) }, view, gap);
  const below = view.height - MARGIN - anchor.bottom - gap;
  const above = anchor.top - gap - MARGIN;
  const down =
    side === "top"
      ? size.height > above && (size.height <= below || below > above)
      : size.height <= below || (size.height > above && below >= above);
  const height = Math.min(size.height, most, Math.max(down ? below : above, LEAST));
  return {
    left: within(align === "end" ? anchor.right - width : anchor.left, width, view.width),
    top: within(down ? anchor.bottom + gap : anchor.top - gap - height, height, view.height),
    height,
  };
}

// Keeps an element placed while it is open. Returns how to stop.
function float(element: HTMLElement, read: () => { anchor: Anchor; options: Placing }) {
  element.classList.add("rubrel-floating");
  element.popover = "manual";
  element.showPopover?.();
  let seen = "";
  let frame = 0;
  const update = (force: boolean) => {
    const { anchor, options } = read();
    const box = anchor();
    if (!box) return;
    const view = document.documentElement;
    const key = () =>
      [
        box.top,
        box.left,
        box.bottom,
        box.right,
        view.clientWidth,
        view.clientHeight,
        element.offsetHeight,
        element.scrollHeight,
      ].join();
    if (!force && key() === seen) return;
    // Measured as the styles alone would size it, then capped; the lists keep their scroll.
    const scrolled = [element, ...element.querySelectorAll("*")]
      .filter((node) => node.scrollTop > 0)
      .map((node) => [node, node.scrollTop] as const);
    Object.assign(element.style, { maxHeight: "", top: "0px", left: "0px" });
    const size = { width: element.offsetWidth, height: element.offsetHeight };
    const at = place(box, size, { width: view.clientWidth, height: view.clientHeight }, options);
    Object.assign(element.style, {
      top: `${Math.round(at.top)}px`,
      left: `${Math.round(at.left)}px`,
      maxHeight: at.height < size.height ? `${Math.floor(at.height)}px` : "",
    });
    for (const [node, top] of scrolled) node.scrollTop = top;
    seen = key();
  };
  // An anchor moves for many reasons (scroll, resize, typing, a toolbar that follows): it is read
  // once a frame, only while something floats, and nothing is written unless it moved.
  const tick = () => {
    update(false);
    frame = requestAnimationFrame(tick);
  };
  frame = requestAnimationFrame(tick);
  return { element, update: () => update(true), stop: () => cancelAnimationFrame(frame) };
}

// Floats the element of `ref` while it is there, next to what `anchor` returns.
export function useFloating(ref: RefObject<HTMLElement | null>, anchor: Anchor, options: Placing = {}) {
  const latest = useRef({ anchor, options });
  const floating = useRef<ReturnType<typeof float> | null>(null);
  useLayoutEffect(() => {
    latest.current = { anchor, options };
    const element = ref.current;
    if ((floating.current?.element ?? null) !== element) {
      floating.current?.stop();
      floating.current = element ? float(element, () => latest.current) : null;
    }
    floating.current?.update();
  });
  useEffect(
    () => () => {
      floating.current?.stop();
      floating.current = null;
    },
    [],
  );
}

// The box of an element, or of the point a menu was asked at.
export const boxOf = (element: Element | null | undefined) => element?.getBoundingClientRect();
export const pointBox = (x: number, y: number): Box => ({ top: y, bottom: y, left: x, right: x });
