// Package publishing declares the publication workflow (F-EDIT-03, F-EDIT-04, ADR 0044) in the
// capability registry (ADR 0014), so that MCP, the palette and agents are generated from one
// declaration. Capabilities are per collection (ADR 0013), named `<collection>.<action>`.
//
// What takes content online or offline is never exposed to MCP or agents (ADR 0016): the registry
// refuses it for publish permissions, and archiving, restoring and autosaving stay off them too. So do
// returning an entry to draft and unarchiving one: AI writes drafts only, and only a person decides that
// an entry in review or archived is one again.
package publishing

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/content"
)

// Input names an entry and what a transition or a revision action takes.
type Input struct {
	ID string `json:"id"`
	// Revision is the revision a transition expects, or the one a revision action is about.
	Revision    int             `json:"revision,omitempty"`
	PublishAt   *time.Time      `json:"publish_at,omitempty"`
	UnpublishAt *time.Time      `json:"unpublish_at,omitempty"`
	Against     string          `json:"against,omitempty"`
	Data        json.RawMessage `json:"data,omitempty"`
	// IDs are the entries to place, in order (reorder).
	IDs []string `json:"ids,omitempty"`
}

func (in Input) transition() content.Transition {
	t := content.Transition{Revision: in.Revision}
	if in.PublishAt != nil {
		t.PublishAt = *in.PublishAt
	}
	if in.UnpublishAt != nil {
		t.UnpublishAt = *in.UnpublishAt
	}
	return t
}

// State is where an entry stands after a transition.
type State struct {
	ID                string     `json:"id"`
	Status            string     `json:"status"`
	Revision          int        `json:"revision"`
	PublishedRevision int        `json:"published_revision,omitempty"`
	PublishAt         *time.Time `json:"publish_at,omitempty"`
	UnpublishAt       *time.Time `json:"unpublish_at,omitempty"`
}

func stateOf(e content.Entry, err error) (State, error) {
	return State{
		ID: e.ID, Status: e.Status, Revision: e.Revision, PublishedRevision: e.Publication.PublishedRevision,
		PublishAt: e.Publication.PublishAt, UnpublishAt: e.Publication.UnpublishAt,
	}, err
}

// Placed is the outcome of placing entries by hand.
type Placed struct {
	Entries int `json:"entries"`
}

// Revision describes one revision of an entry.
type Revision struct {
	Number     int             `json:"number"`
	Reason     string          `json:"reason"`
	AuthorKind string          `json:"author_kind"`
	AuthorID   string          `json:"author_id"`
	CreatedAt  time.Time       `json:"created_at"`
	Data       json.RawMessage `json:"data,omitempty"`
}

func revisionOf(r content.Revision) Revision {
	return Revision{Number: r.Number, Reason: r.Reason, AuthorKind: string(r.Author.Kind), AuthorID: r.Author.ID, CreatedAt: r.CreatedAt, Data: r.Data}
}

// Revisions is the revision list of an entry, newest first.
type Revisions struct {
	Revisions []Revision `json:"revisions"`
}

// Difference is one value that differs between two versions.
type Difference struct {
	Pointer string          `json:"pointer"`
	Op      string          `json:"op"`
	From    json.RawMessage `json:"from,omitempty"`
	To      json.RawMessage `json:"to,omitempty"`
}

// Differences is what changed between two versions.
type Differences struct {
	Changes []Difference `json:"changes"`
}

const (
	stateSchema = `{"type": "object", "required": ["id", "status", "revision"], "properties": {
		"id": {"type": "string"}, "status": {"enum": ["draft", "in_review", "scheduled", "published", "archived"]},
		"revision": {"type": "integer"}, "published_revision": {"type": "integer"},
		"publish_at": {"type": "string"}, "unpublish_at": {"type": "string"}}}`
	placedSchema      = `{"type": "object", "required": ["entries"], "properties": {"entries": {"type": "integer"}}}`
	revisionsSchema   = `{"type": "object", "required": ["revisions"], "properties": {"revisions": {"type": "array", "items": {"type": "object"}}}}`
	revisionSchema    = `{"type": "object", "required": ["number"], "properties": {"number": {"type": "integer"}}}`
	differencesSchema = `{"type": "object", "required": ["changes"], "properties": {"changes": {"type": "array", "items": {"type": "object"}}}}`

	id       = `"id": {"type": "string", "description": "Entry ID."}`
	revision = `"revision": {"type": "integer", "minimum": 1, "description": "The revision you looked at: refused if the entry changed since."}`
	number   = `"revision": {"type": "integer", "minimum": 1, "description": "Revision number."}`
	start    = `"publish_at": {"type": "string", "format": "date-time"}`
	end      = `"unpublish_at": {"type": "string", "format": "date-time"}`
	against  = `"against": {"type": "string", "description": "current (default), published, or a revision number."}`
	ids      = `"ids": {"type": "array", "minItems": 1, "maxItems": 1000, "uniqueItems": true, "items": {"type": "string"}, "description": "Entry IDs, in the order they take: the first becomes position 1. In a tree, the children of one parent."}`
	data     = `"data": {"type": "object", "description": "The unsaved data of the entry."}`
)

