import { useState, type FormEvent } from "react";
import { collectionPath, request, type Entry } from "./api";
import type { Listing } from "./Entries";
import { m } from "./messages";
import { BLUEPRINT, emptyDocument, shapeOf, slugify, type Model } from "./model";
import { go, href } from "./router";
import { Labelled, Problems, TextField } from "./ui";

// The form of a new entry, fetched with a list someone may add to.

// Creates a draft, then opens it in the editor.
export default function NewEntry({ listing }: { listing: Pick<Listing, "collection"> }) {
  const [title, setTitle] = useState("");
  const [typed, setTyped] = useState<string | null>(null);
  const [error, setError] = useState<unknown>(null);
  const [busy, setBusy] = useState(false);
  const { collection } = listing;
  const blueprints = (collection.model as Model).blueprints;
  const [blueprint, setBlueprint] = useState(blueprints[0]?.key);
  const shape = shapeOf(collection.model as Model, { [BLUEPRINT]: blueprint });
  const slug = typed ?? slugify(title);
  const submit = (event: FormEvent) => {
    event.preventDefault();
    setBusy(true);
    setError(null);
    const data = {
      ...(blueprints.length > 1 ? { [BLUEPRINT]: blueprint } : {}),
      ...(shape.title ? { [shape.title.key]: title } : {}),
      ...(shape.document ? { [shape.document]: emptyDocument() } : {}),
    };
    request<Entry>("POST", `${collectionPath(collection.handle)}/entries`, { slug, data }).then(
      (created) => go(href.entry(collection.handle, created.id)),
      (failure) => {
        setError(failure);
        setBusy(false);
      },
    );
  };
  return (
    <form onSubmit={submit} className="admin-new-entry" aria-label={m("entries.new")}>
      {blueprints.length > 1 && (
        <Labelled label={m("entries.blueprint")}>
          {(control) => (
            <select
              {...control}
              className="admin-input"
              value={blueprint}
              onChange={(e) => setBlueprint(e.target.value)}
            >
              {blueprints.map((b) => (
                <option key={b.key} value={b.key}>
                  {b.label || b.key}
                </option>
              ))}
            </select>
          )}
        </Labelled>
      )}
      {shape.title && <TextField label={m("entries.title")} required value={title} onValue={setTitle} />}
      <TextField
        label={m("common.slug")}
        required
        pattern="[a-z0-9]+(-[a-z0-9]+)*"
        value={slug}
        onValue={setTyped}
      />
      <button type="submit" className="admin-button admin-primary" disabled={busy}>
        {m("entries.create")}
      </button>
      <Problems error={error} />
    </form>
  );
}
