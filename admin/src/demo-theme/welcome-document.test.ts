import { describe, expect, it } from "vitest";
import { createBlockRegistry } from "../editor";
import { registerDemoTheme } from ".";
import { welcomeDocument } from "./welcome-document";

// Spec: ADR-0037 (the demo opens on a tour of the editor, one block of each kind).
describe("welcomeDocument", () => {
  it("uses one block of each kind the demo editor offers", () => {
    const registry = createBlockRegistry();
    registerDemoTheme(registry);
    const types = new Set<string>();
    const visit = (node: { type?: string; content?: unknown[] }) => {
      if (node.type) types.add(node.type);
      node.content?.forEach((child) => visit(child as typeof node));
    };
    visit(welcomeDocument());
    for (const type of ["heading", "paragraph", "bulletList", "orderedList", "blockquote", "codeBlock"]) {
      expect(types).toContain(type);
    }
    for (const type of [
      "columns",
      "column",
      "group",
      "table",
      "buttons",
      "button",
      "details",
      "spacer",
      "hero",
    ]) {
      expect(types).toContain(type);
      expect(registry.get(type), type).toBeDefined();
    }
  });
});
