import type { Editor } from "@tiptap/core";
import { useEditorState } from "@tiptap/react";
import { useCallback, useEffect, useState } from "react";
import { t, type MessageKey } from "../i18n";
import {
  FORMAT_MARKS,
  formatState,
  inText,
  isEditingLink,
  LINK_SHORTCUT,
  onToolbarKey,
  setLinkEditing,
  toggleAlignment,
  type FormatState,
} from "./formatting";
import { LinkPopover } from "./LinkPopover";
import { TEXT_ALIGNMENTS } from "./text-align";
import { BarButton } from "./TopBar";

const GAP = 8;

// Transparent rather than hidden until placed, so the link field can take focus at once.
// Puts a floating element above the selection, or below it when there is no room above: it never
// covers the selected text. It follows the selection, never the pointer, so the mouse can travel
// to it. Layout is read in an animation frame only, never while a key is handled.
function useFollowSelection(editor: Editor, element: HTMLElement | null) {
  useEffect(() => {
    if (!element) return;
    let frame = 0;
    const place = () => {
      frame = 0;
      if (editor.isDestroyed) return;
      const { from, to } = editor.state.selection;
      const start = editor.view.coordsAtPos(from);
      const end = editor.view.coordsAtPos(to);
      const above = Math.min(start.top, end.top) - element.offsetHeight - GAP;
      const y = above >= GAP ? above : Math.max(start.bottom, end.bottom) + GAP;
      const x = Math.max(GAP, Math.min(start.left, window.innerWidth - element.offsetWidth - GAP));
      element.style.transform = `translate(${Math.round(x)}px, ${Math.round(y)}px)`;
      element.style.opacity = "1";
    };
    const schedule = () => {
      frame ||= requestAnimationFrame(place);
    };
    const events = ["scroll", "resize"] as const;
    schedule();
    editor.on("transaction", schedule);
    events.forEach((name) => window.addEventListener(name, schedule, { capture: true, passive: true }));
    return () => {
      cancelAnimationFrame(frame);
      editor.off("transaction", schedule);
      events.forEach((name) => window.removeEventListener(name, schedule, { capture: true }));
    };
  }, [editor, element]);
}

// True while a mouse button is held on the text: the toolbar waits for the end of a drag selection
// instead of showing up under the pointer.
function usePointerHeld(editor: Editor): boolean {
  const [held, setHeld] = useState(false);
  useEffect(() => {
    const dom = editor.view.dom;
    const press = () => setHeld(true);
    const release = () => setHeld(false);
    dom.addEventListener("pointerdown", press);
    window.addEventListener("pointerup", release);
    return () => {
      dom.removeEventListener("pointerdown", press);
      window.removeEventListener("pointerup", release);
    };
  }, [editor]);
  return held;
}

// Alt+F10 goes to the formatting toolbar when text is selected, and to the block rail otherwise.
// Listening in the capture phase lets this run before the rail's own Alt+F10 handler.
function useAltF10(editor: Editor, toolbar: HTMLElement | null) {
  useEffect(() => {
    if (!toolbar) return;
    const onKey = (event: KeyboardEvent) => {
      if (event.altKey && event.key === "F10" && event.target === editor.view.dom) {
        event.preventDefault();
        event.stopPropagation();
        toolbar.querySelector<HTMLButtonElement>("button:not(:disabled)")?.focus();
      }
    };
    window.addEventListener("keydown", onKey, { capture: true });
    return () => window.removeEventListener("keydown", onKey, { capture: true });
  }, [editor, toolbar]);
}

const ALIGN_LABELS: Record<(typeof TEXT_ALIGNMENTS)[number], MessageKey> = {
  left: "editor.format.alignLeft",
  center: "editor.format.alignCenter",
  right: "editor.format.alignRight",
};

