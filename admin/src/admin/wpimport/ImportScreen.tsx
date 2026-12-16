import { RadioGroup, RadioGroupItem } from "@/components/ui/radio-group";
import { Table, TableHeader, TableRow, TableHead, TableBody, TableCell } from "@/components/ui/table";
import { Label } from "@/components/ui/label";
import { Input } from "@/components/ui/input";
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select";
import { Button } from "@/components/ui/button";
import { useEffect, useState, type FormEvent } from "react";
import { API, ApiError, csrfHeaders, request } from "../api";
import { useLoad } from "../load";
import { Heading, Labelled, Pending, TextField, EmptyState, TableCard } from "../ui";
import { Check } from "../access/RoleChoices";
import { useAction } from "../access/Reauth";
import { m, type ImportKey } from "./messages";

type Count = { read: number; imported: number; existing: number; skipped: number; rework: number };
type Line = { outcome: string; kind: string; source_id?: string; title?: string; reason: string };
type Report = {
  counts: Record<string, Count>;
  collections: { from: string; handle: string; action: string }[];
  lines: Line[];
  dropped_lines: number;
  flagged: Record<string, number>;
  authors: string[];
  phase: string;
};
type Run = {
  id: string;
  status: "running" | "done" | "failed" | "interrupted";
  dry_run: boolean;
  error: string;
  report: Report;
};

const COLUMNS = ["read", "imported", "existing", "skipped", "rework"] as const;

// The export is sent as it is, not as JSON: the server keeps it for the run.
async function upload(file: File): Promise<string> {
  const response = await fetch(`${API}/admin/import/files`, {
    method: "POST",
    headers: { ...csrfHeaders(), "Content-Type": "application/xml" },
    body: file,
    credentials: "same-origin",
  });
  if (!response.ok) {
    const problem = (await response.json().catch(() => ({}))) as { detail?: string; title?: string };
    throw new ApiError(response.status, problem.detail || problem.title || response.statusText);
  }
  return ((await response.json()) as { file: string }).file;
}

const megabytes = (bytes: number) => `${Math.round(bytes / 1048576)} MB`;

