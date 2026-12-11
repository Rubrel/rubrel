import column from "../../../core/blocks/schemas/column.schema.json";
import columns from "../../../core/blocks/schemas/columns.schema.json";
import group from "../../../core/blocks/schemas/group.schema.json";
import section from "../../../core/blocks/schemas/section.schema.json";

// Layout blocks shipped with the core, in menu order.
export const CORE_BLOCKS: unknown[] = [section, group, columns, column];
