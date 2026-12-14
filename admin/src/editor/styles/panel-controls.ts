import { useState } from "react";
import { t, type MessageKey } from "../../i18n";
import { breakpointNames, isResponsive } from "./config";
import type { Inherited, OptionalControl } from "./style-controls";
import type { PanelProps } from "./panels";
import { BASE, valueAt, withValue } from "./style";
import type { Feature } from "./supports";

// What every style panel shares (docs/specs/Block-styles.md section 8): which of its controls are
// shown (the ones the theme lists in `panels`, the ones the block has a value for, the ones the
// options menu checked), reset at a breakpoint, and the responsive reading of a value (the one it
// inherits, the other sizes that have their own). A panel declares its controls and renders them.

export type ControlDef = {
  id: string;
  label: MessageKey;
  // The key of styles.json "panels" that lists the controls shown by default; no entry shows all.
  group: string;
  features: readonly Feature[];
  // A block attribute outside `style` that the control also owns (the block's width in the layout).
  attr?: "align";
};

export function usePanelState(props: PanelProps, defs: readonly ControlDef[]) {
  const { config, supports, values, breakpoint } = props;
  const [added, setAdded] = useState<ReadonlySet<string>>(new Set());
  const order = [BASE, ...breakpointNames(config)];
  const editableHere = (feature: Feature) => breakpoint === BASE || isResponsive(config, feature);
  const own = (def: ControlDef) => def.features.filter((feature) => supports.has(feature));
  const valueOf = (feature: Feature) => values[feature]?.[breakpoint] ?? null;

  const sizeTitle = (name: string) =>
    name === BASE
      ? t("editor.styles.allSizes")
      : (config.breakpoints.find((bp) => bp.name === name)?.title ?? name);
  // The value a control inherits from a lower breakpoint, and where it comes from.
  const inheritedOf = (feature: Feature): Inherited | undefined => {
    if (breakpoint === BASE || valueOf(feature) !== null) return undefined;
    const found = valueAt(values[feature], order, breakpoint);
    return found
      ? { value: found.value, origin: t("editor.styles.from", { origin: sizeTitle(found.origin) }) }
      : undefined;
  };
  // The other breakpoints that have a value of their own for one of the features.
  const markersOf = (features: readonly Feature[]): string[] =>
    order
      .filter((name) => name !== BASE && name !== breakpoint)
      .filter((name) => features.some((feature) => values[feature]?.[name] !== undefined))
      .map(sizeTitle);

  const available = (def: ControlDef) =>
    def.attr ? breakpoint === BASE && own(def).length > 0 : own(def).some(editableHere);
  const hasValue = (def: ControlDef) =>
    def.attr ? props[def.attr] !== null : own(def).some((feature) => valueOf(feature) !== null);
  const listed = (def: ControlDef) => config.panels[def.group]?.includes(def.id) ?? !config.panels[def.group];
  const shown = (id: string) => {
    const def = defs.find((candidate) => candidate.id === id);
    return !!def && available(def) && (listed(def) || hasValue(def) || added.has(id));
  };

  const setMany = (features: readonly Feature[], value: string | null) =>
    props.onChange({
      style: features.reduce((next, feature) => withValue(next, feature, breakpoint, value), values),
    });
  const resetControl = (def: ControlDef) =>
    def.attr ? props.onChange({ [def.attr]: null }) : setMany(own(def), null);

  const usable = defs.filter(available);
  const optional: OptionalControl[] = usable
    .filter((def) => !listed(def))
    .map((def) => ({ id: def.id, label: t(def.label), shown: shown(def.id) }));
  const toggle = (id: string) => {
    const def = defs.find((candidate) => candidate.id === id);
    if (def && shown(id)) resetControl(def);
    setAdded((current) => {
      const next = new Set(current);
      if (!next.delete(id)) next.add(id);
      return next;
    });
  };
  // Reset all clears the values of this breakpoint only; the others keep theirs.
  const resetAll = () =>
    props.onChange({
      style: usable
        .flatMap(own)
        .reduce((next, feature) => withValue(next, feature, breakpoint, null), values),
      ...(breakpoint === BASE && usable.some((def) => def.attr) && { align: null }),
    });

  const label = (id: string) => t(defs.find((def) => def.id === id)?.label ?? "editor.styles.padding");
  return {
    any: usable.length > 0,
    label,
    shown,
    optional,
    toggle,
    resetAll,
    valueOf,
    inheritedOf,
    markersOf,
    setMany,
    own: (id: string) => {
      const def = defs.find((candidate) => candidate.id === id);
      return def ? own(def) : [];
    },
  };
}
