import { Input } from "@/components/ui/input";
import { Button } from "@/components/ui/button";
import { useEffect, useId, useRef, useState, type KeyboardEvent, type ReactNode } from "react";
import { t } from "../i18n";
import { Icon } from "./Icon";
import { gridMove, type InserterGroup } from "./inserter-items";
import { MenuOption } from "./SlashMenu";

export type Entry = {
  key: string;
  title: string;
  description?: string;
  icon?: string;
  choose: () => void;
  preview?: ReactNode;
  // Dragging the entry onto the page (inserter-drag.ts).
  drag?: { start: (data: DataTransfer) => void; end: () => void };
};

// Tiles per row (inserter.css draws the same number).
const COLUMNS = 3;

// A search box driving a grouped listbox (WAI-ARIA combobox): focus stays in the box, the arrows
// move the active option (by row and column among tiles; left and right once the box is empty, so
// they keep moving the caret otherwise), Enter chooses it, Escape leaves. Tiles have a strip under
// the list that says what the active block is.
export function SearchList(props: {
  label: string;
  empty: string;
  variant: "tile" | "card";
  groups: InserterGroup<Entry>[];
  query: string;
  onQuery: (query: string) => void;
  onEscape: () => void;
  // Whether the box takes focus when the list appears: when the inserter opens, not on a tab change.
  autoFocus?: boolean;
  // Between the box and the list (the pattern categories).
  filters?: ReactNode;
}) {
  const id = useId();
  const input = useRef<HTMLInputElement>(null);
  const [active, setActive] = useState(0);
  const entries = props.groups.flatMap((group) => group.items);
  const sizes = props.groups.map((group) => group.items.length);
  const current = Math.min(active, entries.length - 1);
  const chosen = entries[current];
  const optionId = (index: number) => `${id}-option-${index}`;
  const starts = sizes.map((_, index) => sizes.slice(0, index).reduce((total, size) => total + size, 0));

  useEffect(() => {
    document.getElementById(`${id}-option-${current}`)?.scrollIntoView?.({ block: "nearest" });
  }, [id, current, props.query]);

  const moves = (key: string) =>
    key === "ArrowDown" ||
    key === "ArrowUp" ||
    (props.variant === "tile" && props.query === "" && (key === "ArrowLeft" || key === "ArrowRight"));

  const onKeyDown = (event: KeyboardEvent<HTMLInputElement>) => {
    if (event.metaKey || event.ctrlKey || event.altKey || event.shiftKey) return;
    if (moves(event.key) && entries.length > 0) {
      event.preventDefault();
      setActive(gridMove(sizes, current, event.key, props.variant === "tile" ? COLUMNS : 1));
    } else if (event.key === "Enter") {
      event.preventDefault();
      chosen?.choose();
    } else if (event.key === "Escape") {
      event.preventDefault();
      props.onEscape();
    }
  };
  const search = (query: string) => {
    props.onQuery(query);
    setActive(0);
  };

  return (
    <div className="rubrel-search-list">
      <div className="rubrel-search">
        <Icon name="search" size={18} />
        <Input
          ref={input}
          type="search"
          role="combobox"
          aria-label={t("editor.inserter.search")}
          aria-expanded="true"
          aria-autocomplete="list"
          aria-controls={`${id}-list`}
          aria-activedescendant={current >= 0 ? optionId(current) : undefined}
          // The inserter opens to search: focus goes to the box, as in Gutenberg.
          autoFocus={props.autoFocus}

          placeholder={t("editor.inserter.search")}
          value={props.query}
          onChange={(event) => search(event.target.value)}
          onKeyDown={onKeyDown}
        />
      </div>
      {props.filters}
      {entries.length === 0 && (
        <div className="rubrel-empty">
          <Icon name="search-x" size={32} />
          <p role="status">{props.empty}</p>
          {props.query !== "" && (
            <Button
              variant="outline"
              type="button"

              onClick={() => {
                search("");
                input.current?.focus();
              }}
            >
              {t("editor.inserter.clear")}
            </Button>
          )}
        </div>
      )}
      <div
        id={`${id}-list`}
        role="listbox"
        aria-label={props.label}
        hidden={entries.length === 0}
        className="rubrel-options"
      >
        {props.groups.map((group, index) => (
          <div key={group.id} role="group" aria-label={group.label}>
            <div aria-hidden="true" className="rubrel-list-heading">
              {group.label}
            </div>
            <div className={props.variant === "tile" ? "rubrel-tiles" : "rubrel-cards"}>
              {group.items.map((entry, offset) => {
                const position = (starts[index] ?? 0) + offset;
                return (
                  <MenuOption
                    key={entry.key}
                    id={optionId(position)}
                    variant={props.variant}
                    selected={position === current}
                    title={entry.title}
                    description={entry.description}
                    icon={entry.icon}
                    onChoose={entry.choose}
                    drag={entry.drag}
                    onPoint={() => setActive(position)}
                  >
                    {entry.preview}
                  </MenuOption>
                );
              })}
            </div>
          </div>
        ))}
      </div>
      {props.variant === "tile" && chosen && (
        // A picture of the option's own description, for the eyes: screen readers have the latter.
        <div aria-hidden="true" className="rubrel-about">
          <span className="rubrel-about-icon">
            <Icon name={chosen.icon ?? "box"} size={24} />
          </span>
          <span>
            <strong>{chosen.title}</strong>
            <span>{chosen.description}</span>
          </span>
        </div>
      )}
    </div>
  );
}
