import { useId } from "react";
import { t } from "../../i18n";
import type { Scale } from "./config";
import { ControlHeader } from "./style-controls";
import { humanize } from "../values";

// A palette as a group of radio buttons: a swatch each, named for assistive technology and in the
// tooltip, and the chosen name written under the group.
export function Swatches(props: {
  label: string;
  palette: Scale;
  value: string | null;
  onChange: (value: string | null) => void;
}) {
  const id = useId();
  const chosen = props.palette.find((token) => token.name === props.value);
  const readout =
    props.value === null
      ? t("editor.styles.unset")
      : chosen
        ? (chosen.title ?? humanize(chosen.name))
        : t("editor.styles.unknown", { value: props.value });
  return (
    <div role="radiogroup" aria-labelledby={id} className="rubrel-control">
      <ControlHeader
        label={props.label}
        labelId={id}
        readout={readout}
        resettable={props.value !== null}
        onReset={() => props.onChange(null)}
      />
      <div className="rubrel-swatches">
        {props.palette.map((token) => (
          <button
            key={token.name}
            type="button"
            role="radio"
            aria-checked={props.value === token.name}
            aria-label={`${token.title ?? token.name}, ${token.value}`}
            title={token.title ?? humanize(token.name)}
            className="rubrel-swatch"
            onClick={() => props.onChange(token.name)}
          >
            <span style={{ backgroundColor: token.value }} />
          </button>
        ))}
      </div>
    </div>
  );
}
