package api

import (
	"context"

	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/model"
)

// Spec: F-CONT-03: field sets. Every handler needs the schema.manage permission.

// FieldSet is a group of fields that blueprints include.
type FieldSet struct {
	Handle  string        `json:"handle"`
	Name    string        `json:"name"`
	Version int           `json:"version"`
	Fields  []model.Field `json:"fields"`
}

// ListFieldSetsOutput lists the field sets.
type ListFieldSetsOutput struct {
	Body struct {
		FieldSets []FieldSet `json:"field_sets"`
	}
}

// ListFieldSets lists the field sets.
func (h *Handlers) ListFieldSets(ctx context.Context, _ *struct{}) (*ListFieldSetsOutput, error) {
	if err := h.authorize(ctx, manageSchema); err != nil {
		return nil, err
	}
	all, err := h.content.FieldSets(ctx)
	if err != nil {
		return nil, Problem(ctx, err)
	}
	out := &ListFieldSetsOutput{}
	out.Body.FieldSets = []FieldSet{}
	for _, f := range all {
		out.Body.FieldSets = append(out.Body.FieldSets, FieldSet(f))
	}
	return out, nil
}

// CreateFieldSetInput is a new field set.
type CreateFieldSetInput struct {
	Body struct {
		Handle string        `json:"handle"`
		Name   string        `json:"name"`
		Fields []model.Field `json:"fields"`
	}
}

// FieldSetOutput is one field set.
type FieldSetOutput struct{ Body FieldSet }

// CreateFieldSet adds a field set.
func (h *Handlers) CreateFieldSet(ctx context.Context, in *CreateFieldSetInput) (*FieldSetOutput, error) {
	if err := h.authorize(ctx, manageSchema); err != nil {
		return nil, err
	}
	set, err := h.content.CreateFieldSet(ctx, content.FieldSet{Handle: in.Body.Handle, Name: in.Body.Name, Fields: in.Body.Fields})
	if err != nil {
		return nil, Problem(ctx, err)
	}
	return &FieldSetOutput{Body: FieldSet(set)}, nil
}

// FieldSetPath names a field set.
type FieldSetPath struct {
	Set string `path:"set"`
}

// ReviseFieldSetInput is the next version of a field set.
type ReviseFieldSetInput struct {
	FieldSetPath
	Body struct {
		BasedOn int           `json:"based_on" doc:"Version the change was made from; a stale version is a 409."`
		Name    string        `json:"name"`
		Fields  []model.Field `json:"fields"`
		DryRun  bool          `json:"dry_run,omitempty"`
	}
}

// ReviseFieldSetOutput reports what the change did, or would do, to the stored entries.
type ReviseFieldSetOutput struct {
	Body struct {
		Impact content.Impact `json:"impact"`
	}
}

// ReviseFieldSet publishes a field set and every collection that includes it.
func (h *Handlers) ReviseFieldSet(ctx context.Context, in *ReviseFieldSetInput) (*ReviseFieldSetOutput, error) {
	if err := h.authorize(ctx, manageSchema); err != nil {
		return nil, err
	}
	change := content.FieldSetChange{BasedOn: in.Body.BasedOn, Name: in.Body.Name, Fields: in.Body.Fields}
	impact, err := h.content.ReviseFieldSet(ctx, in.Set, change, in.Body.DryRun)
	if err != nil {
		return nil, Problem(ctx, err)
	}
	out := &ReviseFieldSetOutput{}
	out.Body.Impact = impact
	return out, nil
}

// DeleteFieldSet removes a field set no collection includes.
func (h *Handlers) DeleteFieldSet(ctx context.Context, in *FieldSetPath) (*struct{}, error) {
	return h.deleteSchema(ctx, in.Set, h.content.DeleteFieldSet)
}
