import { createElement } from "react";
import { createRoot } from "react-dom/client";
import { ThemeBlock } from "./theme-block-view";
import { installThemeCss } from "./theme-css";
import type { BlockHandle, MountInput } from "./theme-views";

// The canvas code for theme blocks (ADR 0041), a chunk of its own: React rendering of the theme's
// components in the admin document, one root per block, and the styles scoped under the canvas.

export function mountBlock(container: HTMLElement, input: MountInput): BlockHandle {
  const root = createRoot(container);
  const show = (attrs: Record<string, unknown>) => root.render(createElement(ThemeBlock, { attrs, input }));
  show(input.node.attrs);
  return { update: (node) => show(node.attrs), unmount: () => root.unmount() };
}

export const installCss = installThemeCss;
