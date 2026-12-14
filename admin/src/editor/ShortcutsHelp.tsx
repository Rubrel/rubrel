import { lazy, Suspense } from "react";
import type { BlockActions } from "./block-actions";

// Lot A: the dialog is its own lazy chunk, loaded the first time it opens.
const ShortcutsDialog = lazy(() => import("./ShortcutsDialog"));

export function ShortcutsHelp(props: { open: boolean; actions: BlockActions; onClose: () => void }) {
  if (!props.open) return null;
  return (
    <Suspense fallback={null}>
      <ShortcutsDialog actions={props.actions} onClose={props.onClose} />
    </Suspense>
  );
}
