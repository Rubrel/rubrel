import { useEffect, useRef, useState, type FormEvent } from "react";
import { ApiError, collectionPath, entryPath, request, type Collection, type Entry } from "../api";
import { entryChoices } from "../entry/options";
import { messagesOf, useLoad } from "../load";
import { m } from "../messages";
import { guardLeave, href } from "../router";
import { useTitleFocus } from "../title-focus";
import { Heading, Labelled, Pending, TextField } from "../ui";
import { t } from "./messages";
import {
  allowed,
  changed,
  moved,
  neighbour,
  newLink,
  positionOf,
  problemPosition,
  toStored,
  type Link,
  type Move,
  type Stored,
} from "./tree";
import "./site.css";

// Spec: F-CONT-07, ADR-0055: a menu's links, added, edited and reordered with buttons and the
// keyboard. The draft is saved on request and shown on the site once published.

type Page = { id: string; name: string };

const MOVES: Move[] = ["up", "down", "indent", "outdent", "child", "remove"];

type RowProps = {
  link: Link;
  all: Link[];
  pages: Page[];
  onChange: (key: number, patch: Partial<Link>) => void;
  onMove: (key: number, move: Move) => void;
};

function Target({ link, pages, onChange }: Pick<RowProps, "link" | "pages" | "onChange">) {
  if (link.entry === undefined) {
    return (
      <TextField
        label={t("item.url")}
        help={t("item.url.help")}
        required
        inputMode="url"
        value={link.url}
        onValue={(url) => onChange(link.key, { url })}
      />
    );
  }
  // A stored link stays on screen even when the list does not hold its page.
  const listed = !link.entry || pages.some((page) => page.id === link.entry);
  return (
    <Labelled label={t("item.entry")}>
      {(control) => (
        <select
          {...control}
          className="admin-input"
          required
          value={link.entry}
          onChange={(e) => onChange(link.key, { entry: e.target.value })}
        >
          <option value="">{t("item.choose")}</option>
          {pages.map((page) => (
            <option key={page.id} value={page.id}>
              {page.name}
            </option>
          ))}
          {!listed && <option value={link.entry}>{link.entry}</option>}
        </select>
      )}
    </Labelled>
  );
}

function nameOf(all: Link[], link: Link, pages: Page[]) {
  return (
    link.label ||
    pages.find((page) => page.id === link.entry)?.name ||
    t("item.name", { position: positionOf(all, link.key) })
  );
}

function Row(props: RowProps) {
  const { link, all, pages, onChange, onMove } = props;
  const name = nameOf(all, link, pages);
  const may = allowed(all, link.key);
  return (
    <li>
      <fieldset className="admin-link" data-link={link.key}>
        <legend>{t("item.name", { position: positionOf(all, link.key) })}</legend>
        <div className="admin-link-fields">
          <TextField
            label={t("item.label")}
            help={link.entry === undefined ? undefined : t("item.label.help")}
            required={link.entry === undefined}
            maxLength={200}
            value={link.label}
            onValue={(label) => onChange(link.key, { label })}
          />
          <Labelled label={t("item.kind")}>
            {(control) => (
              <select
                {...control}
                className="admin-input"
                value={link.entry === undefined ? "url" : "entry"}
                onChange={(e) => onChange(link.key, { entry: e.target.value === "url" ? undefined : "" })}
              >
                <option value="url">{t("item.kind.url")}</option>
                <option value="entry">{t("item.kind.entry")}</option>
              </select>
            )}
          </Labelled>
          <Target link={link} pages={pages} onChange={onChange} />
        </div>
        <div className="admin-link-actions">
          {MOVES.map((move) => (
            <button
              key={move}
              type="button"
              className="admin-button"
              data-move={move}
              disabled={!may[move]}
              aria-label={t("item.action", { action: t(`item.${move}`), name })}
              onClick={() => onMove(link.key, move)}
            >
              {t(`item.${move}`)}
            </button>
          ))}
        </div>
      </fieldset>
      {link.children.length > 0 && <Rows {...props} links={link.children} />}
    </li>
  );
}

