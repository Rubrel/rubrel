import { lazy, Suspense, useId, useRef, useState } from "react";
import type { Field } from "../model";
import { m } from "./entry-messages";

const RichField = lazy(() => import("../../editor/rich-field"));

// Rich text outside the canvas: the same field as in a block, with an undo of its own.
export function RichText(props: { field: Field; value: unknown; onValue: (value: unknown) => void }) {
  const { field, value, onValue } = props;
  const id = useId();
  const [current, setCurrent] = useState(value);
  const history = useRef<{ undo: unknown[]; redo: unknown[] }>({ undo: [], redo: [] });
  const show = (next: unknown) => {
    setCurrent(next);
    onValue(Array.isArray(next) && next.length ? next : undefined);
  };
  const step = (action: "undo" | "redo") => {
    const from = history.current[action];
    if (!from.length) return;
    history.current[action === "undo" ? "redo" : "undo"].push(current ?? []);
    show(from.pop());
  };
  const label = field.label || field.key || "";
  return (
    <div className="admin-field">
      <span id={id}>{field.required ? m("field.required", { field: label }) : label}</span>
      <Suspense>
        <RichField
          value={current ?? []}
          label={label}
          labelledBy={id}
          description={field.help}
          required={field.required}
          maxLength={field.max_length}
          className="admin-input"
          onChange={(next) => {
            history.current = { undo: [...history.current.undo, current ?? []], redo: [] };
            show(next);
          }}
          onHistory={step}
        />
      </Suspense>
      {field.help && <p className="admin-help">{field.help}</p>}
    </div>
  );
}
