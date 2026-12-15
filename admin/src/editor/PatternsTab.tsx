import { useState, type ComponentProps } from "react";
import { t } from "../i18n";
import type { StylesRuntime } from "./canvas-styles";
import { filterPatterns, patternGroups } from "./inserter-items";
import { lazyModule } from "./lazy-module";
import type PatternPreview from "./PatternPreview";
import type { Pattern } from "./patterns";
import type { BlockRegistry } from "./registry";
import { SearchList, type Entry } from "./SearchList";
import type { ThemeCanvas } from "./types";

// The Patterns tab of the inserter: a search, the theme's categories as filters, and one card per
// pattern with its preview. A chunk of its own, fetched when the tab first opens.

// The previews (PatternPreview.tsx), fetched when the patterns are first listed.
const PREVIEW = lazyModule(() => Promise.all([import("./PatternPreview"), import("./PreviewFit")]));

function Preview({
  styles,
  ...props
}: ComponentProps<typeof PatternPreview> & { styles: StylesRuntime | null }) {
  const loaded = PREVIEW.use();
  // The frame holds its place while the preview loads.
  if (!loaded) return <div className="rubrel-preview-wait" />;
  const [preview, fit] = loaded;
  return (
    <fit.Fitted styles={styles}>
      <preview.default {...props} />
    </fit.Fitted>
  );
}

export default function PatternsTab(props: {
  // Makes a pattern draggable onto the page (inserter-drag.ts).
  drag?: (pattern: Pattern) => Entry["drag"];
  registry: BlockRegistry;
  theme: ThemeCanvas | null;
  styles: StylesRuntime | null;
  insert: (pattern: Pattern) => void;
  onEscape: () => void;
}) {
  const { registry, theme, styles } = props;
  const patterns = registry.patterns();
  const [query, setQuery] = useState("");
  const [category, setCategory] = useState<string | null>(null);
  const categories = patternGroups(patterns).map((group) => group.label);
  const found = filterPatterns(patterns, query).filter(
    (pattern) => category === null || pattern.category === category,
  );
  const groups = patternGroups(found).map((group) => ({
    ...group,
    items: group.items.map((pattern) => ({
      ...pattern,
      key: pattern.name,
      choose: () => props.insert(pattern),
      drag: props.drag?.(pattern),
      preview: theme && (
        <Preview content={pattern.content} registry={registry} theme={theme} styles={styles} />
      ),
    })),
  }));
  return (
    <SearchList
      label={t("editor.inserter.patterns")}
      empty={t("editor.inserter.noPatterns")}
      variant="card"
      groups={groups}
      query={query}
      onQuery={setQuery}
      onEscape={props.onEscape}
      filters={
        categories.length > 1 && (
          <div role="group" aria-label={t("editor.inserter.categories")} className="rubrel-chips">
            {[null, ...categories].map((name) => (
              <button
                key={name ?? ""}
                type="button"
                className="rubrel-chip"
                aria-pressed={category === name}
                onClick={() => setCategory(name)}
              >
                {name ?? t("editor.inserter.allPatterns")}
              </button>
            ))}
          </div>
        )
      }
    />
  );
}
