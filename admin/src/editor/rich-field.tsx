import { baseKeymap, toggleMark } from "@tiptap/pm/commands";
import { keymap } from "@tiptap/pm/keymap";
import type { Command, EditorState } from "@tiptap/pm/state";
import { TextSelection } from "@tiptap/pm/state";
import { EditorView } from "@tiptap/pm/view";
import { useEffect, useLayoutEffect, useRef, useState, type FocusEvent } from "react";
import { createPortal } from "react-dom";
import { readRich, type RichText } from "../theme/rich";
import { oneLine } from "./inline-text";
import { LinkForm } from "./LinkForm";
import { fitSlice, richLength, markType, richState, richValue } from "./rich-state";
import { RichToolbar } from "./RichToolbar";

// A rich prop's editable text (ADR 0040): a small ProseMirror view limited to bold, italic, code and
// links, on the element the theme chose. It is a labelled textbox; the toolbar above it and Mod-k reach
// the same marks. The caller owns the value and the history.

export type RichFieldProps = {
  value: unknown;
  onChange: (value: RichText) => void;
  onHistory: (action: "undo" | "redo") => void;
  label: string;
  as?: string;
  className?: string;
  required?: boolean;
  maxLength?: number;
  // The view of the document the text is part of: what may not be written there may not here either.
  owner?: { editable: boolean };
  // Set on the regions of the canvas only.
  region?: string;
  labelledBy?: string;
  description?: string;
  onFocus?: () => void;
  onEnter?: (element: HTMLElement) => void;
  onEscape?: () => void;
};

// What the keys and the view read at the time of the event, not of the mount.
type Latest = RichFieldProps & { openLink: () => void; focusToolbar: () => void };

function keys(latest: () => Latest): Record<string, Command> {
  const mark = (name: "bold" | "italic" | "code") => toggleMark(markType(name));
  const run = (action: () => void): Command => {
    return () => {
      action();
      return true;
    };
  };
  return {
    "Mod-b": mark("bold"),
    "Mod-i": mark("italic"),
    "Mod-e": mark("code"),
    "Mod-u": () => true,
    "Mod-k": run(() => latest().openLink()),
    "Alt-F10": run(() => latest().focusToolbar()),
    "Mod-z": run(() => latest().onHistory("undo")),
    "Shift-Mod-z": run(() => latest().onHistory("redo")),
    "Mod-y": run(() => latest().onHistory("redo")),
    Enter: (_state, _dispatch, view) => {
      if (view) latest().onEnter?.(view.dom);
      return true;
    },
    "Shift-Enter": () => true,
    "Mod-Enter": () => true,
    Escape: run(() => latest().onEscape?.()),
  };
}

function attributes(props: RichFieldProps, state: EditorState): Record<string, string> {
  return {
    role: "textbox",
    "aria-multiline": "false",
    ...(props.labelledBy ? { "aria-labelledby": props.labelledBy } : { "aria-label": props.label }),
    ...(props.required && { "aria-required": "true" }),
    ...(props.owner?.editable === false && { "aria-readonly": "true" }),
    ...(props.region && { "data-rubrel-region": props.region }),
    ...(state.doc.content.size === 0 && { "data-empty": "" }),
    "data-placeholder": props.label,
    ...(props.description && { "aria-description": props.description }),
    "data-rich": "",
    ...(props.className && { class: props.className }),
    draggable: "false",
  };
}

function mountView(element: HTMLElement, latest: () => Latest, changed: () => void) {
  const view: EditorView = new EditorView(
    { mount: element },
    {
      state: richState(latest().value, [keymap(keys(latest)), keymap(baseKeymap)]),
      attributes: (state) => attributes(latest(), state),
      editable: () => latest().owner?.editable !== false,
      dispatchTransaction(tr) {
        const next = view.state.apply(tr);
        const max = latest().maxLength;
        const length = richLength(next.doc.textContent);
        // Typing past the limit is refused; a stored text already over it can still be shortened.
        if (max !== undefined && length > max && length > richLength(view.state.doc.textContent)) return;
        view.updateState(next);
        if (tr.docChanged) latest().onChange(richValue(next.doc));
        changed();
      },
      transformPastedText: (text) => oneLine(text),
      // Blocks become words apart, not words run together.
      transformPastedHTML: (html) => html.replace(/(<br[^>]*>|<\/(p|div|li|h[1-6]|tr)>)/gi, " $1"),
      transformPasted: (slice) => {
        const { maxLength } = latest();
        if (maxLength === undefined) return slice;
        const { doc, selection } = view.state;
        const selected = doc.textBetween(selection.from, selection.to);
        return fitSlice(slice, maxLength - richLength(doc.textContent) + richLength(selected));
      },
      handleDrop: () => true,
      // The editor's own shortcuts (Alt+F10, Mod-k) listen further up: here they are the text's.
      handleDOMEvents: {
        keydown: (_view, event) => {
          if (event.altKey || event.metaKey || event.ctrlKey) event.stopPropagation();
          return false;
        },
      },
    },
  );
  return view;
}

