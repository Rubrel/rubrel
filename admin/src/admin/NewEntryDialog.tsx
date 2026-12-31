import { AdminDialog } from "./modal";
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select";
import { Button } from "@/components/ui/button";
import { Kbd } from "@/components/ui/kbd";
import { Suspense, useEffect, useEffectEvent, useState, type FormEvent, type KeyboardEvent } from "react";
import { ariaShortcut, format, formatShortcut, type Values } from "../i18n";
import { collectionPath, request, type Collection, type Entry } from "./api";
import { l } from "./lists/words";
import { m } from "./messages";
import { BLUEPRINT, blueprintOf, emptyDocument, shapeOf, slugify, type Model } from "./model";
import { go, href } from "./router";
import type { Template } from "./TemplatePicker";
import { Labelled, Problems, TemplatePicker, TextField } from "./ui";

// Spec: F-EDIT-02, ADR 0080. The dialog of the new entry button: a title, an address made from it that
// can be changed under "Advanced", and what the entry starts from. Creates a draft, then opens it.

// Creates and keeps the dialog open for the next one.
const ANOTHER = "Mod-Enter";

const words = {
  "entries.made": "“{title}” was created.",
};
const w = (key: keyof typeof words, values?: Values) => format(words[key], values);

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
  // Until the templates are known: the collection may start its entries from one.
  const [busy, setBusy] = useState(true);
  const [start, setStart] = useState("");
  const [canManage, setCanManage] = useState(false);
  const [templates, setTemplates] = useState<Template[]>([]);
  const [chosen, setChosen] = useState("");
  const [open, setOpen] = useState(true);
  const blueprints = (collection.model as Model).blueprints;
  const [blueprint, setBlueprint] = useState(blueprints[0]?.key);
  const shape = shapeOf(collection.model as Model, { [BLUEPRINT]: blueprint });
  const slug = typed ?? slugify(title);
  // What "create and add another" made so far, said in the dialog that stays open.
  const [made, setMade] = useState("");
  // A ready-made template needs a document to fill; a saved one only what its fields hold.
  const usableOf = (all: Template[]) => all.filter((template) => !template.shipped || shape.document);
  const usable = usableOf(templates);
  const template = usable.find((candidate) => candidate.id === chosen);
  // A template brings the blueprint it was saved with. One that cannot be used is a blank page.
  const choose = (id: string, among = templates) => {
    const next = usableOf(among).find((candidate) => candidate.id === id);
    setChosen(next?.id ?? "");
    const asked = next?.data[BLUEPRINT];
    if (blueprints.some((b) => b.key === asked)) setBlueprint(asked as string);
  };
  const loaded = useEffectEvent((found: { templates: Template[]; start: string; can_manage: boolean }) => {
    setTemplates(found.templates);
    setCanManage(found.can_manage);
    setStart(found.start);
    choose(found.start, found.templates);
  });
  useEffect(() => {
    // Without templates the dialog is the same: a refusal or a failure is not worth telling.
    request<{ templates: Template[]; start: string; can_manage: boolean }>(
      "GET",
      `/admin${collectionPath(collection.handle)}/templates`,
    )
      .then((found) => loaded(found))
      .catch(() => undefined)
      .finally(() => setBusy(false));
  }, [collection.handle]);
  const create = (another: boolean) => {
    setBusy(true);
    setError(undefined);
    const start = applied(template, collection, blueprint);
    const data = {
      ...(blueprints.length > 1 ? { [BLUEPRINT]: blueprint } : {}),
      ...(shape.document ? { [shape.document]: emptyDocument() } : {}),
      ...start,
      ...(shape.title ? { [shape.title.key]: title } : {}),
    };
    request<Entry>("POST", `${collectionPath(collection.handle)}/entries`, { slug, data }).then(
      (created) => {
        if (!another) return go(href.entry(collection.handle, created.id));
        setMade(w("entries.made", { title: title || slug }));
        setTitle("");
        setTyped(null);
        setBusy(false);
        document.querySelector<HTMLElement>("[data-slot='dialog-content'] input")?.focus();
        window.dispatchEvent(new Event("rubrel:entries-changed"));
      },
      (failure) => {
        setError(failure);
        setBusy(false);
      },
    );
  };
  const submit = (event: FormEvent) => {
    event.preventDefault();
    create(false);
  };
  // Mod-Enter creates and stays, from any field of the form; the browser's own checks still apply.
  const onKeyDown = (event: KeyboardEvent<HTMLFormElement>) => {
    if (event.key !== "Enter" || !(event.metaKey || event.ctrlKey)) return;
    event.preventDefault();
    if (!busy && event.currentTarget.reportValidity()) create(true);
  };
  return (
    <AdminDialog title={m("entries.new")} open={open} onClose={() => setOpen(false)}>
      <form
        onSubmit={submit}
        onKeyDown={onKeyDown}
        aria-label={m("entries.new")}
        className="flex flex-col gap-4"
      >
        <p role="status" className="text-sm text-success empty:hidden">
          {made}
        </p>
        {usable.length > 0 && (
          <Suspense>
            <TemplatePicker
              collection={collection.handle}
              templates={usable}
              start={usable.some((candidate) => candidate.id === start) ? start : ""}
              canManage={canManage}
              value={chosen}
              onChoose={choose}
              onStart={setStart}
            />
          </Suspense>
        )}
        {blueprints.length > 1 && (
          <Labelled label={m("entries.blueprint")}>
            {(control) => (
              <NativeSelect
                {...control}
                className="w-full"
                value={blueprint}
                onChange={(e) => setBlueprint(e.target.value)}
              >
                {blueprints.map((b) => (
                  <NativeSelectOption key={b.key} value={b.key}>
                    {b.label || b.key}
                  </NativeSelectOption>
                ))}
              </NativeSelect>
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
        <div className="flex flex-wrap justify-end gap-2">
          <Button variant="outline" type="button" onClick={() => setOpen(false)}>
            {l("entries.cancel")}
          </Button>
          <Button
            variant="outline"
            type="button"
            disabled={busy}
            aria-keyshortcuts={ariaShortcut(ANOTHER)}
            onClick={(e) => e.currentTarget.form?.reportValidity() && create(true)}
          >
            {l("entries.another")}
            <Kbd aria-hidden="true">{formatShortcut(ANOTHER)}</Kbd>
          </Button>
          <Button type="submit" disabled={busy}>
            {m("entries.create")}
          </Button>
        </div>
      </form>
    </AdminDialog>
  );
}
