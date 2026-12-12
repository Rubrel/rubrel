// A theme's styles.json (ADR 0043, docs/specs/Block-styles.md section 3) as the editor reads it. Go
// checks the file when the theme is registered and stops startup on a mistake (core/styles), so the
// editor only reads the parts it needs, and trusts their shape the way it trusts the block schemas.
import type { Feature } from "./supports";
import { fromStored, type StyleValues } from "./style";

export type Breakpoint = { name: string; title?: string; minWidth: string };
export type TokenEntry = { name: string; value: string; title?: string };
export type Scale = readonly TokenEntry[];
export type Variant = { name: string; title: string; default?: boolean; style?: StyleValues };
export type BlockConfig = { supports?: unknown; style?: StyleValues; styles?: Variant[] };

export type Renamed = { breakpoints: Record<string, string>; tokens: Record<string, string> };

export type StylesConfig = {
  version: number;
  breakpoints: Breakpoint[];
  layout: { content: string; wide: string };
  // Scales by their key in the file ("spacing", "fontSize"…), each in the order the file gives.
  tokens: Record<string, Scale>;
  custom: Record<string, boolean | string>;
  responsive: string[];
  panels: Record<string, string[]>;
  // Old names to new ones, for content stored under an earlier version of the theme.
  renamed: Renamed;
  blocks: Record<string, BlockConfig>;
};

// The scales, in the order Go writes their custom properties (core/styles.Tokens.scales).
export const SCALES = [
  "spacing",
  "fontSize",
  "lineHeight",
  "fontFamily",
  "color",
  "radius",
  "borderWidth",
  "shadow",
] as const;

// Breakpoints a theme gets when it declares none (core/styles.DefaultBreakpoints).
export const DEFAULT_BREAKPOINTS: Breakpoint[] = [
  { name: "md", title: "Tablet", minWidth: "48rem" },
  { name: "lg", title: "Desktop", minWidth: "64rem" },
];

type Raw = Record<string, unknown>;
const object = (value: unknown): Raw => (typeof value === "object" && value !== null ? (value as Raw) : {});

// A scale is an object in file order; a token is its CSS value or {value, title}.
function readScale(raw: unknown): Scale {
  return Object.entries(object(raw)).map(([name, token]) => {
    const long = object(token);
    return typeof token === "string"
      ? { name, value: token }
      : {
          name,
          value: String(long.value ?? ""),
          title: typeof long.title === "string" ? long.title : undefined,
        };
  });
}

export function parseStylesConfig(raw: unknown): StylesConfig {
  const file = object(raw);
  const breakpoints = Array.isArray(file.breakpoints) ? (file.breakpoints as Breakpoint[]) : [];
  const tokens = object(file.tokens);
  const blocks: Record<string, BlockConfig> = {};
  for (const [name, block] of Object.entries(object(file.blocks))) {
    const config = object(block);
    blocks[name] = {
      supports: config.supports,
      style: config.style === undefined ? undefined : fromStored(config.style),
      styles: Array.isArray(config.styles)
        ? (config.styles as Raw[]).map((variant) => ({
            name: String(variant.name),
            title: String(variant.title),
            default: variant.default === true,
            style: variant.style === undefined ? undefined : fromStored(variant.style),
          }))
        : undefined,
    };
  }
  return {
    version: Number(file.version ?? 1),
    breakpoints: breakpoints.length > 0 ? breakpoints : DEFAULT_BREAKPOINTS,
    layout: { content: "42rem", wide: "72rem", ...object(file.layout) },
    tokens: Object.fromEntries(SCALES.map((key) => [key, readScale(tokens[key])])),
    custom: object(file.custom) as Record<string, boolean | string>,
    responsive: Array.isArray(file.responsive) ? (file.responsive as string[]) : [],
    panels: object(file.panels) as Record<string, string[]>,
    renamed: {
      breakpoints: object(object(file.renamed).breakpoints) as Record<string, string>,
      tokens: object(object(file.renamed).tokens) as Record<string, string>,
    },
    blocks,
  };
}

// Whether a feature may take a value per breakpoint in this theme (core/styles.IsResponsive).
export const isResponsive = (config: StylesConfig, feature: Feature): boolean =>
  config.responsive.some((entry) => entry === feature || feature.startsWith(`${entry}.`));

export const breakpointNames = (config: StylesConfig): string[] => config.breakpoints.map((bp) => bp.name);

export const hasToken = (config: StylesConfig, scale: string, name: string): boolean =>
  config.tokens[scale]?.some((token) => token.name === name) ?? false;

// Whether the theme gives a block styles to pick from (styles.json "blocks.<name>.styles").
export const hasBlockStyles = (config: StylesConfig, block: string): boolean =>
  (config.blocks[block]?.styles?.length ?? 0) > 0;
