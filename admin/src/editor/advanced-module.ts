import { lazyModule } from "./lazy-module";

// The Advanced section of the Settings tab (HTML anchor and additional CSS classes, ADR 0042), a
// small chunk loaded with the first Settings tab that shows it.
export const ADVANCED = lazyModule(() => import("./AdvancedSection"));
