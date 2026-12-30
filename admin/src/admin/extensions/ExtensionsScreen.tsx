import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { dateTime } from "../access/api";
import { useAction } from "../access/Reauth";
import { request } from "../api";
import { confirmAction } from "../confirm";
import { useLoad } from "../load";
import { EmptyState, Pending, TableCard } from "../ui";
import { kindName, m } from "./messages";

// Spec: F-EXT-02, F-EXT-03, ADR 0100: the modules, what each does, and accepting it.

type Capability = { id: string; kind: string; target: string; accepted: boolean };
type Module = {
  id: string;
  name: string;
  description: string;
  version: string;
  core: boolean;
  state: "active" | "pending" | "changed";
  restart: boolean;
  failures: number;
  capabilities: Capability[];
  accepted_at: string | null;
};
type Point = { kind: string; id: string; doc: string };
type Overview = { modules: Module[]; points: Point[] };

const base = "/admin/extensions";
const code = "font-mono text-xs font-normal wrap-anywhere text-muted-foreground";

function State({ module }: { module: Module }) {
  return (
    <Badge
      variant="outline"
      data-state={module.state}
      className="gap-1.5 whitespace-normal before:size-2 before:shrink-0 before:rounded-full before:bg-warning data-[state=active]:before:bg-success"
    >
      {m(module.core ? "extensions.core" : `extensions.state.${module.state}`)}
    </Badge>
  );
}

function Does({ module }: { module: Module }) {
  return (
    <>
      <h4 className="text-sm font-medium">{m("extensions.does")}</h4>
      <ul className="flex flex-col gap-1 text-sm">
        {module.capabilities.map((c) => (
          <li key={c.id}>
            {kindName(c.kind)}: <code className={code}>{c.target}</code>
            {!c.accepted && ` (${m("extensions.new")})`}
          </li>
        ))}
      </ul>
    </>
  );
}

function ModuleCard({ module, onChanged }: { module: Module; onChanged: () => void }) {
  const action = useAction();
  const { name } = module;
  const change = async (question: string, write: () => Promise<unknown>) => {
    if (!(await confirmAction(question))) return;
    action.run(async () => {
      await write();
      onChanged();
    });
  };
  const path = `${base}/${encodeURIComponent(module.id)}`;
  // What is accepted is what this page shows: the server refuses it if the module does something else.
  const accept = () =>
    change(m("extensions.accept.confirm", { name }), () =>
      request("PUT", path, { capabilities: module.capabilities.map((c) => c.id) }),
    );
  const withdraw = () => change(m("extensions.withdraw.confirm", { name }), () => request("DELETE", path));
  return (
    <li className="flex flex-col items-start gap-3 rounded-md border bg-card p-5">
      <div className="flex flex-wrap items-center gap-2">
        <h3 className="font-semibold">{name}</h3>
        <span className="text-xs text-muted-foreground">
          {m("extensions.version", { version: module.version })}
        </span>
        <State module={module} />
      </div>
      <p>{module.description}</p>
      <Does module={module} />
      {module.restart && <p>{m("extensions.restart")}</p>}
      {module.failures > 0 && <p>{m("extensions.failures", { n: module.failures })}</p>}
      {module.accepted_at && (
        <p className="text-xs text-muted-foreground">
          {m("extensions.accepted", { date: dateTime(module.accepted_at) })}
        </p>
      )}
      {action.feedback}
      {!module.core && (
        <div className="flex flex-wrap gap-2">
          {module.state !== "active" && (
            <Button
              type="button"
              disabled={action.busy}
              aria-label={m("extensions.accept.label", { name })}
              onClick={accept}
            >
              {m("extensions.accept")}
            </Button>
          )}
          {module.accepted_at && (
            <Button
              variant="outline"
              type="button"
              disabled={action.busy}
              aria-label={m("extensions.withdraw.label", { name })}
              onClick={withdraw}
            >
              {m("extensions.withdraw")}
            </Button>
          )}
        </div>
      )}
    </li>
  );
}

function Points({ points }: { points: Point[] }) {
  return (
    <TableCard tabIndex={0} role="group" aria-label={m("extensions.points")}>
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead scope="col">{m("extensions.point")}</TableHead>
            <TableHead scope="col">{m("extensions.point.kind")}</TableHead>
            <TableHead scope="col">{m("extensions.point.doc")}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {points.map((p) => (
            <TableRow key={`${p.kind} ${p.id}`}>
              <TableHead scope="row">
                <code className={code}>{p.id}</code>
              </TableHead>
              <TableCell>{kindName(p.kind)}</TableCell>
              <TableCell className="whitespace-normal">{p.doc}</TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </TableCard>
  );
}

export default function ExtensionsScreen() {
  const load = useLoad("extensions", () => request<Overview>("GET", base));
  const data = load.data;
  return (
    <section className="admin-section" aria-label={m("extensions.points")}>
      <p className="text-muted-foreground">{m("extensions.intro")}</p>
      {!data ? (
        <Pending load={load} />
      ) : (
        <>
          <div className="mt-6 flex flex-col gap-3">
            <h2>{m("extensions.modules")}</h2>
            {data.modules.length === 0 ? (
              <EmptyState>{m("extensions.modules.empty")}</EmptyState>
            ) : (
              <ul className="flex flex-col gap-4">
                {data.modules.map((module) => (
                  <ModuleCard key={module.id} module={module} onChanged={load.reload} />
                ))}
              </ul>
            )}
          </div>
          <div className="mt-8 flex flex-col gap-3">
            <h2>{m("extensions.points")}</h2>
            <p className="text-sm text-muted-foreground">{m("extensions.points.help")}</p>
            <Points points={data.points} />
          </div>
        </>
      )}
    </section>
  );
}
