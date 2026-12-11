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
export function SidePanel(props: { id: string; panel: PanelDefinition } & PanelProps) {
  const { id, panel, ...panelProps } = props;
  return (
    <section
      id={id}
      aria-label={t(panel.label)}
      className="self-start rounded-sm border border-border bg-card p-3 lg:sticky lg:top-0"
    >
      <Suspense fallback={<p className="text-muted-foreground">{t("editor.loading")}</p>}>
        {RENDERERS.get(panel.id)?.(panelProps)}
      </Suspense>
    </section>
  );
}
