import { createBlockRegistry, type BlockEditorProps, type BlockRegistry } from "../editor";

// The blocks and styles of the site's theme, so that an entry looks in the editor as on the public page.
// Themes do not serve their admin code yet: the demo theme is the one compiled into the admin, and any
// other theme gets the core blocks, so that an entry holding one of its blocks is not opened.

export type SiteTheme = {
  registry: BlockRegistry;
  loadStyles?: BlockEditorProps["loadStyles"];
  loadTheme?: BlockEditorProps["loadTheme"];
};

const load = async (name: string): Promise<SiteTheme> => {
  const registry = createBlockRegistry();
  if (name !== "demo") return { registry };
  const { demoEditorTheme } = await import("../demo-theme/setup");
  return { registry, ...demoEditorTheme(registry) };
};

const themes = new Map<string, Promise<SiteTheme>>();

// One registry per theme: the editor keeps the one it was opened with.
export function siteTheme(name = ""): Promise<SiteTheme> {
  let theme = themes.get(name);
  if (!theme) {
    theme = load(name);
    themes.set(name, theme);
    theme.catch(() => themes.delete(name));
  }
  return theme;
}
