import { use, useState } from "react";
import { registerDemoTheme } from "./demo-theme";
import { createBlockRegistry, LazyBlockEditor, type BlockDocument, type PreviewMint } from "./editor";
import { t } from "./i18n";

// The block registry, the theme's blocks and patterns load with the editor, not with the admin
// entry: a screen without an editor does not pay for them.
const registry = createBlockRegistry();
registerDemoTheme(registry);

// The theme's style file loads on demand, in a chunk of its own, once the editor is idle.
const loadStyles = () => import("../../themes/demo/styles.json").then((module) => module.default);

// The theme's block components and stylesheet load with the editor's canvas code, in their own chunk.
const loadTheme = () => import("./demo-theme/canvas").then((module) => module.demoCanvas());

const initialDocument: BlockDocument = {
  type: "doc",
  content: [{ type: "paragraph" }],
};

// The demo opens on a tour of the editor written as content, as Gutenberg's demo post does.
// `?demo=large` loads a 200-block page (the editor latency gate), `?demo=empty` an empty page (most
// end-to-end tests).
const param = (name: string) =>
  typeof window === "undefined" ? null : new URLSearchParams(window.location.search).get(name);

// The tour and the 200-block page are chunks of their own, fetched only when shown (the page suspends
// until then).
const demo = param("demo");
const start =
  demo === "empty"
    ? null
    : demo === "large"
      ? import("./demo-theme/large-document").then((module) => module.largeDocument)
      : import("./demo-theme/welcome-document").then((module) => module.welcomeDocument);

// The demo has no server: `?preview=<url>` names an address answering a preview link, which the
// end-to-end tests play.
const preview = param("preview");
const mint: PreviewMint | undefined = preview
  ? () => fetch(preview, { method: "POST" }).then((response) => response.json())
  : undefined;

// The demo has no accounts, so its author holds every permission; `?styles=editor` shows the editor
// who does not hold styles.manage (the managing editor, the editor).
const canManage = () => param("styles") !== "editor";

export default function DemoEditor() {
  const loaded = start ? use(start) : null;
  const [document, setDocument] = useState(() => (loaded ? loaded() : initialDocument));
  return (
    <LazyBlockEditor
      value={document}
      onChange={setDocument}
      label={t("editor.label")}
      registry={registry}
      title={t("app.demoTitle")}
      loadStyles={loadStyles}
      loadTheme={loadTheme}
      canManageStyles={canManage()}
      preview={mint}
    />
  );
}
