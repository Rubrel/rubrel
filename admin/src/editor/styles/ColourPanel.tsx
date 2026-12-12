import { useId } from "react";
import { t } from "../../i18n";
import type { Scale } from "./config";
import { AA_RATIO, contrastRatio } from "./contrast";
import { type ControlDef, usePanelState } from "./panel-controls";
import type { PanelProps } from "./panels";
import { ControlHeader, PanelFrame } from "./style-controls";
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

// A palette as a group of radio buttons: a swatch each, named for assistive technology and in the
// tooltip, and the chosen name written under the group.
function Swatches(props: {
  label: string;
  palette: Scale;
  value: string | null;
  onChange: (value: string | null) => void;
}) {
  const id = useId();
  const chosen = props.palette.find((token) => token.name === props.value);
  return (
    <div role="radiogroup" aria-labelledby={id} className="flex flex-col gap-1">
      <ControlHeader
        label={props.label}
        labelId={id}
        resettable={props.value !== null}
        onReset={() => props.onChange(null)}
      />
      <div className="flex flex-wrap gap-1">
        {props.palette.map((token) => (
          <button
            key={token.name}
            type="button"
            role="radio"
            aria-checked={props.value === token.name}
            aria-label={`${token.title ?? token.name}, ${token.value}`}
            title={token.title ?? token.name}
            className="rubrel-swatch"
            onClick={() => props.onChange(token.name)}
          >
            <span style={{ backgroundColor: token.value }} />
          </button>
        ))}
      </div>
      <p className="text-sm text-muted-foreground" aria-hidden="true">
        {props.value === null
          ? t("editor.styles.unset")
          : chosen
            ? (chosen.title ?? chosen.name)
            : t("editor.styles.unknown", { value: props.value })}
      </p>
    </div>
  );
}

export function ColourPanel(props: PanelProps) {
  const { config, values, block } = props;
  const panel = usePanelState(props, CONTROLS);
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
