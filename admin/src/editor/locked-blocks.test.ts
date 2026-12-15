import { getSchema, type Editor } from "@tiptap/core";
import { readdirSync, readFileSync } from "node:fs";
import { EditorState, TextSelection, type Plugin } from "@tiptap/pm/state";
import type { DecorationSet } from "@tiptap/pm/view";
import { describe, expect, it } from "vitest";
import { blockTypes, coreExtensions } from "./extensions";
import { actionContext } from "./block-actions";
import { lockedBlocks, LOCK_BLOCK_ACTIONS } from "./locked-blocks";
import { createBlockRegistry } from "./registry";
import type { BlockDocument } from "./types";

// Spec: F-EDIT-02, ADR-0080: a block a template locks cannot be changed, removed or unlocked by an editor.
const registry = createBlockRegistry();
const p = (text: string, attrs: Record<string, unknown> = {}): BlockDocument => ({
  type: "paragraph",
  attrs: { id: text, ...attrs },
  content: [{ type: "text", text }],
});
const band = (text: string, locked = true): BlockDocument => ({
  type: "section",
  attrs: { id: "band", locked },
  content: [p(text)],
});

function setup(canLock: boolean, ...content: BlockDocument[]) {
  const extension = lockedBlocks(blockTypes(registry), canLock);
  const schema = getSchema([...coreExtensions(registry), extension]);
  const heard: string[] = [];
  const editor = {
    view: { dom: { dispatchEvent: (event: CustomEvent<string>) => heard.push(event.detail) } },
    state: undefined as unknown as EditorState,
    storage: { lockedBlocks: { canLock } },
  };
  const plugins = extension.config.addProseMirrorPlugins?.call({ editor } as unknown as never) as Plugin[];
  const doc = schema.nodeFromJSON({ type: "doc", content });
  const state = EditorState.create({ doc, plugins });
  editor.state = state;
  return { schema, state, heard, editor: editor as unknown as Editor, plugins };
}

const textAt = (state: EditorState, text: string) => {
  let at = -1;
  state.doc.descendants((node, pos) => {
    if (node.isText && node.text === text) at = pos;
  });
  return at;
};

describe("locked blocks", () => {
  it("keeps the lock through the editor's schema", () => {
    const { state } = setup(false, p("Intro"), band("Fixed"));
    expect(state.doc.child(1).attrs.locked).toBe(true);
    expect(state.doc.child(0).attrs.locked).toBe(false);
  });

  it("refuses a change inside a locked block, and says so", () => {
    const { state, heard } = setup(false, p("Intro"), band("Fixed"));
    const at = textAt(state, "Fixed");
    const next = state.applyTransaction(state.tr.insertText("!", at + 5));
    expect(next.transactions).toHaveLength(0);
    expect(next.state.doc.eq(state.doc)).toBe(true);
    expect(heard).toEqual(["This block is locked by a template and cannot be changed"]);
  });

  it("refuses to remove, unlock or add a lock", () => {
    const { state } = setup(false, p("Intro"), band("Fixed"));
    const section = textAt(state, "Fixed") - 2;
    expect(
      state.applyTransaction(state.tr.delete(section, section + state.doc.child(1).nodeSize)).transactions,
    ).toHaveLength(0);
    const unlock = state.tr.setNodeMarkup(section, undefined, { ...state.doc.child(1).attrs, locked: false });
    expect(state.applyTransaction(unlock).transactions).toHaveLength(0);
    const lock = state.tr.setNodeMarkup(0, undefined, { ...state.doc.child(0).attrs, locked: true });
    expect(state.applyTransaction(lock).transactions).toHaveLength(0);
  });

  it("lets everything else through", () => {
    const { state, heard } = setup(false, p("Intro"), band("Fixed"));
    const next = state.applyTransaction(state.tr.insertText("!", textAt(state, "Intro") + 5));
    expect(next.transactions).toHaveLength(1);
    expect(
      state.applyTransaction(state.tr.setSelection(TextSelection.create(state.doc, 2))).transactions,
    ).toHaveLength(1);
    expect(heard).toEqual([]);
  });

  it("does not announce a refusal of tidying the editor does itself", () => {
    const { state, heard } = setup(false, band("Fixed"));
    const tr = state.tr.insertText("!", textAt(state, "Fixed") + 5).setMeta("appendedTransaction", state.tr);
    expect(state.applyTransaction(tr).transactions).toHaveLength(0);
    expect(heard).toEqual([]);
  });

  it("lets whoever manages templates change a locked block", () => {
    const { state } = setup(true, p("Intro"), band("Fixed"));
    const next = state.applyTransaction(state.tr.insertText("!", textAt(state, "Fixed") + 5));
    expect(next.transactions).toHaveLength(1);
  });

  it("marks the locked blocks for assistive technology", () => {
    const { state, plugins } = setup(false, p("Intro"), band("Fixed"));
    const decorations = plugins[0]?.props.decorations?.call(plugins[0], state);
    const found = (decorations as DecorationSet | undefined)?.find();
    expect(found).toHaveLength(1);
    expect((found?.[0] as unknown as { type: { attrs: Record<string, string> } }).type.attrs).toMatchObject({
      class: "rubrel-locked",
      "aria-description": "Locked by a template",
    });
  });

  it("offers locking only to whoever manages templates, and toggles it", () => {
    const [lock] = LOCK_BLOCK_ACTIONS;
    const inside = (s: ReturnType<typeof setup>) => {
      const seen = s.editor as unknown as { state: EditorState };
      const section = textAt(seen.state, "Fixed") - 2;
      seen.state = seen.state.apply(
        seen.state.tr.setSelection(TextSelection.create(seen.state.doc, section + 2)),
      );
      return actionContext(s.editor, registry) as never;
    };
    const stranger = setup(false, p("Intro"), band("Fixed", false));
    const manager = setup(true, p("Intro"), band("Fixed", false));
    expect(lock?.enabled(inside(stranger))).toBe(false);
    expect(lock?.enabled(inside(manager))).toBe(true);

    const seen = manager.editor as unknown as {
      view: { dispatch: (tr: unknown) => void };
      state: EditorState;
    };
    seen.view.dispatch = (tr) => {
      seen.state = seen.state.apply(tr as never);
    };
    const locked = () => seen.state.doc.child(1).child(0).attrs.locked;
    expect(lock?.run(inside(manager))).toBe(true);
    expect(locked()).toBe(true);
    expect(lock?.describe?.(inside(manager))).toBe("Unlock block");
    expect(lock?.run(inside(manager))).toBe(true);
    expect(locked()).toBe(false);
    expect(manager.heard).toEqual(["Block locked", "Block unlocked"]);
  });
});

