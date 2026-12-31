// What the server says of AI for one entry or file, and the marks of what AI wrote (ADR 0099).

export type Suggestion = {
  id: string;
  task: string;
  provider: string;
  before: Record<string, unknown>;
  after: Record<string, unknown>;
};
export type Assist = {
  tasks: string[];
  jobs: { task: string; status: string; reason: string }[];
  suggestions: Suggestion[];
  applied: Suggestion[];
};
export type Mark = { on: string };

export const waiting = (assist: Assist) =>
  assist.jobs.some((job) => job.status === "queued" || job.status === "running");

type Text = { id: string; text: string };

// The numbered tags that stand for formatting in the texts of an entry mean nothing to a person.
const plain = (text: unknown) => (typeof text === "string" ? text.replace(/<\/?\d+\/?>/g, "") : "");

// What a suggestion replaces and with what: its one text, or the texts of the entry it changes.
// Terms are added to those the entry has, which its fields show: they replace nothing.
export function pairsOf({ before, after }: Suggestion): { id: string; from?: string; to: string }[] {
  if (Array.isArray(after.terms)) {
    const names = (after.terms as { name: string }[]).map((term) => term.name).join(", ");
    return names ? [{ id: "terms", to: names }] : [];
  }
  if (!Array.isArray(after.texts)) {
    return Object.entries(after).map(([id, to]) => ({ id, from: plain(before[id]), to: plain(to) }));
  }
  const from = new Map((before.texts as Text[]).map((one) => [one.id, one.text]));
  return (after.texts as Text[])
    .filter((one) => one.text !== from.get(one.id))
    .map((one) => ({ id: one.id, from: plain(from.get(one.id)), to: plain(one.text) }));
}

export function marksOf(data: Record<string, unknown>): Mark[] {
  const { marks } = (data._ai ?? {}) as { marks?: Mark[] };
  return Array.isArray(marks) ? marks : [];
}

export const withoutMark = (marks: Mark[], on: string) => marks.filter((mark) => mark.on !== on);
