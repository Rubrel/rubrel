import type { Editor } from "@tiptap/core";
import { useEffect, useState } from "react";
import { STATUS_EVENT } from "./block-clipboard";

const STATUS_TIME = 3000;

// A short message about what just happened ("Copied 2 blocks"), shown for a few seconds at the
// foot of the editor and read politely by screen readers (role status).
export function StatusLine({ editor }: { editor: Editor | null }) {
  const [message, setMessage] = useState("");
  useEffect(() => {
    if (!editor) return;
    let timer = 0;
    const show = (event: Event) => {
      setMessage((event as CustomEvent<string>).detail);
      clearTimeout(timer);
      timer = window.setTimeout(() => setMessage(""), STATUS_TIME);
    };
    const dom = editor.view.dom;
    dom.addEventListener(STATUS_EVENT, show);
    return () => {
      clearTimeout(timer);
      dom.removeEventListener(STATUS_EVENT, show);
    };
  }, [editor]);
  return (
    <div role="status" className="rubrel-status text-sm">
      {message}
    </div>
  );
}
