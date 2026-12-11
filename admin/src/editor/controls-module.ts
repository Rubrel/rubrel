import { lazyModule } from "./lazy-module";

// The editor's controls that only show after a selection: the inspector form, the text controls of
// the block toolbar, the link popover and preview. One lazy chunk, preloaded when the editor is idle
// (BlockEditor), keeps them out of the editor chunk.
export const CONTROLS = lazyModule(() => import("./controls"));
