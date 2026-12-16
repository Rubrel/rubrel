import { describe, expect, it } from "vitest";
import corpus from "../../../testdata/markdown/corpus.json";
import { registerDemoTheme } from "../demo-theme";
import { createBlockRegistry } from "../editor/registry";
import { toMarkdown } from "../editor/server";
import type { BlockDocument } from "../editor/types";

// Spec: ADR-0022, ADR-0038. Go renders the Markdown that agents read (core/render/markdown); the
// editor's export must agree with it on this shared corpus, except where the corpus records why Go's
// output is kept instead. Go checks the same file against its own output.
const registry = createBlockRegistry();
registerDemoTheme(registry);

type Case = { name: string; doc: unknown; markdown: string; typescript?: string; why?: string };

describe("Markdown corpus shared with Go", () => {
  it.each((corpus as { cases: Case[] }).cases.map((c) => [c.name, c] as const))("%s", (_, c) => {
    expect(toMarkdown(c.doc as BlockDocument, registry)).toBe(c.typescript ?? c.markdown);
  });
});
