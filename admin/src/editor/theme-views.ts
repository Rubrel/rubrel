import { DOMSerializer, type Node as PMNode } from "@tiptap/pm/model";
import type { EditorView, NodeView } from "@tiptap/pm/view";
import type { ComponentType } from "react";
import type { BlockProps, RegionProps } from "../theme";
import { hasInlineProps, hasRichProps, type BlockSchema } from "./schema";
import type { ThemeCanvas } from "./types";

// Theme blocks in the canvas (ADR 0041): a leaf block of the theme is shown by the theme's own React
// component instead of its summary. The node view lives here, in the editor's main chunk, and is small:
// it keeps the block's frame element, synchronises its attributes and hands the rest to the canvas
// code (theme-canvas.tsx), a lazy chunk that holds React rendering, the error boundary and, later, the
// editable regions. Until that chunk and the theme's components have arrived (or if a block has no
// component), the block shows its summary as before.

export type BlockHandle = { update: (node: PMNode) => void; unmount: () => void };

// What an editable region needs of its block: the editor's view and the block's place in it.
export type RegionHost = { view: EditorView; getPos: () => number | undefined };

// The editable region of the inline props (theme-region.tsx), a lazy chunk of its own.
export type RegionComponent = ComponentType<RegionProps & { host: RegionHost }>;

export type MountInput = {
  node: PMNode;
  schema: BlockSchema;
  Component: ComponentType<BlockProps>;
  // The region of the block's inline props; missing when the block has none.
  Region?: RegionComponent;
  RichRegion?: RegionComponent;
  view: EditorView;
  getPos: () => number | undefined;
  // The component failed (true) or works again (false): the block shows its summary and its frame, or
  // the rendering.
  onFailedChange: (failed: boolean) => void;
};

export type CanvasModule = {
  mountBlock: (container: HTMLElement, input: MountInput) => BlockHandle;
};

// What the node views read: the canvas code and the theme, once loaded, and the views waiting for them.
export type ThemeViews = {
  canvas: CanvasModule | null;
  theme: ThemeCanvas | null;
  region: RegionComponent | null;
  // The region of rich props, when a block has one.
  richRegion?: RegionComponent;
  views: Set<ThemeBlockView>;
  ready: (
    canvas: CanvasModule,
    theme: ThemeCanvas,
    region: RegionComponent | null,
    richRegion?: RegionComponent,
  ) => void;
};

export function createThemeViews(): ThemeViews {
  const holder: ThemeViews = {
    canvas: null,
    theme: null,
    region: null,
    views: new Set(),
    ready(canvas, theme, region, richRegion) {
      holder.richRegion = richRegion;
      holder.canvas = canvas;
      holder.theme = theme;
      holder.region = region;
      holder.views.forEach((view) => view.mount());
      new Set([...holder.views].map((view) => view.view)).forEach(refresh);
    },
  };
  return holder;
}

// What reads whether blocks are rendered (the inspector shows the props typed in place only while they are not)
// follows editor transactions: a transaction that changes nothing tells it to look again.
function refresh(view: EditorView) {
  queueMicrotask(() => {
    if (!view.isDestroyed) view.dispatch(view.state.tr.setMeta("rubrel-theme-refresh", true));
  });
}

// The frame the block has while the theme renders it: the dashed rule and the label of the summary go.
export const RENDERED = "rubrel-block-rendered";
// Attributes the node view never writes: ProseMirror owns the first two (decorations) and the editor
// the others.
const FRAME_ATTRIBUTES = new Set(["class", "style", "contenteditable", "draggable"]);

// The block's frame as its node spec renders it: same element, data attributes and summary.
function frameOf(node: PMNode): HTMLElement {
  const spec = node.type.spec.toDOM?.(node);
  if (!spec) throw new Error(`block ${node.type.name} has no DOM spec`);
  return DOMSerializer.renderSpec(document, spec).dom as HTMLElement;
}

class ThemeBlockView implements NodeView {
  dom: HTMLElement;
  private handle: BlockHandle | null = null;
  private written = new Set<string>();

  constructor(
    private node: PMNode,
    readonly view: EditorView,
    private getPos: () => number | undefined,
    private schema: BlockSchema,
    private source: ThemeViews,
  ) {
    this.dom = frameOf(node);
    this.written = new Set(this.dom.getAttributeNames());
    // A link in a rendered block is a picture of the link: it never navigates, and is no tab stop.
    this.dom.addEventListener("click", (event) => {
      if ((event.target as Element).closest("a")) event.preventDefault();
    });
    this.dom.addEventListener("submit", (event) => event.preventDefault());
    source.views.add(this);
    this.mount();
  }

  mount() {
    const Component = this.source.theme?.components[this.node.type.name];
    if (this.handle || !this.source.canvas || !Component) return;
    // Without the region code its inline props would have no place to be typed: the block keeps its
    // summary, and the inspector keeps those props.
    const Region = this.source.region ?? undefined;
    const RichRegion = this.source.richRegion;
    if (hasInlineProps(this.schema) && !Region) return;
    if (hasRichProps(this.schema) && !RichRegion) return;
    const holder = document.createElement("div");
    holder.className = "rubrel-block-render";
    this.dom.replaceChildren(holder);
    this.dom.classList.add(RENDERED);
    this.handle = this.source.canvas.mountBlock(holder, {
      node: this.node,
      schema: this.schema,
      Component,
      Region,
      RichRegion,
      view: this.view,
      getPos: this.getPos,
      onFailedChange: (failed) => {
        this.dom.classList.toggle(RENDERED, !failed);
        refresh(this.view);
      },
    });
  }

  update(node: PMNode) {
    if (node.type !== this.node.type) return false;
    this.node = node;
    const fresh = frameOf(node);
    this.syncAttributes(fresh);
    if (this.handle) this.handle.update(node);
    else this.dom.replaceChildren(...fresh.childNodes);
    return true;
  }

  private syncAttributes(fresh: HTMLElement) {
    const names = new Set(fresh.getAttributeNames().filter((name) => !FRAME_ATTRIBUTES.has(name)));
    for (const name of names) {
      const value = fresh.getAttribute(name) ?? "";
      if (this.dom.getAttribute(name) !== value) this.dom.setAttribute(name, value);
    }
    for (const name of this.written) {
      if (!names.has(name) && !FRAME_ATTRIBUTES.has(name)) this.dom.removeAttribute(name);
    }
    this.written = names;
  }

  // Events inside an editable region are the region's: the editor leaves them alone.
  stopEvent(event: Event) {
    return event.target instanceof Element && event.target.closest("[data-rubrel-region]") !== null;
  }

  destroy() {
    this.source.views.delete(this);
    const handle = this.handle;
    this.handle = null;
    // Not while ProseMirror or React is in the middle of an update.
    if (handle) queueMicrotask(() => handle.unmount());
  }
}

// The node view of a theme block, or nothing for the blocks the canvas does not render (containers keep
// their editable frames).
export function themeNodeView(schema: BlockSchema, source: ThemeViews) {
  const meta = schema["x-rubrel"];
  if (meta.category !== "theme" || (meta.content ?? "none") !== "none") return undefined;
  return (node: PMNode, view: EditorView, getPos: () => number | undefined): NodeView =>
    new ThemeBlockView(node, view, getPos, schema, source);
}
