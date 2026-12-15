package capability

import "encoding/json"

// MCPTool describes a capability as an MCP tool (ADR 0020). Its JSON form is a `tools/list` entry; the
// permission stays out of it, for the server to filter the list by the token's permissions.
type MCPTool struct {
	Name         string             `json:"name"`
	Title        string             `json:"title"`
	Description  string             `json:"description"`
	InputSchema  json.RawMessage    `json:"inputSchema"`
	OutputSchema json.RawMessage    `json:"outputSchema"`
	Annotations  MCPToolAnnotations `json:"annotations"`
	Permission   Permission         `json:"-"`
	// Permissions lists every permission that grants the tool, Permission first.
	Permissions []Permission `json:"-"`
}

// MCPToolAnnotations are the MCP behavior hints. DestructiveHint is always false, and written out because
// MCP assumes true when it is missing: no capability exposed to MCP can publish or delete (ADR 0013).
type MCPToolAnnotations struct {
	ReadOnlyHint    bool `json:"readOnlyHint"`
	DestructiveHint bool `json:"destructiveHint"`
	OpenWorldHint   bool `json:"openWorldHint"`
}

// PaletteEntry describes a capability as a ⌘K palette command (F-RECH-01). The admin translates the
// keys, falling back on the English texts, and shows the entry only if the user holds the permission.
type PaletteEntry struct {
	ID             string `json:"id"`
	TitleKey       string `json:"titleKey"`
	Title          string `json:"title"`
	DescriptionKey string `json:"descriptionKey"`
	Description    string `json:"description"`
	Permission     string `json:"permission"`
	// ReadOnly is true when the permission only reads. Destructive is true when the person confirms first.
	ReadOnly    bool            `json:"readOnly"`
	Destructive bool            `json:"destructive"`
	InputSchema json.RawMessage `json:"inputSchema"`
}

// MCPTools returns the MCP tool of every capability exposed to MCP, sorted by name.
func (r *Registry) MCPTools() []MCPTool {
	caps := r.ExposedTo(MCP)
	tools := make([]MCPTool, 0, len(caps))
	for _, c := range caps {
		tools = append(tools, MCPTool{
			Name:         c.id,
			Title:        c.title,
			Description:  c.description,
			InputSchema:  c.InputSchema(),
			OutputSchema: c.OutputSchema(),
			Annotations:  MCPToolAnnotations{ReadOnlyHint: c.permission.ReadOnly()},
			Permission:   c.permission,
			Permissions:  c.Permissions(),
		})
	}
	return tools
}

// PaletteEntries returns the palette entry of every capability exposed to the palette, sorted by id.
func (r *Registry) PaletteEntries() []PaletteEntry {
	caps := r.ExposedTo(Palette)
	entries := make([]PaletteEntry, 0, len(caps))
	for _, c := range caps {
		entries = append(entries, PaletteEntry{
			ID:             c.id,
			TitleKey:       c.TitleKey(),
			Title:          c.title,
			DescriptionKey: c.DescriptionKey(),
			Description:    c.description,
			Permission:     c.permission.String(),
			ReadOnly:       c.permission.ReadOnly(),
			Destructive:    c.destructive,
			InputSchema:    c.InputSchema(),
		})
	}
	return entries
}
