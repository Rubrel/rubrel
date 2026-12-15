import { lazyModule } from "./lazy-module";

// The inserter's Patterns tab (PatternsTab.tsx), a chunk of its own.
export const PATTERNS = lazyModule(() => import("./PatternsTab"));

// The most used blocks and dragging from the inserter (most-used.ts).
export const EXTRAS = lazyModule(() => import("./most-used"));

// The inserter panel's chunk and its Patterns tab's, together, so that Tab from the tab reaches the
// search at once. A tab that failed to load is asked for again when it opens.
export const loadInserter = () =>
  Promise.all([
    import("./Inserter"),
    PATTERNS.load().catch(() => undefined),
    EXTRAS.load().catch(() => undefined),
  ]).then(([panel]) => panel);
