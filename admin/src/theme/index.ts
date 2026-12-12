// The theme kit (rendering plan, milestone 1): what a theme imports to write block components that
// render on the server, on the public site and in the editor canvas. No editor code reaches the
// public bundle through here (eslint.config.js restricts this folder's imports).
export {
  BlockContext,
  EditingContext,
  useBlock,
  useEditing,
  type BlockProps,
  type Editing,
  type RegionProps,
} from "./block-context";
export { BlockScope, EditableText, type EditableTextProps, type EditableTag } from "./editable";
