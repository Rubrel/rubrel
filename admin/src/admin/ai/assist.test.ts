import { expect, it } from "vitest";
import { marksOf, textOf, waiting, withoutMark } from "./assist";

// Spec: F-IA-04, F-IA-09, ADR 0099.
it("reads the marks of what AI wrote, and drops one", () => {
  const marks = marksOf({ _ai: { marks: [{ on: "seo.description" }, { on: "title" }] } });
  expect(withoutMark(marks, "title")).toEqual([{ on: "seo.description" }]);
  expect(marksOf({})).toEqual([]);
  expect(marksOf({ _ai: { marks: 3 } })).toEqual([]);
});

it("shows the texts of a suggestion, and nothing for an empty one", () => {
  expect(textOf({ title: "A", other: 3, text: "B" })).toBe("A\nB");
  expect(textOf({ alt: "" })).toBe("");
});

it("waits for jobs that are not over", () => {
  const of = (status: string) => ({
    tasks: [],
    suggestions: [],
    applied: [],
    jobs: [{ task: "t", status, reason: "" }],
  });
  expect(["queued", "running", "failed"].map((status) => waiting(of(status)))).toEqual([true, true, false]);
});