func input(required []string, properties ...string) string {
	names, _ := json.Marshal(required) // strings always encode
	return `{"type": "object", "additionalProperties": false, "required": ` + string(names) + `, "properties": {` + strings.Join(properties, ", ") + `}}`
}

// domain turns a collection handle into the first part of a capability identifier: "press-releases"
// gives "pressReleases".
func domain(collection string) string {
	parts := strings.FieldsFunc(collection, func(r rune) bool { return r == '-' || r == '_' })
	for i := 1; i < len(parts); i++ {
		parts[i] = strings.ToUpper(parts[i][:1]) + parts[i][1:]
	}
	return strings.Join(parts, "")
}

// Register declares the publication capabilities of one collection. guard is the check a restore or an
// autosave must pass, such as the theme's block styles (ADR 0042); nil when the site has none.
func Register(registry *capability.Registry, service *content.Service, collection string, guard content.WriteGuard) error {
	d := declarer{service: service, collection: collection, guard: guard}
	for _, definition := range append(append(d.workflow(), d.revisions()...), d.ordering()...) {
		if err := registry.Register(definition); err != nil {
			return err
		}
	}
	return nil
}

type declarer struct {
	service    *content.Service
	collection string
	guard      content.WriteGuard
}

var (
	everywhere = []capability.Surface{capability.API, capability.MCP, capability.Palette, capability.Agents}
	people     = []capability.Surface{capability.API, capability.Palette}
)

func declare[Out any](d declarer, name string, action capability.Action, title, description, in, out string, surfaces []capability.Surface, handler capability.Handler[Input, Out]) *capability.Builder[Input, Out] {
	return capability.New[Input, Out](domain(d.collection)+"."+name, "entries:"+d.collection+"."+string(action)).
		Title(title).Description(description).Input(in).Output(out).Expose(surfaces...).Handle(handler)
}

type transitionFunc func(ctx context.Context, collection, id string, t content.Transition) (content.Entry, error)

func (d declarer) step(name string, action capability.Action, title, description, in string, surfaces []capability.Surface, do transitionFunc) *capability.Builder[Input, State] {
	return declare(d, name, action, title, description, in, stateSchema, surfaces, func(ctx context.Context, in Input) (State, error) {
		return stateOf(do(ctx, d.collection, in.ID, in.transition()))
	})
}

func (d declarer) workflow() []capability.Definition {
	// Putting content online names the revision approved.
	s, onlyID, approval := d.service, []string{"id"}, []string{"id", "revision"}
	unpublish := func(ctx context.Context, collection, id string, t content.Transition) (content.Entry, error) {
		if t.UnpublishAt.IsZero() {
			return s.Unpublish(ctx, collection, id, t)
		}
		return s.ScheduleUnpublish(ctx, collection, id, t)
	}
	plain := input(onlyID, id, revision)
	return []capability.Definition{
		d.step("submit", capability.Update, "Send to review", "Send a draft to review, for someone who may publish it.", plain, everywhere, s.Submit),
		d.step("returnToDraft", capability.Update, "Return to draft", "Return an entry in review to draft.", plain, people, s.SendBack),
		d.step("unarchive", capability.Update, "Unarchive", "Make an archived entry a draft again.", plain, people, s.Unarchive),
		d.step("publish", capability.Publish, "Publish", "Put an entry online now.", input(approval, id, revision, end), people, s.Publish),
		d.step("schedule", capability.Publish, "Schedule", "Put an entry online later.", input(append(approval, "publish_at"), id, revision, start, end), people, s.Schedule),
		d.step("unpublish", capability.Publish, "Unpublish", "Take an entry offline, now or at a given time.", input(onlyID, id, revision, end), people, unpublish).Destructive(),
		d.step("cancelSchedule", capability.Publish, "Cancel the schedule", "Drop the planned publication and unpublishing.", plain, people, s.CancelSchedule),
		d.step("archive", capability.Update, "Archive", "Archive an entry; an online one needs the publish permission.", plain, people, s.Archive).Destructive(),
		d.duplicate(), d.trash(),
	}
}