describe("locked blocks and the way the editor writes", () => {
  it("lets the editor give ids to the blocks inside a locked block, quietly", () => {
    const inner: BlockDocument = { type: "paragraph", content: [{ type: "text", text: "Fixed" }] };
    const { state, heard } = setup(false, {
      type: "section",
      attrs: { id: "band", locked: true },
      content: [inner],
    });
    const next = state.applyTransaction(
      state.tr.setNodeAttribute(1, "id", "made-by-the-editor").setMeta("appendedTransaction", state.tr),
    );
    expect(next.transactions).toHaveLength(1);
    expect(next.state.doc.child(0).child(0).attrs.id).toBe("made-by-the-editor");
    expect(heard).toEqual([]);
  });

  // The server compares a locked block by what it says (core/content/blocklocks.go): the editor must write a
  // shipped template back as it reads it, or the first save of a page made from it would be refused.
  it("writes every shipped template back as it reads it", () => {
    const say = (value: unknown, attrs = false): unknown => {
      if (Array.isArray(value)) return value.map((child) => say(child));
      if (value === null || typeof value !== "object") return value;
      const out: Record<string, unknown> = {};
      for (const [key, child] of Object.entries(value)) {
        if (attrs && key === "id") continue;
        const kept = say(child, key === "attrs");
        const nothing =
          kept === null ||
          kept === false ||
          kept === "" ||
          (Array.isArray(kept) && kept.length === 0) ||
          (typeof kept === "object" && !Array.isArray(kept) && Object.keys(kept as object).length === 0);
        if (!nothing) out[key] = kept;
      }
      return out;
    };
    const dir = new URL("../../../core/templates/shipped/", import.meta.url);
    const files = readdirSync(dir).filter((name) => name.endsWith(".json"));
    expect(files).toHaveLength(3);
    const schema = getSchema([...coreExtensions(registry), lockedBlocks(blockTypes(registry), false)]);
    for (const file of files) {
      const template = JSON.parse(readFileSync(new URL(file, dir), "utf8")) as {
        data: { $document: BlockDocument };
      };
      const written = schema.nodeFromJSON(template.data.$document).toJSON();
      expect(say(written), file).toEqual(say(template.data.$document));
    }
  });
});
