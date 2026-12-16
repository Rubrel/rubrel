import { lazy, Suspense, useEffect, useRef, useState, useSyncExternalStore } from "react";
import type { EntrySession } from "./entry-session";
import { History } from "./History";
import { StatusBadge } from "./StatusBadge";
import { Problems, TextField } from "./ui";
import { w, type WorkflowKey } from "./workflow-messages";
import "./workflow.css";

const AltWarning = lazy(() => import("./AltWarning"));

// Spec: F-EDIT-03, ADR-0044: what a person may do with an entry from where it stands. The server checks
// every action again, with the revision on screen.

type Props = { session: EntrySession; canPublish: boolean; onClose: () => void; onReload: () => void };

const date = new Intl.DateTimeFormat("en", { dateStyle: "medium", timeStyle: "short" });

type Action = { label: WorkflowKey; method: "POST" | "DELETE"; path: string; primary?: boolean };

type Current = ReturnType<EntrySession["view"]>["entry"];

const post = (label: WorkflowKey, path: string): Action => ({ label, method: "POST", path });

// What putting online and taking offline offers, for someone who may publish.
function publishing(entry: Current): (Action | false)[] {
  const online = !!entry.published_revision;
  const changed = !online || !!entry.has_unpublished_changes;
  return [
    changed && { ...post(online ? "publish.update" : "publish.now", "/publish"), primary: true },
    online && post("publish.unpublish", "/unpublish"),
    !!(entry.publish_at || entry.unpublish_at) && {
      label: "publish.cancel",
      method: "DELETE",
      path: "/schedule",
    },
  ];
}

// An archived entry only comes back as a draft. Archiving takes offline, so an entry that is online or
// planned takes the permission to publish.
function actionsFor(entry: Current, canPublish: boolean): Action[] {
  if (entry.status === "archived") return [post("publish.unarchive", "/unarchive")];
  const out = !entry.published_revision || entry.has_unpublished_changes;
  const held = !!(entry.published_revision || entry.publish_at);
  const list: (Action | false)[] = [
    ...(canPublish ? publishing(entry) : []),
    entry.status === "draft" && !!out && post("publish.submit", "/submit"),
    entry.status === "in_review" && post("publish.return", "/return"),
    (canPublish || !held) && post("publish.archive", "/archive"),
  ];
  return list.filter((action) => action !== false);
}

function Standing({ session }: { session: EntrySession }) {
  const { entry } = session.view();
  const online = entry.published_revision
    ? w(entry.has_unpublished_changes ? "publish.changes" : "publish.online")
    : w("publish.offline");
  return (
    <>
      <p>
        <StatusBadge status={entry.status} /> {online}
      </p>
      {entry.publish_at && <p>{w("publish.publishAt", { date: date.format(new Date(entry.publish_at)) })}</p>}
      {entry.unpublish_at && (
        <p>{w("publish.unpublishAt", { date: date.format(new Date(entry.unpublish_at)) })}</p>
      )}
    </>
  );
}

export default function PublishDialog({ session, canPublish, onClose, onReload }: Props) {
  const dialog = useRef<HTMLDialogElement>(null);
  useEffect(() => dialog.current?.showModal(), []);
  const { entry, theirs } = useSyncExternalStore(session.subscribe, session.view);
  const [at, setAt] = useState("");
  const [error, setError] = useState<unknown>(null);
  const [message, setMessage] = useState("");
  const [busy, setBusy] = useState(false);
  // The conflict notice is on the page: get out of its way.
  useEffect(() => {
    if (theirs) onClose();
  }, [theirs, onClose]);
  const run = (method: "POST" | "DELETE", path: string, extra?: object) => {
    setError(null);
    setMessage("");
    setBusy(true);
    const body = method === "POST" ? (revision?: number) => ({ revision, ...extra }) : undefined;
    session
      .act(method, path, body)
      .then((done) => setMessage(w(done ? "publish.done" : "publish.unsaved")), setError)
      .finally(() => setBusy(false));
  };
  return (
    <dialog
      ref={dialog}
      className="admin-dialog admin-workflow"
      aria-labelledby="admin-publish"
      onClose={onClose}
    >
      <div className="admin-workflow-head">
        <h2 id="admin-publish">{w("publish.title")}</h2>
        <button type="button" className="admin-button" onClick={() => dialog.current?.close()}>
          {w("publish.close")}
        </button>
      </div>
      <Standing session={session} />
      <Suspense>
        <AltWarning data={session.autosave.value().data} />
      </Suspense>
      <div className="admin-workflow-actions">
        {actionsFor(entry, canPublish).map((action) => (
          <button
            key={action.label}
            type="button"
            className={action.primary ? "admin-button admin-primary" : "admin-button"}
            disabled={busy}
            onClick={() => run(action.method, action.path)}
          >
            {w(action.label)}
          </button>
        ))}
      </div>
      {!canPublish && <p className="admin-help">{w("publish.cannot")}</p>}
      {canPublish && entry.status !== "archived" && (
        <form
          className="admin-workflow-actions"
          onSubmit={(event) => {
            event.preventDefault();
            run("POST", "/schedule", { publish_at: new Date(at).toISOString() });
          }}
        >
          <TextField label={w("publish.date")} type="datetime-local" required value={at} onValue={setAt} />
          <button type="submit" className="admin-button" disabled={busy}>
            {w("publish.schedule")}
          </button>
        </form>
      )}
      <p role="status">{message}</p>
      <Problems error={error} />
      <History
        key={entry.revision}
        session={session}
        onRestored={() => {
          onClose();
          onReload();
        }}
      />
    </dialog>
  );
}
