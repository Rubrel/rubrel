import { Label } from "@/components/ui/label";
import { Checkbox } from "@/components/ui/checkbox";
import { useMemo } from "react";
import type { BlockRegistry } from "./registry";
import { Sheet } from "./Modal";
import { setPreference, usePreferences, type Preferences } from "./preferences";
import { slashItems } from "./slash-menu";
import { words } from "./words";

// The preferences dialog (K9, G6 to G11): what shows, how the top bar reads, which blocks the
// inserter offers. A lazy chunk, opened from the options menu.
const w = words({
  title: "Preferences",
  close: "Close",
  general: "General",
  blockPath: "Show the block path",
  listView: "Keep the list view open",
  accessibility: "Accessibility",
  labels: "Show names on the top bar's buttons",
  blocks: "Blocks",
  blocksHelp: "The blocks the inserter and the slash menu offer. Clear a block to hide it.",
});

function Check(props: { name: keyof Preferences & ("blockPath" | "listView" | "labels"); label: string }) {
  const preferences = usePreferences();
  return (
    <Label className="flex items-center gap-2 py-1 text-sm font-normal">
      <Checkbox
        checked={preferences[props.name]}
        onCheckedChange={(checked) => setPreference(props.name, checked)}
      />
      {props.label}
    </Label>
  );
}

export default function PreferencesDialog(props: { registry: BlockRegistry; onClose: () => void }) {
  const { hidden } = usePreferences();
  // Every block, hidden or not; the paragraph always stays, it is what the page falls back to.
  const items = useMemo(
    () => slashItems(props.registry, true).filter((item) => item.id !== "paragraph"),
    [props.registry],
  );
  const toggle = (id: string, shown: boolean) =>
    setPreference("hidden", shown ? hidden.filter((name) => name !== id) : [...hidden, id]);
  return (
    <Sheet title={w("title")} close={w("close")} onClose={props.onClose}>
      <fieldset className="mb-4">
        <legend className="mb-1 font-medium">{w("general")}</legend>
        <Check name="blockPath" label={w("blockPath")} />
        <Check name="listView" label={w("listView")} />
      </fieldset>
      <fieldset className="mb-4">
        <legend className="mb-1 font-medium">{w("accessibility")}</legend>
        <Check name="labels" label={w("labels")} />
      </fieldset>
      <fieldset>
        <legend className="mb-1 font-medium">{w("blocks")}</legend>
        <p className="mb-1 text-sm text-muted-foreground">{w("blocksHelp")}</p>
        {items.map((item) => (
          <Label key={item.id} className="flex items-center gap-2 py-1 text-sm font-normal">
            <Checkbox
              checked={!hidden.includes(item.id)}
              onCheckedChange={(checked) => toggle(item.id, checked)}
            />
            {item.title}
          </Label>
        ))}
      </fieldset>
    </Sheet>
  );
}
