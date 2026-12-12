import { toggleMark } from "@tiptap/pm/commands";
import type { EditorView } from "@tiptap/pm/view";
import { useEffect, useState, type KeyboardEvent, type ReactNode } from "react";
import { t } from "../i18n";
import { FORMAT_MARKS } from "./formatting";
import { markType, richSchema } from "./rich-state";

// The formatting toolbar of a rich prop, above its text. It lives outside the block's rendering, so the
// theme's styles never reach it. Alt+F10 moves to it, arrows move in it, Escape goes back to the text.

const MARKS = FORMAT_MARKS.filter((mark) => mark.name in richSchema.marks);

function useAbove(anchor: HTMLElement) {
  const [box, setBox] = useState(() => anchor.getBoundingClientRect());
  useEffect(() => {
    const place = () => setBox(anchor.getBoundingClientRect());
    const observer = new ResizeObserver(place);
    observer.observe(anchor);
    window.addEventListener("scroll", place, true);
    window.addEventListener("resize", place);
    return () => {
      observer.disconnect();
      window.removeEventListener("scroll", place, true);
      window.removeEventListener("resize", place);
    };
  }, [anchor]);
  // Below the text when there is no room above it.
  return box.top > 56
    ? { left: Math.max(8, box.left), bottom: window.innerHeight - box.top + 6 }
    : { left: Math.max(8, box.left), top: box.bottom + 6 };
}

function isActive(view: EditorView, name: string): boolean {
  const type = markType(name);
  const { from, to, empty, $from } = view.state.selection;
  if (empty) return !!type.isInSet(view.state.storedMarks ?? $from.marks());
  return view.state.doc.rangeHasMark(from, to, type);
}

function arrows(event: KeyboardEvent<HTMLElement>, view: EditorView) {
  if (event.key === "Escape") {
    event.preventDefault();
    view.focus();
    return;
  }
  const step = event.key === "ArrowRight" ? 1 : event.key === "ArrowLeft" ? -1 : 0;
  if (!step) return;
  event.preventDefault();
  const buttons = [...event.currentTarget.querySelectorAll("button")];
  const index = buttons.indexOf(document.activeElement as HTMLButtonElement);
  buttons[(index + step + buttons.length) % buttons.length]?.focus();
}

const buttonClass =
  "rounded-sm px-2 py-1 text-sm hover:bg-accent aria-pressed:bg-accent aria-pressed:font-semibold";

export function RichToolbar(props: {
  view: EditorView;
  anchor: HTMLElement;
  openLink: () => void;
  // The link form, open under the toolbar.
  children?: ReactNode;
}) {
  const { view } = props;
  const position = useAbove(props.anchor);
  return (
    <div className="fixed z-50 flex flex-col items-start gap-1" style={position}>
      <div
        role="toolbar"
        aria-label={t("editor.format.label")}
        className="flex gap-0.5 rounded-sm border border-border bg-popover p-1 text-popover-foreground shadow-sm"
        onMouseDown={(event) => event.preventDefault()}
        onKeyDown={(event) => arrows(event, view)}
      >
        {MARKS.map((mark, index) => (
          <button
            key={mark.name}
            type="button"
            tabIndex={index === 0 ? 0 : -1}
            className={buttonClass}
            aria-pressed={isActive(view, mark.name)}
            aria-keyshortcuts={mark.shortcut.replace("Mod", "Control")}
            onClick={() => toggleMark(markType(mark.name))(view.state, view.dispatch)}
          >
            {t(mark.label)}
          </button>
        ))}
        <button type="button" tabIndex={-1} className={buttonClass} onClick={props.openLink}>
          {t("editor.link.label")}
        </button>
      </div>
      {props.children}
    </div>
  );
}
