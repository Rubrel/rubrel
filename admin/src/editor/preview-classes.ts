import type { StylesRuntime } from "./canvas-styles";

// The static rendering of a pattern carries each block's style attributes but no classes, so they
// are added to it here, as the canvas does (ADR 0042, ADR 0048).

const json = (value: string | undefined): unknown => {
  try {
    return value ? JSON.parse(value) : null;
  } catch {
    return null;
  }
};

type Target = { element: Element; type: string; attrs: Record<string, unknown> };

// The blocks of a rendering: the theme's components (marked by PatternPreview.tsx) and the elements
// the editor's own structure renders.
function targets(root: HTMLElement): Target[] {
  const themed = [...root.querySelectorAll<HTMLElement>("[data-render]")].flatMap((box) => {
    const element = box.firstElementChild;
    const attrs = json(box.dataset.attrs) as Record<string, unknown> | null;
    return element && attrs ? [{ element, type: box.dataset.render ?? "", attrs }] : [];
  });
  const native = [...root.querySelectorAll<HTMLElement>("[data-block], p, h1, h2, h3")]
    .filter((element) => !element.closest("[data-render]"))
    .map((element) => {
      const { block, style, variant, alignWidth, className } = element.dataset;
      const type = block ?? (element.tagName === "P" ? "paragraph" : "heading");
      return { element, type, attrs: { style: json(style), variant, align: alignWidth, className } };
    });
  return [...themed, ...native];
}

export function applyClasses(root: HTMLElement, styles: StylesRuntime): void {
  for (const { element, type, attrs } of targets(root)) {
    const classes = styles.resolve(styles.config, type, attrs, "base");
    element.classList.add(`rubrel-block-${type}`, ...classes);
  }
}