func (d declarer) revisions() []capability.Definition {
	s := d.service
	return []capability.Definition{
		declare(d, "listRevisions", capability.Read, "List revisions", "List the latest revisions of an entry, newest first.",
			input([]string{"id"}, id), revisionsSchema, everywhere, func(ctx context.Context, in Input) (Revisions, error) {
				all, _, err := s.Revisions(ctx, d.collection, in.ID, 0, content.MaxPageSize)
				out := Revisions{Revisions: []Revision{}}
				for _, r := range all {
					r.Data = nil
					out.Revisions = append(out.Revisions, revisionOf(r))
				}
				return out, err
			}),
		declare(d, "compareRevisions", capability.Read, "Compare revisions", "Show what differs between a revision and another version.",
			input([]string{"id", "revision"}, id, number, against), differencesSchema, everywhere, func(ctx context.Context, in Input) (Differences, error) {
				c, err := s.Compare(ctx, d.collection, in.ID, in.Revision, in.Against)
				out := Differences{Changes: []Difference{}}
				for _, change := range c.Changes {
					out.Changes = append(out.Changes, Difference(change))
				}
				return out, err
			}),
		declare(d, "restoreRevision", capability.Update, "Restore a revision", "Make a revision the working copy again. Nothing is published.",
			input([]string{"id", "revision"}, id, number), stateSchema, people, func(ctx context.Context, in Input) (State, error) {
				return stateOf(s.Restore(ctx, d.collection, in.ID, in.Revision, d.guard))
			}).Destructive(),
		declare(d, "autosave", capability.Update, "Autosave", "Keep unsaved work without changing the entry.",
			input([]string{"id", "data"}, id, number, data), revisionSchema, []capability.Surface{capability.API}, d.autosave),
	}
}

func (d declarer) autosave(ctx context.Context, in Input) (Revision, error) {
	if d.guard != nil {
		stored, err := d.service.Entry(ctx, d.collection, in.ID)
		if err == nil {
			err = d.guard(ctx, stored.Data, in.Data)
		}
		if err != nil {
			return Revision{}, err
		}
	}
	r, err := d.service.Autosave(ctx, content.Entry{Collection: d.collection, ID: in.ID, Data: in.Data}, in.Revision)
	return revisionOf(r), err
}

// ordering declares the placement of entries by hand (F-CONT-01, ADR 0078): for the collections whose
// sort mode is manual or tree. Agents do not place entries: the order of a site is an editorial choice.
func (d declarer) ordering() []capability.Definition {
	return []capability.Definition{
		declare(d, "reorder", capability.Update, "Place entries", "Give entries the order of the list: the first takes position 1. For a collection whose sort mode is manual or tree.",
			input([]string{"ids"}, ids), placedSchema, []capability.Surface{capability.API}, func(ctx context.Context, in Input) (Placed, error) {
				return Placed{Entries: len(in.IDs)}, d.service.Reorder(ctx, d.collection, in.IDs)
			}),
	}
}

// Trashed is the outcome of moving an entry to the trash.
type Trashed struct {
	ID      string `json:"id"`
	Trashed bool   `json:"trashed"`
}

const trashedSchema = `{"type": "object", "required": ["id", "trashed"], "properties": {"id": {"type": "string"}, "trashed": {"type": "boolean"}}}`

// trash moves an entry to the trash, which also takes it offline. The service applies the delete
// permission with its scope, and refuses an entry others point to (F-CONT-08).
func (d declarer) trash() capability.Definition {
	return declare(d, "trash", capability.Delete, "Move to trash", "Move an entry to the trash, which takes it offline.",
		input([]string{"id"}, id), trashedSchema, people, func(ctx context.Context, in Input) (Trashed, error) {
			err := d.service.DeleteEntry(ctx, d.collection, in.ID)
			return Trashed{ID: in.ID, Trashed: err == nil}, err
		}).Destructive()
}

// copies is how many slugs a duplicate tries before it gives up: "a-copy", "a-copy-2", and so on.
const copies = 20

// duplicate makes a draft of an entry's current data, under a free slug. It reads the entry as the
// caller may (field rules, own scope) and creates it as the caller may, so it can never copy what the
// caller could not read nor write what they could not write.
func (d declarer) duplicate() capability.Definition {
	return declare(d, "duplicate", capability.Create, "Duplicate", "Make a draft copy of an entry.",
		input([]string{"id"}, id), stateSchema, people, func(ctx context.Context, in Input) (State, error) {
			source, err := d.service.Entry(ctx, d.collection, in.ID)
			if err != nil {
				return State{}, err
			}
			if d.guard != nil { // a copy writes what the original holds, as a new entry
				if err := d.guard(ctx, nil, source.Data); err != nil {
					return State{}, err
				}
			}
			for n := 1; n <= copies; n++ {
				slug := source.Slug + "-copy"
				if n > 1 {
					slug += "-" + strconv.Itoa(n)
				}
				made, err := d.service.CreateEntry(ctx, content.Entry{Collection: d.collection, Slug: slug, Locale: source.Locale, Data: source.Data})
				if !errors.Is(err, content.ErrConflict) {
					return stateOf(made, err)
				}
			}
			return State{}, fmt.Errorf("%w: no free slug for a copy of %q", content.ErrConflict, source.Slug)
		})
}
