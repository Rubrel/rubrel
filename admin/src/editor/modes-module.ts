import { lazyModule } from "./lazy-module";

// The modes and views of the options menu (ModeItems.tsx), a chunk of its own fetched with the top bar.
export const MODES = lazyModule(() => import("./ModeItems"));
