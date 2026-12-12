import type { ReactNode } from "react";
import { BlockContext, type BlockContextValue } from "./block-context";
import { renderStatic } from "./rich-render";

// Gives a component the block it renders, and how its props are drawn: used by the renderers around
// every theme component.
export function BlockScope(props: Omit<BlockContextValue, "render"> & { children: ReactNode }) {
  const { children, ...block } = props;
  return <BlockContext.Provider value={{ ...block, render: renderStatic }}>{children}</BlockContext.Provider>;
}
