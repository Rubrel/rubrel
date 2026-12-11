import { t, type MessageKey } from "../i18n";
import type { Pattern } from "./patterns";
import type { BlockCategory } from "./schema";
import type { SlashItem } from "./slash-menu";

export type InserterGroup<T> = { id: string; label: string; items: T[] };

// Order of the block categories in the inserter.
const CATEGORIES: readonly BlockCategory[] = ["text", "layout", "media", "theme"];

const CATEGORY_LABELS: Record<BlockCategory, MessageKey> = {
  text: "editor.category.text",
  layout: "editor.category.layout",
  media: "editor.category.media",
  theme: "editor.category.theme",
};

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
