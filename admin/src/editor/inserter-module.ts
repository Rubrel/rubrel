import { lazyModule } from "./lazy-module";

// The inserter's Patterns tab (PatternsTab.tsx), a chunk of its own.
export const PATTERNS = lazyModule(() => import("./PatternsTab"));

// The inserter panel's chunk and its Patterns tab's, together, so that Tab from the tab reaches the
// search at once. A tab that failed to load is asked for again when it opens.
export const loadInserter = () =>
  Promise.all([import("./Inserter"), PATTERNS.load().catch(() => undefined)]).then(([panel]) => panel);
