import { RULES } from "./rules";
import type { Feature } from "./supports";

// A block's stored style flattened by feature (core/styles.Style): each feature maps breakpoint names
// to raw values. "base" is no minimum width. Unknown breakpoint names are kept, as storage must.
export const BASE = "base";
export type StyleValues = Partial<Record<Feature, Record<string, string>>>;

type Raw = Record<string, unknown>;
const isObject = (value: unknown): value is Raw =>
  typeof value === "object" && value !== null && !Array.isArray(value);

// A value is a string (short for {base: value}) or an object of breakpoint names to strings.
function readValue(raw: unknown): Record<string, string> | null {
  if (typeof raw === "string") return { [BASE]: raw };
  if (!isObject(raw)) return null;
  const entries = Object.entries(raw).filter(
    (entry): entry is [string, string] => typeof entry[1] === "string",
  );
  return entries.length > 0 ? Object.fromEntries(entries) : null;
}

// Flattens the nested object of urn:rubrel:schema:block-style. What is not a style feature is left
// out: pasted or hand-written JSON never reaches the resolver as it is.
export function fromStored(raw: unknown, prefix = ""): StyleValues {
  const out: StyleValues = {};
  if (!isObject(raw)) return out;
  for (const [key, value] of Object.entries(raw)) {
    const path = prefix ? `${prefix}.${key}` : key;
    if (path in RULES) {
      const values = readValue(value);
      if (values) out[path as Feature] = values;
    } else {
      Object.assign(out, fromStored(value, path));
    }
  }
  return out;
}

// The nested stored form, with plain values where only base is set (Style.MarshalJSON), or null for
// an empty style: unset is absent.
export function toStored(values: StyleValues): Raw | null {
  const root: Raw = {};
  for (const [feature, perBreakpoint] of Object.entries(values)) {
    if (!perBreakpoint || Object.keys(perBreakpoint).length === 0) continue;
    const parts = feature.split(".");
    let node = root;
    for (const part of parts.slice(0, -1)) {
      node = (node[part] ??= {}) as Raw;
    }
    const keys = Object.keys(perBreakpoint);
    node[parts[parts.length - 1] as string] =
      keys.length === 1 && keys[0] === BASE ? perBreakpoint[BASE] : { ...perBreakpoint };
  }
  return Object.keys(root).length > 0 ? root : null;
}

// A copy with the value of a feature at a breakpoint set, or removed when `value` is null (reset
// deletes the key; nothing ever stores a default).
export function withValue(
  values: StyleValues,
  feature: Feature,
  breakpoint: string,
  value: string | null,
): StyleValues {
  const others = Object.entries(values[feature] ?? {}).filter(([bp]) => bp !== breakpoint);
  const perBreakpoint = Object.fromEntries(value === null ? others : [...others, [breakpoint, value]]);
  const rest = Object.entries(values).filter(([key]) => key !== feature);
  return Object.fromEntries(
    Object.keys(perBreakpoint).length === 0 ? rest : [...rest, [feature, perBreakpoint]],
  );
}

// The value in force at a breakpoint and the key it comes from: the nearest key at or below it, going
// down through `order` (base first, then the theme's breakpoints ascending). Null when none is set.
export function valueAt(
  perBreakpoint: Record<string, string> | undefined,
  order: readonly string[],
  breakpoint: string,
): { value: string; origin: string } | null {
  const from = order.indexOf(breakpoint);
  for (let index = from < 0 ? 0 : from; index >= 0; index--) {
    const origin = order[index] as string;
    const value = perBreakpoint?.[origin];
    if (value !== undefined) return { value, origin };
  }
  return null;
}

// The style with the theme's renames applied (ADR 0043: "Renames declared in `renamed` are applied
// when content is read and when it is saved again"): breakpoint keys and token names. No chains: a
// name is renamed once.
export function applyRenames(
  values: StyleValues,
  renamed: { breakpoints: Record<string, string>; tokens: Record<string, string> },
): StyleValues {
  return Object.fromEntries(
    Object.entries(values).map(([feature, perBreakpoint]) => [
      feature,
      Object.fromEntries(
        Object.entries(perBreakpoint ?? {}).map(([bp, value]) => [
          renamed.breakpoints[bp] ?? bp,
          renamed.tokens[value] ?? value,
        ]),
      ),
    ]),
  );
}
