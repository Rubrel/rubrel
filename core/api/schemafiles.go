package api

import (
	"context"

	"github.com/rubrel/rubrel/core/content"
)

// Spec: F-CONT-09, ADR-0003, ADR-0094: the schema of the site as files for Git. Both handlers need the
// schema.manage permission, which no MCP or agent token holds.

// ExportSchemaOutput is the file set.
type ExportSchemaOutput struct {
	Body struct {
		Files []content.SchemaFile `json:"files" doc:"Sorted by path. The same schema always gives the same bytes."`
	}
}

// ExportSchema returns every collection and field set as files.
func (h *Handlers) ExportSchema(ctx context.Context, _ *struct{}) (*ExportSchemaOutput, error) {
	if err := h.authorize(ctx, manageSchema); err != nil {
		return nil, err
	}
	files, err := h.content.ExportSchema(ctx)
	if err != nil {
		return nil, Problem(ctx, err)
	}
	out := &ExportSchemaOutput{}
	out.Body.Files = files
	return out, nil
}

// ImportSchemaInput is a file set to apply.
type ImportSchemaInput struct {
	Body struct {
		Files      []content.SchemaFile           `json:"files" maxItems:"2000"`
		Migrations map[string][]content.Migration `json:"migrations,omitempty" doc:"By collection, what becomes of the stored data the change would lose."`
		DryRun     bool                           `json:"dry_run,omitempty" doc:"Only report what the import would do. Problems are in the impact, and nothing is written."`
	}
}

// ImportSchemaOutput reports what the import did, or would do.
type ImportSchemaOutput struct {
	Body content.ImportReport
}

// ImportSchema applies a file set, all or none; a change that would lose stored data is a 409.
func (h *Handlers) ImportSchema(ctx context.Context, in *ImportSchemaInput) (*ImportSchemaOutput, error) {
	if err := h.authorize(ctx, manageSchema); err != nil {
		return nil, err
	}
	report, err := h.content.ImportSchema(ctx, content.SchemaImport{Files: in.Body.Files, Migrations: in.Body.Migrations, DryRun: in.Body.DryRun})
	if err != nil {
		return nil, Problem(ctx, err)
	}
	return &ImportSchemaOutput{Body: report}, nil
}
