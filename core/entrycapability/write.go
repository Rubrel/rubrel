package entrycapability

// Writes by AI are drafts (ADR 0008): nothing here sets a status, and only a draft is ever changed. A
// draft may have an older revision online: a write does not touch it (ADR 0044).

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"time"

	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/problem"
	"github.com/rubrel/rubrel/core/validation"
)

// editableByAI is the rule of the publication workflow (F-EDIT-03): only a draft is changed in place.
// An entry in any other state needs a suggestion (F-IA-02), which does not exist yet, so it is refused.
func editableByAI(e content.Entry) bool { return e.Status == content.Draft }

type createArguments struct {
	Slug   string          `json:"slug"`
	Locale string          `json:"locale"`
	Data   json.RawMessage `json:"data"`
}

var createTool = tool{
	verb: "createDraft", action: capability.Create, input: createInput, output: summaryOutput,
	title:       "Create a draft in %s",
	description: "Create a draft entry in the %s collection. It is never published: a person reviews it.",
}

func (c *Catalog) create(ctx context.Context, collection string, in createArguments) (summary, error) {
	r, err := rulesFor(ctx, collection, capability.Create)
	if err != nil {
		return summary{}, err
	}
	given, err := fields(in.Data)
	if err != nil {
		return summary{}, err
	}
	if err := r.writable(given); err != nil {
		return summary{}, err
	}
	if err := c.checkStyles(nil, in.Data, false); err != nil {
		return summary{}, err
	}
	e, err := c.Content.CreateEntry(ctx, content.Entry{Collection: collection, Slug: in.Slug, Locale: in.Locale, Data: in.Data})
	if err != nil {
		return summary{}, r.redact(err)
	}
	return summaryOf(e, r), nil
}

type translateArguments struct {
	ID     string `json:"id"`
	Locale string `json:"locale"`
	Slug   string `json:"slug"`
}

// translateTool is declared on a multilingual site only (ADR 0091). It copies, it does not translate.
var translateTool = tool{
	verb: "createTranslation", action: capability.Create, input: translateInput, output: summaryOutput,
	title:       "Create a translation in %s",
	description: "Copy an entry of the %s collection into a draft in another language of the site, to be translated. Nothing is published.",
}

func (c *Catalog) translate(ctx context.Context, collection string, in translateArguments) (summary, error) {
	r, err := rulesFor(ctx, collection, capability.Read, capability.Create)
	if err != nil {
		return summary{}, err
	}
	e, err := c.Content.CreateTranslation(ctx, collection, in.ID, in.Locale, in.Slug)
	if err != nil {
		return summary{}, r.redact(err)
	}
	return summaryOf(e, r), nil
}

type updateArguments struct {
	ID        string          `json:"id"`
	UpdatedAt string          `json:"updatedAt"`
	Slug      string          `json:"slug"`
	Data      json.RawMessage `json:"data"`
}

var updateTool = tool{
	verb: "updateDraft", action: capability.Update, input: updateInput, output: summaryOutput,
	title:       "Update a draft of %s",
	description: "Change fields of a draft entry of the %s collection. Read the entry first: the update needs its updatedAt.",
}

func (c *Catalog) update(ctx context.Context, collection string, in updateArguments) (summary, error) {
	stored, r, err := c.updatable(ctx, collection, in)
	if err != nil {
		return summary{}, err
	}
	data, err := merge(stored.Data, in.Data, r)
	if err != nil {
		return summary{}, err
	}
	if err := c.checkStyles(stored.Data, data, false); err != nil {
		return summary{}, err
	}
	// Conditional in the statement that writes: an entry published, sent to review or changed since it was
	// read is left as it is.
	e, err := c.Content.UpdateEntryIf(ctx, content.Entry{Collection: collection, ID: in.ID, Slug: in.Slug, Data: data},
		content.Expect{Status: content.Draft, Revision: stored.Revision})
	if err != nil {
		return summary{}, r.redact(err)
	}
	return summaryOf(e, r), nil
}

// updatable returns the stored entry when the caller may change it as it now is.
func (c *Catalog) updatable(ctx context.Context, collection string, in updateArguments) (content.Entry, rules, error) {
	// The update answers about a stored entry, so it needs the right to read it too.
	r, err := rulesFor(ctx, collection, capability.Read, capability.Update)
	if err != nil {
		return content.Entry{}, nil, err
	}
	seen, err := time.Parse(time.RFC3339Nano, in.UpdatedAt)
	if err != nil {
		return content.Entry{}, nil, invalid("/updatedAt", "give the updatedAt of the entry as you read it")
	}
	stored, err := c.Content.Entry(ctx, collection, in.ID)
	switch {
	case err != nil:
		return content.Entry{}, nil, err
	case !editableByAI(stored):
		return content.Entry{}, nil, problem.New(problem.Conflict, "Only a draft can be changed.")
	case !stored.UpdatedAt.Equal(seen):
		return content.Entry{}, nil, problem.New(problem.Conflict, "The entry changed since you read it: read it again.")
	}
	return stored, r, nil
}

// merge applies the fields of patch on the stored data. Fields the caller may not write keep their
// stored value, hidden ones included, which a full replacement would have erased.
func merge(stored, patch json.RawMessage, r rules) (json.RawMessage, error) {
	out, err := fields(stored)
	if err != nil {
		return nil, err
	}
	changes, err := fields(patch)
	if err != nil {
		return nil, err
	}
	if err := r.writable(changes); err != nil {
		return nil, err
	}
	maps.Copy(out, changes)
	maps.DeleteFunc(out, func(field string, value json.RawMessage) bool {
		_, changed := changes[field]
		return changed && string(value) == "null"
	})
	return json.Marshal(out)
}

// checkStyles applies the write guard of block styles (ADR 0042). A token never holds styles.manage
// (ADR 0013), so the MCP tools pass may as false: custom values are refused whatever its owner holds.
func (c *Catalog) checkStyles(old, data json.RawMessage, may bool) error {
	if c.Styles == nil {
		return nil
	}
	found := c.Styles.CheckWrite(old, data, may)
	if len(found.Invalid) > 0 {
		broken := &validation.Error{}
		for _, p := range found.Invalid {
			broken.Fields = append(broken.Fields, validation.FieldError{Path: p.Path, Code: "style", Message: p.Message})
		}
		return fmt.Errorf("%w: %w", content.ErrInvalid, broken)
	}
	if len(found.Forbidden) == 0 {
		return nil
	}
	refusal := problem.New(problem.Forbidden, "These values need the styles.manage permission.")
	for _, p := range found.Forbidden {
		refusal = refusal.With(problem.InvalidField{Pointer: "/data" + p.Path, Code: "forbidden", Detail: p.Message})
	}
	return refusal
}
