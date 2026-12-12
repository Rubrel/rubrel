import { t } from "../../i18n";
import type { PanelProps } from "./panels";

// The Styles panel (ADR 0042, docs/specs/Block-styles.md section 2): the theme's block styles for the
// block, one chosen at a time, each shown as a thumbnail. A thumbnail is a sample element that
// carries the block's classes and the style's own class, so the theme's stylesheet (loaded in the
// canvas) draws it the way the block would look. It does not run the theme's component: that would
// bring the static renderer into the browser.
//
// The default style is stored as no value (a block with no style class is the default one); a style
// the theme no longer has is reported and can be removed.

export function VariantsPanel({ config, block, variant, onChange }: PanelProps) {
  const styles = config.blocks[block]?.styles ?? [];
  const fallback = styles.find((style) => style.default)?.name ?? null;
  const current = variant ?? fallback;
  const stale = variant !== null && !styles.some((style) => style.name === variant);
  return (
    <section aria-labelledby="rubrel-variants-title" className="rubrel-style-panel">
      <h3 id="rubrel-variants-title" className="font-semibold">
        {t("editor.styles.variants")}
      </h3>
      <div role="radiogroup" aria-label={t("editor.styles.variants.group")} className="rubrel-variants">
        {styles.map((style) => (
          <button
            key={style.name}
            type="button"
            role="radio"
            aria-checked={!stale && current === style.name}
            className="rubrel-variant"
            onClick={() => onChange({ variant: style.name === fallback ? null : style.name })}
          >
            <span
              aria-hidden="true"
              className={`rubrel-variant-thumb rubrel-block rubrel-block-${block} rubrel-style-${style.name}`}
            >
              Aa
            </span>
            <span>{style.title}</span>
          </button>
        ))}
      </div>
      {stale && (
        <p className="flex items-center justify-between gap-2 text-sm">
          <span>{t("editor.styles.variants.stale", { name: variant })}</span>
          <button
            type="button"
            className="rubrel-button-secondary"
            onClick={() => onChange({ variant: null })}
          >
            {t("editor.styles.removeStale")}
          </button>
        </p>
      )}
    </section>
  );
}
