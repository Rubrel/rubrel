import { lazy, Suspense } from "react";
import { t } from "./i18n";
import { loadLanguage } from "./i18n/language";

const DemoEditor = lazy(() => import("./DemoEditor"));
// The language first: the admin's modules write some of their words as they load.
const AdminApp = lazy(() => loadLanguage().then(() => import("./admin/AdminApp")));

// Harness demo page: gives the accessibility gate (axe) and the editor end-to-end tests a themed
// screen until the real screens land in step 2. The editor takes the whole screen, as Gutenberg's.
export function App() {
  // The Go server serves the admin at /admin/ (ADR 0046); anywhere else is the demo, with no server.
  if (globalThis.location?.pathname.startsWith("/admin")) {
    return (
      <Suspense fallback={null}>
        <AdminApp />
      </Suspense>
    );
  }
  return (
    <main className="flex h-dvh flex-col">
      <h1 className="sr-only">{t("app.title")}</h1>
      <p className="sr-only">{t("app.harnessNotice")}</p>
      <div className="min-h-0 flex-1">
        <Suspense fallback={<p className="p-4 text-muted-foreground">{t("editor.loading")}</p>}>
          <DemoEditor />
        </Suspense>
      </div>
    </main>
  );
}
