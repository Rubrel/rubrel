import { t } from "../i18n";
import type { Pattern } from "./patterns";
import { CATEGORIES, CATEGORY_LABELS, type SlashItem } from "./slash-menu";

export type InserterGroup<T> = { id: string; label: string; items: T[] };

// Blocks grouped by category, in the order above; empty categories are left out.
export function blockGroups(items: readonly SlashItem[]): InserterGroup<SlashItem>[] {
  return CATEGORIES.map((category) => ({
    id: category,
    label: t(CATEGORY_LABELS[category]),
    items: items.filter((item) => item.category === category),
  })).filter((group) => group.items.length > 0);
}

// Patterns grouped by the categories the theme gives them, in the order they first appear.
export function patternGroups(patterns: readonly Pattern[]): InserterGroup<Pattern>[] {
  const groups = new Map<string, Pattern[]>();
  for (const pattern of patterns) {
    groups.set(pattern.category, [...(groups.get(pattern.category) ?? []), pattern]);
  }
  return [...groups].map(([category, items], index) => ({ id: `p${index}`, label: category, items }));
}

// Patterns whose title, description or category contains the query, case-insensitively.
export function filterPatterns(patterns: readonly Pattern[], query: string): Pattern[] {
  const needle = query.trim().toLowerCase();
  return patterns.filter((pattern) =>
    [pattern.title, pattern.description ?? "", pattern.category].some((text) =>
      text.toLowerCase().includes(needle),
    ),
  );
}

// Where an arrow key goes in a list of groups laid out in rows of `columns` tiles. Up and down move
// by row, keeping the column, across groups; with no row that way they step to the next or previous
// tile, wrapping, as in a plain list. Left and right step.
export function gridMove(sizes: readonly number[], index: number, key: string, columns: number): number {
  const total = sizes.reduce((sum, size) => sum + size, 0);
  const forward = key === "ArrowDown" || key === "ArrowRight";
  const step = (index + (forward ? 1 : -1) + total) % total;
  if (key === "ArrowLeft" || key === "ArrowRight") return step;
  const rows: number[][] = [];
  let start = 0;
  for (const size of sizes) {
    for (let row = 0; row < size; row += columns) {
      const length = Math.min(columns, size - row);
      rows.push(Array.from({ length }, (_, column) => start + row + column));
    }
    start += size;
  }
  const at = rows.findIndex((row) => row.includes(index));
  const next = rows[at + (forward ? 1 : -1)];
  if (!next) return step;
  const column = rows[at]?.indexOf(index) ?? 0;
  return next[Math.min(column, next.length - 1)] ?? step;
}
