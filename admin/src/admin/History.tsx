import { Badge } from "@/components/ui/badge";
import { confirmAction } from "./confirm";
import { Button } from "@/components/ui/button";
import { useLayoutEffect, useRef, useState } from "react";
import { request } from "./api";
import { Comparison } from "./Comparison";
import type { EntrySession } from "./entry-session";
import type { Change } from "./revision-text";
import { Problems } from "./ui";
import { w } from "./workflow-messages";

// Spec: F-EDIT-04, the history of an entry: list, compare with the current version, restore.

type Revision = { number: number; reason: string; author_kind: string; created_at: string };
type Page = { revisions: Revision[]; page: { next?: string } };
type Props = { session: EntrySession; onRestored: () => void };

const date = new Intl.DateTimeFormat("en", { dateStyle: "medium", timeStyle: "short" });

function Row({ revision, session, onRestored }: Props & { revision: Revision }) {
  const [changes, setChanges] = useState<Change[]>();
  const [error, setError] = useState<unknown>(null);
  const { entry } = session.view();
  const { number } = revision;
  const run = (work: () => Promise<unknown>) => {
    setError(null);
    work().catch(setError);
  };
  const compare = () =>
    run(async () => {
      if (changes) return setChanges(undefined);
      await session.autosave.flush();
      const path = `${session.path}/revisions/${number}/diff?against=current`;
      setChanges((await request<{ changes: Change[] }>("GET", path)).changes);
    });
  const restore = () =>
    run(async () => {
      if (!(await confirmAction(w("history.restoreConfirm", { number })))) return;
      // The current text becomes a revision of its own before it is replaced.
      if (await session.act("POST", `/revisions/${number}/restore`)) onRestored();
    });
  const marks = [
    number === entry.published_revision && w("history.online"),
    number === entry.revision && w("history.current"),
  ].filter(Boolean);
  return (
    <li tabIndex={-1}>
      <p>
        <strong>{w("history.revision", { number })}</strong>
        {marks.map((mark) => (
          <Badge key={String(mark)} variant="outline">
            {mark}
          </Badge>
        ))}
        <span className="text-xs text-muted-foreground">
          {date.format(new Date(revision.created_at))}, {w(`history.reason.${revision.reason}` as never)}{" "}
          {w(`history.author.${revision.author_kind}` as never)}
        </span>
      </p>
      {number !== entry.revision && (
        <p className="admin-workflow-actions">
          <Button variant="outline" type="button" aria-expanded={!!changes} onClick={compare}>
            {w("history.compare", { number })}
          </Button>
          <Button variant="outline" type="button" onClick={restore}>
            {w("history.restore", { number })}
          </Button>
        </p>
      )}
      {changes && <Comparison changes={changes} from={w("history.then", { number })} to={w("history.now")} />}
      <Problems error={error} />
    </li>
  );
}

export function History(props: Props) {
  const [revisions, setRevisions] = useState<Revision[]>();
  const [next, setNext] = useState<string>();
  const [error, setError] = useState<unknown>(null);
  // The button that asked for revisions may go once they are here, and its focus with it: the focus goes to the
  // first of them, before the dialog sends it back to its top (WCAG 2.4.3).
  const list = useRef<HTMLOListElement>(null);
  const shown = useRef(0);
  useLayoutEffect(() => {
    if (!revisions) return;
    (list.current?.children[shown.current] as HTMLElement | undefined)?.focus();
    shown.current = revisions.length;
  }, [revisions]);
  const load = (after?: string) => {
    setError(null);
    const query = after ? `?page%5Bafter%5D=${after}` : "";
    request<Page>("GET", `${props.session.path}/revisions${query}`).then((found) => {
      setRevisions((known) => (after ? [...(known ?? []), ...found.revisions] : found.revisions));
      setNext(found.page.next);
    }, setError);
  };
  return (
    <section aria-labelledby="admin-history">
      <h3 id="admin-history">{w("history.title")}</h3>
      {!revisions && (
        <Button variant="outline" type="button" onClick={() => load()}>
          {w("history.show")}
        </Button>
      )}
      <ol ref={list} className="admin-history">
        {revisions?.map((revision) => (
          <Row key={revision.number} revision={revision} {...props} />
        ))}
      </ol>
      {next && (
        <Button variant="outline" type="button" onClick={() => load(next)}>
          {w("history.more")}
        </Button>
      )}
      <Problems error={error} />
    </section>
  );
}
