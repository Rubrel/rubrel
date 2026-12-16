import { useLayoutEffect, useRef, type ClipboardEvent, type FormEvent, type KeyboardEvent } from "react";
import { useBlock, type RegionProps } from "../theme";
import { oneLine } from "./inline-text";
import { caretToEnd, commit, history, leave, next, selectBlock } from "./region-actions";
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

// Select all takes the region's text: the browser's own takes the whole page, whose editing host the
// region shares.
function selectedOwnText(event: KeyboardEvent<HTMLElement>): boolean {
  if (!(event.metaKey || event.ctrlKey) || event.key.toLowerCase() !== "a") return false;
  getSelection()?.selectAllChildren(event.currentTarget);
  event.preventDefault();
  return true;
}

// The keys the browser would handle for itself in a text field, but that belong to the editor here.
function onKeyDown(host: RegionHost, event: KeyboardEvent<HTMLElement>) {
  if (event.nativeEvent.isComposing) return;
  if (selectedOwnText(event)) return;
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
      contentEditable={host.view.editable && (PLAIN ? "plaintext-only" : true)}
      aria-readonly={!host.view.editable || undefined}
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