function Rows({ links, ...props }: Omit<RowProps, "link"> & { links: Link[] }) {
  return (
    <ol className="admin-links">
      {links.map((link) => (
        <Row key={link.key} {...props} link={link} />
      ))}
    </ol>
  );
}

// Moves the focus once the tree is drawn again: to the button just used, or to a link's first field.
function useFocusAfterMove() {
  const target = useRef<{ key?: number; move?: Move } | null>(null);
  const form = useRef<HTMLFormElement>(null);
  useEffect(() => {
    const next = target.current;
    if (!next) return;
    target.current = null;
    const row = form.current?.querySelector(`[data-link="${next.key}"]`);
    const button = row?.querySelector<HTMLButtonElement>(`[data-move="${next.move}"]:not(:disabled)`);
    const field = row?.querySelector<HTMLElement>("input");
    const add = form.current?.querySelector<HTMLElement>("[data-add]");
    (button ?? field ?? add)?.focus();
  });
  return { form, focus: (key?: number, move?: Move) => (target.current = { key, move }) };
}

function useLinks(initial: Link[], pages: Page[], edited: () => void) {
  const [links, setLinks] = useState(initial);
  const [said, setSaid] = useState("");
  const { form, focus } = useFocusAfterMove();
  const update = (next: Link[]) => {
    setLinks(next);
    edited();
  };
  const move = (key: number, how: Move) => {
    const at = links.flatMap(function flat(l): Link[] {
      return [l, ...l.children.flatMap(flat)];
    });
    const name = nameOf(links, at.find((l) => l.key === key) as Link, pages);
    const next = moved(links, key, how);
    if (how === "remove") {
      focus(neighbour(links, key));
      setSaid(t("item.removed", { name }));
    } else if (how === "child") {
      focus(childKey(next, key));
    } else {
      focus(key, how);
      setSaid(t("item.moved", { name, position: positionOf(next, key) }));
    }
    update(next);
  };
  const add = () => {
    const link = newLink();
    focus(link.key);
    update([...links, link]);
  };
  const change = (key: number, patch: Partial<Link>) => update(changed(links, key, patch));
  return { links, said, form, move, add, change };
}

function childKey(links: Link[], parent: number): number | undefined {
  for (const link of links) {
    const found = link.key === parent ? link.children.at(-1)?.key : childKey(link.children, parent);
    if (found) return found;
  }
  return undefined;
}

// Asks before unsaved links are left behind.
function useUnsaved(unsaved: boolean) {
  useEffect(() => {
    if (!unsaved) return;
    const unload = (event: BeforeUnloadEvent) => event.preventDefault();
    window.addEventListener("beforeunload", unload);
    const release = guardLeave(async () => window.confirm(m("save.leave")));
    return () => {
      release();
      window.removeEventListener("beforeunload", unload);
    };
  }, [unsaved]);
}

const problemsOf = (error: unknown) =>
  error instanceof ApiError && error.fields.length > 0
    ? error.fields.map(({ pointer, detail }) => {
        const position = problemPosition(pointer);
        return position ? t("item.problem", { position, detail }) : detail;
      })
    : messagesOf(error);

type Loaded = { collection: Collection; entry?: Entry; links: Link[]; pages: Page[] };

