import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select";
import { Button } from "@/components/ui/button";
import { Table, TableHeader, TableRow, TableHead, TableBody, TableCell } from "@/components/ui/table";
import { useState, type FormEvent } from "react";
import { request } from "../api";
import { useLoad } from "../load";
import { Heading, Labelled, Pending, Problems, TextField, TableCard } from "../ui";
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
          <NativeSelect
            {...control}
            className="w-full"
            value={form.category}
            onChange={(e) => set("category")(e.target.value)}
          >
            {CATEGORIES.map((c) => (
              <NativeSelectOption key={c} value={c}>
                {m(`audit.category.${c}` as AccessKey)}
              </NativeSelectOption>
            ))}
          </NativeSelect>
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
      <Button variant="outline" type="submit">
        {m("audit.filter")}
      </Button>
    </form>
  );
}

function Lines({ lines }: { lines: AuditLine[] }) {
  return (
    <TableCard tabIndex={0} role="group" aria-label={m("audit.title")}>
      <Table>
        <TableHeader>
          <TableRow>
            {(["when", "actor", "what", "on", "outcome", "from"] as const).map((column) => (
              <TableHead key={column} scope="col">
                {m(`audit.${column}`)}
              </TableHead>
            ))}
          </TableRow>
        </TableHeader>
        <TableBody>
          {lines.map((l) => (
            <TableRow key={l.id}>
              <TableCell>{dateTime(l.at)}</TableCell>
              <TableHead scope="row">
                {l.actor_name || l.actor_id || m("audit.anonymous")}
                <span className="font-mono text-xs font-normal text-muted-foreground">{l.actor_kind}</span>
              </TableHead>
              <TableCell>
                <span className="font-mono text-xs font-normal text-muted-foreground">{l.action}</span>
              </TableCell>
              <TableCell>
                <span className="font-mono text-xs font-normal text-muted-foreground">
                  {l.target_name || l.target}
                </span>
              </TableCell>
              <TableCell>{l.detail?.outcome === "refused" && m("audit.outcome.refused")}</TableCell>
              <TableCell>
                <span className="font-mono text-xs font-normal text-muted-foreground">{l.address}</span>
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </TableCard>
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
            <Button variant="outline" type="button" onClick={() => void more(load.data as Page)}>
              {m("audit.more")}
            </Button>
          )}
          <Problems error={error} />
        </>
      )}
    </>
  );
}
