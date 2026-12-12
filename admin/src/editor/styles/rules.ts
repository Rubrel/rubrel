import type { Feature } from "./supports";

// How each stored feature renders (core/styles/css.go presets and style.go styleRules): the class
// stem, the CSS properties it sets (logical ones, so right-to-left locales mirror), a selector
// suffix (links are styled through the block's descendants), and where its values come from: a
// token scale of styles.json, or a fixed list of keywords.
export type Rule = {
  stem: string;
  props: readonly string[];
  suffix: string;
  scale?: string;
  keywords?: readonly string[];
};

const WIDTHS = ["25%", "50%", "75%", "100%"] as const;
const rule = (
  stem: string,
  props: string[],
  source: { scale: string } | { keywords: readonly string[] },
  suffix = "",
): Rule => ({
  stem,
  props,
  suffix,
  ...source,
});

export const RULES: Partial<Record<Feature, Rule>> = {
  "spacing.padding.top": rule("padding-top", ["padding-block-start"], { scale: "spacing" }),
  "spacing.padding.right": rule("padding-right", ["padding-inline-end"], { scale: "spacing" }),
  "spacing.padding.bottom": rule("padding-bottom", ["padding-block-end"], { scale: "spacing" }),
  "spacing.padding.left": rule("padding-left", ["padding-inline-start"], { scale: "spacing" }),
  "spacing.margin.top": rule("margin-top", ["margin-block-start"], { scale: "spacing" }),
  "spacing.margin.right": rule("margin-right", ["margin-inline-end"], { scale: "spacing" }),
  "spacing.margin.bottom": rule("margin-bottom", ["margin-block-end"], { scale: "spacing" }),
  "spacing.margin.left": rule("margin-left", ["margin-inline-start"], { scale: "spacing" }),
  "spacing.blockGap": rule("gap", ["gap", "--rubrel-block-gap"], { scale: "spacing" }),
  "dimensions.minHeight": rule("min-height", ["min-block-size"], { scale: "spacing" }),
  "dimensions.width": rule("width", ["inline-size"], { keywords: WIDTHS }),
  "typography.fontSize": rule("font-size", ["font-size"], { scale: "fontSize" }),
  "typography.lineHeight": rule("line-height", ["line-height"], { scale: "lineHeight" }),
  "typography.fontFamily": rule("font-family", ["font-family"], { scale: "fontFamily" }),
  "typography.letterCase": rule("case", ["text-transform"], {
    keywords: ["none", "upper", "lower", "capitalize"],
  }),
  "color.text": rule("color", ["color"], { scale: "color" }),
  "color.background": rule("bg", ["background-color"], { scale: "color" }),
  "color.link": rule("link", ["color"], { scale: "color" }, " a"),
  "border.width": rule("border-width", ["border-width"], { scale: "borderWidth" }),
  "border.style": rule("border-style", ["border-style"], { keywords: ["solid", "dashed", "dotted"] }),
  "border.color": rule("border-color", ["border-color"], { scale: "color" }),
  "border.radius": rule("radius", ["border-radius"], { scale: "radius" }),
  shadow: rule("shadow", ["box-shadow"], { scale: "shadow" }),
};

// The features that take custom values, with the group of styles.json "custom" that switches them on
// (core/styles style.go styleRules): colours take a hexadecimal colour, the others a length.
export const CUSTOM: Partial<Record<Feature, { group: string; color?: boolean }>> = {
  ...Object.fromEntries(
    ["padding.top", "padding.right", "padding.bottom", "padding.left"].map((k) => [
      `spacing.${k}`,
      { group: "spacing" },
    ]),
  ),
  ...Object.fromEntries(
    ["margin.top", "margin.right", "margin.bottom", "margin.left"].map((k) => [
      `spacing.${k}`,
      { group: "spacing" },
    ]),
  ),
  "spacing.blockGap": { group: "spacing" },
  "dimensions.minHeight": { group: "dimensions" },
  "dimensions.width": { group: "dimensions" },
  "typography.fontSize": { group: "typography" },
  "color.text": { group: "color", color: true },
  "color.background": { group: "color", color: true },
  "color.link": { group: "color", color: true },
  "border.width": { group: "border" },
  "border.color": { group: "border", color: true },
  "border.radius": { group: "border" },
};

// Keywords whose CSS differs from the stored word.
export const KEYWORD_CSS: Record<string, string> = { upper: "uppercase", lower: "lowercase" };

// The custom property holding a token ("--rubrel-spacing-space-4"; "fontSize" is "font-size").
export const tokenProperty = (scale: string, name: string): string =>
  `--rubrel-${scale.replace(/[A-Z]/g, (c) => `-${c.toLowerCase()}`)}-${name}`;
