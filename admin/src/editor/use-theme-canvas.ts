import { useEffect } from "react";
import type { BlockRegistry } from "./registry";
import { hasInlineProps, hasRichProps } from "./schema";
import { THEME_CANVAS, THEME_CSS, THEME_REGION, THEME_RICH } from "./theme-canvas-module";
import type { ThemeViews } from "./theme-views";
import type { ThemeCanvas } from "./types";

// Loads the canvas code and the theme's components with the editor, then shows the theme blocks as the
// theme renders them (the node views start with their summary). The theme's stylesheet comes with them,
// and the editable regions when a block has props typed in place.
export function useThemeCanvas(
  views: ThemeViews,
  registry: BlockRegistry,
  load: (() => Promise<ThemeCanvas>) | undefined,
) {
  useEffect(() => {
    if (!load) return;
    let current = true;
    let removeCss: (() => void) | undefined;
    const regions = registry.list().some(hasInlineProps);
    const rich = registry.list().some(hasRichProps);
    Promise.all([
      THEME_CANVAS.load(),
      load(),
      regions ? THEME_REGION.load() : null,
      THEME_CSS.load(),
      rich ? THEME_RICH.load() : null,
    ])
      .then(([canvas, theme, region, css, richRegion]) => {
        if (!current) return;
        if (theme.css) removeCss = css.installThemeCss(theme.css);
        views.ready(canvas, theme, region?.default ?? null, richRegion?.default);
      })
      // A theme that fails to load leaves the summaries: the editor works without its preview.
      .catch((error: unknown) => console.error("The theme's blocks could not be loaded:", error));
    return () => {
      current = false;
      removeCss?.();
    };
  }, [views, registry, load]);
}
