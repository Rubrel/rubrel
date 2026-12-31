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

// A task writes one or more texts: they read one under the other.
export const textOf = (value: Record<string, unknown>) =>
  Object.values(value)
    .filter((part) => typeof part === "string" && part)
    .join("\n");

export function marksOf(data: Record<string, unknown>): Mark[] {
  const { marks } = (data._ai ?? {}) as { marks?: Mark[] };
  return Array.isArray(marks) ? marks : [];
}

export const withoutMark = (marks: Mark[], on: string) => marks.filter((mark) => mark.on !== on);
