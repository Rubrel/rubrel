import type { Editor } from "@tiptap/core";
import { useEditorState } from "@tiptap/react";
import { t, type MessageKey } from "../i18n";
import { ariaShortcut } from "./block-actions";
import {
  blockLink,
  FORMAT_MARKS,
  inText,
  LINK_SHORTCUT,
  setLinkEditing,
  textFormatState,
  toggleAlignment,
  type FormatState,
} from "./formatting";
import type { BlockRegistry } from "./registry";
import { TEXT_ALIGNMENTS, type TextAlignment } from "./text-align";
import { ToolbarMenu } from "./ToolbarMenu";

const buttonClass =
  "flex size-8 items-center justify-center rounded-sm text-foreground hover:bg-accent aria-pressed:bg-accent disabled:opacity-40";

// Bold, italic and link stay on the toolbar, as in Gutenberg; the other marks are in "More".
const MAIN_MARKS = new Set(["bold", "italic"]);

const ALIGN_LABELS: Record<TextAlignment, MessageKey> = {
  left: "editor.format.alignLeft",
  center: "editor.format.alignCenter",
  right: "editor.format.alignRight",
};

// Line widths of the alignment icons: the lines hug the side they are aligned to.
function AlignIcon({ align }: { align: TextAlignment }) {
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

const MARK_ICONS: Record<string, string> = {
  bold: "font-bold",
  italic: "italic",
  strike: "line-through",
};

function MarkIcon({ name }: { name: string }) {
  return name === "code" ? (
    <span aria-hidden="true" className="font-mono text-xs">
      {"</>"}
    </span>
  ) : (
    <span aria-hidden="true" className={`font-serif ${MARK_ICONS[name] ?? ""}`}>
      {name[0]?.toUpperCase()}
    </span>
  );
}

function Button(props: {
  label: string;
  shortcut?: string;
  pressed: boolean;
  onClick: () => void;
  children: React.ReactNode;
}) {
  const title = props.label;
  return (
    <button
      type="button"
      className={buttonClass}
      aria-label={props.label}
      aria-pressed={props.pressed}
      aria-keyshortcuts={props.shortcut ? ariaShortcut(props.shortcut) : undefined}
      title={title}
      // Keep the editor's selection: formatting acts on it.
      onMouseDown={(event) => event.preventDefault()}
      onClick={props.onClick}
    >
      {props.children}
    </button>
  );
}

// Text controls of the block toolbar, shown when the caret or the selection is in text: the marks,
// the link (Mod-k) and the alignment of paragraphs and headings.
// In a block that is a link (a button), the link button edits the block's address and the marks,
// which its label does not take, are left out.
export function TextControls({ editor, registry }: { editor: Editor; registry: BlockRegistry }) {
  const state = useEditorState({
    editor,
    selector: ({ editor: current }) => {
      const text = textFormatState(current);
      const target = text && blockLink(current.state, registry);
      return text && target ? { ...text, link: target.href !== "", block: true } : text;
    },
    equalityFn: (a, b) => JSON.stringify(a) === JSON.stringify(b),
  });
  if (!state) return null;
  const marks = "block" in state ? [] : FORMAT_MARKS;
  return (
    <>
      <span aria-hidden="true" className="mx-0.5 h-5 w-px bg-border" />
      {state.align !== null && <AlignMenu editor={editor} state={state} />}
      {marks
        .filter((mark) => MAIN_MARKS.has(mark.name))
        .map((mark) => (
          <Button
            key={mark.name}
            label={t(mark.label)}
            shortcut={mark.shortcut}
            pressed={state.marks.includes(mark.name)}
            onClick={() => inText(editor).toggleMark(mark.name).run()}
          >
            <MarkIcon name={mark.name} />
          </Button>
        ))}
      <Button
        label={t("editor.format.link")}
        shortcut={LINK_SHORTCUT}
        pressed={state.link}
        onClick={() => setLinkEditing(editor, true)}
      >
        <LinkIcon />
      </Button>
      {marks.length > 0 && (
        <ToolbarMenu
          label={t("editor.format.more")}
          kind="checkbox"
          items={() =>
            marks
              .filter((mark) => !MAIN_MARKS.has(mark.name))
              .map((mark) => ({
                id: mark.name,
                label: t(mark.label),
                shortcut: mark.shortcut,
                checked: editor.isActive(mark.name),
                icon: <MarkIcon name={mark.name} />,
                onSelect: () => inText(editor).toggleMark(mark.name).run(),
              }))
          }
        >
          <span aria-hidden="true" className="px-0.5">
            ⋯
          </span>
        </ToolbarMenu>
      )}
    </>
  );
}

function AlignMenu({ editor, state }: { editor: Editor; state: FormatState }) {
  const current = state.align === "default" || state.align === null ? "left" : state.align;
  return (
    <ToolbarMenu
      label={t("editor.format.align")}
      kind="radio"
      items={() =>
        TEXT_ALIGNMENTS.map((align) => ({
          id: align,
          label: t(ALIGN_LABELS[align]),
          checked: state.align === align,
          icon: <AlignIcon align={align} />,
          onSelect: () => toggleAlignment(editor, align, state.align),
        }))
      }
    >
      <AlignIcon align={current} />
    </ToolbarMenu>
  );
}
