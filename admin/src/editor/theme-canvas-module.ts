import { lazyModule } from "./lazy-module";

// The canvas code for theme blocks (theme-canvas.tsx), fetched with the editor.
export const THEME_CANVAS = lazyModule(() => import("./theme-canvas"));

// The editable regions of inline props (theme-region.tsx), fetched with the canvas code.
export const THEME_REGION = lazyModule(() => import("./theme-region"));

// The regions of rich props (rich-region.tsx), with their ProseMirror view: fetched with the canvas code
// only when a block has one.
export const THEME_RICH = lazyModule(() => import("./rich-region"));

// The theme stylesheet scoper (theme-css.ts), fetched with the canvas code.
export const THEME_CSS = lazyModule(() => import("./theme-css"));
