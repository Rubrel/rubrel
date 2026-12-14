import { lazyModule } from "./lazy-module";
import type { PanelProps } from "./styles/panels";
import type { ComponentType } from "react";

// Each style panel is a chunk of its own, loaded with the Styles tab and prefetched when idle, so a
// theme's blocks only pay for the panels they show. A panel joins this table with its milestone.
type PanelModule = { Panel: ComponentType<PanelProps> };

export const STYLE_PANEL_MODULES: Record<string, ReturnType<typeof lazyModule<PanelModule>>> = {
  styles: lazyModule(() =>
    import("./styles/VariantsPanel").then((module) => ({ Panel: module.VariantsPanel })),
  ),
  custom: lazyModule(() => import("./styles/CustomPanel").then((module) => ({ Panel: module.CustomPanel }))),
  border: lazyModule(() => import("./styles/BorderPanel").then((module) => ({ Panel: module.BorderPanel }))),
  shadow: lazyModule(() => import("./styles/ShadowPanel").then((module) => ({ Panel: module.ShadowPanel }))),
  colour: lazyModule(() => import("./styles/ColourPanel").then((module) => ({ Panel: module.ColourPanel }))),
  typography: lazyModule(() =>
    import("./styles/TypographyPanel").then((module) => ({ Panel: module.TypographyPanel })),
  ),
  dimensions: lazyModule(() =>
    import("./styles/DimensionsPanel").then((module) => ({ Panel: module.DimensionsPanel })),
  ),
};
