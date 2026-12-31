import { Button } from "@/components/ui/button";
import { Kbd } from "@/components/ui/kbd";
import { lazy, Suspense, useEffect, useEffectEvent, useState } from "react";
import { ariaShortcut, formatShortcut, HELP_SHORTCUTS, matchesShortcut, PALETTE_SHORTCUT } from "../../i18n";
import type { Session } from "../api";
import { useHelp } from "../help/catalog";
import type { AdminKey } from "../messages";
import type { Route } from "../router";
import { s } from "./messages";

// Spec: F-RECH-01, F-AIDE-01, ADR 0056: the admin's global keys and the two buttons that do the same.
// The palette and the help are chunks of their own, fetched when first asked for.
const loadPalette = () => import("./Palette");
const Palette = lazy(loadPalette);
const Help = lazy(() => import("./Help"));
// The guided tour of a first article (F-AIDE-01, ADR 0079): a chunk of its own, fetched when it starts.
const Tour = lazy(() => import("../help/Tour"));
const FIRST_TOUR = "first-article";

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
  // A tour starts by itself once per person, on the screen of an entry; the help offers it again.
  const catalog = useHelp();
  const [replay, setReplay] = useState(false);
  const [over, setOver] = useState(false);
  const tour = catalog?.entries[`tour.${FIRST_TOUR}`]?.steps;
  const first = props.route.screen === "entry" && !catalog?.seen.includes(`tour.${FIRST_TOUR}`) && !over;
  const onKey = useEffectEvent((event: KeyboardEvent) => {
    const asked = askedBy(event);
    if (!asked) return;
    // Another modal dialog, such as the one of an ended session, keeps the screen.
    // A toast is a dialog that keeps nothing from the screen.
    const modal = "[role='dialog']:not([aria-modal='false']), [role='alertdialog']:not([aria-modal='false'])";
    if (!open && document.querySelector(modal)) return;
    event.preventDefault();
    setOpen(open === asked ? null : asked);
  });
  useEffect(() => {
    const key = (event: KeyboardEvent) => onKey(event);
    const palette = () => setOpen("palette");
    const again = () => {
      setOpen(null);
      setReplay(true);
    };
    window.addEventListener("keydown", key);
    window.addEventListener("rubrel:palette", palette);
    window.addEventListener("rubrel:tour", again);
    return () => {
      window.removeEventListener("keydown", key);
      window.removeEventListener("rubrel:palette", palette);
      window.removeEventListener("rubrel:tour", again);
    };
  }, []);
  return (
    <>
      {!props.bare && (
        <div className="flex gap-2">
          <Button
            variant="outline"
            className="flex-1 justify-between gap-2 bg-card text-muted-foreground"
            aria-keyshortcuts={ariaShortcut(PALETTE_SHORTCUT)}
            onClick={() => setOpen("palette")}
            onPointerEnter={() => void loadPalette()}
            onFocus={() => void loadPalette()}
          >
            {s("tools.search")}
            {/* The narrowest phones have no room for it beside the French words. */}
            <Kbd aria-hidden="true" className="max-[22rem]:hidden">
              {formatShortcut(PALETTE_SHORTCUT)}
            </Kbd>
          </Button>
          <Button
            variant="outline"
            type="button"

            aria-keyshortcuts={ariaShortcut("Mod-/")}
            onClick={() => setOpen("help")}
          >
            {s("tools.help")}
          </Button>
        </div>
      )}
      <Suspense fallback={null}>
        {open === "palette" && <Palette {...props} onClose={close} onHelp={() => setOpen("help")} />}
        {open === "help" && <Help route={props.route} onClose={close} />}
        {tour && (first || replay) && (
          <Tour
            name={FIRST_TOUR}
            steps={tour}
            onEnd={() => {
              setOver(true);
              setReplay(false);
            }}
          />
        )}
      </Suspense>
    </>
  );
}
