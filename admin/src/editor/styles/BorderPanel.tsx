import { t } from "../../i18n";
import { type ControlDef, usePanelState } from "./panel-controls";
import type { PanelProps } from "./panels";
import { RULES } from "./rules";
import { BASE, withValue } from "./style";
import { Choice, PanelFrame } from "./style-controls";
import { TokenControl } from "./TokenControl";
import { Swatches } from "./swatches";
import { humanize } from "../values";

// The Border panel (ADR 0042, docs/specs/Block-styles.md section 8): width, style, colour and corner
// radius, all from the theme's presets. None of them is responsive.

const CONTROLS: readonly ControlDef[] = [
  { id: "width", label: "editor.styles.border.width", group: "border", features: ["border.width"] },
  { id: "style", label: "editor.styles.border.style", group: "border", features: ["border.style"] },
  { id: "color", label: "editor.styles.border.color", group: "border", features: ["border.color"] },
  { id: "radius", label: "editor.styles.border.radius", group: "border", features: ["border.radius"] },
];
const STYLES = RULES["border.style"]?.keywords ?? [];

export function BorderPanel(props: PanelProps) {
  const { config, supports, values } = props;
  const panel = usePanelState(props, CONTROLS);
  if (!panel.any) return null;
  // A width on its own draws nothing (the CSS default style is none): choosing a width also picks
  // a solid line when the block takes a style and has none yet.
  const setWidth = (value: string | null) =>
    props.onChange({
      style: withValue(
        value !== null && supports.has("border.style") && !values["border.style"]?.[BASE]
          ? withValue(values, "border.style", BASE, "solid")
          : values,
        "border.width",
        BASE,
        value,
      ),
    });
  return (
    <PanelFrame
      title={t("editor.styles.border")}
      optional={panel.optional}
      onToggle={panel.toggle}
      onResetAll={panel.resetAll}
    >
      {panel.shown("width") && (
        <TokenControl
          label={panel.label("width")}
          scale={config.tokens.borderWidth ?? []}
          value={panel.valueOf("border.width")}
          onChange={setWidth}
        />
      )}
      {panel.shown("style") && (
        <Choice
          label={panel.label("style")}
          options={STYLES.map((name) => ({ value: name, label: humanize(name) }))}
          value={panel.valueOf("border.style")}
          onChange={(value) => panel.setMany(["border.style"], value)}
        />
      )}
      {panel.shown("color") && (
        <Swatches
          label={panel.label("color")}
          palette={config.tokens.color ?? []}
          value={panel.valueOf("border.color")}
          onChange={(value) => panel.setMany(["border.color"], value)}
        />
      )}
      {panel.shown("radius") && (
        <TokenControl
          label={panel.label("radius")}
          scale={config.tokens.radius ?? []}
          value={panel.valueOf("border.radius")}
          onChange={(value) => panel.setMany(["border.radius"], value)}
        />
      )}
    </PanelFrame>
  );
}
