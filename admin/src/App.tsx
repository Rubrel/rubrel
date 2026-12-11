import { useState } from "react";
import { registerDemoTheme } from "./demo-theme";
import { largeDocument } from "./demo-theme/large-document";
import { createBlockRegistry, LazyBlockEditor, type BlockDocument } from "./editor";
import { t } from "./i18n";

const registry = createBlockRegistry();
registerDemoTheme(registry);

const initialDocument: BlockDocument = {
  type: "doc",
  content: [{ type: "paragraph" }],
};

// Harness demo page: gives the accessibility gate (axe) and the editor end-to-end tests a themed
// screen until the real screens land in step 2.
// `?demo=large` loads a 200-block page, used by the editor latency gate.
const startDocument = () =>
  typeof window !== "undefined" && new URLSearchParams(window.location.search).get("demo") === "large"
    ? largeDocument()
    : initialDocument;

export function App() {
  const [document, setDocument] = useState(startDocument);
  return (
    <main className="mx-auto max-w-5xl p-8">
      <h1 className="font-display text-title-1">{t("app.title")}</h1>
      <p className="mt-4 text-muted-foreground">{t("app.harnessNotice")}</p>
      <div className="mt-6">
        <LazyBlockEditor
          value={document}
          onChange={setDocument}
          label={t("editor.label")}
          registry={registry}
        />
      </div>
    </main>
  );
}
