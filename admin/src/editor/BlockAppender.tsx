import type { Editor } from "@tiptap/core";
import { lazy, Suspense, useCallback, useEffect, useState } from "react";
import { APPENDER_EVENT } from "./block-appender";
import type { BlockRegistry } from "./registry";

// Same chunk as the inserter panel (panels.ts): loaded when a "+" is first used.
const QuickInserter = lazy(() => import("./Inserter").then((module) => ({ default: module.QuickInserter })));

// The quick inserter of every "+": the one under the current block (BlockToolbar.tsx) and those of
// empty containers (block-appender.ts). Blocks go after the current block, in its container.
export function Appender(props: { editor: Editor; registry: BlockRegistry; onBrowseAll: () => void }) {
  const { editor } = props;
  const [rect, setRect] = useState<DOMRect | null>(null);

  useEffect(() => {
    const dom = editor.view.dom;
    const open = (event: Event) => setRect((event as CustomEvent<DOMRect>).detail);
    dom.addEventListener(APPENDER_EVENT, open);
    return () => dom.removeEventListener(APPENDER_EVENT, open);
  }, [editor]);

  const close = useCallback(
    (inserted: boolean) => {
      setRect(null);
      if (!inserted) editor.commands.focus();
    },
    [editor],
  );

  if (!rect) return null;
  return (
    <Suspense fallback={null}>
      <QuickInserter
        editor={editor}
        registry={props.registry}
        at="current"
        rect={rect}
        close={close}
        onBrowseAll={() => {
          setRect(null);
          props.onBrowseAll();
        }}
      />
    </Suspense>
  );
}
