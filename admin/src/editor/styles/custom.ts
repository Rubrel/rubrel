import type { StylesConfig } from "./config";
import { CUSTOM, RULES } from "./rules";
import type { Feature } from "./supports";
import { formatValue, parseValue } from "./value";

// The TypeScript twin of core/styles custom.go (ADR 0042): the rule a custom value renders as. The
// class is named after its content ("rubrel-c-" and the FNV-1a hash of the rule body and breakpoint),
// so equal values share one rule. Both twins read testdata/styles/custom.json.

export type CustomRule = { class: string; css: string };

function fnv1a(text: string): string {
  let hash = 0x811c9dc5;
  for (let i = 0; i < text.length; i++) hash = Math.imul(hash ^ text.charCodeAt(i), 0x01000193) >>> 0;
  return hash.toString(16).padStart(8, "0");
}

// Why a value cannot be a custom value of the feature, or null: "format" (not a length or colour),
// "kind" (a length where a colour goes, or the reverse), "off" (the theme does not allow custom
// values here), "max" (longer than the theme's limit).
export type CustomProblem = "format" | "kind" | "off" | "max";

const pixels = (number: number, unit: string): number | null =>
  unit === "px" || number === 0 ? number : unit === "rem" || unit === "em" ? number * 16 : null;

export function customProblem(config: StylesConfig, feature: Feature, raw: string): CustomProblem | null {
  const value = parseValue(raw);
  const custom = CUSTOM[feature];
  if (!value || value.kind === "token") return "format";
  if (!custom || (value.kind === "color") !== !!custom.color) return "kind";
  if (config.custom[custom.group] !== true) return "off";
  const limit = parseValue(String(config.custom.maxLength ?? ""));
  if (value.kind === "length" && limit?.kind === "length") {
    const max = pixels(limit.number, limit.unit);
    const px = pixels(value.number, value.unit);
    if (max !== null && px !== null && Math.abs(px) > max) return "max";
  }
  return null;
}

// The rule of a custom value at a breakpoint, or null when it is not one the theme allows. `media`
// false leaves the breakpoint's media query out (the canvas shows one breakpoint at a time).
export function customRule(
  config: StylesConfig,
  feature: Feature,
  breakpoint: string,
  raw: string,
  media = true,
): CustomRule | null {
  const rule = RULES[feature as keyof typeof RULES];
  const value = parseValue(raw);
  const custom = CUSTOM[feature];
  if (!rule || !value || value.kind === "token" || !custom) return null;
  if ((value.kind === "color") !== !!custom.color || config.custom[custom.group] !== true) return null;
  const body = rule.props.map((prop) => `${prop}:${formatValue(value)}`).join(";");
  const name = `rubrel-c-${fnv1a(`${rule.suffix}{${body}}@${breakpoint}`)}`;
  let css = `.${name}${rule.suffix}{${body}}`;
  const bp = config.breakpoints.find((candidate) => candidate.name === breakpoint);
  if (media && bp) css = `@media (min-width:${bp.minWidth}){${css}}`;
  return { class: name, css: `@layer rubrel.custom{${css}}` };
}
