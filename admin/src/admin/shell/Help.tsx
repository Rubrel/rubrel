import { KeyList, Sheet } from "../../editor/Modal";
import { formatShortcut, HELP_SHORTCUTS, PALETTE_SHORTCUT } from "../../i18n";
import type { Route } from "../router";
import { helpKey, s } from "./messages";

// Spec: F-AIDE-01: the short help of the screen one is on, and the sheet of keyboard shortcuts with
// the names of this platform's keys.

const keys = (...chords: string[]) => chords.map((chord) => formatShortcut(chord));

export default function Help({ route, onClose }: { route: Route; onClose: () => void }) {
  return (
    <Sheet title={s("help.title")} close={s("help.close")} onClose={onClose}>
      <section className="mb-4">
        <h3 className="mb-1 font-medium">{s("help.screen")}</h3>
        <p className="text-sm">{s(helpKey(route))}</p>
      </section>
      <KeyList
        title={s("help.anywhere")}
        rows={[
          { label: s("help.palette"), keys: keys(PALETTE_SHORTCUT) },
          { label: s("help.help"), keys: keys(...HELP_SHORTCUTS) },
        ]}
      />
      <KeyList
        title={s("help.results")}
        rows={[
          { label: s("help.results.move"), keys: keys("ArrowUp", "ArrowDown") },
          { label: s("help.results.run"), keys: keys("Enter") },
          { label: s("help.results.close"), keys: keys("Escape") },
        ]}
      />
    </Sheet>
  );
}
