import { t } from "../../i18n";
import { type ControlDef, usePanelState } from "./panel-controls";
import type { PanelProps } from "./panels";
import { Choice, PanelFrame } from "./style-controls";
import { tokenLabels } from "../values";

// The Shadow panel (ADR 0042, docs/specs/Block-styles.md section 8): one shadow among the theme's
// presets, "none" being no value. Not responsive.

const CONTROLS: readonly ControlDef[] = [
  { id: "preset", label: "editor.styles.shadow.preset", group: "shadow", features: ["shadow"] },
];

export function ShadowPanel(props: PanelProps) {
  const panel = usePanelState(props, CONTROLS);
  if (!panel.any) return null;
  return (
    <PanelFrame
      title={t("editor.styles.shadow")}
      optional={panel.optional}
      onToggle={panel.toggle}
      onResetAll={panel.resetAll}
    >
      {panel.shown("preset") && (
        <Choice
          label={panel.label("preset")}
          options={(props.config.tokens.shadow ?? []).map((token, index, scale) => ({
            value: token.name,
            label: tokenLabels(scale)[index] ?? token.name,
          }))}
          value={panel.valueOf("shadow")}
          onChange={(value) => panel.setMany(["shadow"], value)}
        />
      )}
    </PanelFrame>
  );
}
