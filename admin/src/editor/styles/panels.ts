import type { StylesConfig } from "./config";
import type { StyleValues } from "./style";
import type { Feature, Supports } from "./supports";

// What every style panel receives from the Styles tab: the theme's styles, what the block supports,
// its stored style flattened, the breakpoint edited ("base" is All sizes), and one way to write
// changes (a new style, a new alignment, or both, in one undo step).
export type PanelProps = {
  config: StylesConfig;
  // The block the panel edits (its theme defaults count in the contrast check).
  block: string;
  supports: Supports;
  values: StyleValues;
  align: string | null;
  breakpoint: string;
  onChange: (change: { style?: StyleValues; align?: string | null }) => void;
};

// The panels of the inspector's Styles tab, in the order of docs/specs/Block-styles.md section 8,
// with the features each one edits. A panel joins this list in the milestone that builds it, so a
// block shows its Styles tab only once it has something to show (milestone 3 adds Dimensions).
export type StylePanel = { id: string; features: readonly Feature[] };

export const STYLE_PANELS: readonly StylePanel[] = [
  { id: "colour", features: ["color.text", "color.background", "color.link"] },
  {
    id: "typography",
    features: [
      "typography.fontSize",
      "typography.lineHeight",
      "typography.fontFamily",
      "typography.letterCase",
    ],
  },
  {
    id: "dimensions",
    features: [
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
      "align.wide",
      "align.full",
    ],
  },
  { id: "border", features: ["border.width", "border.style", "border.color", "border.radius"] },
  { id: "shadow", features: ["shadow"] },
];

// The panels that apply to a block: those editing at least one feature it supports.
export const stylePanelsFor = (supports: Supports, panels = STYLE_PANELS): StylePanel[] =>
  panels.filter((panel) => panel.features.some((feature) => supports.has(feature)));

// The tab a key moves to in a WAI-ARIA tab list (arrows wrap, Home and End go to the ends), or
// undefined for any other key.
export function tabForKey<T extends string>(
  tabs: readonly { id: T }[],
  current: T,
  key: string,
): T | undefined {
  const index = tabs.findIndex((tab) => tab.id === current);
  const count = tabs.length;
  const moves: Record<string, number> = {
    ArrowRight: (index + 1) % count,
    ArrowLeft: (index - 1 + count) % count,
    Home: 0,
    End: count - 1,
  };
  const move = moves[key];
  return move === undefined ? undefined : tabs[move]?.id;
}
