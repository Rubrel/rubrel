import { confirmAction } from "../confirm";
import { Textarea } from "@/components/ui/textarea";
import { Button } from "@/components/ui/button";
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select";
import { Label } from "@/components/ui/label";
import { Checkbox } from "@/components/ui/checkbox";
import { Table, TableBody, TableRow, TableHead, TableCell } from "@/components/ui/table";
import { useState, type FormEvent } from "react";
import { request } from "../api";
import { useAction } from "../access/Reauth";
import { RowButton } from "../access/RoleChoices";
import { useLoad } from "../load";
import { Heading, Labelled, Pending, TextField, EmptyState, TableCard } from "../ui";
import { forgetHelp, type HelpEntry, type HelpStep } from "./catalog";
import { h } from "./guide-words";

// Spec: F-AIDE-02, ADR 0079: the screen where the site administrator writes over the help the product
// ships, per key and language. Each level is a plain text; one left empty keeps the shipped text.

type Row = {
  key: string;
  kind: string;
  source: string;
  shipped: HelpEntry;
  site: HelpEntry;
  effective: HelpEntry;
  orphan?: boolean;
};

const LEVELS = ["hint", "tooltip", "panel"] as const;
const MAX_ROWS = 100;
const KINDS = ["screen", "collection", "field", "action", "tour"];

const changed = (r: Row) => !!(r.site.hint || r.site.tooltip || r.site.panel || r.site.steps?.length);

const path = (key: string, locale: string) =>
  `/admin/help/entries/${encodeURIComponent(key)}?locale=${encodeURIComponent(locale)}`;

function Steps(props: { steps: HelpStep[]; onChange: (steps: HelpStep[]) => void }) {
  const set = (at: number, change: Partial<HelpStep>) =>
    props.onChange(props.steps.map((s, i) => (i === at ? { ...s, ...change } : s)));
  return (
    <fieldset className="admin-group">
      <legend>{h("help.screen.steps")}</legend>
      {props.steps.map((step, i) => (
        <div
          key={i}
          className="flex w-full max-w-md flex-col items-start gap-4 *:data-[slot=field]:w-full [&>div]:w-full"
        >
          <TextField
            label={h("help.screen.step.title", { n: i + 1 })}
            value={step.title}
            maxLength={80}
            onValue={(title) => set(i, { title })}
          />
          <TextField
            label={h("help.screen.step.target", { n: i + 1 })}
            value={step.target ?? ""}
            maxLength={80}
            onValue={(target) => set(i, { target })}
          />
          <Labelled label={h("help.screen.step.body", { n: i + 1 })}>
            {(control) => (
              <Textarea
                {...control}

                rows={2}
                maxLength={400}
                value={step.body}
                onChange={(e) => set(i, { body: e.target.value })}
              />
            )}
          </Labelled>
          <RowButton
            text={h("help.screen.step.remove", { n: i + 1 })}
            label={h("help.screen.step.remove", { n: i + 1 })}
            onClick={() => props.onChange(props.steps.filter((_, at) => at !== i))}
          />
        </div>
      ))}
      <Button
        variant="outline"
        type="button"

        onClick={() => props.onChange([...props.steps, { title: "", body: "" }])}
      >
        {h("help.screen.step.add")}
      </Button>
    </fieldset>
  );
}

function Editor(props: { row: Row; locale: string; onDone: () => void }) {
  const { row } = props;
  const [entry, setEntry] = useState<HelpEntry>(row.site);
  const action = useAction();
  const tour = row.kind === "tour";
  const done = () => {
    forgetHelp();
    props.onDone();
  };
  const save = (event: FormEvent) => {
    event.preventDefault();
    action.run(async () => {
      await request("PUT", path(row.key, props.locale), tour ? { steps: entry.steps ?? [] } : entry);
      done();
    });
  };
  return (
    <form
      onSubmit={save}
      className="flex w-full max-w-md flex-col items-start gap-4 *:data-[slot=field]:w-full [&>div]:w-full rounded-md border bg-card p-5"
      aria-labelledby="help-edit"
    >
      <h2 id="help-edit">{h("help.screen.title.edit", { key: row.key })}</h2>
      {row.orphan && <p role="status">{h("help.screen.orphan")}</p>}
      {!tour &&
        !row.orphan &&
        LEVELS.map((level) => (
          <Labelled key={level} label={h(`help.screen.${level}`)} help={shipped(row, level)}>
            {(control) => (
              <Textarea
                {...control}

                rows={level === "panel" ? 6 : 2}
                maxLength={{ hint: 200, tooltip: 300, panel: 4000 }[level]}
                value={entry[level] ?? ""}
                onChange={(e) => setEntry({ ...entry, [level]: e.target.value })}
              />
            )}
          </Labelled>
        ))}
      {tour && !row.orphan && (
        <Steps steps={entry.steps ?? row.shipped.steps ?? []} onChange={(steps) => setEntry({ steps })} />
      )}
      {action.feedback}
      <div className="flex flex-wrap gap-2">
        {!row.orphan && (
          <Button type="submit" disabled={action.busy}>
            {h("help.screen.save")}
          </Button>
        )}
        {changed(row) && (
          <Button
            variant="outline"
            type="button"

            disabled={action.busy}
            onClick={async () => {
              if (!(await confirmAction(h("help.screen.reset.confirm", { key: row.key })))) return;
              action.run(async () => {
                await request("DELETE", path(row.key, props.locale));
                done();
              });
            }}
          >
            {h("help.screen.reset")}
          </Button>
        )}
        <Button variant="outline" type="button" onClick={props.onDone}>
          {h("help.screen.cancel")}
        </Button>
      </div>
    </form>
  );
}

