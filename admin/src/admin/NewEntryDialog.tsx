import { useEffect, useRef, useState, type FormEvent } from "react";
import { format, type Values } from "../i18n";
import { collectionPath, request, type Collection, type Entry } from "./api";
import { l } from "./lists/words";
import { m } from "./messages";
import { BLUEPRINT, blueprintOf, emptyDocument, shapeOf, slugify, type Model } from "./model";
import { go, href } from "./router";
import { Labelled, Problems, TextField } from "./ui";

// Spec: F-EDIT-02, ADR 0080. The dialog of the new entry button: a title, an address made from it that
// can be changed under "Advanced", and what the entry starts from. Creates a draft, then opens it.

const words = {
  "template.start": "Start from",
  "template.blank": "A blank page",
  "template.saved": "Saved by your team",
  "template.shipped": "Ready-made",
};
const w = (key: keyof typeof words, values?: Values) => format(words[key], values);

type Template = {
  id: string;
  name: string;
  description: string;
  shipped: boolean;
  data: Record<string, unknown>;
};

// A template's data in the fields of this collection's blueprint: the document goes where the collection
// has one, and a field the blueprint lacks, or the person may not write, is left out.
function applied(template: Template | undefined, collection: Collection, blueprint: string | undefined) {
  const { fields } = blueprintOf(collection.model as Model, { [BLUEPRINT]: blueprint });
  const own = fields.map((field) => field.key);
  const document = shapeOf(collection.model as Model, { [BLUEPRINT]: blueprint }).document;
  return Object.fromEntries(
    Object.entries(template?.data ?? {})
      .map(([key, value]) => [key === "$document" ? document : key, value] as const)
      .filter(([key]) => key && own.includes(key) && !collection.read_only_fields?.includes(key)),
  );
}

export default function NewEntryDialog({ collection }: { collection: Collection }) {
  const [title, setTitle] = useState("");
  const [typed, setTyped] = useState<string | null>(null);
  const [error, setError] = useState<unknown>();
  const [busy, setBusy] = useState(false);
  const [templates, setTemplates] = useState<Template[]>([]);
  const [chosen, setChosen] = useState("");
  const dialog = useRef<HTMLDialogElement>(null);
  const blueprints = (collection.model as Model).blueprints;
  const [blueprint, setBlueprint] = useState(blueprints[0]?.key);
  const shape = shapeOf(collection.model as Model, { [BLUEPRINT]: blueprint });
  const slug = typed ?? slugify(title);
  useEffect(() => {
    if (!dialog.current?.open) dialog.current?.showModal();
    // Without templates the dialog is the same: a refusal or a failure is not worth telling.
    request<{ templates: Template[] }>("GET", `/admin${collectionPath(collection.handle)}/templates`).then(
      (found) => setTemplates(found.templates),
      () => undefined,
    );
  }, [collection.handle]);
  // A ready-made template needs a document to fill; a saved one only what its fields hold.
  const usable = templates.filter((template) => !template.shipped || shape.document);
  const template = usable.find((candidate) => candidate.id === chosen);
  const submit = (event: FormEvent) => {
    event.preventDefault();
    setBusy(true);
    const start = applied(template, collection, blueprint);
    const data = {
      ...(blueprints.length > 1 ? { [BLUEPRINT]: blueprint } : {}),
      ...(shape.document ? { [shape.document]: emptyDocument() } : {}),
      ...start,
      ...(shape.title ? { [shape.title.key]: title } : {}),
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
    <dialog ref={dialog} className="admin-dialog">
      <form onSubmit={submit} aria-label={m("entries.new")}>
        <h2>{m("entries.new")}</h2>
        {usable.length > 0 && (
          <Labelled label={w("template.start")} help={template?.description}>
            {(control) => (
              <select
                {...control}
                className="admin-input"
                value={chosen}
                onChange={(e) => {
                  setChosen(e.target.value);
                  const asked = usable.find((candidate) => candidate.id === e.target.value)?.data[BLUEPRINT];
                  if (blueprints.some((b) => b.key === asked)) setBlueprint(asked as string);
                }}
              >
                <option value="">{w("template.blank")}</option>
                {[true, false].map((shipped) => (
                  <optgroup key={String(shipped)} label={w(shipped ? "template.shipped" : "template.saved")}>
                    {usable
                      .filter((candidate) => candidate.shipped === shipped)
                      .map((candidate) => (
                        <option key={candidate.id} value={candidate.id}>
                          {candidate.name}
                        </option>
                      ))}
                  </optgroup>
                ))}
              </select>
            )}
          </Labelled>
        )}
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
  );
}
