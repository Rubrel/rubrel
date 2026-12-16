import { ApiError, entryPath, request, type Collection, type Entry } from "../api";

// What the list can do to entries, one call of the API each: the server applies the same permission and
// workflow checks as for the entry's own screen (ADR 0089). What is offered here is only a hint.

export type Act = "publish" | "unpublish" | "submit" | "return" | "archive" | "unarchive" | "delete";

// Taking something offline, archive included, takes the right to publish.
const online = (entry: Entry) => !!entry.published_revision || entry.status === "scheduled";

type Rule = (collection: Collection, entry: Entry) => boolean;

const changed = (entry: Entry) => entry.status === "published" && !!entry.has_unpublished_changes;

const RULES: Record<Act, Rule> = {
  publish: (c, e) => !!c.can_publish && (changed(e) || !["published", "archived"].includes(e.status ?? "")),
  unpublish: (c, e) => !!c.can_publish && !!e.published_revision,
  submit: (_, e) => changed(e) || e.status === "draft",
  return: (_, e) => e.status === "in_review",
  archive: (c, e) => e.status !== "archived" && (!!c.can_publish || !online(e)),
  unarchive: (_, e) => e.status === "archived",
  delete: (c) => !!c.can_delete,
};

export const allows = (collection: Collection, entry: Entry, act: Act) => RULES[act](collection, entry);

export const ACTS: Act[] = ["publish", "submit", "return", "unpublish", "archive", "unarchive", "delete"];

export const actsFor = (collection: Collection, entry: Entry) =>
  ACTS.filter((act) => allows(collection, entry, act));

// What an entry was before is brought back exactly by the opposite step only from a draft.
export const undoes = (act: Act, entries: Entry[]): Act | undefined =>
  act === "archive" && entries.every((e) => e.status === "draft" && !online(e)) ? "unarchive" : undefined;

function call(handle: string, entry: Entry, act: Act): Promise<Entry | undefined> {
  const path = entryPath(handle, entry.id);
  if (act === "delete") return request("DELETE", path);
  // The revision seen in the list: the server refuses if the entry changed since.
  return request("POST", `${path}/${act}`, entry.revision ? { revision: entry.revision } : {});
}

export type Outcome = {
  done: { before: Entry; after?: Entry }[];
  failed: { entry: Entry; message: string }[];
};

// One after the other: the server's rate limit and its audit log see what a person could have done.
export async function perform(handle: string, entries: Entry[], act: Act): Promise<Outcome> {
  const outcome: Outcome = { done: [], failed: [] };
  for (const entry of entries) {
    try {
      outcome.done.push({ before: entry, after: await call(handle, entry, act) });
    } catch (error) {
      outcome.failed.push({ entry, message: error instanceof ApiError ? error.message : String(error) });
    }
  }
  return outcome;
}
