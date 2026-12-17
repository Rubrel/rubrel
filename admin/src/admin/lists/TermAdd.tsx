import { Button } from "@/components/ui/button";
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select";
import { useState, type FormEvent } from "react";
import { collectionPath, request, type Collection, type Entry } from "../api";
import { emptyDocument, slugify, type EntryShape } from "../model";
import { Labelled, Problems, TextField } from "../ui";
import { nameOf } from "./name";
import type { TermsView } from "./term-rows";
import { l } from "./words";
import "./terms.css";

// Spec: F-CONT-06: a term is added where the terms are: a name and, in a tree, a parent, then the next one.
// It starts as a draft, as an entry does; a term is a small thing, so there is no dialog.

type Props = { collection: Collection; shape: EntryShape; entries: Entry[]; view?: TermsView };

export default function TermAdd({ collection, shape, entries, view }: Props) {
  const [name, setName] = useState("");
  const [parent, setParent] = useState("");
  const [error, setError] = useState<unknown>(null);
  const [busy, setBusy] = useState(false);
  const [made, setMade] = useState("");
  const tree = collection.sort === "tree";
  const submit = (event: FormEvent) => {
    event.preventDefault();
    setBusy(true);
    setError(null);
    const data = {
      ...(shape.document ? { [shape.document]: emptyDocument() } : {}),
      ...(shape.title ? { [shape.title.key]: name } : {}),
      ...(tree && parent ? { parent } : {}),
    };
    request<Entry>("POST", `${collectionPath(collection.handle)}/entries`, {
      slug: slugify(name),
      data,
    }).then(
      () => {
        setMade(l("terms.added", { name }));
        setName("");
        setBusy(false);
        document.querySelector<HTMLElement>("[data-term-name]")?.focus();
        window.dispatchEvent(new Event("rubrel:entries-changed"));
      },
      (failure) => {
        setError(failure);
        setBusy(false);
      },
    );
  };
  return (
    <form onSubmit={submit} aria-label={l("terms.add")} className="admin-term-add">
      <TextField label={l("terms.name")} required value={name} onValue={setName} data-term-name="" />
      {tree && (
        <Labelled label={l("terms.parent")}>
          {(control) => (
            <NativeSelect
              {...control}
              className="w-full"
              value={parent}
              onChange={(e) => setParent(e.target.value)}
            >
              <NativeSelectOption value="">{l("terms.noParent")}</NativeSelectOption>
              {entries.map((entry) => (
                <NativeSelectOption key={entry.id} value={entry.id}>
                  {"– ".repeat(view?.depth(entry.id) ?? 0) + nameOf(shape, entry)}
                </NativeSelectOption>
              ))}
            </NativeSelect>
          )}
        </Labelled>
      )}
      <Button type="submit" disabled={busy}>
        {l("terms.addButton")}
      </Button>
      <p role="status" className="basis-full text-sm text-success empty:hidden">
        {made}
      </p>
      <Problems error={error} />
    </form>
  );
}
