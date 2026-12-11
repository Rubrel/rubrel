import { lazy, Suspense } from "react";
import { t } from "../i18n";
import type { BlockEditorProps } from "./types";

const BlockEditor = lazy(() => import("./BlockEditor"));

export function LazyBlockEditor(props: BlockEditorProps) {
  return (
    <Suspense fallback={<p className="text-muted-foreground">{t("editor.loading")}</p>}>
      <BlockEditor {...props} />
    </Suspense>
  );
}
