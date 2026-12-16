import { Button } from "@/components/ui/button";
import { KeyList, Sheet } from "../../editor/Modal";
import { formatShortcut, HELP_SHORTCUTS, PALETTE_SHORTCUT } from "../../i18n";
import { screenName, useHelp, type HelpCatalog } from "../help/catalog";
import type { Route } from "../router";
import { s } from "./messages";

// Spec: F-AIDE-01, ADR 0079: the panel of the screen one is on, as the server serves it (the product's
// text or the site's), and the sheet of keyboard shortcuts with the names of this platform's keys.

const keys = (...chords: string[]) => chords.map((chord) => formatShortcut(chord));

function Panel({ title, text }: { title: string; text?: string }) {
  return (
    <section className="mb-4">
      <h3 className="mb-1 font-medium">{title}</h3>
      {text?.split("\n\n").map((paragraph) => (
        <p key={paragraph} className="text-sm">
          {paragraph}
        </p>
      ))}
    </section>
  );
}

function Panels({ route, catalog }: { route: Route; catalog?: HelpCatalog }) {
  const screen = catalog?.entries[`screen.${screenName(route)}`]?.panel;
  const collection = "collection" in route ? route.collection : undefined;
  const about = collection && catalog?.entries[`collection.${collection}`]?.panel;
  return (
    <>
      <Panel title={s("help.screen")} text={screen ?? (catalog ? undefined : s("help.unavailable"))} />
      {about && <Panel title={s("help.collection")} text={about} />}
      {route.screen === "entry" && catalog?.entries["tour.first-article"] && (
        <Button
          variant="outline"
          type="button"
          className="mb-4"
          onClick={() => window.dispatchEvent(new Event("rubrel:tour"))}
        >
          {s("help.tour")}
        </Button>
      )}
    </>
  );
}

export default function Help({ route, onClose }: { route: Route; onClose: () => void }) {
  const catalog = useHelp();
  return (
    <Sheet title={s("help.title")} close={s("help.close")} onClose={onClose}>
      <Panels route={route} catalog={catalog} />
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
      <KeyList
        title={s("help.lists")}
        rows={[
          { label: s("help.lists.range"), keys: [s("help.lists.rangeKeys")] },
          { label: s("help.lists.clear"), keys: keys("Escape") },
          { label: s("help.lists.another"), keys: keys("Mod-Enter") },
          { label: s("help.lists.toast"), keys: ["F6"] },
        ]}
      />
    </Sheet>
  );
}
