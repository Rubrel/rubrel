import { Component, useLayoutEffect, useMemo, useRef, type ReactNode } from "react";
import { EditingContext, type Editing } from "../theme";
import { BlockScope } from "../theme/block-scope";
import { summary } from "./nodes";
import type { MountInput } from "./theme-views";

// What a theme block is rendered in, in the canvas (ADR 0041): the error boundary and the inert wrapper.

type BoundaryProps = {
  attrs: Record<string, unknown>;
  fallback: ReactNode;
  onFailedChange: (failed: boolean) => void;
  children: ReactNode;
};

type BoundaryState = { failed: boolean; attrs: Record<string, unknown> };

// A component that throws leaves the editor working: the block shows its summary until its props
// change (an editor's fix in the inspector is tried again).
class Boundary extends Component<BoundaryProps, BoundaryState> {
  state = { failed: false, attrs: this.props.attrs };

  static getDerivedStateFromError(): Pick<BoundaryState, "failed"> {
    return { failed: true };
  }

  static getDerivedStateFromProps(props: BoundaryProps, state: BoundaryState): BoundaryState | null {
    return props.attrs === state.attrs ? null : { failed: false, attrs: props.attrs };
  }

  componentDidCatch(error: unknown) {
    console.error("A theme block failed to render in the canvas:", error);
    this.props.onFailedChange(true);
  }

  componentDidUpdate(_props: BoundaryProps, previous: BoundaryState) {
    if (previous.failed && !this.state.failed) this.props.onFailedChange(false);
  }

  render() {
    return this.state.failed ? this.props.fallback : this.props.children;
  }
}

// What is rendered in the canvas is a picture of the page: its links, buttons and fields are not tab
// stops (the editable regions of ADR 0040 are, and mark themselves). Applied after every render.
const FOCUSABLE = "a[href], button, input, select, textarea, summary, [tabindex]:not([data-rubrel-region])";

function Inert({ children }: { children: ReactNode }) {
  const box = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    box.current?.querySelectorAll(FOCUSABLE).forEach((element) => {
      // The links typed in a rich region are the text view's own nodes: it keeps them as they are.
      if (!element.closest("[data-rich]")) element.setAttribute("tabindex", "-1");
    });
  });
  return (
    <div ref={box} style={{ display: "contents" }}>
      {children}
    </div>
  );
}

export function ThemeBlock({
  attrs,
  input,
}: {
  attrs: Record<string, unknown>;
  input: Pick<
    MountInput,
    "schema" | "Component" | "Region" | "RichRegion" | "view" | "getPos" | "onFailedChange"
  >;
}) {
  const { schema, Component: Block } = input;
  // The editing context of the block: which props are typed in place, and the region that does it. One
  // per mounted block, so the regions keep their identity (and their focus) across renders.
  const editing = useMemo<Editing | null>(() => {
    const { Region, RichRegion, view, getPos } = input;
    if (!Region) return null;
    const host = { view, getPos };
    return {
      inline: (prop) => schema.properties?.[prop]?.["x-rubrel-inline"] !== undefined,
      Region: (props) => {
        const rich = schema.properties?.[props.prop]?.["x-rubrel-inline"] === "rich";
        const Editable = rich && RichRegion ? RichRegion : Region;
        return <Editable {...props} host={host} />;
      },
    };
  }, [input, schema]);
  return (
    <Boundary
      attrs={attrs}
      onFailedChange={input.onFailedChange}
      fallback={<span className="rubrel-block-summary">{summary(schema, attrs)}</span>}
    >
      <Inert>
        <EditingContext.Provider value={editing}>
          <BlockScope attrs={attrs} schema={schema}>
            <Block attrs={attrs} />
          </BlockScope>
        </EditingContext.Provider>
      </Inert>
    </Boundary>
  );
}
