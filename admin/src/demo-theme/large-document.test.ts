import { describe, expect, it } from "vitest";
import type { BlockDocument } from "../editor";
import { largeDocument } from "./large-document";

// Spec: ADR-0037 (latency measured on a 200-block page with nested columns).
const BLOCKS = new Set([
  "section",
  "heading",
  "paragraph",
  "columns",
  "column",
  "hero",
  "bulletList",
  "listItem",
]);
const count = (node: BlockDocument): number =>
  (BLOCKS.has(node.type) && node.type !== "listItem" ? 1 : 0) +
  (node.content ?? []).reduce((n, c) => n + count(c), 0);

describe("largeDocument", () => {
  it("has at least 200 blocks, columns included", () => {
    const doc = largeDocument();
    expect(count(doc)).toBeGreaterThanOrEqual(200);
    expect(JSON.stringify(doc)).toContain('"type":"column"');
  });
});
