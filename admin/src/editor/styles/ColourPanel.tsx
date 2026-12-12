import { t } from "../../i18n";
import { AA_RATIO, contrastRatio } from "./contrast";
import { type ControlDef, usePanelState } from "./panel-controls";
import type { PanelProps } from "./panels";
import { PanelFrame } from "./style-controls";
import { Swatches } from "./swatches";
import type { Feature } from "./supports";

// The Colour panel (ADR 0042, docs/specs/Block-styles.md section 8): text, background and link
// colours picked from the theme's palette, with a warning when text and background fall under the
// AA contrast for body text (4.5:1). Colours are not responsive.

const CONTROLS: readonly ControlDef[] = [
  { id: "text", label: "editor.styles.colour.text", group: "color", features: ["color.text"] },
  {
    id: "background",
    label: "editor.styles.colour.background",
    group: "color",
    features: ["color.background"],
  },
  { id: "link", label: "editor.styles.colour.link", group: "color", features: ["color.link"] },
];

export function ColourPanel(props: PanelProps) {
  const { config, values, block } = props;
  const panel = usePanelState(props, CONTROLS);
  if (!panel.any) return null;
  const palette = config.tokens.color ?? [];
  const feature = (id: string) => CONTROLS.find((control) => control.id === id)?.features[0] as Feature;

  // The colour in force: the block's own, or its theme default (block defaults in styles.json).
  const effective = (name: Feature) => {
    const given = values[name]?.base ?? config.blocks[block]?.style?.[name]?.base;
    return palette.find((token) => token.name === given)?.value ?? null;
  };
  const text = effective("color.text");
  const background = effective("color.background");
  const ratio = text && background ? contrastRatio(text, background) : null;

  return (
    <PanelFrame
      title={t("editor.styles.colour")}
      optional={panel.optional}
      onToggle={panel.toggle}
      onResetAll={panel.resetAll}
    >
      {CONTROLS.map(
        (control) =>
          panel.shown(control.id) && (
            <Swatches
              key={control.id}
              label={panel.label(control.id)}
              palette={palette}
              value={panel.valueOf(feature(control.id))}
              onChange={(value) => panel.setMany([feature(control.id)], value)}
            />
          ),
      )}
      <div role="status">
        {ratio !== null && ratio < AA_RATIO && (
          <p className="rubrel-warning">{t("editor.styles.contrast", { ratio: ratio.toFixed(1) })}</p>
        )}
      </div>
    </PanelFrame>
  );
}
