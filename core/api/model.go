package api

import (
	"context"
	"time"

	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/model"
)

// Spec: F-CONT-05, F-CONT-09, ADR-0050: editing a collection's model and its history. Every handler
// needs the schema.manage permission.

// ReviseModelInput publishes a new model of a collection.
type ReviseModelInput struct {
	CollectionPath
	Body struct {
		BasedOn    int                 `json:"based_on" doc:"Schema version the change was made from; a stale version is a 409."`
		Model      model.Model         `json:"model"`
		Migrations []content.Migration `json:"migrations,omitempty" doc:"What becomes of the stored data the change would lose."`
		DryRun     bool                `json:"dry_run,omitempty" doc:"Only report what the change would do to the stored entries."`
	}
}

// ReviseModelOutput reports a change of model.
type ReviseModelOutput struct {
	Body struct {
		Impact     *content.Impact `json:"impact,omitempty" doc:"Present after a dry run."`
		Collection *Collection     `json:"collection,omitempty" doc:"The collection after the change."`
	}
}

// ReviseModel publishes a new schema version from a model, or reports what it would do.
func (h *Handlers) ReviseModel(ctx context.Context, in *ReviseModelInput) (*ReviseModelOutput, error) {
	if err := h.authorize(ctx, manageSchema); err != nil {
		return nil, err
	}
	out := &ReviseModelOutput{}
	change := content.ModelChange{BasedOn: in.Body.BasedOn, Model: in.Body.Model, Migrations: in.Body.Migrations}
	if in.Body.DryRun {
		impact, err := h.content.PreviewModel(ctx, in.Collection, change)
		if err != nil {
			return nil, Problem(ctx, err)
		}
		out.Body.Impact = &impact
		return out, nil
	}
	if _, err := h.content.ReviseModel(ctx, in.Collection, change); err != nil {
		return nil, Problem(ctx, err)
	}
	collection, err := h.collectionWithSchema(ctx, in.Collection)
	if err != nil {
		return nil, err
	}
	out.Body.Collection = &collection.Body
	return out, nil
}

// SchemaVersion is one version of a collection's schema in its history.
type SchemaVersion struct {
	Version    int       `json:"version"`
	CreatedAt  time.Time `json:"created_at"`
	AuthorKind string    `json:"author_kind,omitempty"`
	AuthorID   string    `json:"author_id,omitempty"`
}

// ListSchemaRevisionsOutput lists a schema's versions, newest first.
type ListSchemaRevisionsOutput struct {
	Body struct {
		Revisions []SchemaVersion `json:"revisions"`
	}
}

// ListSchemaRevisions lists every version of a collection's schema.
func (h *Handlers) ListSchemaRevisions(ctx context.Context, in *CollectionPath) (*ListSchemaRevisionsOutput, error) {
	if err := h.authorize(ctx, manageSchema); err != nil {
		return nil, err
	}
	all, err := h.content.SchemaRevisions(ctx, in.Collection)
	if err != nil {
		return nil, Problem(ctx, err)
	}
	out := &ListSchemaRevisionsOutput{}
	for i := len(all) - 1; i >= 0; i-- {
		r := all[i]
		out.Body.Revisions = append(out.Body.Revisions, SchemaVersion{Version: r.Version, CreatedAt: r.CreatedAt, AuthorKind: r.AuthorKind, AuthorID: r.AuthorID})
	}
	return out, nil
}

// RevertSchemaInput undoes schema changes.
type RevertSchemaInput struct {
	CollectionPath
	Body struct {
		BasedOn    int                 `json:"based_on" doc:"Current schema version; a stale version is a 409."`
		To         int                 `json:"to" doc:"Version to publish again."`
		Migrations []content.Migration `json:"migrations,omitempty" doc:"What becomes of the stored data the change would lose."`
	}
}

// RevertSchema publishes an earlier version again, under the same guard as any change.
func (h *Handlers) RevertSchema(ctx context.Context, in *RevertSchemaInput) (*CollectionOutput, error) {
	collection, body := in.Collection, in.Body
	revert := func() (content.SchemaRevision, error) {
		return h.content.RevertSchema(ctx, collection, body.BasedOn, body.To, body.Migrations...)
	}
	return h.changeSchema(ctx, collection, revert)
}
