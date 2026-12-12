import type { Editor } from "@tiptap/core";
import { useEffect, useState, type RefObject } from "react";
import { STYLES_REFRESH, type StyleSource, type StylesRuntime } from "./canvas-styles";
import { styleClipboard } from "./style-actions";
import { STYLE_CORE } from "./style-core-module";

// The theme's styles for the canvas (ADR 0042): the style file and the code that reads it load once
// the editor is up; the canvas then gets the theme's stylesheet and the blocks their classes. The
// breakpoint the inspector's switcher is on decides which values the blocks show, and how wide the
// page is. Returns the loaded styles, for the inspector.
export function useThemeStyles(
  editor: Editor | null,
  loadStyles: (() => Promise<unknown>) | undefined,
  source: StyleSource,
  breakpoint: string,
  page: RefObject<HTMLElement | null>,
  canManage?: boolean,
): StylesRuntime | null {
  const [styles, setStyles] = useState<StylesRuntime | null>(null);

  // The paste of styles follows the permission (style-actions.ts).
  useEffect(() => {
    styleClipboard.canManage = canManage === true;
  }, [canManage]);

  useEffect(() => {
    if (!editor || !loadStyles) return;
    let remove: (() => void) | undefined;
    let current = true;
    Promise.all([STYLE_CORE.load(), loadStyles()])
      .then(([core, file]) => {
        if (!current || editor.isDestroyed) return;
        const config = core.parseStylesConfig(file);
        // The editor's copy has no media queries: they would answer to the admin window's width.
        const removeTheme = core.installSheet(core.generateCss(config, false));
        const custom = core.createCustomSheet();
        source.rules.clear();
        source.update({ addRule: custom.add });
        remove = () => {
          removeTheme();
          custom.remove();
        };
        const runtime = { config, resolve: core.resolveClasses, canManage: canManage === true };
        source.update({ runtime });
        setStyles(runtime);
        editor.view.dispatch(editor.state.tr.setMeta(STYLES_REFRESH, true));
      })
      .catch(() => undefined);
    return () => {
      current = false;
      remove?.();
      source.update({ runtime: null, addRule: null });
    };
  }, [editor, loadStyles, source, canManage]);

  useEffect(() => {
    source.update({ breakpoint });
    if (editor && !editor.isDestroyed) editor.view.dispatch(editor.state.tr.setMeta(STYLES_REFRESH, true));
  }, [editor, breakpoint, source]);

  // The page takes the width of the breakpoint (at most the room there is).
  const width = styles?.config.breakpoints.find((bp) => bp.name === breakpoint)?.minWidth;
  useEffect(() => {
    page.current?.style.setProperty("--rubrel-page-width", width ?? "42rem");
  }, [page, width]);

  return styles;
}
