import { Fragment, useEffect, useRef, useSyncExternalStore, type ReactNode } from "react";
import { t } from "../i18n";
import { useFloating } from "./floating";
import { Icon } from "./Icon";
import { CATEGORY_LABELS, optionId, type MenuStore } from "./slash-menu";

// Listbox of insertable blocks. Focus stays in the editor; the active option is exposed to
// assistive technologies through aria-activedescendant on the editing area.
export function SlashMenu({ store, editorElement }: { store: MenuStore; editorElement: HTMLElement | null }) {
  const state = useSyncExternalStore(store.subscribe, store.get, store.get);
  const active = state?.items[state.active];
  const list = useRef<HTMLDivElement>(null);
  useFloating(list, () => state?.rect?.());

  useEffect(() => {
    if (!editorElement) return;
    if (active) {
      editorElement.setAttribute("aria-activedescendant", optionId(active.id));
      editorElement.setAttribute("aria-controls", "rubrel-slash-menu");
      // The list scrolls under the keys: the active option stays in sight.
      document.getElementById(optionId(active.id))?.scrollIntoView?.({ block: "nearest" });
    } else {
      editorElement.removeAttribute("aria-activedescendant");
      editorElement.removeAttribute("aria-controls");
    }
  }, [active, editorElement]);

  if (!state) return null;
  return (
    <div
      ref={list}
      id="rubrel-slash-menu"
      role="listbox"
      aria-label={t("editor.insert.menu")}
      className="rubrel-popup rubrel-slash"
    >
      {state.items.length === 0 && <p className="rubrel-popup-note">{t("editor.insert.empty")}</p>}
      {/* The items come sorted by category: a heading where it changes. */}
      {state.items.map((item, index) => (
        <Fragment key={item.id}>
          {item.category !== state.items[index - 1]?.category && (
            <div role="presentation" className="rubrel-list-heading">
              {t(CATEGORY_LABELS[item.category])}
            </div>
          )}
          <MenuOption
            id={optionId(item.id)}
            selected={index === state.active}
            title={item.title}
            description={item.description}
            icon={item.icon}
            onChoose={() => state.choose(item)}
          />
        </Fragment>
      ))}
    </div>
  );
}

// One option of an insertion list: the `/` menu and the inserter's rows, tiles and pattern cards.
// A tile is named by its title and described by its description, which it does not show (the strip
// under the list does); rows and cards are read as they show. A press does not move the focus, which stays in the text or the search box.
export function MenuOption(props: {
  id: string;
  selected: boolean;
  title: string;
  description?: string;
  icon?: string;
  variant?: "row" | "tile" | "card";
  onChoose: () => void;
  // Makes the option under the pointer the active one.
  onPoint?: () => void;
  // A picture of what the option inserts.
  children?: ReactNode;
  // Makes the option draggable onto the page (the inserter's); chosen on click then, since a
  // mouse down that is not cancelled is what starts a drag.
  drag?: { start: (data: DataTransfer) => void; end: () => void };
}) {
  const { id, title, description, variant = "row" } = props;
  const tile = variant === "tile";
  return (
    <div
      id={id}
      role="option"
      aria-selected={props.selected}
      aria-labelledby={tile ? `${id}-title` : undefined}
      aria-describedby={tile && description ? `${id}-text` : undefined}
      className={`rubrel-option rubrel-option-${variant}`}
      onMouseMove={props.onPoint}
      draggable={props.drag ? true : undefined}
      onDragStart={props.drag && ((event) => props.drag?.start(event.dataTransfer))}
      onDragEnd={props.drag?.end}
      onMouseDown={(event) => {
        if (props.drag) return;
        event.preventDefault();
        props.onChoose();
      }}
      onClick={props.drag ? props.onChoose : undefined}
    >
      {props.children}
      {props.icon && (
        <span className="rubrel-option-icon">
          <Icon name={props.icon} size={tile ? 24 : 20} />
        </span>
      )}
      <span className="rubrel-option-words">
        <span id={`${id}-title`} className="rubrel-option-title">
          {title}
        </span>
        {description && (
          <span id={`${id}-text`} className="rubrel-option-text" hidden={tile}>
            {description}
          </span>
        )}
      </span>
    </div>
  );
}
