import { TextSelection } from "@tiptap/pm/state";
import { describe, expect, it } from "vitest";
import { clearTransaction, nextStage } from "./current-block";
import { cursorIn, docOf, p } from "./test-state";

// Spec: ADR-0037, K7: the block path's Document item leaves no block current until the text takes
// focus again or a block is selected; before the first focus, a selection alone changes nothing.
describe("nextStage", () => {
  const state = cursorIn(docOf(p("One"), p("Two")), "One");
  const select = () => state.tr.setSelection(TextSelection.create(state.doc, 6));

  it("clears from any stage", () => {
    expect(nextStage(clearTransaction(state), "editing")).toBe("cleared");
    expect(nextStage(clearTransaction(state), "idle")).toBe("cleared");
  });

  it("starts again on a selection after a clear, not before the first focus", () => {
    expect(nextStage(select(), "cleared")).toBe("editing");
    expect(nextStage(select(), "idle")).toBe("idle");
    expect(nextStage(state.tr.insertText("x", 2), "cleared")).toBe("cleared");
    expect(nextStage(select(), "editing")).toBe("editing");
  });
});
