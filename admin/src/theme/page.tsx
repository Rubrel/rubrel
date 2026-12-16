import { renderToStaticMarkup } from "react-dom/server";
import { createKit, KitContext, type Kit } from "./kit";
import type { Head, ThemeServer, View } from "./types";

// Renders one page: the template's body inside the kit, and its head. Failures say what failed, so
// Go can map them (ADR 0038): a missing template, a block, or the page as a whole.

export class RenderFailure extends Error {
  constructor(
    readonly kind: "template" | "block" | "render",
    message: string,
    readonly block?: { id: string; type: string },
  ) {
    super(message);
  }

  toJSON() {
    return {
      kind: this.kind,
      message: this.message.slice(0, 2000),
      blockId: this.block?.id,
      blockType: this.block?.type,
    };
  }
}

const kits = new WeakMap<ThemeServer, Kit>();

function kitOf(theme: ThemeServer): Kit {
  let kit = kits.get(theme);
  if (!kit) {
    kit = createKit(theme.blocks, theme.components);
    kits.set(theme, kit);
  }
  return kit;
}

export type RenderedPage = { status: number; head: Head; body: string };

export function renderPage(theme: ThemeServer, view: View): RenderedPage {
  const template = theme.templates[view?.template];
  if (!template) throw new RenderFailure("template", `the theme has no template "${view?.template}"`);
  // The last theme block entered is the one that failed: rendering is depth-first and synchronous.
  let current: { id: string; type: string } | undefined;
  const kit = { ...kitOf(theme), enter: (id: string, type: string) => (current = { id, type }) };
  const { Body } = template;
  let body: string;
  try {
    body = renderToStaticMarkup(
      <KitContext.Provider value={kit}>
        <Body view={view} />
      </KitContext.Provider>,
    );
  } catch (error) {
    if (current) throw new RenderFailure("block", String(error), current);
    throw error;
  }
  const title = view.entry?.fields.title;
  const head = template.head?.(view) ?? { title: typeof title === "string" ? title : "" };
  return { status: 0, head, body };
}
