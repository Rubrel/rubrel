import { Button } from "@/components/ui/button";
import { useState, type FormEvent } from "react";
import { format, type Values } from "../../i18n";
import { entryPath, request, type Collection, type Entry } from "../api";
import { useLoad } from "../load";
import { m } from "../messages";
import { AdminDialog } from "../modal";
import type { EntryShape } from "../model";
import { Pending, Problems, TextField } from "../ui";

// The title and the address of an entry, changed without leaving the list (ADR 0089). It saves the
// working copy, as the entry's screen does: what is online changes only when published.

const words = {
  "quick.title": "Quick edit: {entry}",
  "quick.shared": "The title is the same in every language: saving changes the other versions too.",
  "quick.online": "What is online changes when the entry is published again.",
  "quick.save": "Save",
  "quick.cancel": "Cancel",
};
const w = (key: keyof typeof words, values?: Values) => format(words[key], values);

type Props = {
  collection: Collection;
  shape: EntryShape;
  entry: Entry;
  name: string;
  onClose: (saved?: Entry) => void;
};

function Form({ collection, shape, entry, onClose }: Props) {
  const key = shape.title?.key;
  const [title, setTitle] = useState(String((key && entry.data?.[key]) ?? ""));
  const [slug, setSlug] = useState(entry.slug ?? "");
  const [error, setError] = useState<unknown>();
  const [busy, setBusy] = useState(false);
  const submit = (event: FormEvent) => {
    event.preventDefault();
    setBusy(true);
    const data = { ...entry.data, ...(key ? { [key]: title } : {}) };
    request<Entry>("PUT", entryPath(collection.handle, entry.id), {
      slug,
      data,
      revision: entry.revision,
    }).then(onClose, (failure) => {
      setError(failure);
      setBusy(false);
    });
  };
  return (
    <form onSubmit={submit} className="flex flex-col gap-4">
      {key && !collection.read_only_fields?.includes(key) && (
        <TextField
          label={m("entries.title")}
          help={shape.title?.shared ? w("quick.shared") : undefined}
          required
          value={title}
          onValue={setTitle}
        />
      )}
      <TextField
        label={m("common.slug")}
        required
        pattern="[a-z0-9]+(-[a-z0-9]+)*"
        value={slug}
        onValue={setSlug}
      />
      {!!entry.published_revision && <p className="text-xs text-muted-foreground">{w("quick.online")}</p>}
      <Problems error={error} />
      <div className="flex flex-wrap justify-end gap-2">
        <Button variant="outline" type="button" onClick={() => onClose()}>
          {w("quick.cancel")}
        </Button>
        <Button type="submit" disabled={busy}>
          {w("quick.save")}
        </Button>
      </div>
    </form>
  );
}

export default function QuickEdit(props: Props) {
  // The list holds a few fields only: saving needs the whole entry.
  const load = useLoad(`quick:${props.entry.id}`, () =>
    request<Entry>("GET", entryPath(props.collection.handle, props.entry.id)),
  );
  return (
    <AdminDialog title={w("quick.title", { entry: props.name })} onClose={() => props.onClose()}>
      {load.data ? <Form {...props} entry={load.data} /> : <Pending load={load} />}
    </AdminDialog>
  );
}
