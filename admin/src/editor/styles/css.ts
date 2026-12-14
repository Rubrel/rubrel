import { breakpointNames, isResponsive, SCALES, type StylesConfig } from "./config";
import { presetClass } from "./resolve";
import { KEYWORD_CSS, RULES, tokenProperty, type Rule } from "./rules";
import { BASE, type StyleValues } from "./style";
import { FEATURES, type Feature } from "./supports";

// The TypeScript twin of core/styles.Generate: the theme's stylesheet written from styles.json, for
// the canvas. A test checks it byte for byte against the file Go generates (themes/demo/generated),
// so the canvas and the published page cannot drift apart.

export const LAYER_ORDER =
  "@layer rubrel.theme, rubrel.defaults, rubrel.variants, rubrel.presets, rubrel.custom;";

// A valid stored value of a feature as CSS: a keyword, or the custom property of a token.
function cssValue(rule: Rule, raw: string): string {
  if (rule.keywords?.includes(raw)) return KEYWORD_CSS[raw] ?? raw;
  return `var(${tokenProperty(rule.scale as string, raw)})`;
}

const styled = (feature: Feature): feature is keyof typeof RULES => feature in RULES;

function writeRoot(config: StylesConfig): string {
  let out = ":root{";
  for (const scale of SCALES) {
    for (const token of config.tokens[scale] ?? [])
      out += `${tokenProperty(scale, token.name)}:${token.value};`;
  }
  return `${out}--rubrel-content-size:${config.layout.content};--rubrel-wide-size:${config.layout.wide}}\n`;
}

// One rule per preset value of every feature, for one breakpoint. Only responsive features get rules
// at a breakpoint other than base.
function writePresets(config: StylesConfig, breakpoint: string): string {
  let out = "";
  for (const feature of FEATURES) {
    const rule = styled(feature) ? RULES[feature] : undefined;
    if (!rule || (breakpoint !== BASE && !isResponsive(config, feature))) continue;
    const values = rule.scale
      ? (config.tokens[rule.scale] ?? []).map((token) => token.name)
      : (rule.keywords ?? []);
    for (const value of values) {
      const declarations = rule.props.map((prop) => `${prop}:${cssValue(rule, value)}`).join(";");
      out += `.${presetClass(feature as keyof typeof RULES, breakpoint, value)}${rule.suffix}{${declarations}}\n`;
    }
  }
  return out;
}

// A theme default or block style as rules on a selector, base first, then each breakpoint in
// ascending order inside its media query.
function writeStyle(config: StylesConfig, selector: string, style: StyleValues, media: boolean): string {
  let out = writeRules(selector, style, BASE);
  for (const bp of media ? config.breakpoints : []) {
    const inner = writeRules(selector, style, bp.name);
    if (inner !== "") out += `@media (min-width:${bp.minWidth}){\n${inner}}\n`;
  }
  return out;
}

function writeRules(selector: string, style: StyleValues, breakpoint: string): string {
  const bySuffix = new Map<string, string[]>();
  for (const feature of FEATURES) {
    const raw = style[feature]?.[breakpoint];
    const rule = styled(feature) ? RULES[feature] : undefined;
    if (raw === undefined || !rule) continue;
    const declarations = bySuffix.get(rule.suffix) ?? [];
    for (const prop of rule.props) declarations.push(`${prop}:${cssValue(rule, raw)}`);
    bySuffix.set(rule.suffix, declarations);
  }
  return [...bySuffix]
    .map(([suffix, declarations]) => `${selector}${suffix}{${declarations.join(";")}}\n`)
    .join("");
}

const sorted = <T>(record: Record<string, T>) => Object.keys(record).sort();

// `media: false` is the editor's copy: no breakpoint rules, since the canvas applies the values of the
// active breakpoint as base classes and a media query would answer to the admin window's width.
export function generateCss(config: StylesConfig, media = true): string {
  let css = `${LAYER_ORDER}\n@layer rubrel.defaults {\n${writeRoot(config)}`;
  for (const name of sorted(config.blocks)) {
    const style = config.blocks[name]?.style;
    if (style) css += writeStyle(config, `.rubrel-block-${name}`, style, media);
  }
  css += "}\n@layer rubrel.variants {\n";
  for (const name of sorted(config.blocks)) {
    for (const variant of config.blocks[name]?.styles ?? []) {
      if (variant.style)
        css += writeStyle(config, `.rubrel-block-${name}.rubrel-style-${variant.name}`, variant.style, media);
    }
  }
  css += `}\n@layer rubrel.presets {\n${writePresets(config, BASE)}`;
  css += ".rubrel-align-wide{max-inline-size:var(--rubrel-wide-size);margin-inline:auto}\n";
  css += ".rubrel-align-full{max-inline-size:none}\n";
  for (const bp of media ? breakpointNames(config) : []) {
    const minWidth = config.breakpoints.find((candidate) => candidate.name === bp)?.minWidth;
    css += `@media (min-width:${minWidth}){\n${writePresets(config, bp)}}\n`;
  }
  return `${css}}\n`;
}
