import { lazyModule } from "./lazy-module";

// Markdown (the marked parser and Tiptap's serializer, about 22 kB brotli) in a chunk of its own,
// preloaded when the editor is idle: copying blocks and pasting Markdown use it once it is there.
export const MARKDOWN = lazyModule(() => import("./markdown"));
