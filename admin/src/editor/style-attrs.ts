import type { Attributes } from "@tiptap/core";
import { fromStored, toStored } from "./styles/style";
import { styleFeatures, supportsOf } from "./styles/supports";
import { NAME_PATTERN, parseValue } from "./styles/value";

// The style attributes of a block node (ADR 0042, docs/specs/Block-styles.md section 4), generated
// from its supports: `style`, `align`, `className` and `anchor`. They have their own parse and render
// functions: pasted HTML never brings a style or a class in as it is, only a shape the grammar allows,
// and a pasted anchor is dropped (anchors stay unique, so copies never keep one).

export const CLASS_NAME = /^[a-z][a-z0-9_-]{0,39}$/;
export const ALIGNMENTS = ["content", "wide", "full"] as const;

// A stored style, cleaned: only style features, each value written in the grammar of values.
function cleanStyle(raw: string | null): Record<string, unknown> | null {
  if (!raw) return null;
  try {
    const values = fromStored(JSON.parse(raw));
    const clean = Object.entries(values).map(([feature, perBreakpoint]) => [
      feature,
      Object.fromEntries(
        Object.entries(perBreakpoint ?? {}).filter(
          ([bp, value]) => NAME_PATTERN.test(bp) && parseValue(value),
        ),
      ),
    ]);
    return toStored(Object.fromEntries(clean));
  } catch {
    return null;
  }
}

const cleanClasses = (raw: string | null): string | null => {
  const names = (raw ?? "")
    .split(/\s+/)
    .filter((name) => CLASS_NAME.test(name) && !name.startsWith("rubrel-"));
  return names.length > 0 ? names.slice(0, 4).join(" ") : null;
};

// Takes anything that declares supports: a block schema, or a text node's own declaration.
export function styleAttributes(schema: { "x-rubrel": { supports?: unknown } }): Attributes {
  const supports = supportsOf(schema);
  const attributes: Attributes = {};
  if (styleFeatures(supports).some((feature) => !feature.startsWith("align."))) {
    attributes.style = {
      default: null,
      parseHTML: (element: HTMLElement) => cleanStyle(element.getAttribute("data-style")),
      renderHTML: (attrs: Record<string, unknown>) =>
        attrs.style ? { "data-style": JSON.stringify(attrs.style) } : {},
    };
  }
  if (supports.has("align.wide") || supports.has("align.full")) {
    attributes.align = {
      default: null,
      parseHTML: (element: HTMLElement) => {
        const align = element.getAttribute("data-align-width");
        return align === "wide" || align === "full" ? align : null;
      },
      renderHTML: (attrs: Record<string, unknown>) =>
        attrs.align ? { "data-align-width": String(attrs.align) } : {},
    };
  }
  // A block that supports styles can take one of the theme's block styles (section 2).
  if (schema["x-rubrel"].supports !== undefined) {
    attributes.variant = {
      default: null,
      parseHTML: (element: HTMLElement) => {
        const variant = element.getAttribute("data-variant");
        return variant && NAME_PATTERN.test(variant) ? variant : null;
      },
      renderHTML: (attrs: Record<string, unknown>) =>
        attrs.variant ? { "data-variant": String(attrs.variant) } : {},
    };
  }
  if (supports.has("className")) {
    attributes.className = {
      default: null,
      parseHTML: (element: HTMLElement) => cleanClasses(element.getAttribute("data-class-name")),
      renderHTML: (attrs: Record<string, unknown>) =>
        attrs.className ? { "data-class-name": String(attrs.className) } : {},
    };
  }
  if (supports.has("anchor")) {
    attributes.anchor = {
      default: null,
      parseHTML: () => null,
      // Two blocks never share an anchor, so splitting one does not copy it.
      keepOnSplit: false,
      renderHTML: (attrs: Record<string, unknown>) =>
        attrs.anchor ? { "data-anchor": String(attrs.anchor) } : {},
    };
  }
  return attributes;
}
