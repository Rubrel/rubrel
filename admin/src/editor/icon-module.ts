import { lazyModule } from "./lazy-module";

// The icons of the editor's panels (icon-set.ts): one lazy chunk, preloaded when the editor is idle.
export const ICONS = lazyModule(() => import("./icon-set"));
