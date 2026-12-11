import { lazy, Suspense } from "react";
import { t } from "./i18n";

const DemoEditor = lazy(() => import("./DemoEditor"));

// Harness demo page: gives the accessibility gate (axe) and the editor end-to-end tests a themed
// screen until the real screens land in step 2.
export function App() {
  return (
    <main className="mx-auto max-w-5xl p-8">
      <h1 className="font-display text-title-1">{t("app.title")}</h1>
      <p className="mt-4 text-muted-foreground">{t("app.harnessNotice")}</p>
      <div className="mt-6">
        <Suspense fallback={<p className="text-muted-foreground">{t("editor.loading")}</p>}>
          <DemoEditor />
        </Suspense>
      </div>
    </main>
  );
}
