import { useState, type FormEvent } from "react";
import { request } from "../api";
import { useLoad } from "../load";
import { Heading, Labelled, Pending, Problems, TextField } from "../ui";
import { dateTime, type AuditLine } from "./api";
import { m, type AccessKey } from "./messages";
import { Check } from "./RoleChoices";

const CATEGORIES = ["", "sign-ins", "publishing", "accounts", "schema", "ai"];

const EMPTY = { actor: "", category: "", action: "", target: "", since: "", until: "", refused: false };

type Filters = typeof EMPTY;

type Page = { lines: AuditLine[]; next: number };

// The dates are whole days where the reader is; "to" includes its day.
function queryOf(filters: Filters, before: number) {
  const query = new URLSearchParams();
  for (const key of ["actor", "category", "action", "target"] as const) {
    if (filters[key]) query.set(key, filters[key]);
  }
  if (filters.since) query.set("since", new Date(`${filters.since}T00:00`).toISOString());
  if (filters.until) {
    const until = new Date(`${filters.until}T00:00`);
    until.setDate(until.getDate() + 1);
    query.set("until", until.toISOString());
  }
  if (filters.refused) query.set("refused", "true");
  if (before) query.set("before", String(before));
  return query;
}

const fetchPage = (filters: Filters, before: number) =>
  request<Page>("GET", `/admin/audit?${queryOf(filters, before)}`);

function FilterForm({ onFilter }: { onFilter: (filters: Filters) => void }) {
  const [form, setForm] = useState(EMPTY);
  const set = (key: keyof Filters) => (value: string) => setForm((f) => ({ ...f, [key]: value }));
  const submit = (event: FormEvent) => {
    event.preventDefault();
    onFilter(form);
  };
  return (
    <form onSubmit={submit} className="admin-filters" role="search">
      <Labelled label={m("audit.category")}>
        {(control) => (
          <select
            {...control}
            className="admin-input"
            value={form.category}
            onChange={(e) => set("category")(e.target.value)}
          >
            {CATEGORIES.map((c) => (
              <option key={c} value={c}>
                {m(`audit.category.${c}` as AccessKey)}
              </option>
            ))}
          </select>
        )}
      </Labelled>
      <TextField label={m("audit.actor")} value={form.actor} onValue={set("actor")} />
      <TextField label={m("audit.action")} value={form.action} onValue={set("action")} />
      <TextField label={m("audit.target")} value={form.target} onValue={set("target")} />
      <TextField label={m("audit.since")} type="date" value={form.since} onValue={set("since")} />
      <TextField label={m("audit.until")} type="date" value={form.until} onValue={set("until")} />
      <Check
        label={m("audit.refused")}
        checked={form.refused}
        onChange={(refused) => setForm({ ...form, refused })}
      />
      <button type="submit" className="admin-button">
        {m("audit.filter")}
      </button>
    </form>
  );
}

function Lines({ lines }: { lines: AuditLine[] }) {
  return (
    <div className="admin-table-scroll" tabIndex={0} role="group" aria-label={m("audit.title")}>
      <table className="admin-table">
        <thead>
          <tr>
            {(["when", "actor", "what", "on", "outcome", "from"] as const).map((column) => (
              <th key={column} scope="col">
                {m(`audit.${column}`)}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {lines.map((l) => (
            <tr key={l.id}>
              <td>{dateTime(l.at)}</td>
              <th scope="row">
                {l.actor_name || l.actor_id || m("audit.anonymous")}
                <span className="admin-data">{l.actor_kind}</span>
              </th>
              <td>
                <span className="admin-data">{l.action}</span>
              </td>
              <td>
                <span className="admin-data">{l.target_name || l.target}</span>
              </td>
              <td>{l.detail?.outcome === "refused" && m("audit.outcome.refused")}</td>
              <td>
                <span className="admin-data">{l.address}</span>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

// F-USR-03: the log, newest first, filtered and read page by page.
export default function AuditScreen() {
  const [filters, setFilters] = useState(EMPTY);
  const [error, setError] = useState<unknown>(null);
  const key = queryOf(filters, 0).toString();
  const load = useLoad(`audit ${key}`, () => fetchPage(filters, 0));
  const more = (page: Page) =>
    fetchPage(filters, page.next).then(
      (next) => load.set({ lines: [...page.lines, ...next.lines], next: next.next }),
      setError,
    );
  return (
    <>
      <Heading>{m("audit.title")}</Heading>
      <FilterForm onFilter={setFilters} />
      {!load.data ? (
        <Pending load={load} />
      ) : load.data.lines.length === 0 ? (
        <p role="status">{m("audit.empty")}</p>
      ) : (
        <>
          <Lines lines={load.data.lines} />
          {!!load.data.next && (
            <button type="button" className="admin-button" onClick={() => void more(load.data as Page)}>
              {m("audit.more")}
            </button>
          )}
          <Problems error={error} />
        </>
      )}
    </>
  );
}
