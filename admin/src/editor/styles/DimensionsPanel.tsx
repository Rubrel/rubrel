import { useState } from "react";
import { t, type MessageKey } from "../../i18n";
import { breakpointNames, isResponsive, type Scale } from "./config";
import { Choice, PanelFrame, TokenSlider, type Inherited, type OptionalControl } from "./style-controls";
import { RULES } from "./rules";
import { BASE, valueAt, withValue } from "./style";
import type { PanelProps } from "./panels";
import type { Feature } from "./supports";

// The Dimensions panel (ADR 0042, docs/specs/Block-styles.md section 8): padding, margin, block
// gap, minimum height, width and the block's width in the layout. Spacing values are tokens of the
// theme's spacing scale; the values are stored by feature, one key per side.

const SIDES = ["top", "right", "bottom", "left"] as const;
type Side = (typeof SIDES)[number];
const WIDTHS = RULES["dimensions.width"]?.keywords ?? [];

type Control = "padding" | "margin" | "blockGap" | "minHeight" | "width" | "align";
const LABELS: Record<Control, MessageKey> = {
  padding: "editor.styles.padding",
  margin: "editor.styles.margin",
  blockGap: "editor.styles.blockGap",
  minHeight: "editor.styles.minHeight",
  width: "editor.styles.width",
  align: "editor.styles.align",
};
// The group of styles.json "panels" that lists a control's name, when the theme narrows the panel.
const GROUP: Record<Control, string> = {
  padding: "spacing",
  margin: "spacing",
  blockGap: "spacing",
  minHeight: "dimensions",
  width: "dimensions",
  align: "align",
};

const sideFeature = (group: "padding" | "margin", side: Side) => `spacing.${group}.${side}` as Feature;

export function DimensionsPanel(props: PanelProps) {
  const { config, supports, values, breakpoint } = props;
  const [added, setAdded] = useState<ReadonlySet<Control>>(new Set());
  const valueOf = (feature: Feature) => values[feature]?.[breakpoint] ?? null;
  const sides = (group: "padding" | "margin") =>
    SIDES.filter((side) => supports.has(sideFeature(group, side)));

  // Responsive editing (section 4): the value a control inherits and where it comes from, and the
  // other breakpoints that have a value of their own.
  const order = [BASE, ...breakpointNames(config)];
  const sizeTitle = (name: string) =>
    name === BASE
      ? t("editor.styles.allSizes")
      : (config.breakpoints.find((bp) => bp.name === name)?.title ?? name);
  const inheritedOf = (feature: Feature): Inherited | undefined => {
    if (breakpoint === BASE || valueOf(feature) !== null) return undefined;
    const found = valueAt(values[feature], order, breakpoint);
    return found
      ? { value: found.value, origin: t("editor.styles.from", { origin: sizeTitle(found.origin) }) }
      : undefined;
  };
  const markersOf = (features: Feature[]): string[] =>
    order
      .filter((name) => name !== BASE && name !== breakpoint)
      .filter((name) => features.some((feature) => values[feature]?.[name] !== undefined))
      .map(sizeTitle);
  // A feature that is not responsive is edited at All sizes only.
  const editableHere = (feature: Feature) => breakpoint === BASE || isResponsive(config, feature);

  const available = (control: Control): boolean => {
    if (control === "align")
      return breakpoint === BASE && (supports.has("align.wide") || supports.has("align.full"));
    return featuresOf(control, supports).some(editableHere);
  };
  const hasValue = (control: Control): boolean => {
    if (control === "align") return props.align !== null;
    if (control === "padding" || control === "margin")
      return sides(control).some((side) => valueOf(sideFeature(control, side)));
    return (
      valueOf(control === "blockGap" ? "spacing.blockGap" : (`dimensions.${control}` as Feature)) !== null
    );
  };
  // The theme's `panels` entry for a group lists the controls shown by default; no entry shows all.
  const listed = (control: Control) =>
    config.panels[GROUP[control]]?.includes(control) ?? !config.panels[GROUP[control]];
  const shown = (control: Control) =>
    available(control) && (listed(control) || hasValue(control) || added.has(control));

  const set = (feature: Feature, value: string | null) =>
    props.onChange({ style: withValue(values, feature, breakpoint, value) });
  const setMany = (features: Feature[], value: string | null) =>
    props.onChange({
      style: features.reduce((next, feature) => withValue(next, feature, breakpoint, value), values),
    });
  const resetControl = (control: Control) => {
    if (control === "align") return props.onChange({ align: null });
    const features: Feature[] =
      control === "padding" || control === "margin"
        ? sides(control).map((side) => sideFeature(control, side))
        : [control === "blockGap" ? "spacing.blockGap" : (`dimensions.${control}` as Feature)];
    setMany(features, null);
  };

  const controls = (Object.keys(LABELS) as Control[]).filter(available);
  const optional: OptionalControl[] = controls
    .filter((control) => !listed(control))
    .map((control) => ({ id: control, label: t(LABELS[control]), shown: shown(control) }));
  const toggle = (id: string) => {
    const control = id as Control;
    if (shown(control)) resetControl(control);
    setAdded((current) => {
      const next = new Set(current);
      if (!next.delete(control)) next.add(control);
      return next;
    });
  };
  // Reset all clears the values of this breakpoint only; the others keep theirs.
  const resetAll = () => {
    const features = controls.flatMap((control) => featuresOf(control, supports));
    props.onChange({
      style: features.reduce((next, feature) => withValue(next, feature, breakpoint, null), values),
      ...(breakpoint === BASE && { align: null }),
    });
  };

  const spacing = config.tokens.spacing ?? [];
  return (
    <PanelFrame
      title={t("editor.styles.dimensions")}
      optional={optional}
      onToggle={toggle}
      onResetAll={resetAll}
    >
      {(["padding", "margin"] as const).map(
        (group) =>
          shown(group) && (
            <SpacingControl
              key={group}
              label={t(LABELS[group])}
              sides={sides(group)}
              scale={spacing}
              valueOf={(side) => valueOf(sideFeature(group, side))}
              inheritedOf={(side) => inheritedOf(sideFeature(group, side))}
              markers={markersOf(sides(group).map((side) => sideFeature(group, side)))}
              onChange={(chosen, value) =>
                setMany(
                  chosen.map((side) => sideFeature(group, side)),
                  value,
                )
              }
            />
          ),
      )}
      {shown("blockGap") && (
        <TokenSlider
          label={t(LABELS.blockGap)}
          scale={spacing}
          value={valueOf("spacing.blockGap")}
          inherited={inheritedOf("spacing.blockGap")}
          markers={markersOf(["spacing.blockGap"])}
          onChange={(value) => set("spacing.blockGap", value)}
        />
      )}
      {shown("minHeight") && (
        <TokenSlider
          label={t(LABELS.minHeight)}
          scale={spacing}
          value={valueOf("dimensions.minHeight")}
          inherited={inheritedOf("dimensions.minHeight")}
          markers={markersOf(["dimensions.minHeight"])}
          onChange={(value) => set("dimensions.minHeight", value)}
        />
      )}
      {shown("width") && (
        <Choice
          label={t(LABELS.width)}
          options={WIDTHS.map((width) => ({ value: width, label: width }))}
          value={valueOf("dimensions.width")}
          onChange={(value) => set("dimensions.width", value)}
        />
      )}
      {shown("align") && (
        <Choice
          label={t(LABELS.align)}
          options={(["content", "wide", "full"] as const)
            .filter((align) => align === "content" || supports.has(`align.${align}` as Feature))
            .map((align) => ({ value: align, label: t(`editor.styles.align.${align}`) }))}
          value={props.align ?? "content"}
          onChange={(value) => props.onChange({ align: value === "content" ? null : value })}
        />
      )}
    </PanelFrame>
  );
}

