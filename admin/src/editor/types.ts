import type { ComponentType, ReactNode } from "react";
import type { BlockProps } from "../theme";
import type { PreviewMint } from "./preview-session";
import type { BlockRegistry } from "./registry";

// Our document type, kept independent from Tiptap's so callers never import @tiptap/*.
export type BlockDocument = {
  type: string;
  attrs?: Record<string, unknown>;
  content?: BlockDocument[];
  marks?: { type: string; attrs?: Record<string, unknown> }[];
  text?: string;
};

// What a theme gives the editor to show its blocks in the canvas (ADR 0041): the React component of
// each block, the same one the site renders with, and the theme's stylesheet for components. The editor
// scopes the stylesheet under the canvas, in a cascade layer, so it never reaches the admin.
export type ThemeCanvas = {
  components: Record<string, ComponentType<BlockProps>>;
  css?: string;
};

// A file of the host's media library, as the editor shows it (ADR 0049).
// `preview` is a picture of it, `url` where a file that is not an image is read.
export type MediaFile = { id: string; name: string; alt?: string; preview?: string; url?: string };

// "file" is any file but an image; "captions" is a WebVTT file.
export type MediaKind = "image" | "file" | "video" | "audio" | "captions";

// A video of another site: whether the site lets visitors play it, and its title when known.
export type EmbedInfo = { provider: string; enabled: boolean; title?: string };

// What a host with a media library gives the editor, which knows no API: without it, image and file
// blocks keep what they hold and offer no file.
export type MediaHost = {
  // Opens the library; null when the person closes it without choosing.
  pick(kind: MediaKind): Promise<MediaFile | null>;
  get(id: string): Promise<MediaFile>;
  upload(file: File): Promise<MediaFile>;
  // What the page would show of a video at this address; null when it can only be a link (ADR 0102).
  embed?(url: string): Promise<EmbedInfo | null>;
};

export type BlockEditorProps = {
  // The host's media library, for the blocks that hold files.
  media?: MediaHost;
  value: BlockDocument;
  onChange: (value: BlockDocument) => void;
  // The text may be read and not changed, such as a field the actor's role may not write.
  readOnly?: boolean;
  // Accessible name of the editing area.
  label: string;
  // Blocks available in this editor, core layout blocks and theme blocks included.
  registry: BlockRegistry;
  // The entry's title, shown in the middle of the top bar.
  title?: string;
  // What the host shows at the head of the page, above the content (an entry's title and fields).
  header?: ReactNode;
  // What belongs to the document and not to a block (an entry's fields, its search and sharing): a tab of
  // the sidebar beside the block's. `issues` counts the fields that need attention.
  entry?: { panel: ReactNode; issues?: number };
  // The host's controls at the end of the top bar (save state, publish actions).
  actions?: ReactNode;
  // Called when `value` holds content this editor cannot show (an unknown block): it would be lost on
  // the next save, so the host must not offer to edit it.
  onContentError?: () => void;
  // Where "back" goes (the list of entries) and its accessible name; no back button without it.
  back?: { href: string; label: string };
  // The theme's styles.json (ADR 0043), loaded on demand: the editor fetches it with its style code
  // once it is idle, so a theme without block styles costs nothing.
  loadStyles?: () => Promise<unknown>;
  // The theme's block components and stylesheet, loaded on demand with the editor's canvas code. A block
  // without a component keeps its summary in the canvas.
  loadTheme?: () => Promise<ThemeCanvas>;
  // Whether the actor holds `styles.manage` (ADR 0042): custom style values and additional CSS classes
  // are added or changed only then. Defaults to false; resetting them is always possible.
  canManageStyles?: boolean;
  // Whether the actor holds `templates.manage` (ADR 0080): only then may blocks that a template locks be
  // changed, and blocks be locked or unlocked. Defaults to false.
  canLock?: boolean;
  // Saves the draft and mints a device preview link (ADR 0041). Without it, as before an entry has a
  // site to render it, the preview panel says so.
  preview?: PreviewMint;
};
