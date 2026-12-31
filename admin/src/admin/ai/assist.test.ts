import { expect, it } from "vitest";
import { marksOf, pairsOf, waiting, withoutMark } from "./assist";

// Spec: F-IA-04, F-IA-09, ADR 0099.
it("reads the marks of what AI wrote, and drops one", () => {
  const marks = marksOf({ _ai: { marks: [{ on: "seo.description" }, { on: "title" }] } });
  expect(withoutMark(marks, "title")).toEqual([{ on: "seo.description" }]);
  expect(marksOf({})).toEqual([]);
  expect(marksOf({ _ai: { marks: 3 } })).toEqual([]);
});

it("pairs what is there with what is proposed", () => {
  const of = (before: Record<string, unknown>, after: Record<string, unknown>) =>
    pairsOf({ id: "s", task: "t", provider: "p", before, after });
  expect(of({}, { alt: "A cat" })).toEqual([{ id: "alt", from: "", to: "A cat" }]);
  expect(of({ terms: ["1"] }, { terms: [{ name: "News" }, { name: "Sport" }] })).toEqual([
    { id: "terms", to: "News, Sport" },
  ]);
  expect(of({ terms: [] }, { terms: [] })).toEqual([]);
  const texts = (...all: string[]) => ({ texts: all.map((text, i) => ({ id: String(i + 1), text })) });
  expect(of(texts("One", "a <2>b</2><3/>"), texts("One", "<2>c</2> d<3/>"))).toEqual([
    { id: "2", from: "a b", to: "c d" },
  ]);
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
