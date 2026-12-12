import type { StylesConfig } from "./config";
import type { StyleValues } from "./style";
import { styleFeatures, supportsOf, type Supports } from "./supports";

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
  // The block style chosen (null: the theme's default one).
  variant: string | null;
  breakpoint: string;
  // Whether the actor holds `styles.manage`: only then are custom values added or changed.
  canManage: boolean;
  onChange: (change: { style?: StyleValues; align?: string | null; variant?: string | null }) => void;
};

// Whether a block has a Styles tab: the theme's styles are loaded and the block either supports a
// style feature (every one belongs to a panel) or has block styles of the theme's.
export const hasStylesTab = (
  config: StylesConfig | undefined,
  schema: { "x-rubrel": { supports?: unknown } },
  block: string,
): boolean =>
  !!config &&
  (styleFeatures(supportsOf(schema)).length > 0 || (config.blocks[block]?.styles?.length ?? 0) > 0);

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
