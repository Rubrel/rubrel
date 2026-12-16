import type { Editor } from "@tiptap/core";
import type { ComponentType } from "react";
import type { MessageKey } from "../i18n";
import type { BlockActions } from "./block-actions";
import type { BlockMenuRequest } from "./BlockMenu";
import { loadInserter } from "./inserter-module";
import type { StylesRuntime } from "./canvas-styles";
import type { PreviewMint } from "./preview-session";
import type { BlockRegistry } from "./registry";
import type { ThemeCanvas } from "./types";

export type PanelProps = {
  editor: Editor;
  registry: BlockRegistry;
  // The theme's components, once loaded (pattern previews).
  theme: () => ThemeCanvas | null;
  // Mints a preview link, when the host can (device preview).
  preview?: PreviewMint;
  // The theme's styles and the breakpoint the canvas and the inspector are on (device preview).
  styles: StylesRuntime | null;
  breakpoint: string;
  onBreakpoint: (name: string) => void;
  actions: BlockActions;
  // Closes the panel and returns focus to the text.
  close: () => void;
  // Opens the block menu at a point for the editor's current selection (list view rows).
  openBlockMenu: (request: BlockMenuRequest) => void;
};

// A panel of the editor's left side (block inserter, list view…), opened from the top bar. Each
// panel is its own lazy chunk: the editor does not pay for a panel until it is opened.
export type PanelDefinition = {
  id: string;
  label: MessageKey;
  // Name of the close button in the panel's header.
  closeLabel: MessageKey;
  // Tiptap key notation, toggles the panel from the text.
  shortcut?: string;
  // More chords, as for block actions (block-actions.ts): Gutenberg's where ours differ.
  aliases?: readonly string[];
  load: () => Promise<{ default: ComponentType<PanelProps> }>;
};

// One line per panel. Nothing else needs to change to add one.
export const PANELS: readonly PanelDefinition[] = [
  // Block inserter (lot C). Mod-Shift-Enter: free in Gutenberg, the browsers and Tiptap.
  {
    id: "inserter",
    label: "editor.inserter.label",
    closeLabel: "editor.inserter.close",
    shortcut: "Mod-Shift-Enter",
    load: loadInserter,
  },
  // Shift+Alt+O on every platform, and Gutenberg's access chord too (Ctrl+Alt+O on macOS; the same
  // chord elsewhere). The key's letter is matched, so macOS typing "Ø" does not get in the way.
  {
    id: "overview",
    label: "editor.overview.panel",
    closeLabel: "editor.overview.close",
    shortcut: "Shift-Alt-o",
    aliases: ["Access-o"],
    load: () => import("./DocumentOverview"),
  },
  // Device preview (ADR 0041).
  {
    id: "preview",
    label: "editor.preview.label",
    closeLabel: "editor.preview.close",
    load: () => import("./PreviewPanel"),
  },
];
