import { describe, expect, it } from "vitest";
import corpus from "../../../../testdata/styles/values.json";
import { formatValue, parseValue } from "./value";

// Spec: ADR-0042 (value grammar). The corpus is shared with core/styles/value_test.go: both
// implementations read the same file.
describe("parseValue on testdata/styles/values.json", () => {
  for (const item of corpus.valid) {
    it(`reads ${JSON.stringify(item.in)} as a ${item.kind}, written back as ${item.canonical}`, () => {
      const value = parseValue(item.in);
      expect(value?.kind).toBe(item.kind);
      expect(formatValue(value as NonNullable<typeof value>)).toBe(item.canonical);
    });
  }
  for (const bad of corpus.invalid) {
    it(`refuses ${JSON.stringify(bad)}`, () => {
      expect(parseValue(bad)).toBeNull();
    });
  }
});
