import { Button } from "@/components/ui/button";
import { buttonVariants } from "@/components/ui/button-variants";
import { useState, type FormEvent } from "react";
import { collectionPath, request, type Collection, type Entry } from "../api";
import { versionOf } from "../languages/locales";
import { useLoad } from "../load";
import { m } from "../messages";
import { slugify } from "../model";
import { go, href } from "../router";
import { Heading, Pending, Problems, TextField, EmptyState } from "../ui";
import { t } from "./messages";
import "./site.css";

// Spec: F-CONT-07, ADR-0055: the menus and the global content of the site. Each is a collection with
// one entry: a menu opens in its own editor, global content in the entry editor.

export type SingleKind = "menu" | "global";

function NewSingle({ kind }: { kind: SingleKind }) {
  const [name, setName] = useState("");
  const [typed, setTyped] = useState<string | null>(null);
  const [error, setError] = useState<unknown>(null);
  const handle = typed ?? slugify(name);
  const submit = (event: FormEvent) => {
    event.preventDefault();
    setError(null);
    // Global content starts with one text; its fields are then edited like any collection's.
    const model =
      kind === "global"
        ? {
            blueprints: [
              { key: "default", fields: [{ key: "text", type: "textarea", label: t("global.field") }] },
            ],
          }
        : undefined;
    request<Collection>("POST", "/collections", { kind, name, handle, model }).then(
      () => go(href.single(kind, handle)),
      setError,
    );
  };
  return (
    <form
      className="flex w-full max-w-md flex-col items-start gap-4 *:data-[slot=field]:w-full [&>div]:w-full rounded-md border bg-card p-5"
      onSubmit={submit}
      aria-labelledby="new-single"
    >
      <h2 id="new-single">{t(`${kind}.new`)}</h2>
      <TextField label={t("single.name")} required value={name} onValue={setName} />
      <TextField
        label={t("single.handle")}
        help={t("single.handle.help")}
        required
        pattern="[a-z0-9]+(-[a-z0-9]+)*"
        value={handle}
        onValue={setTyped}
      />
      <Button variant="outline" type="submit">
        {t(`${kind}.create`)}
      </Button>
      <Problems error={error} />
    </form>
  );
}

export function SiteContent({ kind, canCreate }: { kind: SingleKind; canCreate: boolean }) {
  const load = useLoad(kind, () =>
    request<{ collections: Collection[] }>("GET", "/collections").then((body) =>
      body.collections.filter((c) => c.kind === kind),
    ),
  );
  if (!load.data) return <Pending load={load} />;
  return (
    <>
      {load.data.length === 0 ? (
        <EmptyState>{t(`${kind}.empty`)}</EmptyState>
      ) : (
        <ul className="admin-singles">
          {load.data.map((c) => (
            <li key={c.handle}>
              <a href={href.single(kind, c.handle)}>{c.name}</a>
              <span className="font-mono text-xs font-normal text-muted-foreground">{c.handle}</span>
            </li>
          ))}
        </ul>
      )}
      {canCreate && <NewSingle kind={kind} />}
    </>
  );
}

// One global content: its entry opens in the editor, and is created at the first visit that writes.
export function GlobalContent({ handle, canModel }: { handle: string; canModel: boolean }) {
  const [error, setError] = useState<unknown>(null);
  const path = collectionPath(handle);
  const load = useLoad(handle, async () => {
    const [collection, { entries }] = await Promise.all([
      request<Collection>("GET", path),
      request<{ entries: Entry[] }>("GET", `${path}/entries?page%5Bsize%5D=50`),
    ]);
    const entry = await versionOf(entries);
    // Replaced, so that going back does not land here and come straight forward again.
    if (entry) window.location.replace(href.entry(handle, entry.id));
    return { collection, entry };
  });
  if (!load.data) return <Pending load={load} />;
  const { collection, entry } = load.data;
  if (entry) return null;
  const start = () =>
    request<Entry>("POST", `${path}/entries`, { slug: handle, data: {} }).then(
      (created) => go(href.entry(handle, created.id)),
      setError,
    );
  return (
    <>
      <Heading>{collection.name}</Heading>
      <p>{t("global.start.help")}</p>
      <div className="flex flex-wrap gap-2">
        {collection.can_create && (
          <Button type="button" onClick={() => void start()}>
            {t("global.start")}
          </Button>
        )}
        {canModel && (
          <a className={buttonVariants({ variant: "outline" })} href={href.fields(handle)}>
            {t("global.fields")}
          </a>
        )}
        <a className={buttonVariants({ variant: "outline" })} href={href.globals}>
          {m("common.cancel")}
        </a>
      </div>
      <Problems error={error} />
    </>
  );
}
