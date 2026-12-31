import type { Node as PMNode } from "@tiptap/pm/model";
import type { EditorView } from "@tiptap/pm/view";
import { insertPoint } from "@tiptap/pm/transform";
import { t } from "../i18n";
import { ACCEPT } from "./media-accept";
import { chosen } from "./media-host";
import type { MediaHost, MediaKind } from "./types";
import "./media-view.css";

// The blocks of the canvas that hold a file: what they hold, the buttons that choose or upload it, and
// the upload of files pasted or dropped on the page.

// What is under way or went wrong, by block id, and the blocks to redraw when it changes.
const notes = new Map<string, string>();
const redraws = new Set<() => void>();

function note(id: string, message: string | null) {
  if (message === null) notes.delete(id);
  else notes.set(id, message);
  redraws.forEach((redraw) => redraw());
}

type Found = { node: PMNode; pos: number };

function blockById(view: EditorView, id: string): Found | undefined {
  let found: Found | undefined;
  view.state.doc.descendants((node, pos) => {
    if (node.attrs.id === id) found = { node, pos };
    return !found;
  });
  return found;
}

// Uploads a file into the block of this id, if it is still there when the upload ends.
async function fill(view: EditorView, host: MediaHost, id: string, file: File, kind: MediaKind) {
  note(id, t("editor.media.uploading", { name: file.name }));
  try {
    const stored = await host.upload(file);
    const block = blockById(view, id);
    note(id, null);
    if (!block || view.isDestroyed) return;
    const attrs = { ...block.node.attrs, ...chosen(kind, block.node.attrs, stored) };
    view.dispatch(view.state.tr.setNodeMarkup(block.pos, undefined, attrs));
  } catch (error) {
    const reason = error instanceof Error ? error.message : String(error);
    note(id, t("editor.media.failed", { name: file.name, reason }));
  }
}

const KINDS = ["image", "video", "audio"] as const;

// Adds one block per file where they were dropped or pasted, then fills each as its upload ends.
export function uploadInto(view: EditorView, host: MediaHost, files: File[], pos: number) {
  let after = Math.min(pos, view.state.doc.content.size);
  for (const file of files) {
    // The block named after what the file is ("video/mp4"), or a link to it.
    const { nodes } = view.state.schema;
    const kind = KINDS.find((name) => file.type.startsWith(`${name}/`) && nodes[name]) ?? "file";
    const type = nodes[kind];
    if (!type) continue;
    const { tr, doc } = view.state;
    const $pos = doc.resolve(after);
    // Below the block they were dropped in; an empty paragraph is replaced.
    const empty = $pos.parent.type.name === "paragraph" && $pos.parent.content.size === 0;
    const at = insertPoint(doc, $pos.depth ? $pos.after() : after, type);
    if (at === null) continue;
    const id = crypto.randomUUID();
    const block = type.create({ id });
    tr.insert(at, block);
    if (empty) tr.delete($pos.before(), $pos.after());
    view.dispatch(tr.scrollIntoView());
    after = (blockById(view, id)?.pos ?? 0) + block.nodeSize;
    void fill(view, host, id, file, kind);
  }
}

type Input = {
  node: PMNode;
  kind: MediaKind;
  view: EditorView;
  getPos: () => number | undefined;
  host?: MediaHost;
};

function element<K extends keyof HTMLElementTagNameMap>(
  tag: K,
  props: Record<string, unknown>,
): HTMLElementTagNameMap[K] {
  const created: HTMLElement = document.createElement(tag);
  return Object.assign(created, props) as HTMLElementTagNameMap[K];
}

const button = (label: string, onclick: () => void) =>
  element("button", { type: "button", className: "rubrel-media-button", textContent: label, onclick });

export function mountBlock(dom: HTMLElement, input: Input) {
  const { view, host, getPos, kind } = input;
  let node = input.node;
  const shown = element("div", { className: "rubrel-media-shown" });
  const status = element("p", { className: "rubrel-media-status" });
  status.setAttribute("role", "status");
  const actions = element("div", { className: "rubrel-media-actions" });
  dom.contentEditable = "false";
  dom.replaceChildren(shown, status, actions);

  const set = (patch: Record<string, unknown>) => {
    const pos = getPos();
    if (pos !== undefined) {
      view.dispatch(view.state.tr.setNodeMarkup(pos, undefined, { ...node.attrs, ...patch }));
    }
  };
  const choose = button("", () => {
    void host?.pick(kind).then((file) => file && set(chosen(kind, node.attrs, file)));
  });
  const picker = element("input", { type: "file", hidden: true });
  picker.accept = ACCEPT[kind] ?? "";
  picker.onchange = () => {
    const file = picker.files?.[0];
    if (file && host) void fill(view, host, String(node.attrs.id), file, kind);
    picker.value = "";
  };

  // What the block holds: the picture or the file's name, then what is missing.
  const show = async (asset: string) => {
    if (shown.dataset.asset !== asset) {
      shown.dataset.asset = asset;
      shown.replaceChildren();
      if (asset && host) {
        // Deleted, or not the reader's to see: the server says which.
        const file = await host.get(asset).catch((error: Error) => error);
        if (shown.dataset.asset !== asset) return;
        const gone = (reason: string) =>
          element("p", {
            className: "rubrel-media-warning",
            textContent: t("editor.media.gone", { reason }),
          });
        shown.replaceChildren(
          file instanceof Error
            ? gone(file.message)
            : file.preview
              ? element("img", { src: file.preview, alt: "" })
              : element("span", { textContent: file.name }),
          // The browser's own player, as on the site.
          ...(!(file instanceof Error) && file.url && (kind === "video" || kind === "audio")
            ? [element(kind, { src: file.url, controls: true, preload: "metadata", ariaLabel: file.name })]
            : []),
        );
      }
    }
    const picture = shown.querySelector("img");
    if (picture) picture.alt = String(node.attrs.alt ?? "");
  };

  const caption = element("p", { className: "rubrel-media-caption" });
  const warning = element("p", { className: "rubrel-media-warning", textContent: t("editor.media.noAlt") });
  status.before(caption, warning);

  const draw = () => {
    const asset = String(node.attrs.asset ?? "");
    void show(asset);
    caption.textContent = String(node.attrs.caption ?? node.attrs.label ?? "");
    warning.hidden = !(kind === "image" && asset && !node.attrs.decorative && !node.attrs.alt);
    status.textContent = notes.get(String(node.attrs.id)) ?? "";
    choose.textContent = t(`editor.media.${asset ? "replace" : "choose"}.${kind}`);
    actions.hidden = !host || !view.editable;
  };
  actions.append(
    choose,
    button(t("editor.media.upload"), () => picker.click()),
    picker,
  );
  redraws.add(draw);
  draw();
  return {
    update(next: PMNode) {
      node = next;
      draw();
    },
    destroy: () => void redraws.delete(draw),
  };
}