function featuresOf(control: Control, supports: PanelProps["supports"]): Feature[] {
  const all: Feature[] = [
    ...SIDES.map((side) => sideFeature("padding", side)),
    ...SIDES.map((side) => sideFeature("margin", side)),
    "spacing.blockGap",
    "dimensions.minHeight",
    "dimensions.width",
  ];
  const own = all.filter((feature) =>
    control === "padding" || control === "margin"
      ? feature.startsWith(`spacing.${control}.`)
      : feature === (control === "blockGap" ? "spacing.blockGap" : `dimensions.${control}`),
  );
  return own.filter((feature) => supports.has(feature));
}

// Padding or margin: one slider for all supported sides while linked, one per side otherwise. The
// sides start linked when they hold the same value (or none).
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
  const single = props.sides.length === 1;
  return (
    <div className="flex flex-col gap-2">
      {!single && (
        <button
          type="button"
          aria-pressed={linked}
          className="rubrel-button-secondary self-start"
          onClick={() => setLinked(!linked)}
        >
          {t("editor.styles.linked")}
        </button>
      )}
      {linked || single ? (
        <TokenSlider
          label={props.label}
          scale={props.scale}
          value={same ? (current[0] ?? null) : null}
          mixed={!same}
          inherited={current.every((value) => value === null) && sameInherited ? inherited[0] : undefined}
          markers={props.markers}
          onChange={(value) => props.onChange(props.sides, value)}
        />
      ) : (
        props.sides.map((side) => (
          <TokenSlider
            key={side}
            label={`${props.label} ${t(`editor.styles.side.${side}`)}`}
            scale={props.scale}
            value={props.valueOf(side)}
            inherited={props.inheritedOf(side)}
            onChange={(value) => props.onChange([side], value)}
          />
        ))
      )}
    </div>
  );
}
