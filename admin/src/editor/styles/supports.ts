// Block supports (ADR 0042, docs/specs/Block-styles.md section 1): the style features a block schema
// takes in "x-rubrel.supports", read as Go's core/styles/supports.go reads them, so the editor and
// the server agree on what a block may carry.

// Every feature, in the inspector's order (the same list as core/styles.Features).
export const FEATURES = [
  "spacing.padding.top",
  "spacing.padding.right",
  "spacing.padding.bottom",
  "spacing.padding.left",
  "spacing.margin.top",
  "spacing.margin.right",
  "spacing.margin.bottom",
  "spacing.margin.left",
  "spacing.blockGap",
  "dimensions.minHeight",
  "dimensions.width",
  "typography.fontSize",
  "typography.lineHeight",
  "typography.fontFamily",
  "typography.letterCase",
  "textAlign",
  "color.text",
  "color.background",
  "color.link",
  "border.width",
  "border.style",
  "border.color",
  "border.radius",
  "shadow",
  "align.wide",
  "align.full",
  "anchor",
  "className",
] as const;

export type Feature = (typeof FEATURES)[number];
export type Supports = ReadonlySet<Feature>;

// For each key a supports object may name ("spacing", "spacing.margin"…), the features it covers.
const GROUPS = new Map<string, Feature[]>();
for (const feature of FEATURES) {
  const parts = feature.split(".");
  for (let i = 1; i <= parts.length; i++) {
    const key = parts.slice(0, i).join(".");
    GROUPS.set(key, [...(GROUPS.get(key) ?? []), feature]);
  }
}

const join = (prefix: string, key: string) => (prefix ? `${prefix}.${key}` : key);

function setGroup(key: string, on: boolean, settings: Map<Feature, boolean>) {
  const features = GROUPS.get(key);
  if (!features) throw new Error(`unknown style feature "${key}"`);
  for (const feature of features) settings.set(feature, on);
}

// A key is true, false, a list of its sub-keys ("margin": ["top", "bottom"]) or an object of sub-keys.
function readKey(prefix: string, raw: unknown, settings: Map<Feature, boolean>) {
  if (typeof raw === "boolean") return setGroup(prefix, raw, settings);
  if (Array.isArray(raw)) {
    setGroup(prefix, false, settings);
    for (const item of raw) {
      if (typeof item !== "string") throw new Error(`${prefix} lists a value that is not a key`);
      setGroup(join(prefix, item), true, settings);
    }
    return;
  }
  if (typeof raw !== "object" || raw === null) {
    throw new Error(`${prefix || "supports"} must be true, false, a list or an object`);
  }
  for (const key of Object.keys(raw).sort()) {
    readKey(join(prefix, key), (raw as Record<string, unknown>)[key], settings);
  }
}

// The features a block takes. Additional CSS classes are on unless the block says "className":
// false; every other feature is off unless declared. Throws on an unknown key.
export function parseSupports(raw: unknown): Supports {
  const settings = new Map<Feature, boolean>([["className", true]]);
  if (raw !== undefined) readKey("", raw, settings);
  return new Set(FEATURES.filter((feature) => settings.get(feature)));
}

// The features shown in the Styles tab: everything but the attributes of the Settings tab (anchor,
// classes) and text alignment, which stays in the block toolbar.
const SETTINGS_FEATURES = new Set<Feature>(["anchor", "className", "textAlign"]);

export const styleFeatures = (supports: Supports): Feature[] =>
  [...supports].filter((feature) => !SETTINGS_FEATURES.has(feature));

const cache = new WeakMap<object, Supports>();

// The style features of a block schema, read once.
export function supportsOf(schema: { "x-rubrel": { supports?: unknown } }): Supports {
  let supports = cache.get(schema);
  if (!supports) {
    supports = parseSupports(schema["x-rubrel"].supports);
    cache.set(schema, supports);
  }
  return supports;
}
