import { setPreference, usePreferences, type Preferences } from "./preferences";
import { words } from "./words";

// The modes in the options menu (K9, G1 to G5): how the editor looks, and which view of the entry
// shows. A chunk of its own, fetched with the menu's, like the preferences dialog it opens.
const w = words({
  view: "View",
  topToolbar: "Top toolbar",
  spotlight: "Spotlight",
  distractionFree: "Distraction free",
  editor: "Editor",
  visual: "Visual editor",
  markdown: "Markdown",
  json: "JSON",
  preferences: "Preferences",
});

export type View = "visual" | "markdown" | "json";

const itemClass =
  "flex w-full items-center gap-2 rounded-sm px-2 py-1.5 text-start text-sm hover:bg-accent focus:bg-accent focus:outline-none";

const MODES = ["topToolbar", "spotlight", "distractionFree"] as const satisfies (keyof Preferences)[];
const VIEWS = ["visual", "markdown", "json"] as const;

function Item(props: {
  role: "menuitemcheckbox" | "menuitemradio" | "menuitem";
  checked?: boolean;
  label: string;
  onClick: () => void;
}) {
  return (
    <button
      type="button"
      role={props.role}
      aria-checked={props.checked}
      tabIndex={-1}
      className={itemClass}
      onClick={props.onClick}
    >
      <span aria-hidden="true" className="w-4">
        {props.checked ? "✓" : ""}
      </span>
      <span className="flex-1">{props.label}</span>
    </button>
  );
}

export default function ModeItems(props: {
  view: View;
  onView: (view: View) => void;
  onPreferences: () => void;
}) {
  const preferences = usePreferences();
  return (
    <>
      <div role="group" aria-label={w("view")}>
        {MODES.map((mode) => (
          <Item
            key={mode}
            role="menuitemcheckbox"
            checked={preferences[mode]}
            label={w(mode)}
            onClick={() => setPreference(mode, !preferences[mode])}
          />
        ))}
      </div>
      <div role="group" aria-label={w("editor")}>
        {VIEWS.map((view) => (
          <Item
            key={view}
            role="menuitemradio"
            checked={props.view === view}
            label={w(view === "visual" ? "visual" : view)}
            onClick={() => props.onView(view)}
          />
        ))}
      </div>
      <div role="group" aria-label={w("preferences")}>
        <Item role="menuitem" label={w("preferences")} onClick={props.onPreferences} />
      </div>
    </>
  );
}
