import type { KeyboardEvent } from "react";
import { itemFor } from "./roving";

export type Segment = {
  value: string;
  // What shows; `name` is what is read and hovered when it says more.
  label: string;
  name?: string;
};

// A one-of choice among a few values, as joined buttons: a WAI-ARIA radio group with one tab stop,
// whose arrows, Home and End move and choose.
export function Segmented(props: {
  labelledBy: string;
  describedBy?: string;
  options: readonly Segment[];
  value: string | null;
  // The value in force from elsewhere (a smaller screen size) while none is chosen here.
  inherited?: string;
  onChange: (value: string) => void;
}) {
  const chosen = props.options.findIndex((option) => option.value === props.value);
  const onKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    const items = [...event.currentTarget.querySelectorAll<HTMLElement>('[role="radio"]')];
    const index = items.indexOf(event.target as HTMLElement);
    const vertical = event.key === "ArrowUp" || event.key === "ArrowDown";
    const target = itemFor(
      items,
      index,
      event.key,
      vertical ? "ArrowUp" : "ArrowLeft",
      vertical ? "ArrowDown" : "ArrowRight",
      true,
    );
    if (!target) return;
    event.preventDefault();
    target.focus();
    target.click();
  };
  return (
    <div
      role="radiogroup"
      aria-labelledby={props.labelledBy}
      aria-describedby={props.describedBy}
      className="rubrel-segments"
      onKeyDown={onKeyDown}
    >
      {props.options.map((option, index) => (
        <button
          key={option.value}
          type="button"
          role="radio"
          aria-checked={index === chosen}
          tabIndex={index === Math.max(chosen, 0) ? 0 : -1}
          aria-label={option.name}
          title={option.name}
          data-inherited={(chosen < 0 && option.value === props.inherited) || undefined}
          className="rubrel-segment"
          onClick={() => props.onChange(option.value)}
        >
          {option.label}
        </button>
      ))}
    </div>
  );
}
