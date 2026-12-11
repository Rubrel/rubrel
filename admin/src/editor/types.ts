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
};
