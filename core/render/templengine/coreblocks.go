package templengine

// CoreBlocks are the layout blocks of the core: section, group, columns and column. Their props are
// generated from core/blocks/schemas (props_gen.go).
func CoreBlocks() []Block {
	return []Block{ColumnBlock, ColumnsBlock, GroupBlock, SectionBlock}
}