function Result({ run }: { run: Run }) {
  const { report } = run;
  const summary = Object.entries(report.counts);
  const rows = report.lines.filter((l) => l.outcome !== "imported");
  return (
    <section className="admin-section" aria-labelledby="import-summary">
      <h2 id="import-summary">{m("import.summary")}</h2>
      {run.status === "running" ? (
        <p role="status">{m("import.running", { phase: report.phase })}</p>
      ) : (
        <p role="status">
          {run.status === "done"
            ? m(run.dry_run ? "import.dry.done" : "import.done")
            : m(run.status === "failed" ? "import.failed" : "import.interrupted", { error: run.error })}
        </p>
      )}
      {summary.length > 0 && (
        <TableCard tabIndex={0} role="group" aria-labelledby="import-summary">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead scope="col">{m("import.kind")}</TableHead>
                {COLUMNS.map((c) => (
                  <TableHead key={c} scope="col">
                    {m(`import.${c}`)}
                  </TableHead>
                ))}
              </TableRow>
            </TableHeader>
            <TableBody>
              {summary.map(([kind, count]) => (
                <TableRow key={kind}>
                  <TableHead scope="row">
                    <span className="font-mono text-xs font-normal text-muted-foreground">{kind}</span>
                  </TableHead>
                  {COLUMNS.map((c) => (
                    <TableCell key={c}>{count[c]}</TableCell>
                  ))}
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </TableCard>
      )}
      {report.collections.length > 0 && (
        <>
          <h3>{m("import.collections.title")}</h3>
          <ul>
            {report.collections.map((c) => (
              <li key={c.from}>{m("import.collection", c)}</li>
            ))}
          </ul>
        </>
      )}
      <h3>{m("import.lines")}</h3>
      {rows.length === 0 ? (
        <EmptyState>{m("import.lines.none")}</EmptyState>
      ) : (
        <TableCard tabIndex={0} role="group" aria-label={m("import.lines")}>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead scope="col">{m("import.lines.what")}</TableHead>
                <TableHead scope="col">{m("import.lines.why")}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {rows.map((l, i) => (
                <TableRow key={i}>
                  <TableHead scope="row">
                    {l.title || l.source_id || l.kind}
                    <div className="font-mono text-xs font-normal text-muted-foreground">
                      {m(`import.${l.outcome}.tag` as ImportKey)} · {l.kind}
                    </div>
                  </TableHead>
                  <TableCell>{l.reason}</TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </TableCard>
      )}
      {report.dropped_lines > 0 && <p>{m("import.lines.dropped", { n: report.dropped_lines })}</p>}
      {Object.keys(report.flagged ?? {}).length > 0 && (
        <>
          <h3>{m("import.flagged")}</h3>
          <ul>
            {Object.entries(report.flagged).map(([name, n]) => (
              <li key={name}>
                <span className="font-mono text-xs font-normal text-muted-foreground">{name}</span> ({n})
              </li>
            ))}
          </ul>
        </>
      )}
      {report.authors?.length > 0 && (
        <>
          <h3>{m("import.authors")}</h3>
          <p>{report.authors.join(", ")}</p>
        </>
      )}
    </section>
  );
}

// The run being watched: asked again every moment until it ends.
function Watch({ first }: { first: Run }) {
  const [run, setRun] = useState(first);
  useEffect(() => {
    if (run.status !== "running") return;
    const timer = setTimeout(
      () => request<Run>("GET", `/admin/import/runs/${run.id}`).then(setRun, () => undefined),
      1500,
    );
    return () => clearTimeout(timer);
  }, [run]);
  return <Result run={run} />;
}

// ADR 0084: an export file or a site's address in, drafts out, and the report of what is left to do.
export default function ImportScreen() {
  const load = useLoad("import runs", () =>
    request<{ runs: Run[]; limits: { max_file: number } }>("GET", "/admin/import/runs"),
  );
  const [kind, setKind] = useState<"wxr" | "rest">("wxr");
  const [file, setFile] = useState<File | null>(null);
  const [url, setUrl] = useState("");
  const [collections, setCollections] = useState(true);
  const [redirects, setRedirects] = useState(true);
  const [media, setMedia] = useState("referenced");
  const [run, setRun] = useState<Run | null>(null);
  const action = useAction();
  const submit = (event: FormEvent) => {
    event.preventDefault();
    const dry = (event.nativeEvent as SubmitEvent).submitter?.id === "import-dry";
    action.run(async () => {
      const body = {
        kind,
        file: kind === "wxr" && file ? await upload(file) : undefined,
        url: kind === "rest" ? url : undefined,
        dry_run: dry,
        create_collections: collections,
        skip_redirects: !redirects,
        media,
      };
      setRun(await request<Run>("POST", "/admin/import/runs", body));
    });
  };
  const shown = run ?? load.data?.runs[0];
  return (
    <>
      <Heading>{m("import.title")}</Heading>
      <p>{m("import.intro")}</p>
      {!load.data ? (
        <Pending load={load} />
      ) : (
        <form
          onSubmit={submit}
          className="flex w-full max-w-md flex-col items-start gap-4 *:data-[slot=field]:w-full [&>div]:w-full"
          aria-label={m("import.title")}
        >
          <fieldset className="admin-choices">
            <legend>{m("import.source")}</legend>
            <RadioGroup value={kind} onValueChange={(value) => setKind(value as typeof kind)}>
              {(["wxr", "rest"] as const).map((k) => (
                <Label key={k}>
                  <RadioGroupItem value={k} />
                  {m(k === "wxr" ? "import.source.file" : "import.source.rest")}
                </Label>
              ))}
            </RadioGroup>
          </fieldset>
          {kind === "wxr" ? (
            <Labelled
              label={m("import.file")}
              help={m("import.file.help", { max: megabytes(load.data.limits.max_file) })}
            >
              {(control) => (
                <Input
                  {...control}
                  type="file"
                  accept=".xml,text/xml,application/xml"
                  required
                  onChange={(e) => setFile(e.target.files?.[0] ?? null)}
                />
              )}
            </Labelled>
          ) : (
            <TextField
              label={m("import.url")}
              help={m("import.url.help")}
              type="url"
              required
              value={url}
              onValue={setUrl}
            />
          )}
          <fieldset className="admin-choices">
            <legend>{m("import.options")}</legend>
            <Check label={m("import.collections")} checked={collections} onChange={setCollections} />
            <Check label={m("import.redirects")} checked={redirects} onChange={setRedirects} />
          </fieldset>
          <Labelled label={m("import.media")}>
            {(control) => (
              <NativeSelect
                {...control}
                className="w-full"
                value={media}
                onChange={(e) => setMedia(e.target.value)}
              >
                {(["referenced", "all", "none"] as const).map((v) => (
                  <NativeSelectOption key={v} value={v}>
                    {m(`import.media.${v}`)}
                  </NativeSelectOption>
                ))}
              </NativeSelect>
            )}
          </Labelled>
          {action.feedback}
          <div className="flex flex-wrap gap-2">
            <Button variant="outline" type="submit" id="import-dry" disabled={action.busy}>
              {m("import.dry")}
            </Button>
            <Button type="submit" disabled={action.busy}>
              {m("import.run")}
            </Button>
          </div>
        </form>
      )}
      {shown && <Watch key={shown.id} first={shown} />}
    </>
  );
}
