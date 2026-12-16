import { Button } from "@/components/ui/button";
import { t } from "../../i18n";
import type { PanelProps } from "./panels";
import { STYLE_PANEL_MODULES } from "../style-panels-module";
import { BreakpointSwitcher } from "./style-controls";
import { applyRenames, BASE, fromStored, toStored, type StyleValues } from "./style";
import { styleFeatures, supportsOf, type Supports } from "./supports";
import { hasBlockStyles, isResponsive, type StylesConfig } from "./config";

// The Styles tab of the inspector (ADR 0042, docs/specs/Block-styles.md section 8), a lazy chunk of
// its own (styles-module.ts), loaded the first time the tab opens and prefetched when idle. Each
// panel reads the stored style and writes it back through `update`, one attribute at a time.
// The panels of the inspector's Styles tab, in the order of docs/specs/Block-styles.md section 8.
// A panel decides for itself whether the block has anything for it (it renders nothing when none of
// its controls is supported), so this list holds names only, and the inspector chunk does not carry
// the feature lists.
const STYLE_PANELS: readonly string[] = [
  "styles",
  "colour",
  "typography",
  "dimensions",
  "border",
  "shadow",
  "custom",
];

export type StylesPanelProps = {
  // The block schema, or a text block's declaration of what it takes.
  schema: { "x-rubrel": { supports?: unknown } };
  // The block type, for its theme defaults.
  block: string;
  config: StylesConfig;
  attrs: Record<string, unknown>;
  // The breakpoint edited ("base" is All sizes) and how the switcher changes it.
  breakpoint: string;
  onBreakpoint: (name: string) => void;
  // Writes attributes of the block in one step (one undo).
  update: (patch: Record<string, unknown>) => void;
  // Whether the actor holds `styles.manage` (custom values).
  canManage: boolean;
};

export function StylesPanel({
  schema,
  block,
  config,
  attrs,
  breakpoint,
  onBreakpoint,
  update,
  canManage,
}: StylesPanelProps) {
  const supports: Supports = supportsOf(schema);
  const values: StyleValues = applyRenames(fromStored(attrs.style), config.renamed);
  const features = new Set(styleFeatures(supports));
  // The switcher shows only when the block has a feature the theme lets vary per screen size.
  const responsive = config.breakpoints.length > 0 && [...features].some((f) => isResponsive(config, f));
  // A breakpoint the theme no longer has falls back to All sizes.
  const active = config.breakpoints.some((bp) => bp.name === breakpoint) ? breakpoint : BASE;
  // Values stored for a breakpoint the theme no longer has: ignored when rendering, shown here so
  // they can be removed (section 4, "When breakpoints or tokens change").
  const known = [BASE, ...config.breakpoints.map((bp) => bp.name)];
  const stale = Object.values(values).flatMap((perBreakpoint) =>
    Object.keys(perBreakpoint ?? {}).filter((name) => !known.includes(name)),
  );
  const removeStale = () =>
    update({
      style: toStored(
        Object.fromEntries(
          Object.entries(values).map(([feature, perBreakpoint]) => [
            feature,
            Object.fromEntries(Object.entries(perBreakpoint ?? {}).filter(([name]) => known.includes(name))),
          ]),
        ),
      ),
    });
  return (
    <div className="flex flex-col gap-4">
      {stale.length > 0 && (
        <p className="flex items-center justify-between gap-2 text-sm">
          <span>
            {t("editor.styles.stale")} ({stale.length})
          </span>
          <Button variant="outline" type="button" onClick={removeStale}>
            {t("editor.styles.removeStale")}
          </Button>
        </p>
      )}
      {responsive && (
        <BreakpointSwitcher
          value={active}
          onChange={onBreakpoint}
          options={[
            { name: BASE, label: t("editor.styles.allSizes"), description: t("editor.styles.allSizes") },
            ...config.breakpoints.map((bp) => ({
              name: bp.name,
              label: bp.title ?? bp.name,
              description: t("editor.styles.upFrom", { title: bp.title ?? bp.name, width: bp.minWidth }),
            })),
          ]}
        />
      )}
      {STYLE_PANELS.filter((id) => id !== "styles" || hasBlockStyles(config, block)).map((id) => (
        <PanelHost
          key={id}
          id={id}
          config={config}
          block={block}
          supports={supports}
          values={values}
          align={typeof attrs.align === "string" ? attrs.align : null}
          variant={typeof attrs.variant === "string" ? attrs.variant : null}
          breakpoint={responsive ? active : BASE}
          canManage={canManage}
          onChange={({ style, align, variant }) =>
            update({
              ...(style && { style: toStored(style) }),
              ...(align !== undefined && { align }),
              ...(variant !== undefined && { variant }),
            })
          }
        />
      ))}
    </div>
  );
}

// One panel, rendered once its chunk is there (a panel's chunk loads with the Styles tab).
function PanelHost({ id, ...props }: PanelProps & { id: string }) {
  const module = STYLE_PANEL_MODULES[id]?.use();
  return module ? <module.Panel {...props} /> : null;
}
