import { useEffect, useRef, useState, type FormEvent } from "react";
import { format, type Values } from "../../i18n";
import { ApiError, collectionPath, entryPath, may, request } from "../api";
import { Problems, TextField } from "../ui";
import "./tools.css";

// Spec: F-EDIT-05, F-EDIT-02, ADR 0080. What helps people edit together, in a chunk of its own fetched
// with an entry: the warning that someone else has it open, and saving it as a template.

const words = {
  "lock.other":
    "{name} has had this entry open since {time}. You can keep editing, but you and {name} may overwrite each other.",
  "lock.you":
    "You have this entry open in another window since {time}. Changes from the two windows may overwrite each other.",
  "lock.taken":
    "{name} took over editing at {time}. Your changes are still saved, but they may overwrite {name}'s.",
  "lock.someone": "Someone",
  "lock.take": "Take over editing",
  "lock.back": "You are the one editing this entry again.",
  "template.save": "Save as a template",
  "template.name": "Template name",
  "template.note": "What it is for",
  "template.help": "Fields and blocks of this entry become the start of new ones. Locked blocks stay locked.",
  "template.done": "Saved as a template: {name}.",
  "template.create": "Save template",
  "template.cancel": "Cancel",
};
const w = (key: keyof typeof words, values?: Values) => format(words[key], values);

type Claim = { held: boolean; holder?: { name: string; you: boolean; since: string }; beat: number };

const clock = (iso: string) => new Date(iso).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });

// The lock is soft: a claim that fails never stops a save, and nothing here reads the lock before one.
function useLock(path: string) {
  const [tab] = useState(() => crypto.randomUUID());
  const [claim, setClaim] = useState<Claim>();
  const [lost, setLost] = useState(false);
  const held = useRef(false);
  const taken = useRef(false);
  const lock = `/admin${path}/lock`;
  const apply = (next: Claim) => {
    // Having had the lock and not having it now is a take-over; not having had it is only a neighbour.
    taken.current = !next.held && (held.current || taken.current);
    setLost(taken.current);
    held.current = next.held;
    setClaim(next);
  };
  useEffect(() => {
    let timer: number | undefined;
    let stopped = false;
    const beat = () => {
      window.clearTimeout(timer);
      request<Claim>("POST", lock, { tab }).then(
        (next) => {
          if (stopped) return;
          apply(next);
          timer = window.setTimeout(beat, next.beat * 1000);
        },
        // Not being allowed to edit leaves nothing to hold; a server out of reach is tried at the next beat.
        (error) => {
          if (!stopped && !(error instanceof ApiError && error.status === 404))
            timer = window.setTimeout(beat, 15000);
        },
      );
    };
    const visible = () => document.visibilityState === "visible" && beat();
    document.addEventListener("visibilitychange", visible);
    beat();
    return () => {
      stopped = true;
      window.clearTimeout(timer);
      document.removeEventListener("visibilitychange", visible);
      // Closing the window instead leaves the lock to expire.
      request("DELETE", lock, { tab }).catch(() => undefined);
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps -- apply only reads refs and sets state
  }, [lock, tab]);
  return { claim, lost, take: () => request<Claim>("POST", `${lock}/take`, { tab }).then(apply) };
}

function LockNotice({ path }: { path: string }) {
  const { claim, lost, take } = useLock(path);
  const [back, setBack] = useState(false);
  const holder = claim?.holder;
  let text = "";
  if (holder) {
    const values = { name: holder.name || w("lock.someone"), time: clock(holder.since) };
    text = w(lost ? "lock.taken" : holder.you ? "lock.you" : "lock.other", values);
  } else if (back) text = w("lock.back");
  // The region stays in the page, so that a screen reader announces a change of its text and nothing else.
  return (
    <div role="status" className={text ? "admin-lock" : undefined}>
      {text && <p>{text}</p>}
      {holder && (
        <button
          type="button"
          className="admin-button"
          onClick={() =>
            take().then(
              () => setBack(true),
              () => undefined,
            )
          }
        >
          {w("lock.take")}
        </button>
      )}
    </div>
  );
}

function SaveTemplate({ collection, id }: { collection: string; id: string }) {
  const dialog = useRef<HTMLDialogElement>(null);
  const [name, setName] = useState("");
  const [note, setNote] = useState("");
  const [error, setError] = useState<unknown>();
  const [saved, setSaved] = useState("");
  const submit = (event: FormEvent) => {
    event.preventDefault();
    request("POST", `/admin${collectionPath(collection)}/templates`, {
      entry: id,
      name,
      description: note,
    }).then(() => {
      setSaved(name);
      dialog.current?.close();
    }, setError);
  };
  return (
    <div className="admin-entry-tools">
      <button type="button" className="admin-button" onClick={() => dialog.current?.showModal()}>
        {w("template.save")}
      </button>
      <p role="status">{saved && w("template.done", { name: saved })}</p>
      <dialog ref={dialog} className="admin-dialog">
        <form onSubmit={submit} aria-label={w("template.save")}>
          <h2>{w("template.save")}</h2>
          <p className="admin-help">{w("template.help")}</p>
          <TextField label={w("template.name")} required maxLength={80} value={name} onValue={setName} />
          <TextField label={w("template.note")} maxLength={300} value={note} onValue={setNote} />
          <Problems error={error} />
          <div className="admin-actions">
            <button type="button" className="admin-button" onClick={() => dialog.current?.close()}>
              {w("template.cancel")}
            </button>
            <button type="submit" className="admin-button admin-primary">
              {w("template.create")}
            </button>
          </div>
        </form>
      </dialog>
    </div>
  );
}

export default function EntryTools(props: { collection: string; id: string; templates: boolean }) {
  const { collection, id } = props;
  return (
    <>
      <LockNotice path={entryPath(collection, id)} />
      {may.templates && props.templates && <SaveTemplate collection={collection} id={id} />}
    </>
  );
}
