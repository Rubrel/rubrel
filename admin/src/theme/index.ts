// The theme kit (rendering plan, milestone 1): what a theme imports to write block components that
// render on the server, on the public site and in the editor canvas. No editor code reaches the
// public bundle through here (eslint.config.js restricts this folder's imports). What only the server
// renderer needs (the block tree, templates, the protocol) is in ./server.
export {
  BlockContext,
  EditingContext,
  useBlock,
  useEditing,
  type BlockProps,
  type Editing,
  type RegionProps,
} from "./block-context";
export { EditableText, type EditableTextProps, type EditableTag } from "./editable";
// BlockScope is for renderers, not themes: import it from ./block-scope, which brings the static drawing.
