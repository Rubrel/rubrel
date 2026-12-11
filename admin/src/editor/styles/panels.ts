import type { Feature, Supports } from "./supports";

// The panels of the inspector's Styles tab, in the order of docs/specs/Block-styles.md section 8,
// with the features each one edits. A panel joins this list in the milestone that builds it, so a
// block shows its Styles tab only once it has something to show (milestone 1 adds none).
export type StylePanel = { id: string; features: readonly Feature[] };

export const STYLE_PANELS: readonly StylePanel[] = [];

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
