import { lazyModule } from "./lazy-module";

// The top bar is a chunk of its own, Lucide icons included, so the editor chunk keeps its budget.
// BlockEditor fetches it as soon as its own chunk runs and waits for it.
export const TOP_BAR = lazyModule(() => import("./TopBar"));
