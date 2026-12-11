import { useEffect, useSyncExternalStore } from "react";
import { t } from "../i18n";
import { optionId, type MenuStore } from "./slash-menu";

// Listbox of insertable blocks. Focus stays in the editor; the active option is exposed to
// assistive technologies through aria-activedescendant on the editing area.
export function SlashMenu({ store, editorElement }: { store: MenuStore; editorElement: HTMLElement | null }) {
  const state = useSyncExternalStore(store.subscribe, store.get, store.get);
  const active = state?.items[state.active];

  useEffect(() => {
    if (!editorElement) return;
    if (active) {
      editorElement.setAttribute("aria-activedescendant", optionId(active.id));
      editorElement.setAttribute("aria-controls", "rubrel-slash-menu");
    } else {
      editorElement.removeAttribute("aria-activedescendant");
      editorElement.removeAttribute("aria-controls");
    }
  }, [active, editorElement]);

  if (!state) return null;
  const style = state.rect ? { top: state.rect.bottom + 4, left: state.rect.left } : undefined;
  return (
    <div
      id="rubrel-slash-menu"
      role="listbox"
      aria-label={t("editor.insert.menu")}
      className="fixed z-50 max-h-80 w-72 overflow-y-auto rounded-sm border border-border bg-popover p-1 text-popover-foreground"
      style={style}
    >
      {state.items.length === 0 && (
        <p className="px-3 py-2 text-muted-foreground">{t("editor.insert.empty")}</p>
      )}
      {state.items.map((item, index) => (
        <div
          key={item.id}
          id={optionId(item.id)}
          role="option"
          aria-selected={index === state.active}
          className="cursor-pointer rounded-sm px-3 py-2 aria-selected:bg-accent aria-selected:text-accent-foreground"
          onMouseDown={(event) => {
            event.preventDefault();
            state.choose(item);
          }}
        >
          <span className="block font-medium">{item.title}</span>
          {item.description && (
            <span className="block text-sm text-muted-foreground">{item.description}</span>
          )}
        </div>
      ))}
    </div>
  );
}
