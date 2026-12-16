import { useLayoutEffect, useRef, type ReactNode } from "react";
import type { StylesRuntime } from "./canvas-styles";
import { applyClasses } from "./preview-classes";

// Fits a pattern preview to its card (ADR 0048): the page is laid out narrow, so its text stays
// legible, scaled to the card's width, and the card is as tall as the page.

// The width the pattern is laid out at (30rem), in CSS pixels.
const PAGE_WIDTH = 480;

export function Fitted(props: { styles: StylesRuntime | null; children: ReactNode }) {
  const frame = useRef<HTMLDivElement>(null);
  const { styles } = props;
  useLayoutEffect(() => {
    const box = frame.current;
    const page = box?.querySelector<HTMLElement>(".rubrel-preview-page");
    if (!box || !page) return;
    if (styles) applyClasses(page, styles);
    const fit = () => {
      if (box.clientWidth > 0) page.style.zoom = String(box.clientWidth / PAGE_WIDTH);
    };
    fit();
    const observer = typeof ResizeObserver === "function" ? new ResizeObserver(fit) : null;
    observer?.observe(box);
    return () => observer?.disconnect();
  });
  return (
    <div ref={frame} className="rubrel-preview-fit">
      {props.children}
    </div>
  );
}
