import type { Editor } from "@tiptap/core";
import { lazy, Suspense, useCallback, useEffect, useRef, useState } from "react";
import { t } from "../i18n";
import { APPENDER_EVENT } from "./block-appender";
import type { InsertAt } from "./insert-blocks";
import type { BlockRegistry } from "./registry";

// Same chunk as the inserter panel (panels.ts): loaded when a "+" is first used.
const QuickInserter = lazy(() => import("./Inserter").then((module) => ({ default: module.QuickInserter })));

type Request = { at: InsertAt; rect: DOMRect };

// The block appender: a "+" button under the document that adds a block at its end, and the quick
// inserter of every "+", this one and those of empty containers (block-appender.ts).
export function Appender(props: { editor: Editor; registry: BlockRegistry; onBrowseAll: () => void }) {
  const { editor } = props;
  const [request, setRequest] = useState<Request | null>(null);
  const button = useRef<HTMLButtonElement>(null);

  useEffect(() => {
    const dom = editor.view.dom;
    const open = (event: Event) =>
      setRequest({ at: "current", rect: (event as CustomEvent<DOMRect>).detail });
    dom.addEventListener(APPENDER_EVENT, open);
    return () => dom.removeEventListener(APPENDER_EVENT, open);
  }, [editor]);

  const at = request?.at;
  const close = useCallback(
    (inserted: boolean) => {
      setRequest(null);
      if (inserted) return;
      if (at === "end") button.current?.focus();
      else editor.commands.focus();
    },
    [at, editor],
  );

  return (
    <>
      <button
        ref={button}
        type="button"
        aria-label={t("editor.inserter.add")}
        aria-haspopup="dialog"
        aria-expanded={at === "end"}
        title={t("editor.inserter.add")}
        className="mt-2 flex size-8 items-center justify-center rounded-sm border border-input hover:bg-accent"
        onClick={(event) => setRequest({ at: "end", rect: event.currentTarget.getBoundingClientRect() })}
      >
        <span aria-hidden="true">+</span>
      </button>
      {request && (
        <Suspense fallback={null}>
          <QuickInserter
            editor={editor}
            registry={props.registry}
            at={request.at}
            rect={request.rect}
            close={close}
            onBrowseAll={() => {
              setRequest(null);
              // Blocks chosen in the panel then go where this "+" would have put them.
              if (request.at === "end") editor.commands.focus("end");
              props.onBrowseAll();
            }}
          />
        </Suspense>
      )}
    </>
  );
}
