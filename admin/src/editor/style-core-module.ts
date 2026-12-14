import { lazyModule } from "./lazy-module";

// The theme's style code (the file's reader, the resolver, the stylesheet writer): a lazy chunk the
// editor fetches once it is idle, only when the theme has a styles.json (ADR 0043).
export const STYLE_CORE = lazyModule(() => import("./styles/style-core"));
