// The theme kit, server side (rendering plan, milestone 8): what a theme's server entry and templates
// import. Kept apart from ./index so the components a public page loads stay small.
export { Blocks } from "./blocks";
export { documents } from "./kit";
export { serve } from "./serve";
export type {
  BlockProps,
  Head,
  LanguageLink,
  ListItem,
  MenuItem,
  Template,
  ThemeServer,
  View,
} from "./types";
