import { useId, useState, type KeyboardEvent } from "react";
import { h } from "./guide-words";
import "./tip.css";

// Spec: F-AIDE-01, WCAG 1.4.13: a tooltip is shown by hover or focus, stays while the pointer is over
// it, and goes away with Escape without moving anything. A tap or a click keeps it open.
type State = { hover: boolean; focus: boolean; pinned: boolean; dismissed: boolean };

export default function HelpTip(props: { field: string; text: string }) {
  const id = useId();
  const [s, setS] = useState<State>({ hover: false, focus: false, pinned: false, dismissed: false });
  const set = (change: Partial<State>) => setS((last) => ({ ...last, ...change }));
  const shown = !s.dismissed && (s.hover || s.focus || s.pinned);
  const escape = (event: KeyboardEvent) => {
    if (event.key !== "Escape" || !shown) return;
    event.stopPropagation();
    set({ dismissed: true, pinned: false });
  };
  return (
    <span
      className="help-tip"
      onPointerEnter={() => set({ hover: true, dismissed: false })}
      onPointerLeave={() => set({ hover: false })}
      onKeyDown={escape}
    >
      <button
        type="button"
        aria-label={h("tip.label", { field: props.field })}
        aria-describedby={id}
        onFocus={() => set({ focus: true, dismissed: false })}
        onBlur={() => set({ focus: false, pinned: false })}
        onClick={() => set({ pinned: !s.pinned, dismissed: false })}
      >
        ?
      </button>
      <span id={id} role="tooltip" hidden={!shown}>
        {props.text}
      </span>
    </span>
  );
}
