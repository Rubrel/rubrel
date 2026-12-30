import { useEffect, useId, useState } from "react";
import { Button } from "@/components/ui/button";
import { request } from "../api";
import { useLoad } from "../load";
import { Problems } from "../ui";
import { a, type AssistWord } from "./assist-words";
import { marksOf, pairsOf, waiting, withoutMark, type Assist, type Suggestion } from "./assist";

// Spec: F-IA-02, F-IA-04, F-IA-09, ADR 0099: what a person may ask of AI for an entry or a file. Each
// result is a suggestion shown next to what it would replace; only a person's approval applies it.

type Props = {
  // "entries/<collection>/<id>" or "assets/<id>".
  target: string;
  // Saves what is typed before the server reads it, false when it could not.
  leave?: () => Promise<boolean>;
  // Shows afresh what an approved suggestion changed.
  onReload: () => void;
  // The entry's data, for the marks of what AI wrote in it, and how to change it.
  data?: Record<string, unknown>;
  change?: (patch: Record<string, unknown>) => void;
};

const word = (kind: string, task: string) => a(`${kind}.${task}` as AssistWord);

function Proposal(props: { of: Suggestion; busy: boolean; onApprove: () => void; onReject: () => void }) {
  const { task, provider } = props.of;
  const pairs = pairsOf(props.of);
  const id = useId();
  return (
    <div role="group" aria-labelledby={id} className="flex w-full flex-col items-start gap-3">
      <p id={id} className="text-sm font-medium">
        {word("suggested", task)}
      </p>
      {pairs.length === 0 && <p className="text-sm">{a("same")}</p>}
      {pairs.map(({ id, from, to }) => (
        <dl key={id} className="flex w-full flex-col gap-2 text-sm wrap-anywhere">
          {from !== undefined && (
            <>
              <dt className="text-muted-foreground">{a("now")}</dt>
              <dd>{from || a("empty")}</dd>
            </>
          )}
          <dt className="text-muted-foreground">{a("by", { provider })}</dt>
          <dd className="font-medium">{to}</dd>
        </dl>
      ))}
      <div className="flex flex-wrap gap-2">
        {pairs.length > 0 && (
          <Button type="button" disabled={props.busy} onClick={props.onApprove}>
            {a(task === "entry.terms" ? "approve.terms" : pairs.length > 1 ? "approve.all" : "approve")}
          </Button>
        )}
        <Button type="button" variant="outline" disabled={props.busy} onClick={props.onReject}>
          {a("reject")}
        </Button>
      </div>
    </div>
  );
}

// What AI wrote in the entry, until a person who rewrote it says so.
function Marks({ data, change }: Required<Pick<Props, "data" | "change">>) {
  const [marks, setMarks] = useState(() => marksOf(data));
  return marks.map((mark) => (
    <div key={mark.on} className="flex w-full flex-wrap items-center gap-2">
      <p className="text-sm">{a("mark", { on: a(`on.${mark.on}` as AssistWord) })}</p>
      <Button
        type="button"
        variant="outline"
        onClick={() => {
          const left = withoutMark(marks, mark.on);
          setMarks(left);
          change({ _ai: { marks: left } });
        }}
      >
        {a("mark.remove")}
      </Button>
    </div>
  ));
}

const read = (target: string) =>
  request<Assist>("GET", `/admin/ai/assist?target=${encodeURIComponent(target)}`);

export default function AssistPanel({ target, leave, onReload, data, change }: Props) {
  const load = useLoad(target, () => read(target));
  const [doing, setDoing] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const title = useId();
  const found = load.data;
  const { set } = load;
  useEffect(() => {
    if (!found || !waiting(found)) return;
    const timer = setTimeout(() => read(target).then(set, () => set({ ...found, jobs: [] })), 2000);
    return () => clearTimeout(timer);
  }, [found, target, set]);
  // Without a task, a right or a server that answers, there is nothing to offer: no empty section.
  const marked = data && change && marksOf(data).length > 0;
  if (!found || (!marked && found.tasks.length + found.suggestions.length + found.applied.length === 0))
    return null;
  const run = (act: () => Promise<void>) => {
    setDoing(true);
    setError(null);
    act()
      .catch(setError)
      .finally(() => setDoing(false));
  };
  const ask = (task: string) =>
    run(async () => {
      if (leave && !(await leave())) return;
      await request("POST", "/admin/ai/assist", { target, task });
      set(await read(target));
    });
  const decide = (of: Suggestion, approve: boolean) =>
    run(async () => {
      if (approve && leave && !(await leave())) return;
      const path = `/admin/ai/suggestions/${encodeURIComponent(of.id)}`;
      try {
        await (approve ? request("POST", `${path}/approval`) : request("DELETE", path));
      } finally {
        set(await read(target));
      }
      if (approve) onReload();
    });
  const busy = (task: string) => found.jobs.some((job) => job.task === task && job.status !== "failed");
  return (
    <section aria-labelledby={title} className="flex w-full max-w-md flex-col items-start gap-4">
      <h3 id={title} className="admin-fields-title">
        {a("title")}
      </h3>
      <p className="text-xs text-muted-foreground">{a("help")}</p>
      {found.suggestions.map((one) => (
        <Proposal
          key={one.id}
          of={one}
          busy={doing}
          onApprove={() => decide(one, true)}
          onReject={() => decide(one, false)}
        />
      ))}
      {found.tasks.map((task) => (
        <Button
          key={task}
          type="button"
          variant="outline"
          disabled={doing || busy(task)}
          onClick={() => ask(task)}
        >
          {word("ask", task)}
        </Button>
      ))}
      <p role="status" className="text-sm">
        {waiting(found) ? a("waiting") : ""}
      </p>
      {found.jobs
        .filter((job) => job.status === "failed")
        .map((job) => (
          <p key={job.task} className="text-sm text-destructive">
            {a("failed", { reason: job.reason })}
          </p>
        ))}
      <Problems error={error} />
      {!data && found.applied.map((one) => <p key={one.id}>{word("applied", one.task)}</p>)}
      {data && change && <Marks data={data} change={change} />}
    </section>
  );
}
