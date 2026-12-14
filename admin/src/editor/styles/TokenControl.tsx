import { useId, type ReactNode } from "react";
import { t } from "../../i18n";
import { Segmented } from "../Segmented";
import { tokenLabels } from "../values";
import type { Scale } from "./config";
import { ControlHeader, type Inherited } from "./style-controls";

// The most steps a scale shows as joined buttons; a longer one is picked on a slider.
const SEGMENTS = 7;

// One value of a scale: joined buttons named by their step (S, M, L…), or a slider whose first step is
// "Default" (nothing stored) for a long scale. The readout says the chosen step and its CSS value.
export function TokenControl(props: {
  label: string;
  scale: Scale;
  value: string | null;
  onChange: (value: string | null) => void;
  inherited?: Inherited;
  // Names of the breakpoints that have their own value for this control.
  markers?: string[];
  // Linked sides that do not hold the same value.
  mixed?: boolean;
  // Before the reset button (the link between sides).
  tools?: ReactNode;
}) {
  const id = useId();
  const labels = tokenLabels(props.scale);
  const index = props.scale.findIndex((token) => token.name === props.value);
  const text = (name: string) => {
    const at = props.scale.findIndex((token) => token.name === name);
    return at < 0 ? name : `${labels[at]} · ${props.scale[at]?.value}`;
  };
  const readout = props.mixed
    ? t("editor.styles.mixed")
    : props.value !== null
      ? index < 0
        ? // A stored name the theme no longer has: shown, never hidden, and removable.
          t("editor.styles.unknown", { value: props.value })
        : text(props.value)
      : props.inherited
        ? `${text(props.inherited.value)} (${props.inherited.origin})`
        : t("editor.styles.unset");
  const also = props.markers?.length ? t("editor.styles.alsoAt", { sizes: props.markers.join(", ") }) : "";
  const slider = props.scale.length > SEGMENTS;
  const step = (at: number) => props.onChange(props.scale[at - 1]?.name ?? null);
  return (
    <div className="rubrel-control">
      <ControlHeader
        label={props.label}
        labelId={`${id}-label`}
        field={slider ? id : undefined}
        readout={readout}
        readoutId={`${id}-readout`}
        tools={props.tools}
        resettable={props.value !== null}
        onReset={() => props.onChange(null)}
      />
      {slider ? (
        <input
          id={id}
          type="range"
          min={0}
          max={props.scale.length}
          step={1}
          value={index + 1}
          aria-valuetext={also ? `${readout}, ${also}` : readout}
          className="rubrel-range"
          onChange={(event) => step(Number(event.target.value))}
        />
      ) : (
        <Segmented
          labelledBy={`${id}-label`}
          describedBy={also ? `${id}-readout ${id}-also` : `${id}-readout`}
          options={props.scale.map((token, at) => ({
            value: token.name,
            label: labels[at] ?? token.name,
            name: `${labels[at]}, ${token.value}`,
          }))}
          value={props.value}
          inherited={props.inherited?.value}
          onChange={props.onChange}
        />
      )}
      {also && (
        <p id={`${id}-also`} className="rubrel-hint">
          {also}
        </p>
      )}
    </div>
  );
}
