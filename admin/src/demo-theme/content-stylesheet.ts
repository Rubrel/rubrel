// The theme's fonts and its styles for pages and core blocks, as text: the files the site serves
// (theme.json, ADR 0047). The build follows the font paths, so the editor loads the same fonts.
import fonts from "../../../themes/demo/fonts.css?inline";
import content from "../../../themes/demo/content.css?inline";

export default fonts + content;