function Workspace({ collection, entry: opened, links: initial, pages }: Loaded) {
  useTitleFocus();
  const [entry, setEntry] = useState(opened);
  const [unsaved, setUnsaved] = useState(false);
  const [status, setStatus] = useState("");
  const [error, setError] = useState<unknown>(null);
  const [busy, setBusy] = useState(false);
  const { links, said, form, move, add, change } = useLinks(initial, pages, () => {
    setUnsaved(true);
    setStatus("");
  });
  useUnsaved(unsaved);
  const editable = !!collection.can_create;
  const handle = collection.handle;

  const save = async () => {
    const data = { items: toStored(links) };
    const saved = entry
      ? await request<Entry>("PUT", entryPath(handle, entry.id), { revision: entry.revision, data })
      : await request<Entry>("POST", `${collectionPath(handle)}/entries`, { slug: handle, data });
    setEntry(saved);
    setUnsaved(false);
    return saved;
  };
  const run = (action: () => Promise<string>) => {
    setBusy(true);
    setError(null);
    setStatus("");
    action()
      .then(setStatus, setError)
      .finally(() => setBusy(false));
  };
  const submit = (event: FormEvent) => {
    event.preventDefault();
    run(async () => {
      await save();
      return t("menu.saved");
    });
  };
  const publish = () => {
    if (!form.current?.reportValidity()) return;
    run(async () => {
      const saved = unsaved || !entry ? await save() : entry;
      const path = `${entryPath(handle, saved.id)}/publish`;
      setEntry(await request<Entry>("POST", path, { revision: saved.revision }));
      return t("menu.published");
    });
  };
  return (
    <form ref={form} className="admin-menu" onSubmit={submit} aria-label={t("menu.items")}>
      {!editable && <p className="admin-help">{t("menu.readOnly")}</p>}
      <fieldset className="admin-menu-links" disabled={!editable || busy}>
        {links.length === 0 && <p className="admin-empty">{t("menu.noItems")}</p>}
        <Rows links={links} all={links} pages={pages} onChange={change} onMove={move} />
        <button type="button" className="admin-button" data-add onClick={add}>
          {t("menu.add")}
        </button>
      </fieldset>
      {entry?.published_revision && (unsaved || entry.has_unpublished_changes) ? (
        <p className="admin-help">{t("menu.unpublished")}</p>
      ) : null}
      {error ? (
        <div role="alert" className="admin-problem">
          {problemsOf(error).map((message) => (
            <p key={message}>{message}</p>
          ))}
        </div>
      ) : null}
      <p role="status">{status}</p>
      <p role="status" className="admin-hidden">
        {said}
      </p>
      {editable && (
        <div className="admin-actions">
          <button type="submit" className="admin-button" disabled={busy}>
            {t("menu.save")}
          </button>
          {collection.can_publish && (
            <button type="button" className="admin-button admin-primary" disabled={busy} onClick={publish}>
              {t("menu.publish")}
            </button>
          )}
        </div>
      )}
    </form>
  );
}

// The pages a menu may link to: the entries of every collection that has addresses.
async function linkablePages(): Promise<Page[]> {
  const { collections } = await request<{ collections: Collection[] }>("GET", "/collections");
  const routable = collections.filter((c) => c.url_pattern && !c.kind);
  const lists = await Promise.all(routable.map((c) => entryChoices(c.handle)));
  return lists.flatMap(({ collection, entries }) =>
    entries.map(({ entry, name }) => {
      const full = `${name} (${collection.name})`;
      const online = !!entry.published_revision;
      return { id: entry.id, name: online ? full : t("item.offline", { name: full }) };
    }),
  );
}

async function load(handle: string): Promise<Loaded> {
  const path = collectionPath(handle);
  const [collection, { entries }, pages] = await Promise.all([
    request<Collection>("GET", path),
    request<{ entries: Entry[] }>("GET", `${path}/entries?page%5Bsize%5D=1`),
    linkablePages(),
  ]);
  const entry = entries[0];
  const stored = (entry?.data?.items ?? []) as Stored[];
  return { collection, entry, links: stored.map(newLink), pages };
}

export default function MenuEditor({ handle }: { handle: string }) {
  const loaded = useLoad(handle, () => load(handle));
  return (
    <>
      <a href={href.menus}>{t("menu.back")}</a>
      {!loaded.data ? (
        <Pending load={loaded} />
      ) : (
        <>
          <Heading>{loaded.data.collection.name}</Heading>
          <Workspace {...loaded.data} />
        </>
      )}
    </>
  );
}