// What the product ships for a level, under the field that overrides it.
const shipped = (row: Row, level: (typeof LEVELS)[number]) =>
  row.shipped[level] ? h("help.screen.shipped", { text: row.shipped[level] }) : undefined;

const summary = (e: HelpEntry) =>
  e.hint || e.tooltip || e.panel || e.steps?.map((s) => s.title).join(" · ") || "";

export default function HelpScreen() {
  const [locale, setLocale] = useState(document.documentElement.lang || "en");
  const [filter, setFilter] = useState("");
  const [kind, setKind] = useState("");
  const [only, setOnly] = useState(false);
  const [editing, setEditing] = useState<Row | null>(null);
  const load = useLoad(`help ${locale}`, () =>
    request<{ entries: Row[] }>("GET", `/admin/help/entries?locale=${encodeURIComponent(locale)}`),
  );
  const rows = (load.data?.entries ?? []).filter(
    (r) =>
      (!kind || r.kind === kind) &&
      (!only || changed(r)) &&
      r.key.toLowerCase().includes(filter.trim().toLowerCase()),
  );
  return (
    <>
      <Heading>{h("help.screen.title")}</Heading>
      <p>{h("help.screen.intro")}</p>
      {editing ? (
        <Editor
          row={editing}
          locale={locale}
          onDone={() => {
            setEditing(null);
            load.reload();
          }}
        />
      ) : !load.data ? (
        <Pending load={load} />
      ) : (
        <>
          <div className="flex flex-wrap gap-2">
            <TextField label={h("help.screen.locale")} value={locale} maxLength={20} onValue={setLocale} />
            <TextField label={h("help.screen.filter")} value={filter} onValue={setFilter} />
            <Labelled label={h("help.screen.kind")}>
              {(control) => (
                <NativeSelect
                  {...control}
                  className="w-full"
                  value={kind}
                  onChange={(e) => setKind(e.target.value)}
                >
                  <NativeSelectOption value="">{h("help.screen.all")}</NativeSelectOption>
                  {KINDS.map((k) => (
                    <NativeSelectOption key={k} value={k}>
                      {k}
                    </NativeSelectOption>
                  ))}
                </NativeSelect>
              )}
            </Labelled>
            <Label>
              <Checkbox checked={only} onCheckedChange={(checked) => setOnly(checked)} />
              {h("help.screen.changed")}
            </Label>
          </div>
          {rows.length === 0 ? (
            <EmptyState>{h("help.screen.none")}</EmptyState>
          ) : (
            <TableCard tabIndex={0} role="group" aria-label={h("help.screen.title")}>
              <Table>
                <TableBody>
                  {rows.slice(0, MAX_ROWS).map((r) => (
                    <TableRow key={r.key}>
                      <TableHead scope="row">
                        <span className="font-mono text-xs font-normal text-muted-foreground">{r.key}</span>
                        <div>{h("help.screen.source", { source: r.source })}</div>
                      </TableHead>
                      <TableCell>
                        {changed(r) && <strong>{h("help.screen.changed.badge")} </strong>}
                        {summary(r.effective)}
                      </TableCell>
                      <TableCell>
                        <RowButton
                          text={h("help.screen.change")}
                          label={h("help.screen.edit", { key: r.key })}
                          onClick={() => setEditing(r)}
                        />
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </TableCard>
          )}
        </>
      )}
    </>
  );
}
