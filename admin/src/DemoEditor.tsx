import { useState } from "react";
import { registerDemoTheme } from "./demo-theme";
import { largeDocument } from "./demo-theme/large-document";
import { welcomeDocument } from "./demo-theme/welcome-document";
import { createBlockRegistry, LazyBlockEditor, type BlockDocument } from "./editor";
import { t } from "./i18n";

// The block registry, the theme's blocks and patterns load with the editor, not with the admin
// entry: a screen without an editor does not pay for them.
const registry = createBlockRegistry();
registerDemoTheme(registry);

// The theme's style file loads on demand, in a chunk of its own, once the editor is idle.
const loadStyles = () => import("../../themes/demo/styles.json").then((module) => module.default);

// The theme's block components and stylesheet load with the editor's canvas code, in their own chunk.
// `?theme=broken` loads a theme whose hero throws (the canvas fallback test).
const loadTheme = () =>
  import("./demo-theme/canvas").then((module) =>
    new URLSearchParams(window.location.search).get("theme") === "broken"
      ? module.brokenCanvas
      : module.demoCanvas,
  );

const initialDocument: BlockDocument = {
  type: "doc",
  content: [{ type: "paragraph" }],
};

// The demo opens on a tour of the editor written as content, as Gutenberg's demo post does.
// `?demo=large` loads a 200-block page (the editor latency gate), `?demo=empty` an empty page (most
// end-to-end tests).
const startDocument = (): BlockDocument => {
  const demo = typeof window === "undefined" ? null : new URLSearchParams(window.location.search).get("demo");
  if (demo === "large") return largeDocument();
  if (demo === "empty") return initialDocument;
  return welcomeDocument();
};

// The demo has no accounts, so its author holds every permission; `?styles=editor` shows the editor
// who does not hold styles.manage (the managing editor, the editor).
const canManage = () =>
  typeof window === "undefined" || new URLSearchParams(window.location.search).get("styles") !== "editor";

export default function DemoEditor() {
  const [document, setDocument] = useState(startDocument);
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
    />
  );
}
