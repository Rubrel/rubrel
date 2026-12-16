import { Hero } from "./Hero";

// The React components of the theme's blocks, by block name: what the server renderer, the public site
// and the editor canvas render them with. Kept apart from the registration so the editor loads them
// only when it shows the blocks.
export const demoComponents = { hero: Hero };
