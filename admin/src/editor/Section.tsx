import { useId, useState, type ReactNode } from "react";
import { Icon } from "./Icon";

// A collapsible section of the inspector: its heading is the button that folds it;
// its menu, if any, sits beside the heading, outside the button.
export function Section(props: {
  title: string;
  menu?: ReactNode;
  // Closed at first (the advanced settings).
  closed?: boolean;
  children: ReactNode;
}) {
  const id = useId();
  const [open, setOpen] = useState(!props.closed);
  return (
    <section aria-labelledby={id} className="rubrel-style-panel">
      <div className="rubrel-style-panel-header">
        <h3>
          <button type="button" aria-expanded={open} onClick={() => setOpen(!open)}>
            <Icon name={open ? "chevron-down" : "chevron-right"} size={16} />
            <span id={id}>{props.title}</span>
          </button>
        </h3>
        {props.menu}
      </div>
      <div className="rubrel-style-panel-body" hidden={!open}>
        {props.children}
      </div>
    </section>
  );
}
