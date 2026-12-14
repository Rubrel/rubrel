import { useBlock, type RegionProps } from "../theme";
import { commit, history, leave, next, selectBlock } from "./region-actions";
import RichField from "./rich-field";
import type { RegionHost } from "./theme-views";

// The editable region of a rich prop in the canvas (ADR 0040), bound to the block's node. A chunk of its
// own, loaded with the canvas when a block has a rich prop.
export default function RichRegion({ prop, as, className, host }: RegionProps & { host: RegionHost }) {
  const { attrs, schema } = useBlock();
  const property = schema?.properties?.[prop];
  return (
    <RichField
      value={attrs[prop]}
      as={as}
      className={className}
      region={prop}
      label={property?.title ?? prop}
      description={property?.description}
      required={schema?.required?.includes(prop)}
      maxLength={property?.maxLength}
      owner={host.view}
      onChange={(value) => commit(host, prop, value)}
      onHistory={(action) => history(host, action)}
      onFocus={() => selectBlock(host)}
      onEnter={(element) => next(host, element)}
      onEscape={() => leave(host)}
    />
  );
}