export default function RichField(props: RichFieldProps) {
  const element = useRef<HTMLDivElement>(null);
  const view = useRef<EditorView | null>(null);
  // The same view and element for what is drawn beside them, which a ref cannot feed.
  const [shown, setShown] = useState<{ view: EditorView; anchor: HTMLElement } | null>(null);
  const [focused, setFocused] = useState(false);
  const [linking, setLinking] = useState(false);
  const [, setRevision] = useState(0);
  const toolbar = useRef<HTMLDivElement>(null);
  const latest = useRef<Latest>(null as unknown as Latest);
  const onEscape = () => {
    if (linking) setLinking(false);
    else props.onEscape?.();
  };

  useLayoutEffect(() => {
    latest.current = {
      ...props,
      onEscape,
      openLink: () => setLinking(true),
      focusToolbar: () => toolbar.current?.querySelector("button")?.focus(),
    };
  });

  useLayoutEffect(() => {
    view.current = mountView(
      element.current as HTMLDivElement,
      () => latest.current,
      () => setRevision((revision) => revision + 1),
    );
    setShown({ view: view.current, anchor: element.current as HTMLDivElement });
    return () => {
      // The element stays React's: the view only lets go of it.
      view.current?.destroy();
      view.current = null;
    };
  }, [props.as]);

  // The text follows the value (undo, the AI, another editor); while typing it already matches.
  useLayoutEffect(() => {
    const current = view.current;
    if (!current || JSON.stringify(richValue(current.state.doc)) === JSON.stringify(readRich(props.value)))
      return;
    const fresh = richState(props.value, [...current.state.plugins]);
    current.updateState(fresh.apply(fresh.tr.setSelection(TextSelection.atEnd(fresh.doc))));
    setRevision((revision) => revision + 1);
  }, [props.value]);

  // Attributes follow the props (a title or a limit from another schema).
  useEffect(() => {
    view.current?.setProps({});
  }, [props.label, props.required, props.className]);

  const onBlur = (event: FocusEvent) => {
    const to = event.relatedTarget as Node | null;
    if (to && (toolbar.current?.contains(to) || element.current?.contains(to))) return;
    setFocused(false);
    setLinking(false);
  };
  const close = () => {
    setLinking(false);
    shown?.view.focus();
  };

  const Tag = (props.as ?? "div") as "div";
  return (
    <>
      <Tag
        ref={element}
        onFocus={() => {
          setFocused(true);
          props.onFocus?.();
        }}
        onBlur={onBlur}
      />
      {focused &&
        shown &&
        createPortal(
          <div ref={toolbar} onBlur={onBlur}>
            <RichToolbar view={shown.view} anchor={shown.anchor} openLink={() => setLinking(true)}>
              {linking && <RichLink view={shown.view} close={close} />}
            </RichToolbar>
          </div>,
          document.body,
        )}
    </>
  );
}

// The link of the selection: the whole link around a caret, or exactly what is selected.
function linkRange(state: EditorState): { from: number; to: number; href: string | null } {
  const link = markType("link");
  const { from, to, empty, $from } = state.selection;
  const mark = (empty ? $from.marks() : (state.doc.nodeAt(from)?.marks ?? [])).find((m) => m.type === link);
  const href = mark ? String(mark.attrs.href) : null;
  if (!empty || !mark) return { from, to, href };
  let range = { from, to, href };
  state.doc.forEach((node, offset) => {
    if (offset <= from && from <= offset + node.nodeSize && mark.isInSet(node.marks)) {
      range = { from: offset, to: offset + node.nodeSize, href };
    }
  });
  return range;
}

function RichLink({ view, close }: { view: EditorView; close: () => void }) {
  const { from, to, href } = linkRange(view.state);
  const link = markType("link");
  return (
    <LinkForm
      current={href}
      cancel={close}
      remove={() => {
        view.dispatch(view.state.tr.removeMark(from, to, link));
        close();
      }}
      apply={(url) => {
        const { tr } = view.state;
        // No text selected: the address itself becomes the linked text, as in the document.
        if (from === to) tr.insertText(url, from);
        const end = from === to ? from + url.length : to;
        tr.removeMark(from, end, markType("code")).addMark(from, end, link.create({ href: url }));
        view.dispatch(tr);
        close();
      }}
    />
  );
}
