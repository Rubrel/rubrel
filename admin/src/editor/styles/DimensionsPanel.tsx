import { Label } from "@/components/ui/label";
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select";
import { useId, useState } from "react";
import { t } from "../../i18n";
import type { Scale } from "./config";
import { type ControlDef, usePanelState } from "./panel-controls";
import { Choice, ControlHeader, PanelFrame, type Inherited } from "./style-controls";
import { TokenControl } from "./TokenControl";
import { Icon } from "../Icon";
import { humanize, tokenLabels } from "../values";
import { RULES } from "./rules";
import type { PanelProps } from "./panels";
import type { Feature } from "./supports";

// The Dimensions panel (ADR 0042, docs/specs/Block-styles.md section 8): padding, margin, block
// gap, minimum height, width and the block's width in the layout. Spacing values are tokens of the
// theme's spacing scale; the values are stored by feature, one key per side.

const SIDES = ["top", "right", "bottom", "left"] as const;
type Side = (typeof SIDES)[number];
const WIDTHS = RULES["dimensions.width"]?.keywords ?? [];
const sideFeature = (group: "padding" | "margin", side: Side) => `spacing.${group}.${side}` as Feature;

const CONTROLS: readonly ControlDef[] = [
  {
    id: "padding",
    label: "editor.styles.padding",
    group: "spacing",
    features: SIDES.map((s) => sideFeature("padding", s)),
  },
  {
    id: "margin",
    label: "editor.styles.margin",
    group: "spacing",
    features: SIDES.map((s) => sideFeature("margin", s)),
  },
  { id: "blockGap", label: "editor.styles.blockGap", group: "spacing", features: ["spacing.blockGap"] },
  {
    id: "minHeight",
    label: "editor.styles.minHeight",
    group: "dimensions",
    features: ["dimensions.minHeight"],
  },
  { id: "width", label: "editor.styles.width", group: "dimensions", features: ["dimensions.width"] },
  {
    id: "align",
    label: "editor.styles.align",
    group: "align",
    features: ["align.wide", "align.full"],
    attr: "align",
  },
];

export function DimensionsPanel(props: PanelProps) {
  const { config, supports } = props;
  const panel = usePanelState(props, CONTROLS);
  if (!panel.any) return null;
  const spacing = config.tokens.spacing ?? [];
  const sides = (group: "padding" | "margin") =>
    SIDES.filter((side) => supports.has(sideFeature(group, side)));
  const single = (id: string, feature: Feature) =>
    panel.shown(id) && (
      <TokenControl
        label={panel.label(id)}
        scale={spacing}
        value={panel.valueOf(feature)}
        inherited={panel.inheritedOf(feature)}
        markers={panel.markersOf([feature])}
        onChange={(value) => panel.setMany([feature], value)}
      />
    );
  return (
    <PanelFrame
      title={t("editor.styles.dimensions")}
      optional={panel.optional}
      onToggle={panel.toggle}
      onResetAll={panel.resetAll}
    >
      {(["padding", "margin"] as const).map(
        (group) =>
          panel.shown(group) && (
            <SpacingControl
              key={group}
              label={panel.label(group)}
              sides={sides(group)}
              scale={spacing}
              valueOf={(side) => panel.valueOf(sideFeature(group, side))}
              inheritedOf={(side) => panel.inheritedOf(sideFeature(group, side))}
              markers={panel.markersOf(panel.own(group))}
              onChange={(chosen, value) =>
                panel.setMany(
                  chosen.map((side) => sideFeature(group, side)),
                  value,
                )
              }
            />
          ),
      )}
      {single("blockGap", "spacing.blockGap")}
      {single("minHeight", "dimensions.minHeight")}
      {panel.shown("width") && (
        <Choice
          label={panel.label("width")}
          options={WIDTHS.map((width) => ({ value: width, label: humanize(width) }))}
          value={panel.valueOf("dimensions.width")}
          onChange={(value) => panel.setMany(["dimensions.width"], value)}
        />
      )}
      {panel.shown("align") && (
        <Choice
          label={panel.label("align")}
          options={(["content", "wide", "full"] as const)
            .filter((align) => align === "content" || supports.has(`align.${align}` as Feature))
            .map((align) => ({ value: align, label: t(`editor.styles.align.${align}`) }))}
          value={props.align ?? "content"}
          resettable={props.align !== null}
          onChange={(value) => props.onChange({ align: value === "content" ? null : value })}
        />
      )}
    </PanelFrame>
  );
}

// Padding or margin: one choice for all supported sides while linked; a box with one per side
// otherwise. The sides start linked when they hold the same value (or none).
function SpacingControl(props: {
  label: string;
  sides: Side[];
  scale: Scale;
  valueOf: (side: Side) => string | null;
  inheritedOf: (side: Side) => Inherited | undefined;
  markers: string[];
  onChange: (sides: Side[], value: string | null) => void;
}) {
  const current = props.sides.map((side) => props.valueOf(side));
  const same = current.every((value) => value === current[0]);
  const inherited = props.sides.map((side) => props.inheritedOf(side));
  const sameInherited = inherited.every((entry) => entry?.value === inherited[0]?.value);
  const [linked, setLinked] = useState(same);
  const id = useId();
  const single = props.sides.length === 1;
  const link = !single && (
    <button
      type="button"
      aria-pressed={linked}
      aria-label={t("editor.styles.linked")}
      title={t("editor.styles.linked")}
      className="rubrel-icon-button"
      onClick={() => setLinked(!linked)}
    >
      <Icon name={linked ? "link-2" : "link-2-off"} size={16} />
    </button>
  );
  if (linked || single) {
    return (
      <TokenControl
        label={props.label}
        scale={props.scale}
        value={same ? (current[0] ?? null) : null}
        mixed={!same}
        inherited={current.every((value) => value === null) && sameInherited ? inherited[0] : undefined}
        markers={props.markers}
        tools={link}
        onChange={(value) => props.onChange(props.sides, value)}
      />
    );
  }
  const labels = tokenLabels(props.scale);
  const option = (name: string) => {
    const at = props.scale.findIndex((token) => token.name === name);
    return at < 0 ? t("editor.styles.unknown", { value: name }) : `${labels[at]} · ${props.scale[at]?.value}`;
  };
  return (
    <div role="group" aria-labelledby={id} className="rubrel-control">
      <ControlHeader
        label={props.label}
        labelId={id}
        tools={link}
        resettable={current.some((value) => value !== null)}
        onReset={() => props.onChange(props.sides, null)}
      />
      {/* The box: each side's choice where the side is. */}
      <div className="rubrel-box">
        {props.sides.map((side) => {
          const value = props.valueOf(side);
          const from = props.inheritedOf(side);
          const unknown = value !== null && !props.scale.some((token) => token.name === value);
          return (
            <Label key={side} data-side={side}>
              <span>{t(`editor.styles.side.${side}`)}</span>
              <NativeSelect
                className="w-full"
                aria-label={`${props.label} ${t(`editor.styles.side.${side}`)}`}
                value={value ?? ""}
                onChange={(event) => props.onChange([side], event.target.value || null)}
              >
                <NativeSelectOption value="">
                  {from ? option(from.value) : t("editor.styles.unset")}
                </NativeSelectOption>
                {unknown && <NativeSelectOption value={value}>{option(value)}</NativeSelectOption>}
                {props.scale.map((token) => (
                  <NativeSelectOption key={token.name} value={token.name}>
                    {option(token.name)}
                  </NativeSelectOption>
                ))}
              </NativeSelect>
            </Label>
          );
        })}
      </div>
    </div>
  );
}
