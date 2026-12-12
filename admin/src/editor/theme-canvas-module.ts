import { lazyModule } from "./lazy-module";

// The canvas code for theme blocks (theme-canvas.tsx), fetched with the editor.
export const THEME_CANVAS = lazyModule(() => import("./theme-canvas"));
