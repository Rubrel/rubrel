import { Label } from "@/components/ui/label";
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select";
import { useId } from "react";
import { t } from "../../i18n";
import type { Scale } from "./config";
import { type ControlDef, usePanelState } from "./panel-controls";
import type { PanelProps } from "./panels";
import { RULES } from "./rules";
import { Choice, PanelFrame } from "./style-controls";
import { TokenControl } from "./TokenControl";
import type { Feature } from "./supports";
import { humanize } from "../values";

// The Typography panel (ADR 0042, docs/specs/Block-styles.md section 8): font size and line height
// on the theme's scales, font family among its families and letter case. Only the font size is
// responsive.

const CONTROLS: readonly ControlDef[] = [
  { id: "fontSize", label: "editor.styles.fontSize", group: "typography", features: ["typography.fontSize"] },
  {
    id: "lineHeight",
    label: "editor.styles.lineHeight",
    group: "typography",
    features: ["typography.lineHeight"],
  },
  {
    id: "fontFamily",
    label: "editor.styles.fontFamily",
    group: "typography",
    features: ["typography.fontFamily"],
  },
  {
    id: "letterCase",
    label: "editor.styles.letterCase",
    group: "typography",
    features: ["typography.letterCase"],
  },
];
const CASES = RULES["typography.letterCase"]?.keywords ?? [];

// One family among the theme's, in a native select (a short list; the browser's own control).
function FamilySelect(props: {
  label: string;
  scale: Scale;
  value: string | null;
  onChange: (value: string | null) => void;
}) {
  const id = useId();
  const known = props.scale.some((token) => token.name === props.value);
  return (
    <div className="rubrel-control">
      <Label htmlFor={id} className="rubrel-control-header">
        {props.label}
      </Label>
      <NativeSelect
        id={id}
        className="w-full"
        value={props.value ?? ""}
        onChange={(event) => props.onChange(event.target.value === "" ? null : event.target.value)}
      >
        <NativeSelectOption value="">{t("editor.styles.unset")}</NativeSelectOption>
        {props.value !== null && !known && (
          <NativeSelectOption value={props.value}>
            {t("editor.styles.unknown", { value: props.value })}
          </NativeSelectOption>
        )}
        {props.scale.map((token) => (
          <NativeSelectOption key={token.name} value={token.name}>
            {token.title ?? humanize(token.name)}
          </NativeSelectOption>
        ))}
      </NativeSelect>
    </div>
  );
}

export function TypographyPanel(props: PanelProps) {
  const { config } = props;
  const panel = usePanelState(props, CONTROLS);
  if (!panel.any) return null;
  const slider = (id: string, feature: Feature, scale: Scale) =>
    panel.shown(id) && (
      <TokenControl
        label={panel.label(id)}
        scale={scale}
        value={panel.valueOf(feature)}
        inherited={panel.inheritedOf(feature)}
        markers={panel.markersOf([feature])}
        onChange={(value) => panel.setMany([feature], value)}
      />
    );
  return (
    <PanelFrame
      title={t("editor.styles.typography")}
      optional={panel.optional}
      onToggle={panel.toggle}
      onResetAll={panel.resetAll}
    >
      {slider("fontSize", "typography.fontSize", config.tokens.fontSize ?? [])}
      {slider("lineHeight", "typography.lineHeight", config.tokens.lineHeight ?? [])}
      {panel.shown("fontFamily") && (
        <FamilySelect
          label={panel.label("fontFamily")}
          scale={config.tokens.fontFamily ?? []}
          value={panel.valueOf("typography.fontFamily")}
          onChange={(value) => panel.setMany(["typography.fontFamily"], value)}
        />
      )}
      {panel.shown("letterCase") && (
        <Choice
          label={panel.label("letterCase")}
          options={CASES.map((name) => ({ value: name, label: t(`editor.styles.case.${name}` as never) }))}
          value={panel.valueOf("typography.letterCase")}
          onChange={(value) => panel.setMany(["typography.letterCase"], value)}
        />
      )}
    </PanelFrame>
  );
}
