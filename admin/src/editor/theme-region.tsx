import { undo, redo } from "@tiptap/pm/history";
import { NodeSelection, Selection } from "@tiptap/pm/state";
import { useLayoutEffect, useRef, type ClipboardEvent, type FormEvent, type KeyboardEvent } from "react";
import { useBlock, type RegionProps } from "../theme";
import { INLINE_EDIT, oneLine } from "./inline-text";
import type { RegionHost } from "./theme-views";

// The editable region of a plain inline prop (ADR 0040): the element the theme chose, as a labelled
// textbox. Every change is a transaction on the block's props in the editor's document, so undo, redo
// and what reads the document see an ordinary edit. A chunk of its own, loaded with the canvas.

// Chromium, Safari and Firefox 136+ keep a region plain text by themselves; elsewhere paste and drop
// are held to text below.
const PLAIN = (() => {
  const probe = document.createElement("div");
  probe.contentEditable = "plaintext-only";
  return probe.contentEditable === "plaintext-only";
})();

function caretToEnd(element: HTMLElement) {
  const range = document.createRange();
  range.selectNodeContents(element);
  range.collapse(false);
  const selection = getSelection();
  selection?.removeAllRanges();
  selection?.addRange(range);
}

function selectBlock(host: RegionHost): number | undefined {
  const pos = host.getPos();
  if (pos === undefined) return undefined;
  const { state } = host.view;
  if (!(state.selection instanceof NodeSelection && state.selection.from === pos)) {
    host.view.dispatch(state.tr.setSelection(NodeSelection.create(state.doc, pos)));
  }
  return pos;
}

function commit(host: RegionHost, prop: string, value: string) {
  const pos = host.getPos();
  const node = pos === undefined ? null : host.view.state.doc.nodeAt(pos);
  if (pos === undefined || !node || node.attrs[prop] === value) return;
  const tr = host.view.state.tr.setNodeMarkup(pos, undefined, { ...node.attrs, [prop]: value });
  host.view.dispatch(tr.setMeta(INLINE_EDIT, pos));
}

// Enter: the next region of the block, then out of the block, to what follows it.
function next(host: RegionHost, element: HTMLElement) {
  const regions = [
    ...(element.closest("[data-block]")?.querySelectorAll<HTMLElement>("[data-rubrel-region]") ?? []),
  ];
  const following = regions[regions.indexOf(element) + 1];
  if (following) {
    following.focus();
    caretToEnd(following);
    return;
  }
  const pos = selectBlock(host);
  const node = pos === undefined ? null : host.view.state.doc.nodeAt(pos);
  if (pos === undefined || !node) return;
  const { state } = host.view;
  const after = Selection.findFrom(state.doc.resolve(pos + node.nodeSize), 1);
  if (after) host.view.dispatch(state.tr.setSelection(after).scrollIntoView());
  host.view.focus();
}

// Escape: back to the block itself, selected, with the editor's keys.
function leave(host: RegionHost) {
  selectBlock(host);
  host.view.focus();
}

function history(host: RegionHost, action: "undo" | "redo") {
  (action === "undo" ? undo : redo)(host.view.state, host.view.dispatch);
}

// The keys the browser would handle for itself in a text field, but that belong to the editor here.
function onKeyDown(host: RegionHost, event: KeyboardEvent<HTMLElement>) {
  if (event.nativeEvent.isComposing) return;
  const mod = event.metaKey || event.ctrlKey;
  const key = event.key.toLowerCase();
  if (event.key === "Enter") next(host, event.currentTarget);
  else if (event.key === "Escape") leave(host);
  else if (mod && key === "z") history(host, event.shiftKey ? "redo" : "undo");
  else if (mod && key === "y") history(host, "redo");
  // No formatting in plain text.
  else if (!(mod && "biu".includes(key) && key.length === 1)) return;
  event.preventDefault();
}

export default function TextRegion({ prop, as, className, host }: RegionProps & { host: RegionHost }) {
  const { attrs, schema } = useBlock();
  const property = schema?.properties?.[prop];
  const stored = typeof attrs[prop] === "string" ? attrs[prop] : "";
  const element = useRef<HTMLDivElement>(null);

  // The text follows the document (undo, the AI, another editor); while typing it already matches.
  useLayoutEffect(() => {
    const el = element.current;
    if (!el || el.textContent === stored) return;
    el.textContent = stored;
    if (document.activeElement === el) caretToEnd(el);
  }, [stored]);

  // Native listener: React's onBeforeInput does not carry the input type.
  useLayoutEffect(() => {
    const el = element.current;
    const onBeforeInput = (event: InputEvent) => {
      if (event.inputType === "historyUndo" || event.inputType === "historyRedo") {
        event.preventDefault();
        history(host, event.inputType === "historyUndo" ? "undo" : "redo");
      } else if (/^(insertParagraph|insertLineBreak|format)/.test(event.inputType)) {
        event.preventDefault();
      }
    };
    el?.addEventListener("beforeinput", onBeforeInput);
    return () => el?.removeEventListener("beforeinput", onBeforeInput);
  }, [host]);

  const onInput = (event: FormEvent<HTMLElement>) => {
    const el = event.currentTarget;
    const typed = el.textContent ?? "";
    // Not in the middle of a composition: cutting it would break the input method.
    const clean = (event.nativeEvent as InputEvent).isComposing ? typed : oneLine(typed, property?.maxLength);
    if (clean !== typed) {
      el.textContent = clean;
      caretToEnd(el);
    }
    // A browser leaves a line break in an emptied field; the placeholder needs it really empty.
    if (clean === "" && el.firstChild) el.replaceChildren();
    commit(host, prop, clean);
  };

  const onPaste = (event: ClipboardEvent<HTMLElement>) => {
    event.preventDefault();
    const text = oneLine(event.clipboardData.getData("text/plain"));
    if (text !== "") document.execCommand("insertText", false, text);
  };

  // The tag is the theme's, one of EditableTag's; typed as a div for the attributes all of them take.
  const Tag = as as "div";
  return (
    <Tag
      ref={element}
      className={className}
      role="textbox"
      contentEditable={PLAIN ? "plaintext-only" : true}
      suppressContentEditableWarning
      // A drag from the text selects it: the block's own drag starts from its toolbar.
      draggable={false}
      aria-label={property?.title ?? prop}
      aria-multiline={false}
      aria-required={schema?.required?.includes(prop) || undefined}
      data-rubrel-region={prop}
      data-placeholder={property?.title ?? prop}
      onFocus={() => selectBlock(host)}
      onInput={onInput}
      onKeyDown={(event) => onKeyDown(host, event)}
      onPaste={onPaste}
      onDrop={(event) => event.preventDefault()}
    />
  );
}
