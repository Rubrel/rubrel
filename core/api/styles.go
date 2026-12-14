package api

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/problem"
	"github.com/rubrel/rubrel/core/validation"
)

var manageStyles = capability.Permission{Resource: "styles", Action: capability.Manage}

// checkStyles applies the write guard of block styles (ADR 0042) to the data an entry is about to
// take. old is the stored data, nil for a creation. Values the theme refuses answer 422; custom values
// and additional classes written without `styles.manage` answer 403, naming each one. A write that
// only keeps or removes them passes.
func (h *Handlers) checkStyles(ctx context.Context, old, data json.RawMessage) error {
	if h.styles == nil {
		return nil
	}
	found := h.styles.CheckWrite(old, data, h.authz.Authorize(ctx, manageStyles) == nil)
	if len(found.Invalid) > 0 {
		fields := make([]validation.FieldError, len(found.Invalid))
		for i, p := range found.Invalid {
			fields[i] = validation.FieldError{Path: p.Path, Code: "style", Message: p.Message}
		}
		return Problem(ctx, fmt.Errorf("%w: %w", content.ErrInvalid, &validation.Error{Fields: fields}))
	}
	if len(found.Forbidden) > 0 {
		denied := problem.New(problem.Forbidden, "These values need the styles.manage permission.")
		for _, p := range found.Forbidden {
			denied = denied.With(problem.InvalidField{Pointer: "/data" + p.Path, Code: "forbidden", Detail: p.Message})
		}
		return Problem(ctx, denied)
	}
	return nil
}
