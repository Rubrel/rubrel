package templengine

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/a-h/templ"

	"github.com/rubrel/rubrel/core/render/markdown"
)

// CoreBlocks are the core blocks that have a rendering of their own: the layout blocks, whose props are
// generated from core/blocks/schemas (props_gen.go), and the blocks whose meaning needs real elements,
// a table, a disclosure, a link and a spacer. A theme's block of the same name replaces one.
func CoreBlocks() []Block {
	return []Block{ColumnBlock, ColumnsBlock, GroupBlock, SectionBlock, ButtonsBlock, tableBlockType, detailsBlockType, buttonBlockType, spacerBlockType}
}

// The elements are those of the editor's server components (admin/src/editor/core-components.tsx) and
// of the React walker (admin/src/theme/blocks.tsx).
var (
	tableBlockType = Block{Name: "table", Title: "Table", Render: func(in Input) templ.Component {
		var rows [][]templ.Component
		width := 0
		for _, row := range in.Node.Content {
			cells := make([]templ.Component, 0, len(row.Content))
			for _, cell := range row.Content {
				cells = append(cells, in.Nodes(cell.Content))
			}
			width = max(width, len(cells))
			rows = append(rows, cells)
		}
		// Rows from the API may be ragged: every row gets as many cells as the widest one.
		for i, row := range rows {
			for len(row) < width {
				row = append(row, templ.NopComponent)
			}
			rows[i] = row
		}
		header := DecodeBool(in.Attrs, "headerRow", true) && len(rows) > 0
		var head []templ.Component
		if header {
			head, rows = rows[0], rows[1:]
		}
		return tableBlock(in.Node, in.Style, strings.TrimSpace(DecodeString(in.Attrs, "caption", "")), header, head, rows)
	}}

	detailsBlockType = Block{Name: "details", Title: "Details", Render: func(in Input) templ.Component {
		return detailsBlock(in.Node, in.Style, strings.TrimSpace(DecodeString(in.Attrs, "summary", "")), DecodeBool(in.Attrs, "open", false), in.Children)
	}}

	buttonBlockType = Block{Name: "button", Title: "Button", Render: func(in Input) templ.Component {
		href := markdown.SafeURL(DecodeString(in.Attrs, "url", ""))
		newTab := href != "" && DecodeBool(in.Attrs, "newTab", false)
		return buttonBlock(in.Node, in.Style, href, newTab, DecodeString(in.Attrs, "variant", ""), in.Children)
	}}

	spacerBlockType = Block{Name: "spacer", Title: "Spacer", Render: func(in Input) templ.Component {
		return spacerBlock(in.Node, in.Style, jsString(in.Attrs["height"]))
	}}
)

// jsString writes an attr the way JavaScript's String() does for the values a document holds.
func jsString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(x)
	case nil:
		return ""
	}
	return fmt.Sprint(v)
}
