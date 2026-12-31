import { createBlockRegistry, type BlockEditorProps, type BlockRegistry } from "../editor";

// The blocks and styles of the site's theme, so that an entry looks in the editor as on the public page.
// Themes do not serve their admin code yet: the demo theme is the one compiled into the admin, and any
// other theme gets the core blocks, so that an entry holding one of its blocks is not opened.

export type SiteTheme = {
  registry: BlockRegistry;
  loadStyles?: BlockEditorProps["loadStyles"];
  loadTheme?: BlockEditorProps["loadTheme"];
  media?: BlockEditorProps["media"];
};

const load = async (name: string): Promise<SiteTheme> => {
  const registry = createBlockRegistry();
  // The image, file, gallery, video, audio and embed blocks and the library behind them: the admin's, not the demo's.
  const [{ addMedia }, players] = await Promise.all([
    import("./media/media-blocks"),
    import("./media/player-blocks"),
  ]);
  const media = addMedia(registry, players.default);
  if (name !== "demo") return { registry, media };
  const { demoEditorTheme } = await import("../demo-theme/setup");
  return { registry, media, ...demoEditorTheme(registry) };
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
