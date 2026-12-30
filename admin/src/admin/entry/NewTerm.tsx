import { Button } from "@/components/ui/button";
import type { Entry } from "../api";
import TermAdd from "../lists/TermAdd";
import { AdminDialog } from "../modal";
import { shapeOf, type Model } from "../model";
import { m } from "./entry-messages";
import type { entryChoices } from "./options";

// Spec: F-CONT-06, F-CONT-08: a term is added from the field that points to it, with the form of the terms'
// own screen. Closing the dialog gives the focus back to the button that opened it.

type Props = {
  target: Awaited<ReturnType<typeof entryChoices>>;
  onMade: (entry: Entry, name: string) => void;
  onClose: () => void;
};

export default function NewTerm({ target: { collection, entries }, onMade, onClose }: Props) {
  const depths = new Map(entries.map(({ entry, depth }) => [entry.id, depth]));
  return (
    <AdminDialog title={m("term.new", { name: collection.name })} onClose={onClose}>
      <p className="text-sm text-muted-foreground">{m("term.draft")}</p>
      <TermAdd
        collection={collection}
        shape={shapeOf(collection.model as Model)}
        entries={entries.map(({ entry }) => entry)}
        view={{ depth: (id) => depths.get(id) ?? 0 }}
        onMade={onMade}
      />
      <Button type="button" variant="ghost" className="justify-self-start" onClick={onClose}>
        {m("term.cancel")}
      </Button>
    </AdminDialog>
  );
}
