import { lazy, Suspense, useEffect, useEffectEvent, useState } from "react";
import { ariaShortcut, formatShortcut, HELP_SHORTCUTS, matchesShortcut, PALETTE_SHORTCUT } from "../../i18n";
import type { Session } from "../api";
import type { AdminKey } from "../messages";
import type { Route } from "../router";
import { s } from "./messages";
import "./shell.css";

// Spec: F-RECH-01, F-AIDE-01, ADR 0056: the admin's global keys and the two buttons that do the same.
// The palette and the help are chunks of their own, fetched when first asked for.
const loadPalette = () => import("./Palette");
const Palette = lazy(loadPalette);
const Help = lazy(() => import("./Help"));

export type ToolsProps = {
  route: Route;
  session: Session;
  // The sections of the main navigation this session is offered.
  screens: readonly (readonly [string, AdminKey, boolean, AdminKey?])[];
  onSignOut: () => void;
  // The editor's screen has no sidebar: only the keys, and the events of its own button.
  bare?: boolean;
};

type Open = "palette" | "help" | null;

// Which dialog a key asks for. A key something else used (the editor, adding a link) is left alone.
function askedBy(event: KeyboardEvent): Open {
  if (event.defaultPrevented || event.isComposing) return null;
  if (matchesShortcut(event, PALETTE_SHORTCUT)) return "palette";
  const typing = (event.target as Element).closest?.("input, textarea, select, [contenteditable='true']");
  const help = HELP_SHORTCUTS.some(
    // Option+Shift+H types a character in a field on a Mac: only Mod-/ opens the help there.
    (key) => !(typing && key.startsWith("Shift-Alt")) && matchesShortcut(event, key),
  );
  return help ? "help" : null;
}

export default function Tools(props: ToolsProps) {
  const [open, setOpen] = useState<Open>(null);
  const close = () => setOpen(null);
  const onKey = useEffectEvent((event: KeyboardEvent) => {
    const asked = askedBy(event);
    if (!asked) return;
    // Another modal dialog, such as the one of an ended session, keeps the screen.
    if (!open && document.querySelector("dialog[open]")) return;
    event.preventDefault();
    setOpen(open === asked ? null : asked);
  });
  useEffect(() => {
    const key = (event: KeyboardEvent) => onKey(event);
    const palette = () => setOpen("palette");
    window.addEventListener("keydown", key);
    window.addEventListener("rubrel:palette", palette);
    return () => {
      window.removeEventListener("keydown", key);
      window.removeEventListener("rubrel:palette", palette);
    };
  }, []);
  return (
    <>
      {!props.bare && (
        <div className="shell-tools">
          <button
            type="button"
            className="admin-button"
            aria-keyshortcuts={ariaShortcut(PALETTE_SHORTCUT)}
            onClick={() => setOpen("palette")}
            onPointerEnter={() => void loadPalette()}
            onFocus={() => void loadPalette()}
          >
            {s("tools.search")}
            <kbd aria-hidden="true">{formatShortcut(PALETTE_SHORTCUT)}</kbd>
          </button>
          <button
            type="button"
            className="admin-button"
            aria-keyshortcuts={ariaShortcut("Mod-/")}
            onClick={() => setOpen("help")}
          >
            {s("tools.help")}
          </button>
        </div>
      )}
      <Suspense fallback={null}>
        {open === "palette" && <Palette {...props} onClose={close} onHelp={() => setOpen("help")} />}
        {open === "help" && <Help route={props.route} onClose={close} />}
      </Suspense>
    </>
  );
}
