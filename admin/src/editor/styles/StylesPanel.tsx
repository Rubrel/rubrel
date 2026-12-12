import { STYLE_PANELS } from "./panels";
import { DimensionsPanel } from "./DimensionsPanel";
import { fromStored, toStored, type StyleValues } from "./style";
import { styleFeatures, supportsOf, type Supports } from "./supports";
import type { StylesConfig } from "./config";
import type { BlockSchema } from "../schema";

// The Styles tab of the inspector (ADR 0042, docs/specs/Block-styles.md section 8), a lazy chunk of
// its own (styles-module.ts), loaded the first time the tab opens and prefetched when idle. Each
// panel reads the stored style and writes it back through `update`, one attribute at a time.
export type StylesPanelProps = {
  schema: BlockSchema;
  config: StylesConfig;
  attrs: Record<string, unknown>;
  // Writes attributes of the block in one step (one undo).
  update: (patch: Record<string, unknown>) => void;
};

export function StylesPanel({ schema, config, attrs, update }: StylesPanelProps) {
  const supports: Supports = supportsOf(schema);
  const values: StyleValues = fromStored(attrs.style);
  const features = new Set(styleFeatures(supports));
  return (
    <div className="flex flex-col gap-4">
      {STYLE_PANELS.filter((panel) => panel.features.some((feature) => features.has(feature))).map((panel) =>
        panel.id === "dimensions" ? (
          <DimensionsPanel
            key={panel.id}
            config={config}
            supports={supports}
            values={values}
            align={typeof attrs.align === "string" ? attrs.align : null}
            onChange={({ style, align }) =>
              update({ ...(style && { style: toStored(style) }), ...(align !== undefined && { align }) })
            }
          />
        ) : null,
      )}
    </div>
  );
}
