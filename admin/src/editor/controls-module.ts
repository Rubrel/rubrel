import { lazyModule } from "./lazy-module";

// The editor's controls that only show after a selection: the text controls of the block toolbar,
// its menus, the link popover and preview. One lazy chunk, preloaded when the editor is idle
// (BlockEditor), keeps them out of the editor chunk.
export const CONTROLS = lazyModule(() => import("./controls"));

// The field of a rich prop (ADR 0040), for the inspector of a block the canvas cannot render.
export const RICH_FIELD = lazyModule(() => import("./rich-field"));
