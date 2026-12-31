// The core blocks' schemas. They live in the theme kit, which the server renderer bundles without any
// editor code; the editor re-exports them.
import column from "../../../core/blocks/schemas/column.schema.json";
import columns from "../../../core/blocks/schemas/columns.schema.json";
import group from "../../../core/blocks/schemas/group.schema.json";
import section from "../../../core/blocks/schemas/section.schema.json";
// Content blocks (lot E of the Gutenberg parity matrix).
import button from "../../../core/blocks/schemas/button.schema.json";
import buttons from "../../../core/blocks/schemas/buttons.schema.json";
import callout from "../../../core/blocks/schemas/callout.schema.json";
import details from "../../../core/blocks/schemas/details.schema.json";
import spacer from "../../../core/blocks/schemas/spacer.schema.json";
import table from "../../../core/blocks/schemas/table.schema.json";

// Layout blocks shipped with the core, in menu order.
export const CORE_BLOCKS: unknown[] = [section, group, columns, column];
// Content blocks (lot E of the Gutenberg parity matrix), after the layout blocks.
CORE_BLOCKS.push(table, buttons, button, details, callout, spacer);
