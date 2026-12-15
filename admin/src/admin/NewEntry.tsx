import { useRef, useState, type FormEvent } from "react";
import { collectionPath, request, type Entry } from "./api";
import type { Listing } from "./lists/Entries";
import { l } from "./lists/words";
import { m } from "./messages";
import { BLUEPRINT, emptyDocument, shapeOf, slugify, type Model } from "./model";
import { go, href } from "./router";
import { Labelled, Problems, TextField } from "./ui";

// The primary action of a list: a button that opens a dialog asking for the title. The address is made
// from it, and can be changed under "Advanced". Fetched with a list someone may add to.

// Creates a draft, then opens it in the editor.
export default function NewEntry({ listing }: { listing: Pick<Listing, "collection"> }) {
  const [title, setTitle] = useState("");
  const [typed, setTyped] = useState<string | null>(null);
  const [error, setError] = useState<unknown>(null);
  const [busy, setBusy] = useState(false);
  const dialog = useRef<HTMLDialogElement>(null);
  const { collection } = listing;
  const blueprints = (collection.model as Model).blueprints;
  const [blueprint, setBlueprint] = useState(blueprints[0]?.key);
  const shape = shapeOf(collection.model as Model, { [BLUEPRINT]: blueprint });
  const slug = typed ?? slugify(title);
  const submit = (event: FormEvent) => {
    event.preventDefault();
    setBusy(true);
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
    <>
      <button
        type="button"
        className="admin-button admin-primary"
        data-open
        onClick={() => dialog.current?.showModal()}
      >
        {m("entries.new")}
      </button>
      <dialog ref={dialog} className="admin-dialog">
        <form onSubmit={submit} aria-label={m("entries.new")}>
          <h2>{m("entries.new")}</h2>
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
          {/* An address that is refused opens the part that holds it. */}
          <details open={typed !== null || (!!title && !slug)}>
            <summary>{l("entries.advanced")}</summary>
            <TextField
              label={m("common.slug")}
              required
              pattern="[a-z0-9]+(-[a-z0-9]+)*"
              value={slug}
              onValue={setTyped}
            />
          </details>
          <Problems error={error} />
          <div className="admin-actions">
            <button type="button" className="admin-button" onClick={() => dialog.current?.close()}>
              {l("entries.cancel")}
            </button>
            <button type="submit" className="admin-button admin-primary" disabled={busy}>
              {m("entries.create")}
            </button>
          </div>
        </form>
      </dialog>
    </>
  );
}
