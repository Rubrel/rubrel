import { Component, useMemo, type ReactNode } from "react";
import type { BlockRegistry } from "./registry";
import { renderDocument, type BlockComponent } from "./server";
import type { BlockDocument, ThemeCanvas } from "./types";

// What a pattern looks like, in the inserter (milestone 5 of docs/specs/Rendering.md, ADR 0041): its
// blocks rendered by the theme's own components, with the theme's stylesheet (scoped to
// .rubrel-canvas), scaled down. A picture only: inert, and hidden from assistive technology, which has
// the pattern's title. A chunk of its own, fetched when the patterns are first listed.

// A pattern whose preview cannot be drawn keeps its title alone.
class Boundary extends Component<{ children: ReactNode }, { failed: boolean }> {
  state = { failed: false };
  static getDerivedStateFromError = () => ({ failed: true });
  render() {
    return this.state.failed ? null : this.props.children;
  }
}

// Theme components inside the boundary that keeps the admin's text styles out of their rendering.
function framed(theme: ThemeCanvas): Record<string, BlockComponent> {
  return Object.fromEntries(
    Object.entries(theme.components).map(([name, Block]) => [
      name,
      (props) => (
        // What preview-classes.ts reads to give the component its block's style classes.
        <div className="rubrel-block-render" data-render={name} data-attrs={JSON.stringify(props.attrs)}>
          <Block {...props} />
        </div>
      ),
    ]),
  );
}

function Rendering(props: {
  content: readonly BlockDocument[];
  registry: BlockRegistry;
  theme: ThemeCanvas;
}) {
  const { content, registry, theme } = props;
  return useMemo(
    () => renderDocument({ type: "doc", content: [...content] }, registry, framed(theme)),
    [content, registry, theme],
  );
}

export default function PatternPreview(props: {
  content: readonly BlockDocument[];
  registry: BlockRegistry;
  theme: ThemeCanvas;
}) {
  return (
    <div className="rubrel-canvas rubrel-preview" aria-hidden="true" inert>
      <div className="rubrel-editor rubrel-content rubrel-preview-page" data-theme="light">
        <Boundary>
          <Rendering {...props} />
        </Boundary>
      </div>
    </div>
  );
}
