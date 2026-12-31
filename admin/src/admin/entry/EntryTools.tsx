import { AdminDialog } from "../modal";
import { Button } from "@/components/ui/button";
import { useEffect, useRef, useState, type FormEvent } from "react";
import { format, locale, type Values } from "../../i18n";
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

const clock = (iso: string) =>
  new Date(iso).toLocaleTimeString(locale, { hour: "2-digit", minute: "2-digit" });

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
    <div
      role="status"
      className={
        text
          ? "flex w-full flex-wrap items-center gap-3 rounded-md border border-warning bg-ocre-soft px-4 py-2"
          : undefined
      }
    >
      {text && <p>{text}</p>}
      {holder && (
        <Button
          variant="outline"
          type="button"

          onClick={() =>
            take().then(
              () => setBack(true),
              () => undefined,
            )
          }
        >
          {w("lock.take")}
        </Button>
      )}
    </div>
  );
}

function SaveTemplate({ collection, id }: { collection: string; id: string }) {
  const [open, setOpen] = useState(false);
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
      setOpen(false);
    }, setError);
  };
  return (
    <div className="admin-entry-tools">
      <Button variant="outline" type="button" onClick={() => setOpen(true)}>
        {w("template.save")}
      </Button>
      <p role="status">{saved && w("template.done", { name: saved })}</p>
      <AdminDialog title={w("template.save")} open={open} onClose={() => setOpen(false)}>
        <form onSubmit={submit} aria-label={w("template.save")} className="flex flex-col gap-4">
          <p className="text-xs text-muted-foreground">{w("template.help")}</p>
          <TextField label={w("template.name")} required maxLength={80} value={name} onValue={setName} />
          <TextField label={w("template.note")} maxLength={300} value={note} onValue={setNote} />
          <Problems error={error} />
          <div className="flex flex-wrap justify-end gap-2">
            <Button variant="outline" type="button" onClick={() => setOpen(false)}>
              {w("template.cancel")}
            </Button>
            <Button type="submit">{w("template.create")}</Button>
          </div>
        </form>
      </AdminDialog>
    </div>
  );
}

// The warning stays under the title, where it is seen; the template goes with the entry's other settings.
export default function EntryTools(props: {
  collection: string;
  id: string;
  lock: boolean;
  templates: boolean;
}) {
  const { collection, id } = props;
  return (
    <>
      {props.lock && <LockNotice path={entryPath(collection, id)} />}
      {may.templates && props.templates && <SaveTemplate collection={collection} id={id} />}
    </>
  );
}
