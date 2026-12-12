import { lazyModule } from "./lazy-module";

// The style panels of the inspector's Styles tab (ADR 0042), a chunk loaded the first time the tab
// opens and prefetched when the browser is idle after the inspector opens.
export const STYLES = lazyModule(() => import("./styles/StylesPanel"));
