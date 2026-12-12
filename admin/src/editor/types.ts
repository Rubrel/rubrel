import type { BlockRegistry } from "./registry";

// Our document type, kept independent from Tiptap's so callers never import @tiptap/*.
export type BlockDocument = {
  type: string;
  attrs?: Record<string, unknown>;
  content?: BlockDocument[];
  marks?: { type: string; attrs?: Record<string, unknown> }[];
  text?: string;
};

export type BlockEditorProps = {
  value: BlockDocument;
  onChange: (value: BlockDocument) => void;
  // Accessible name of the editing area.
  label: string;
  // Blocks available in this editor, core layout blocks and theme blocks included.
  registry: BlockRegistry;
  // The entry's title, shown in the middle of the top bar.
  title?: string;
  // Where "back" goes (the list of entries) and its accessible name; no back button without it.
  back?: { href: string; label: string };
  // The theme's styles.json (ADR 0043), loaded on demand: the editor fetches it with its style code
  // once it is idle, so a theme without block styles costs nothing.
  loadStyles?: () => Promise<unknown>;
  // Whether the actor holds `styles.manage` (ADR 0042): custom style values and additional CSS classes
  // are added or changed only then. Defaults to false; resetting them is always possible.
  canManageStyles?: boolean;
};
