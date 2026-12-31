import { Extension } from "@tiptap/core";
import type { Node as PMNode } from "@tiptap/pm/model";
import { Plugin } from "@tiptap/pm/state";
import type { EditorView, NodeView } from "@tiptap/pm/view";
import { mediaKind } from "./media-host";
import type { BlockRegistry } from "./registry";
import type { BlockSchema } from "./schema";
import type { MediaHost } from "./types";

// Blocks that hold a file (image, file, video, audio) in the canvas, and files pasted or dropped there (ADR 0049). Only what has to
// answer at once lives here; the views and the upload are a chunk of their own (media-view.ts).

const load = () => import("./media-view");

const holdsFile = (schema: BlockSchema) =>
  Object.values(schema.properties ?? {}).some((property) => property["x-rubrel-widget"] === "asset");

// An empty frame at once, filled when the view's code is there.
function assetView(schema: BlockSchema, host: MediaHost | undefined) {
  return (node: PMNode, view: EditorView, getPos: () => number | undefined): NodeView => {
    const name = schema["x-rubrel"].name;
    const dom = document.createElement("div");
    dom.className = `rubrel-block rubrel-block-${name}`;
    dom.dataset.block = name;
    dom.dataset.label = schema.title;
    const kind = mediaKind(schema.properties?.asset);
    let current = node;
    let handle: { update: (node: PMNode) => void; destroy: () => void } | undefined;
    let destroyed = false;
    void load().then(({ mountBlock }) => {
      if (!destroyed) handle = mountBlock(dom, { node: current, kind, view, getPos, host });
    });
    return {
      dom,
      update(next) {
        if (next.type !== node.type) return false;
        current = next;
        handle?.update(next);
        return true;
      },
      // Its buttons are its own; a click elsewhere still selects the block.
      stopEvent: (event) =>
        event.target instanceof Element && !!event.target.closest("button, input, video, audio"),
      ignoreMutation: () => true,
      destroy() {
        destroyed = true;
        handle?.destroy();
      },
    };
  };
}

// Files in a paste or a drop, unless it carries text too: a word processor adds a picture of its text.
const filesOf = (data: DataTransfer | null): File[] =>
  data && !data.getData("text/plain") ? [...data.files] : [];

export const mediaExtension = (registry: BlockRegistry, host?: MediaHost) =>
  Extension.create({
    name: "rubrelMedia",
    // Before the handlers of pasted text and dragged blocks.
    priority: 1000,
    addStorage: () => ({ host }),
    addProseMirrorPlugins() {
      const blocks = registry.list().filter(holdsFile);
      const take = (view: EditorView, files: File[], pos: number) => {
        if (!host || !view.editable || files.length === 0 || blocks.length === 0) return false;
        void load().then(({ uploadInto }) => uploadInto(view, host, files, pos));
        return true;
      };
      return [
        new Plugin({
          props: {
            nodeViews: Object.fromEntries(
              blocks.map((schema) => [schema["x-rubrel"].name, assetView(schema, host)]),
            ),
            handlePaste: (view, event) => take(view, filesOf(event.clipboardData), view.state.selection.from),
            handleDrop: (view, event) => {
              const at = view.posAtCoords({ left: event.clientX, top: event.clientY });
              const taken = take(view, filesOf(event.dataTransfer), at?.pos ?? view.state.selection.from);
              if (taken) event.preventDefault();
              return taken;
            },
          },
        }),
      ];
    },
  });
