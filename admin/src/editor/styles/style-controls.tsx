import { useId, type ReactNode } from "react";
import { t } from "../../i18n";
import { Icon } from "../Icon";
import { Section } from "../Section";
import { Segmented, type Segment } from "../Segmented";
import { ToolbarMenu, type ToolbarMenuItem } from "../ToolbarMenu";

// The controls every style panel is made of (ADR 0042, docs/specs/Block-styles.md section 8): a
// titled section with an options menu, a step of a scale, a one-of choice. Their API holds everything the
// responsive editing of milestone 4 needs (the inherited value, its origin, the breakpoints that have
// their own value), so that milestone adds callers and no code here.

// A value another breakpoint gives the control, shown greyed with where it comes from.
export type Inherited = { value: string; origin: string };

export type OptionalControl = { id: string; label: string; shown: boolean };

// A panel: a collapsible section whose options menu lists its optional controls as checkable items,
// then "Reset all". The controls the theme lists in `panels` are always shown; the others appear when
// checked or when the block already has a value for them.
export function PanelFrame(props: {
  title: string;
  optional: OptionalControl[];
  onToggle: (id: string) => void;
  onResetAll: () => void;
  children: ReactNode;
}) {
  const items = (): ToolbarMenuItem[] => [
    ...props.optional.map((control) => ({
      id: control.id,
      label: control.label,
      checked: control.shown,
      onSelect: () => props.onToggle(control.id),
    })),
    { id: "reset-all", label: t("editor.styles.resetAll"), action: true, onSelect: props.onResetAll },
  ];
  return (
    <Section
      title={props.title}
      menu={
        <ToolbarMenu
          bare
          label={t("editor.styles.options", { panel: props.title })}
          kind="checkbox"
          items={items}
        >
          <Icon name="ellipsis-vertical" size={16} />
        </ToolbarMenu>
      }
    >
      {props.children}
    </Section>
  );
}

// A one-of choice among a few words (width, block alignment).
export function Choice(props: {
  label: string;
  options: Segment[];
  value: string | null;
  // Whether a value is stored (the reset button); by default, when there is one.
  resettable?: boolean;
  onChange: (value: string | null) => void;
}) {
  const id = useId();
  return (
    <div className="rubrel-control">
      <ControlHeader
        label={props.label}
        labelId={id}
        resettable={props.resettable ?? props.value !== null}
        onReset={() => props.onChange(null)}
      />
      <Segmented labelledBy={id} options={props.options} value={props.value} onChange={props.onChange} />
    </div>
  );
}

export type BreakpointOption = { name: string; label: string; description: string };

// The breakpoint switcher at the top of the Styles tab: "All sizes" and one entry per breakpoint of
// the theme. A group of toggle buttons (one pressed), sticky while the panels scroll.
export function BreakpointSwitcher(props: {
  options: BreakpointOption[];
  value: string;
  onChange: (name: string) => void;
}) {
  return (
    <div role="group" aria-label={t("editor.styles.screenSize")} className="rubrel-breakpoints">
      <div className="rubrel-segments">
        {props.options.map((option) => (
          <button
            key={option.name}
            type="button"
            aria-pressed={props.value === option.name}
            aria-label={option.description}
            className="rubrel-segment"
            onClick={() => props.onChange(option.name)}
          >
            {option.label}
          </button>
        ))}
      </div>
    </div>
  );
}

// The title of a control, its value in words and its reset button, shown when the control has a
// value. The title labels a field (`field`, the id of the input) or names a group (`labelId`).
export function ControlHeader(props: {
  label: string;
  field?: string;
  labelId?: string;
  readout?: string;
  readoutId?: string;
  tools?: ReactNode;
  resettable: boolean;
  onReset: () => void;
}) {
  return (
    <div className="rubrel-control-header">
      {props.field ? (
        <label id={props.labelId} htmlFor={props.field}>
          {props.label}
        </label>
      ) : (
        <span id={props.labelId}>{props.label}</span>
      )}
      {props.readout && (
        <span id={props.readoutId} className="rubrel-readout">
          {props.readout}
        </span>
      )}
      <span className="rubrel-control-tools">
        {props.tools}
        {props.resettable && (
          <button
            type="button"
            className="rubrel-icon-button"
            aria-label={t("editor.styles.reset", { control: props.label })}
            title={t("editor.styles.reset", { control: props.label })}
            onClick={props.onReset}
          >
            <Icon name="rotate-ccw" size={16} />
          </button>
        )}
      </span>
    </div>
  );
}
