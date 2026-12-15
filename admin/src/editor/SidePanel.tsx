import { lazy, Suspense, type ReactNode } from "react";
import { t } from "../i18n";
import { PANELS, type PanelDefinition, type PanelProps } from "./panels";

// One lazy component per panel, made once: its chunk loads when the panel first opens.
const RENDERERS = new Map<string, (props: PanelProps) => ReactNode>(
  PANELS.map((panel) => {
    const Panel = lazy(panel.load);
    return [panel.id, (props: PanelProps) => <Panel {...props} />];
  }),
);

// The left side of the editor: the open panel, loaded on first opening.
export function SidePanel(props: { id: string; panel: PanelDefinition; header: ReactNode } & PanelProps) {
  const { id, panel, header, ...panelProps } = props;
  return (
    <section id={id} aria-label={t(panel.label)} data-region="" tabIndex={-1} className="rubrel-side-panel">
      {header}
      <Suspense fallback={<p className="rubrel-panel-body text-muted-foreground">{t("editor.loading")}</p>}>
        {RENDERERS.get(panel.id)?.(panelProps)}
      </Suspense>
    </section>
  );
}
