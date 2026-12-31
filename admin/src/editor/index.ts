// Public interface of the editor package. Nothing outside src/editor imports @tiptap/* (lint rule),
// so the editor library can change without touching the rest of the admin (ADR 0037).
export { LazyBlockEditor } from "./lazy";
export type { BlockDocument, BlockEditorProps, ThemeCanvas } from "./types";
export { createBlockRegistry, createEmptyBlockRegistry, type BlockRegistry } from "./registry";
export type { BlockSchema, PropertySchema } from "./schema";
export type { Pattern } from "./patterns";
export { DRAFT_EVENT } from "./preview-session";
export type { PreviewLink, PreviewMint } from "./preview-session";
export { safeUrl } from "./safe-url";
export { OPEN_ENTRY_EVENT } from "./editor-chords";
