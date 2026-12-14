import { useState, type FormEvent } from "react";
import { request, type Collection } from "./api";
import { useLoad } from "./load";
import { m, type AdminKey } from "./messages";
import { go, href } from "./router";
import { defaultModel, slugify, type Model } from "./model";
import { Heading, Labelled, Pending, Problems, TextField } from "./ui";

const SORTS: Record<string, AdminKey> = {
  date: "collections.sort.date",
  manual: "collections.sort.manual",
  tree: "collections.sort.tree",
};

const sortName = (sort: string) => {
  const key = SORTS[sort];
  return key ? m(key) : sort;
};

export function Collections({ canCreate }: { canCreate: boolean }) {
  const load = useLoad("collections", () =>
    request<{ collections: Collection[] }>("GET", "/collections").then((body) => body.collections),
  );
  return (
    <>
      <div className="admin-head">
        <Heading>{m("collections.title")}</Heading>
        {canCreate && (
          <a href={href.newCollection} className="admin-button admin-primary">
            {m("collections.new")}
          </a>
        )}
      </div>
      {!load.data ? (
        <Pending load={load} />
      ) : load.data.length === 0 ? (
        <p className="admin-empty">{m("collections.empty")}</p>
      ) : (
        <div className="admin-table-scroll">
          <table className="admin-table">
            <thead>
              <tr>
                <th scope="col">{m("common.name")}</th>
                <th scope="col">{m("collections.url")}</th>
                <th scope="col">{m("collections.sort")}</th>
              </tr>
            </thead>
            <tbody>
              {load.data.map((c) => (
                <tr key={c.handle}>
                  <th scope="row">
                    <a href={href.entries(c.handle)}>{c.name}</a>
                    <span className="admin-data">{c.handle}</span>
                  </th>
                  <td className="admin-data">{c.url_pattern}</td>
                  <td>{sortName(c.sort)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </>
  );
}

// F-CONT-06: a classification is a collection of terms; a hierarchical one gives each a parent.
const KINDS: Record<string, AdminKey> = {
  content: "collections.kind.content",
  flat: "collections.kind.flat",
  tree: "collections.kind.hierarchical",
};

function modelFor(kind: string, handle: string): Model {
  const model = defaultModel(m("schema.title"), m("schema.content"));
  if (kind === "tree") {
    const parent = { key: "parent", type: "reference", label: m("schema.parent"), to: [handle] };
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
export function NewCollection() {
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
      <Heading>{m("collections.new")}</Heading>
      <form onSubmit={submit} className="admin-form">
        <TextField label={m("common.name")} required value={form.name} onValue={form.set("name")} />
        <TextField
          label={m("collections.handle")}
          help={m("collections.handle.help")}
          required
          pattern="[a-z0-9]+(-[a-z0-9]+)*"
          value={form.handle}
          onValue={form.set("handle")}
        />
        <TextField
          label={m("collections.url")}
          help={m("collections.url.help", { slug: "{slug}" })}
          value={form.url}
          onValue={form.set("url")}
        />
        <TextField
          label={m("collections.icon")}
          help={m("collections.icon.help")}
          value={form.icon}
          onValue={form.set("icon")}
        />
        <Labelled label={m("collections.sort")}>
          {(control) => (
            <select
              {...control}
              className="admin-input"
              value={form.sort}
              onChange={(event) => form.set("sort")(event.target.value)}
            >
              {Object.entries(SORTS).map(([value, label]) => (
                <option key={value} value={value}>
                  {m(label)}
                </option>
              ))}
            </select>
          )}
        </Labelled>
        <Labelled label={m("collections.kind")} help={m("collections.kind.help")}>
          {(control) => (
            <select
              {...control}
              className="admin-input"
              value={form.kind}
              onChange={(event) => form.set("kind")(event.target.value)}
            >
              {Object.entries(KINDS).map(([value, label]) => (
                <option key={value} value={value}>
                  {m(label)}
                </option>
              ))}
            </select>
          )}
        </Labelled>
        <p className="admin-help">{m("collections.fields")}</p>
        <Problems error={error} />
        <div className="admin-actions">
          <button type="submit" className="admin-button admin-primary" disabled={busy}>
            {m("collections.create")}
          </button>
          <a href={href.collections} className="admin-button">
            {m("common.cancel")}
          </a>
        </div>
      </form>
    </>
  );
}
