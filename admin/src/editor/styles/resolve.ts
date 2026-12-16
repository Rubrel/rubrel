import { customRule } from "./custom";
import { breakpointNames, hasToken, isResponsive, type StylesConfig } from "./config";
import { RULES } from "./rules";
import { applyRenames, BASE, fromStored, valueAt, type StyleValues } from "./style";
import { FEATURES } from "./supports";
import { NAME_PATTERN } from "./value";

// The TypeScript twin of the view builder's resolver (docs/specs/Block-styles.md section 5): a block's
// stored attributes become the class list its element carries. Nothing renders as a style attribute.
// The Go twin, core/styles/resolve.go, reads the same corpus, testdata/styles/resolve.json; the public
// site prints Go's classes, and this one serves the canvas.

export const CLASS_NAME_PATTERN = /^[a-z][a-z0-9_-]{0,39}$/;
const MAX_CLASSES = 4;

// The class a preset value renders as (core/styles.PresetClass): "rubrel-padding-top-space-4",
// "rubrel-md-padding-top-space-8", "rubrel-width-50".
export function presetClass(feature: keyof typeof RULES, breakpoint: string, value: string): string {
  const name = value.replace(/%$/, "");
  const stem = (RULES[feature] as NonNullable<(typeof RULES)[typeof feature]>).stem;
  return breakpoint === BASE ? `rubrel-${stem}-${name}` : `rubrel-${breakpoint}-${stem}-${name}`;
}

// Whether a stored value is a preset of this theme for the feature: a token of its scale or one of
// its keywords. Custom values and unknown names are not (see customClass).
export function isPreset(config: StylesConfig, feature: keyof typeof RULES, value: string): boolean {
  const rule = RULES[feature];
  if (!rule) return false;
  return rule.scale ? hasToken(config, rule.scale, value) : (rule.keywords?.includes(value) ?? false);
}

export type BlockStyleAttrs = {
  style?: unknown;
  variant?: unknown;
  className?: unknown;
  align?: unknown;
};

const text = (value: unknown): string | null => (typeof value === "string" ? value : null);

const variantClass = (config: StylesConfig, block: string, variant: string | null): string[] =>
  variant &&
  NAME_PATTERN.test(variant) &&
  config.blocks[block]?.styles?.some((style) => style.name === variant)
    ? [`rubrel-style-${variant}`]
    : [];

// The preset classes of a stored style: features in the inspector's order, base first, then the
// breakpoints in the theme's ascending order. A breakpoint key counts only for a responsive feature
// and a breakpoint the theme has.
// With `at`, the canvas form: the value in force at that breakpoint as one base class, no breakpoint
// classes, because the editor's copy of the stylesheet has no media queries (section 4, "Editing per
// breakpoint").
function presetClasses(
  config: StylesConfig,
  style: unknown,
  at: string | undefined,
  sink: Map<string, string> | undefined,
): string[] {
  const values: StyleValues = applyRenames(fromStored(style), config.renamed);
  const breakpoints = breakpointNames(config);
  return FEATURES.flatMap((feature) => {
    const perBreakpoint = values[feature];
    if (!perBreakpoint || !(feature in RULES)) return [];
    const styled = feature as keyof typeof RULES;
    if (at !== undefined) {
      const order = isResponsive(config, feature) ? [BASE, ...breakpoints] : [BASE];
      const found = valueAt(perBreakpoint, order, order.includes(at) ? at : BASE);
      if (!found) return [];
      return isPreset(config, styled, found.value)
        ? [presetClass(styled, BASE, found.value)]
        : customClass(config, styled, BASE, found.value, sink);
    }
    const allowed = [BASE, ...(isResponsive(config, feature) ? breakpoints : [])];
    return allowed.flatMap((bp) => {
      const value = perBreakpoint[bp];
      if (value === undefined) return [];
      return isPreset(config, styled, value)
        ? [presetClass(styled, bp, value)]
        : customClass(config, styled, bp, value, sink);
    });
  });
}

// The class of a custom value; its rule goes to `sink` (the canvas installs it), which has no media
// queries at the base breakpoint. Without a sink (the static render) the class is still named.
function customClass(
  config: StylesConfig,
  feature: keyof typeof RULES,
  breakpoint: string,
  value: string,
  sink: Map<string, string> | undefined,
): string[] {
  const rule = customRule(config, feature, breakpoint, value, breakpoint !== BASE);
  if (!rule) return [];
  sink?.set(rule.class, rule.css);
  return [rule.class];
}

const ownClasses = (value: unknown, taken: string[]): string[] =>
  (text(value) ?? "")
    .split(/\s+/)
    .filter(Boolean)
    .slice(0, MAX_CLASSES)
    .filter(
      (name, index, all) =>
        CLASS_NAME_PATTERN.test(name) &&
        !name.startsWith("rubrel-") &&
        all.indexOf(name) === index &&
        !taken.includes(name),
    );

// The classes of a block, in a fixed order: its block style, its presets, its alignment, its own
// classes. An unknown token, breakpoint or class is dropped, never written.
export function resolveClasses(
  config: StylesConfig,
  block: string,
  attrs: BlockStyleAttrs,
  at?: string,
  sink?: Map<string, string>,
): string[] {
  const align = text(attrs.align);
  const classes = [
    ...variantClass(config, block, text(attrs.variant)),
    ...presetClasses(config, attrs.style, at, sink),
    ...(align === "wide" || align === "full" ? [`rubrel-align-${align}`] : []),
  ];
  return [...classes, ...ownClasses(attrs.className, classes)];
}
