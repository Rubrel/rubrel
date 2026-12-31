import { Label } from "@/components/ui/label";
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select";
import { RadioGroup, RadioGroupItem } from "@/components/ui/radio-group";
import { Button } from "@/components/ui/button";
import { buttonVariants } from "@/components/ui/button-variants";
import { FileTextIcon, ListTreeIcon, TagIcon, type LucideIcon } from "lucide-react";
import { Suspense, useState, type FormEvent } from "react";
import { format, type Values } from "../i18n";
import { request, type Collection } from "./api";
import { m } from "./messages";
import { go, href } from "./router";
import { SORTS } from "./sorts";
import { defaultModel, slugify, type Model } from "./model";
import { CollectionStarters, Labelled, Problems, TextField } from "./ui";
import "./new-collection.css";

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
  "collections.kind": "What does it hold?",
  "collections.kind.content.about": "Entries written in the block editor, such as articles or pages.",
  "collections.kind.flat.about":
    "A list of terms that content points to with a reference field, such as tags.",
  "collections.kind.hierarchical.about":
    "Terms that each have a parent, such as themes or categories. Content points to them like tags.",
  "collections.create": "Create collection",
};

const w = (key: keyof typeof words, values?: Values) => format(words[key], values);

// F-CONT-06: a classification is a collection of terms; a hierarchical one gives each a parent.
const KINDS: { value: string; label: keyof typeof words; about: keyof typeof words; icon: LucideIcon }[] = [
  {
    value: "content",
    label: "collections.kind.content",
    about: "collections.kind.content.about",
    icon: FileTextIcon,
  },
  {
    value: "flat",
    label: "collections.kind.flat",
    about: "collections.kind.flat.about",
    icon: TagIcon,
  },
  {
    value: "tree",
    label: "collections.kind.hierarchical",
    about: "collections.kind.hierarchical.about",
    icon: ListTreeIcon,
  },
];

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
  // The fields it starts from, when they are not the usual two.
  const [model, setModel] = useState<Model>();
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
      model: (form.kind === "content" && model) || modelFor(form.kind, form.handle),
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
        <RadioGroup
          aria-label={w("collections.kind")}
          value={form.kind}
          onValueChange={(kind) => {
            form.set("kind")(kind as string);
            // Terms are placed by hand, a tree of them as a tree, unless a sort was chosen.
            if (form.sort === "date" && kind !== "content") {
              form.set("sort")(kind === "tree" ? "tree" : "manual");
            }
          }}
        >
          <span className="text-sm font-medium">{w("collections.kind")}</span>
          {KINDS.map(({ value, label, about, icon: Icon }) => (
            <Label key={value} className="admin-kind">
              <RadioGroupItem value={value} />
              <Icon aria-hidden="true" className="size-5 text-muted-foreground" />
              <span className="flex flex-col gap-0.5">
                <span className="font-medium">{w(label)}</span>
                <span className="text-xs font-normal text-muted-foreground">{w(about)}</span>
              </span>
            </Label>
          ))}
        </RadioGroup>
        {form.kind === "content" && (
          <Suspense>
            <CollectionStarters onModel={setModel} />
          </Suspense>
        )}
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
