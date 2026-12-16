import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select";
import { Button } from "@/components/ui/button";
import { buttonVariants } from "@/components/ui/button-variants";
import { useState, type FormEvent } from "react";
import { format, type Values } from "../i18n";
import { request, type Collection } from "./api";
import { m } from "./messages";
import { go, href } from "./router";
import { SORTS } from "./sorts";
import { defaultModel, slugify, type Model } from "./model";
import { Labelled, Problems, TextField } from "./ui";

// A chunk of its own: collections are read far more often than they are made.

// Words only this screen says, so they travel with it.
const words = {
  "collections.kind.content": "Content",
  "collections.kind.flat": "Flat classification",
  "collections.kind.hierarchical": "Hierarchical classification",
  "schema.title": "Title",
  "schema.parent": "Parent term",
  "collections.handle": "Handle",
  "collections.handle.help": "Lowercase letters, digits and hyphens. It cannot be changed later.",
  "collections.url.help":
    "Where entries are published, with {slug}. Without it, entries have no page and no preview.",
  "collections.icon": "Icon",
  "collections.icon.help": "Name of a Lucide icon, optional.",
  "collections.kind": "Kind",
  "collections.kind.help":
    "A classification holds terms that other collections point to with a reference field.",
  "collections.fields": "New entries have a title and a content field written with the block editor.",
  "collections.create": "Create collection",
};

const w = (key: keyof typeof words, values?: Values) => format(words[key], values);

// F-CONT-06: a classification is a collection of terms; a hierarchical one gives each a parent.
const KINDS: Record<string, keyof typeof words> = {
  content: "collections.kind.content",
  flat: "collections.kind.flat",
  tree: "collections.kind.hierarchical",
};

function modelFor(kind: string, handle: string): Model {
  const model = defaultModel(w("schema.title"), m("schema.content"));
  if (kind === "tree") {
    const parent = { key: "parent", type: "reference", label: w("schema.parent"), to: [handle] };
    model.blueprints[0]?.fields.splice(1, 0, parent);
  }
  return model;
}

// The handle and the URL pattern follow the name until they are edited.
function useCollectionForm() {
  const [form, setForm] = useState({
    name: "",
    handle: "",
    url: "",
    icon: "",
    sort: "date",
    kind: "content",
  });
  const [edited, setEdited] = useState({ handle: false, url: false });
  const handle = edited.handle ? form.handle : slugify(form.name);
  const url = edited.url ? form.url : handle && `/${handle}/{slug}`;
  const set = (key: keyof typeof form) => (value: string) => {
    setForm((previous) => ({ ...previous, [key]: value }));
    if (key === "handle" || key === "url") setEdited((previous) => ({ ...previous, [key]: true }));
  };
  return { ...form, handle, url, set };
}

// F-CONT-01: a collection, created without writing code.
export default function NewCollection() {
  const form = useCollectionForm();
  const [error, setError] = useState<unknown>(null);
  const [busy, setBusy] = useState(false);
  const submit = (event: FormEvent) => {
    event.preventDefault();
    setBusy(true);
    setError(null);
    request<Collection>("POST", "/collections", {
      name: form.name,
      handle: form.handle,
      url_pattern: form.url,
      icon: form.icon,
      sort: form.sort,
      classification: form.kind !== "content",
      model: modelFor(form.kind, form.handle),
    }).then(
      (created) => go(href.entries(created.handle)),
      (failure) => {
        setError(failure);
        setBusy(false);
      },
    );
  };
  return (
    <>
      <form
        onSubmit={submit}
        className="flex w-full max-w-md flex-col items-start gap-4 *:data-[slot=field]:w-full [&>div]:w-full"
      >
        <TextField label={m("common.name")} required value={form.name} onValue={form.set("name")} />
        <TextField
          label={w("collections.handle")}
          help={w("collections.handle.help")}
          required
          pattern="[a-z0-9]+(-[a-z0-9]+)*"
          value={form.handle}
          onValue={form.set("handle")}
        />
        <TextField
          label={m("collections.url")}
          help={w("collections.url.help", { slug: "{slug}" })}
          value={form.url}
          onValue={form.set("url")}
        />
        <TextField
          label={w("collections.icon")}
          help={w("collections.icon.help")}
          value={form.icon}
          onValue={form.set("icon")}
        />
        <Labelled label={m("collections.sort")}>
          {(control) => (
            <NativeSelect
              {...control}
              className="w-full"
              value={form.sort}
              onChange={(event) => form.set("sort")(event.target.value)}
            >
              {Object.entries(SORTS).map(([value, label]) => (
                <NativeSelectOption key={value} value={value}>
                  {m(label)}
                </NativeSelectOption>
              ))}
            </NativeSelect>
          )}
        </Labelled>
        <Labelled label={w("collections.kind")} help={w("collections.kind.help")}>
          {(control) => (
            <NativeSelect
              {...control}
              className="w-full"
              value={form.kind}
              onChange={(event) => {
                form.set("kind")(event.target.value);
                // Terms are placed by hand, a tree of them as a tree, unless a sort was chosen.
                if (form.sort === "date" && event.target.value !== "content") {
                  form.set("sort")(event.target.value === "tree" ? "tree" : "manual");
                }
              }}
            >
              {Object.entries(KINDS).map(([value, label]) => (
                <NativeSelectOption key={value} value={value}>
                  {w(label)}
                </NativeSelectOption>
              ))}
            </NativeSelect>
          )}
        </Labelled>
        <p className="text-xs text-muted-foreground">{w("collections.fields")}</p>
        <Problems error={error} />
        <div className="flex flex-wrap gap-2">
          <Button type="submit" disabled={busy}>
            {w("collections.create")}
          </Button>
          <a href={href.collections} className={buttonVariants({ variant: "outline" })}>
            {m("common.cancel")}
          </a>
        </div>
      </form>
    </>
  );
}
