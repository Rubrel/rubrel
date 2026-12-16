import { Extension } from "@tiptap/core";
import { ReplaceStep } from "@tiptap/pm/transform";
import { Plugin, PluginKey, type Transaction } from "@tiptap/pm/state";
import { Decoration, DecorationSet } from "@tiptap/pm/view";
import type { Node as PMNode } from "@tiptap/pm/model";
import { INLINE_EDIT } from "./inline-text";
import type { StylesConfig } from "./styles/config";
import { NATIVE_STYLED, styleSchema } from "./native-blocks";
import type { BlockRegistry } from "./registry";

// The canvas applies each block's resolved classes (ADR 0042, docs/specs/Block-styles.md sections 4
// and 5) as node decorations: the document and its DOM markup stay as they are, and the theme's
// generated stylesheet, loaded in the page, does the rest. The resolver is a lazy chunk, so the
// decorations appear once it has arrived (the editor asks for a refresh then).

export type StylesRuntime = {
  config: StylesConfig;
  // Whether the actor holds `styles.manage` (custom values and classes are added only then).
  canManage: boolean;
  resolve: (
    config: StylesConfig,
    block: string,
    attrs: Record<string, unknown>,
    at?: string,
    sink?: Map<string, string>,
  ) => string[];
};

// What the canvas reads when it decorates: the theme's styles once loaded, and the breakpoint the
// inspector's switcher is on ("base" is All sizes).
export type StyleSource = {
  runtime: StylesRuntime | null;
  breakpoint: string;
  // Adds the rule of a custom value to the page; the rules already added, by class.
  addRule: ((css: string) => void) | null;
  rules: Map<string, string>;
  update: (change: Partial<Pick<StyleSource, "runtime" | "breakpoint" | "addRule">>) => void;
};

export function createStyleSource(): StyleSource {
  const source: StyleSource = {
    runtime: null,
    breakpoint: "base",
    addRule: null,
    rules: new Map(),
    update: (change) => Object.assign(source, change),
  };
  return source;
}

export const STYLES_REFRESH = new PluginKey<DecorationSet>("canvasStyles");

// Whether a transaction only typed or deleted inline text inside one textblock: the decorations of
// the blocks around it are unchanged, so they are mapped instead of computed again for every keystroke.
function typedText(tr: Transaction): boolean {
  return tr.steps.every((step, index) => {
    if (!(step instanceof ReplaceStep)) return false;
    const before = tr.docs[index] as PMNode;
    const { from, to } = step as unknown as { from: number; to: number };
    const parent = before.resolve(from).parent;
    return (
      parent.isTextblock &&
      before.resolve(to).parent === parent &&
      step.slice.content.childCount <= 1 &&
      !step.slice.content.firstChild?.isBlock
    );
  });
}

// A custom value's rule joins the page the first time a block uses it.
function addRules(found: Map<string, string>, source: StyleSource) {
  for (const [name, css] of found) {
    if (source.rules.has(name)) continue;
    source.rules.set(name, css);
    source.addRule?.(css);
  }
}

// The classes of one block as its decoration. A registered block renders the class its theme defaults
// and block styles aim at; a text block gets it here, when the theme styles its type. A plain
// paragraph costs nothing.
function blockDecoration(
  node: PMNode,
  pos: number,
  source: StyleSource,
  runtime: StylesRuntime,
  found: Map<string, string>,
): Decoration | null {
  const type = node.type.name;
  const defaults = runtime.config.blocks[type];
  const marker = NATIVE_STYLED[type] && (defaults?.style || defaults?.styles);
  const { style, variant, className } = node.attrs;
  if (NATIVE_STYLED[type] && !marker && !style && !variant && !className) return null;
  const classes = runtime.resolve(runtime.config, type, node.attrs, source.breakpoint, found);
  if (marker) classes.push(`rubrel-block-${type}`);
  return classes.length > 0 ? Decoration.node(pos, pos + node.nodeSize, { class: classes.join(" ") }) : null;
}

function decorate(
  doc: PMNode,
  registry: BlockRegistry,
  source: StyleSource,
  runtime: StylesRuntime,
): DecorationSet {
  const decorations: Decoration[] = [];
  const found = new Map<string, string>();
  doc.descendants((node, pos) => {
    if (!styleSchema(registry, node.type.name)) return node.isBlock && !node.isTextblock;
    const decoration = blockDecoration(node, pos, source, runtime, found);
    if (decoration) decorations.push(decoration);
    return true;
  });
  addRules(found, source);
  return DecorationSet.create(doc, decorations);
}

// A prop typed in the canvas replaces its block's node, and the decoration with it: only this block's
// classes are computed again, the rest of the page is mapped (as for typed text).
function afterInlineEdit(
  set: DecorationSet,
  tr: Transaction,
  pos: number,
  source: StyleSource,
  runtime: StylesRuntime,
): DecorationSet {
  const node = tr.doc.nodeAt(pos);
  const mapped = set.map(tr.mapping, tr.doc);
  if (!node) return mapped;
  const found = new Map<string, string>();
  const decoration = blockDecoration(node, pos, source, runtime, found);
  addRules(found, source);
  const cleared = mapped.remove(mapped.find(pos, pos + node.nodeSize));
  return decoration ? cleared.add(tr.doc, [decoration]) : cleared;
}

export function canvasStylesExtension(registry: BlockRegistry, source: StyleSource) {
  return Extension.create({
    name: "canvasStyles",
    addProseMirrorPlugins() {
      return [
        new Plugin<DecorationSet>({
          key: STYLES_REFRESH,
          state: {
            init: (_config, state) =>
              source.runtime ? decorate(state.doc, registry, source, source.runtime) : DecorationSet.empty,
            apply(tr, set, _old, state) {
              if (!source.runtime) return DecorationSet.empty;
              if (!tr.docChanged && !tr.getMeta(STYLES_REFRESH)) return set;
              if (tr.docChanged && !tr.getMeta(STYLES_REFRESH) && typedText(tr))
                return set.map(tr.mapping, tr.doc);
              const edited = tr.getMeta(INLINE_EDIT) as number | undefined;
              if (tr.docChanged && edited !== undefined && !tr.getMeta(STYLES_REFRESH))
                return afterInlineEdit(set, tr, edited, source, source.runtime);
              return decorate(state.doc, registry, source, source.runtime);
            },
          },
          props: { decorations: (state) => STYLES_REFRESH.getState(state) },
        }),
      ];
    },
  });
}
