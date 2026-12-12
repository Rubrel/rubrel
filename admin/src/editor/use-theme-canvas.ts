import { useEffect } from "react";
import { THEME_CANVAS } from "./theme-canvas-module";
import type { ThemeViews } from "./theme-views";
import type { ThemeCanvas } from "./types";

// Loads the canvas code and the theme's components with the editor, then shows the theme blocks as the
// theme renders them (the node views start with their summary). The theme's stylesheet comes with them.
export function useThemeCanvas(views: ThemeViews, load: (() => Promise<ThemeCanvas>) | undefined) {
  useEffect(() => {
    if (!load) return;
    let current = true;
    let removeCss: (() => void) | undefined;
    Promise.all([THEME_CANVAS.load(), load()])
      .then(([canvas, theme]) => {
        if (!current) return;
        if (theme.css) removeCss = canvas.installCss(theme.css);
        views.ready(canvas, theme);
      })
      // A theme that fails to load leaves the summaries: the editor works without its preview.
      .catch((error: unknown) => console.error("The theme's blocks could not be loaded:", error));
    return () => {
      current = false;
      removeCss?.();
    };
  }, [views, load]);
}
