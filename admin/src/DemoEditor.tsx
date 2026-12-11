import { useState } from "react";
import { registerDemoTheme } from "./demo-theme";
import { largeDocument } from "./demo-theme/large-document";
import { createBlockRegistry, LazyBlockEditor, type BlockDocument } from "./editor";
import { t } from "./i18n";

// The block registry, the theme's blocks and patterns load with the editor, not with the admin
// entry: a screen without an editor does not pay for them.
const registry = createBlockRegistry();
registerDemoTheme(registry);

const initialDocument: BlockDocument = {
  type: "doc",
  content: [{ type: "paragraph" }],
};

// `?demo=large` loads a 200-block page, used by the editor latency gate.
const startDocument = () =>
  typeof window !== "undefined" && new URLSearchParams(window.location.search).get("demo") === "large"
    ? largeDocument()
    : initialDocument;

export default function DemoEditor() {
  const [document, setDocument] = useState(startDocument);
  return (
    <LazyBlockEditor value={document} onChange={setDocument} label={t("editor.label")} registry={registry} />
  );
}
