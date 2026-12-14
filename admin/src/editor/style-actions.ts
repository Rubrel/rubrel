import type { Transaction } from "@tiptap/pm/state";
import { t } from "../i18n";
import { announce } from "./block-clipboard";
import type { BlockAction, BlockActionContext } from "./block-actions";
import { dispatch } from "./block-edit";
import { styleSchema } from "./native-blocks";
import { fromStored, toStored } from "./styles/style";
import { styleFeatures, supportsOf } from "./styles/supports";
import { isCustom, parseValue } from "./styles/value";

// Copy styles, paste styles and reset styles (ADR 0042, docs/specs/Block-styles.md section 8),
// declared in the block action registry like every block action. What is copied is the block's
// stored `style` and `variant` and its additional classes, never its anchor (it must stay unique).
// A paste keeps what the target block supports and says how many values it left out; custom values
// and classes are pasted only for an actor with `styles.manage`, as the server would refuse them.

type Copied = { type: string; style: unknown; variant: string | null; className: string | null };

// One clipboard for the page: the editor's own, not the system one (styles are not text).
export const styleClipboard: { copied: Copied | null; canManage: boolean } = {
  copied: null,
  canManage: false,
};

const text = (value: unknown): string | null => (typeof value === "string" && value !== "" ? value : null);

// The block's type name: the node at the start of the located block.
const typeOf = ({ editor, block }: BlockActionContext) =>
  editor.state.doc.nodeAt(block.start)?.type.name ?? "";

function supportsFor(context: BlockActionContext) {
  const schema = styleSchema(context.registry, typeOf(context));
  return schema ? supportsOf(schema) : null;
}

const hasStyles = (context: BlockActionContext) => {
  const supports = supportsFor(context);
  return !!supports && (styleFeatures(supports).length > 0 || supports.has("className"));
};

function setAttrs(context: BlockActionContext, patch: Record<string, unknown>): Transaction | null {
  const { editor, block } = context;
  const node = editor.state.doc.nodeAt(block.start);
  return node ? editor.state.tr.setNodeMarkup(block.start, undefined, { ...node.attrs, ...patch }) : null;
}

const attrsOf = ({ editor, block }: BlockActionContext) => editor.state.doc.nodeAt(block.start)?.attrs ?? {};

const COPY_STYLES: BlockAction = {
  id: "block.copyStyles",
  label: "editor.action.copyStyles",
  icon: "palette",
  group: "edit",
  enabled: hasStyles,
  run(context) {
    const attrs = attrsOf(context);
    styleClipboard.copied = {
      type: typeOf(context),
      style: attrs.style ?? null,
      variant: text(attrs.variant),
      className: text(attrs.className),
    };
    announce(context.editor, t("editor.status.stylesCopied"));
    return true;
  },
};

type Supported = ReturnType<typeof supportsOf>;

// The values of a stored style the target can take: its features, and custom values only for an actor
// with styles.manage. Counts the others.
export function keepStyle(style: unknown, supports: Supported, canManage: boolean) {
  let skipped = 0;
  const kept: Record<string, Record<string, string>> = {};
  for (const [feature, perBreakpoint] of Object.entries(fromStored(style))) {
    for (const [breakpoint, value] of Object.entries(perBreakpoint ?? {})) {
      const parsed = parseValue(value);
      if (!supports.has(feature as never) || (!canManage && parsed && isCustom(parsed))) {
        skipped++;
        continue;
      }
      (kept[feature] ??= {})[breakpoint] = value;
    }
  }
  return { kept, skipped };
}

// The paste for a target: the styles it can take, and how many values were left out. A block style
// belongs to its block type; classes need styles.manage and a block that takes them.
export function pastePatch(
  copied: Copied,
  target: { type: string; supports: Supported },
  canManage: boolean,
) {
  const { kept, skipped } = keepStyle(copied.style, target.supports, canManage);
  const sameType = copied.type === target.type;
  const classes = canManage && target.supports.has("className");
  return {
    skipped: skipped + (copied.variant && !sameType ? 1 : 0) + (copied.className && !classes ? 1 : 0),
    patch: {
      style: toStored(kept),
      variant: sameType ? copied.variant : null,
      ...(classes && { className: copied.className }),
    },
  };
}

const PASTE_STYLES: BlockAction = {
  id: "block.pasteStyles",
  label: "editor.action.pasteStyles",
  icon: "palette",
  group: "edit",
  enabled: (context) => styleClipboard.copied !== null && hasStyles(context),
  run(context) {
    const supports = supportsFor(context);
    if (!styleClipboard.copied || !supports) return false;
    const { patch, skipped } = pastePatch(
      styleClipboard.copied,
      { type: typeOf(context), supports },
      styleClipboard.canManage,
    );
    const done = dispatch(context.editor, setAttrs(context, patch));
    announce(
      context.editor,
      skipped > 0 ? t("editor.status.stylesPastedSkipped", { skipped }) : t("editor.status.stylesPasted"),
    );
    return done;
  },
};

const RESET_STYLES: BlockAction = {
  id: "block.resetStyles",
  label: "editor.action.resetStyles",
  icon: "rotate-ccw",
  group: "edit",
  enabled(context) {
    const attrs = attrsOf(context);
    return hasStyles(context) && (attrs.style != null || text(attrs.variant) !== null);
  },
  run(context) {
    const done = dispatch(context.editor, setAttrs(context, { style: null, variant: null }));
    announce(context.editor, t("editor.status.stylesReset"));
    return done;
  },
};

export const STYLE_BLOCK_ACTIONS: readonly BlockAction[] = [COPY_STYLES, PASTE_STYLES, RESET_STYLES];
