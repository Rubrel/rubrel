import { entryPath, request, type Entry } from "../api";
import { messagesOf } from "../load";
import { go, href, mayLeave } from "../router";
import { CommandRun, type Done } from "./CommandRun";
import type { Command } from "./commands";
import { s } from "./messages";

// What the palette runs on the entry that is open (F-RECH-01, F-IA-06, ADR 0056): the capabilities the
// server lists for this person, for the collection. The server decides and refuses; nothing here is a
// permission check. A chunk of its own, fetched only on the screen of an entry.

type Listed = { id: string; title: string; required: string[]; read_only: boolean; destructive: boolean };
type Ran = { result: { id?: string; trashed?: boolean } };

// The steps that make sense for each status; the server still refuses the rest.
const FROM: Record<string, string> = {
  draft: "submit publish archive duplicate trash",
  in_review: "returnToDraft publish archive duplicate trash",
  scheduled: "cancelSchedule unpublish archive duplicate trash",
  published: "unpublish archive duplicate trash",
  archived: "unarchive duplicate trash",
};

// Runs a capability on the entry and says what happened, or what went wrong.
async function run(collection: string, id: string, c: Listed): Promise<Done> {
  try {
    // What is typed in the editor is saved first, then the revision is read as it now is.
    if (!(await mayLeave())) return { text: s("palette.unsaved"), changed: false };
    const fresh = await request<Entry>("GET", entryPath(collection, id));
    const { result } = await request<Ran>("POST", "/palette/run", {
      capability: c.id,
      input: { id, ...(c.required.includes("revision") ? { revision: fresh.revision } : {}) },
      confirm: c.destructive,
    });
    const copy = result.id && result.id !== id;
    if (result.trashed) go(href.entries(collection));
    else if (copy) go(href.entry(collection, result.id as string));
    return { text: s("palette.done", { title: c.title }), changed: !result.trashed && !copy };
  } catch (error) {
    return { text: messagesOf(error).join(" "), changed: false };
  }
}

export async function entryCommands({
  collection,
  id,
}: {
  collection: string;
  id: string;
}): Promise<Command[]> {
  const [{ capabilities }, entry] = await Promise.all([
    request<{ capabilities: Listed[] }>(
      "GET",
      `/palette/capabilities?collection=${encodeURIComponent(collection)}`,
    ),
    request<Entry>("GET", entryPath(collection, id)),
  ]);
  const steps = (FROM[entry.status ?? ""] ?? "").split(" ");
  return capabilities
    .filter((c) => !c.read_only && c.required.every((r) => r === "id" || r === "revision"))
    .filter((c) => steps.includes(c.id.split(".")[1] ?? ""))
    .map((c) => ({
      id: c.id,
      label: c.title,
      hint: s("palette.thisEntry"),
      run: () => undefined,
      view: (onClose: () => void) => (
        <CommandRun
          key={c.id}
          label={c.title}
          destructive={c.destructive}
          act={() => run(collection, id, c)}
          onClose={onClose}
        />
      ),
    }));
}
