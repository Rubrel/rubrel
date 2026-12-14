import { useId, type ReactNode } from "react";
import { t } from "../../i18n";
import { ToolbarMenu, type ToolbarMenuItem } from "../ToolbarMenu";
import type { Scale } from "./config";

// The controls every style panel is made of (ADR 0042, docs/specs/Block-styles.md section 8): a
// titled group with an options menu, a token slider, a one-of choice. Their API holds everything the
// responsive editing of milestone 4 needs (the inherited value, its origin, the breakpoints that have
// their own value), so that milestone adds callers and no code here.

// A value another breakpoint gives the control, shown greyed with where it comes from.
export type Inherited = { value: string; origin: string };

export type OptionalControl = { id: string; label: string; shown: boolean };

// A panel: a titled group whose "⋮" menu lists its optional controls as checkable items, then
// "Reset all". The controls the theme lists in `panels` are always shown; the others appear when
// checked or when the block already has a value for them.
export function PanelFrame(props: {
  title: string;
  optional: OptionalControl[];
  onToggle: (id: string) => void;
  onResetAll: () => void;
  children: ReactNode;
}) {
  const titleId = useId();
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
    <section aria-labelledby={titleId} className="rubrel-style-panel">
      <div className="flex items-center justify-between">
        <h3 id={titleId} className="font-semibold">
          {props.title}
        </h3>
        <ToolbarMenu label={t("editor.styles.options", { panel: props.title })} kind="checkbox" items={items}>
          <span aria-hidden="true">⋮</span>
        </ToolbarMenu>
      </div>
      <div className="flex flex-col gap-3">{props.children}</div>
    </section>
  );
}

// The readable name of a token: its title when the theme gives one, its name otherwise, and its value.
const tokenText = (token: { name: string; value: string; title?: string }) =>
  `${token.title ?? token.name}, ${token.value}`;

// One value of a scale, picked on a slider whose first step is "Default" (nothing stored). The
// readout and aria-valuetext say the token's name and CSS value, so the slider is not only a position.
export function TokenSlider(props: {
  label: string;
  scale: Scale;
  value: string | null;
  onChange: (value: string | null) => void;
  inherited?: Inherited;
  // Names of the breakpoints that have their own value for this control.
  markers?: string[];
  // Linked sides that do not hold the same value.
  mixed?: boolean;
}) {
  const id = useId();
  const index = props.value === null ? 0 : props.scale.findIndex((token) => token.name === props.value) + 1;
  // A stored name the theme no longer has: shown, never hidden, and removable.
  const unknown = props.value !== null && index === 0;
  const current = index > 0 ? tokenText(props.scale[index - 1] as Scale[number]) : null;
  const readout = props.mixed
    ? t("editor.styles.mixed")
    : unknown
      ? t("editor.styles.unknown", { value: String(props.value) })
      : (current ??
        (props.inherited
          ? `${props.inherited.value} (${props.inherited.origin})`
          : t("editor.styles.unset")));
  return (
    <div className="flex flex-col gap-1">
      <ControlHeader
        label={props.label}
        field={id}
        resettable={props.value !== null}
        onReset={() => props.onChange(null)}
      />
      <input
        id={id}
        type="range"
        min={0}
        max={props.scale.length}
        step={1}
        value={index}
        aria-valuetext={
          props.markers && props.markers.length > 0
            ? `${readout}, ${t("editor.styles.alsoAt", { sizes: props.markers.join(", ") })}`
            : readout
        }
        className="rubrel-range"
        onChange={(event) => {
          const step = Number(event.target.value);
          props.onChange(step === 0 ? null : (props.scale[step - 1]?.name ?? null));
        }}
      />
      <p className={`text-sm ${props.value === null ? "text-muted-foreground" : ""}`} aria-hidden="true">
        {readout}
        {props.markers && props.markers.length > 0 && <span> · {props.markers.join(", ")}</span>}
      </p>
    </div>
  );
}

// A one-of choice among a few words (width, block alignment): a group of radio buttons.
export function Choice(props: {
  label: string;
  options: { value: string; label: string }[];
  value: string | null;
  onChange: (value: string | null) => void;
}) {
  const id = useId();
  return (
    <div role="radiogroup" aria-labelledby={id} className="flex flex-col gap-1">
      <ControlHeader
        label={props.label}
        labelId={id}
        resettable={props.value !== null}
        onReset={() => props.onChange(null)}
      />
      <div className="flex gap-1">
        {props.options.map((option) => (
          <button
            key={option.value}
            type="button"
            role="radio"
            aria-checked={props.value === option.value}
            className="rubrel-choice"
            onClick={() => props.onChange(option.value)}
          >
            {option.label}
          </button>
        ))}
      </div>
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
      {props.options.map((option) => (
        <button
          key={option.name}
          type="button"
          aria-pressed={props.value === option.name}
          aria-label={option.description}
          className="rubrel-choice"
          onClick={() => props.onChange(option.name)}
        >
          {option.label}
        </button>
      ))}
    </div>
  );
}

// The title of a control and its reset button, shown when the control has a value. The title labels
// a field (`field`, the id of the input) or names a group (`labelId`, the id the group points to).
export function ControlHeader(props: {
  label: string;
  field?: string;
  labelId?: string;
  resettable: boolean;
  onReset: () => void;
}) {
  return (
    <div className="flex items-center justify-between gap-2">
      {props.field ? (
        <label htmlFor={props.field} className="font-medium">
          {props.label}
        </label>
      ) : (
        <span id={props.labelId} className="font-medium">
          {props.label}
        </span>
      )}
      {props.resettable && (
        <button
          type="button"
          className="rubrel-button-secondary"
          aria-label={t("editor.styles.reset", { control: props.label })}
          onClick={props.onReset}
        >
          ↺
        </button>
      )}
    </div>
  );
}