// Line widths of the alignment icons: the lines hug the side they are aligned to.
function AlignIcon({ align }: { align: (typeof TEXT_ALIGNMENTS)[number] }) {
  const x = (width: number) => (align === "left" ? 3 : align === "right" ? 17 - width : 10 - width / 2);
  return (
    <svg aria-hidden="true" viewBox="0 0 20 20" className="size-4" fill="currentColor">
      {[14, 9, 14, 9].map((width, row) => (
        <rect key={row} x={x(width)} y={4 + row * 3.5} width={width} height={1.5} />
      ))}
    </svg>
  );
}

function LinkIcon() {
  return (
    <svg
      aria-hidden="true"
      viewBox="0 0 20 20"
      className="size-4"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.6"
    >
      <g transform="rotate(-45 10 10)">
        <rect x="2" y="7" width="9" height="6" rx="3" />
        <rect x="9" y="7" width="9" height="6" rx="3" />
      </g>
    </svg>
  );
}

const MARK_ICONS: Record<string, string> = { bold: "font-bold", italic: "italic", strike: "line-through" };

function Toolbar({ editor, state }: { editor: Editor; state: FormatState }) {
  return (
    <>
      {FORMAT_MARKS.map((mark) => (
        <BarButton
          key={mark.name}
          label={t(mark.label)}
          shortcut={mark.shortcut}
          pressed={state.marks.includes(mark.name)}
          onClick={() => inText(editor).toggleMark(mark.name).run()}
        >
          {mark.name === "code" ? (
            <span aria-hidden="true" className="font-mono text-xs">
              {"</>"}
            </span>
          ) : (
            <span aria-hidden="true" className={`font-serif ${MARK_ICONS[mark.name]}`}>
              {mark.name[0]?.toUpperCase()}
            </span>
          )}
        </BarButton>
      ))}
      <BarButton
        label={t("editor.format.link")}
        shortcut={LINK_SHORTCUT}
        pressed={state.link}
        onClick={() => setLinkEditing(editor, true)}
      >
        <LinkIcon />
      </BarButton>
      {state.align !== null && <span aria-hidden="true" className="mx-0.5 h-5 w-px bg-border" />}
      {state.align !== null &&
        TEXT_ALIGNMENTS.map((align) => (
          <BarButton
            key={align}
            label={t(ALIGN_LABELS[align])}
            pressed={state.align === align}
            onClick={() => toggleAlignment(editor, align, state.align)}
          >
            <AlignIcon align={align} />
          </BarButton>
        ))}
    </>
  );
}

// Formatting toolbar of the selected text (bold, italic, link, alignment…), and the link popover
// that takes its place while a link is edited.
export function FormatToolbar({ editor }: { editor: Editor }) {
  const state = useEditorState({
    editor,
    selector: ({ editor: current }) => formatState(current),
    equalityFn: (a, b) => JSON.stringify(a) === JSON.stringify(b),
  });
  const editingLink = useEditorState({
    editor,
    selector: ({ editor: current }) => isEditingLink(current.state),
  });
  const held = usePointerHeld(editor);
  const closeLink = useCallback(() => setLinkEditing(editor, false), [editor]);
  const [floating, setFloating] = useState<HTMLDivElement | null>(null);
  const showToolbar = state !== null && !held && !editingLink;
  useFollowSelection(editor, editingLink || showToolbar ? floating : null);
  useAltF10(editor, showToolbar ? floating : null);

  if (!editingLink && !showToolbar) return null;
  return (
    <div ref={setFloating} className="rubrel-format fixed top-0 left-0 z-40 opacity-0">
      {editingLink ? (
        <LinkPopover editor={editor} close={closeLink} />
      ) : (
        <div
          role="toolbar"
          aria-label={t("editor.format.label")}
          className="flex items-center gap-0.5 rounded-sm border border-border bg-card p-0.5 shadow-sm"
          onKeyDown={(event) => onToolbarKey(editor, event)}
        >
          {state && <Toolbar editor={editor} state={state} />}
        </div>
      )}
    </div>
  );
}
