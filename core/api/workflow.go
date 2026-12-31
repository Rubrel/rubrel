package api

import (
	"context"
	"encoding/json"
	"strconv"
	"time"

	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/content"
)

// The publication workflow (F-EDIT-03, ADR 0044). The handlers check that the caller holds the
// permission at all; the service checks it again on the entry, own scope included.

// TransitionBody is what every workflow transition accepts.
type TransitionBody struct {
	Revision int `json:"revision,omitempty" minimum:"1" doc:"The revision you looked at: the transition answers 409 if the entry changed since."`
}

// TransitionInput is a transition without dates.
type TransitionInput struct {
	EntryPath
	Body *TransitionBody
}

// Approval is what putting content online takes: the revision the caller approves is named, so that
// an edit made after they read it, by a person or an agent, never goes online with their approval.
type Approval struct {
	Revision    int        `json:"revision" minimum:"1" doc:"The revision you approve, as read: the request answers 409 if the entry changed since."`
	UnpublishAt *time.Time `json:"unpublish_at,omitempty" doc:"Take the entry offline at this time. Absent keeps what was planned."`
}

func (a Approval) transition() content.Transition {
	return content.Transition{Revision: a.Revision, UnpublishAt: orZero(a.UnpublishAt)}
}

// PublishInput publishes now, and can plan the end of the publication.
type PublishInput struct {
	EntryPath
	Body Approval
}

// ScheduleInput plans a publication.
type ScheduleInput struct {
	EntryPath
	Body struct {
		Approval
		PublishAt time.Time `json:"publish_at" doc:"Put the approved revision online at this time."`
	}
}

// UnpublishInput takes an entry offline, now or later.
type UnpublishInput struct {
	EntryPath
	Body *struct {
		TransitionBody
		UnpublishAt *time.Time `json:"unpublish_at,omitempty" doc:"Absent takes the entry offline now and cancels what was scheduled."`
	}
}

type transitionFunc func(ctx context.Context, collection, id string, t content.Transition) (content.Entry, error)

func (h *Handlers) transition(ctx context.Context, path EntryPath, action capability.Action, t content.Transition, do transitionFunc) (*EntryOutput, error) {
	if err := h.authorize(ctx, entriesPermission(path.Collection, action)); err != nil {
		if action == capability.Publish {
			h.content.Refused(ctx, path.Collection, path.ID, "entries.publication")
		}
		return nil, err
	}
	return entryOutput(ctx)(do(ctx, path.Collection, path.ID, t))
}

// entryOutput makes the response of a write from what the service returned.
func entryOutput(ctx context.Context) func(content.Entry, error) (*EntryOutput, error) {
	return func(e content.Entry, err error) (*EntryOutput, error) {
		if err != nil {
			return nil, Problem(ctx, err)
		}
		return &EntryOutput{Body: entryOf(e, content.Fields{})}, nil
	}
}

func expected(b *TransitionBody) content.Transition {
	if b == nil {
		return content.Transition{}
	}
	return content.Transition{Revision: b.Revision}
}

func orZero(t *time.Time) time.Time {
	if t == nil {
		return time.Time{}
	}
	return *t
}

// SubmitEntry sends an entry to review.
func (h *Handlers) SubmitEntry(ctx context.Context, in *TransitionInput) (*EntryOutput, error) {
	return h.transition(ctx, in.EntryPath, capability.Update, expected(in.Body), h.content.Submit)
}

// ReturnEntry returns an entry in review to draft.
func (h *Handlers) ReturnEntry(ctx context.Context, in *TransitionInput) (*EntryOutput, error) {
	return h.transition(ctx, in.EntryPath, capability.Update, expected(in.Body), h.content.SendBack)
}

// PublishEntry puts an entry online now.
func (h *Handlers) PublishEntry(ctx context.Context, in *PublishInput) (*EntryOutput, error) {
	return h.transition(ctx, in.EntryPath, capability.Publish, in.Body.transition(), h.content.Publish)
}

// ScheduleEntry plans the publication of an entry.
func (h *Handlers) ScheduleEntry(ctx context.Context, in *ScheduleInput) (*EntryOutput, error) {
	t := in.Body.transition()
	t.PublishAt = in.Body.PublishAt
	return h.transition(ctx, in.EntryPath, capability.Publish, t, h.content.Schedule)
}

// UnpublishEntry takes an entry offline, or plans it.
func (h *Handlers) UnpublishEntry(ctx context.Context, in *UnpublishInput) (*EntryOutput, error) {
	var t content.Transition
	if in.Body != nil {
		t = content.Transition{Revision: in.Body.Revision, UnpublishAt: orZero(in.Body.UnpublishAt)}
	}
	do := h.content.Unpublish
	if !t.UnpublishAt.IsZero() {
		do = h.content.ScheduleUnpublish
	}
	return h.transition(ctx, in.EntryPath, capability.Publish, t, do)
}

// CancelEntrySchedule drops what was planned.
func (h *Handlers) CancelEntrySchedule(ctx context.Context, in *EntryPath) (*EntryOutput, error) {
	return h.transition(ctx, *in, capability.Publish, content.Transition{}, h.content.CancelSchedule)
}

// ArchiveEntry archives an entry; taking an online one offline needs the publish permission too.
func (h *Handlers) ArchiveEntry(ctx context.Context, in *TransitionInput) (*EntryOutput, error) {
	return h.transition(ctx, in.EntryPath, capability.Update, expected(in.Body), h.content.Archive)
}

// UnarchiveEntry makes an archived entry a draft again.
func (h *Handlers) UnarchiveEntry(ctx context.Context, in *TransitionInput) (*EntryOutput, error) {
	return h.transition(ctx, in.EntryPath, capability.Update, expected(in.Body), h.content.Unarchive)
}

// Revision describes a revision of an entry (F-EDIT-04).
type Revision struct {
	Number        int             `json:"number"`
	Reason        string          `json:"reason" doc:"create, update, restore or autosave."`
	BasedOn       int             `json:"based_on,omitempty" doc:"The revision an autosave was made from."`
	SchemaVersion int             `json:"schema_version"`
	Slug          string          `json:"slug"`
	Locale        string          `json:"locale"`
	AuthorKind    string          `json:"author_kind" doc:"user, token, agent, or ai for an approved suggestion."`
	AuthorID      string          `json:"author_id"`
	CreatedAt     time.Time       `json:"created_at"`
	Data          json.RawMessage `json:"data,omitempty" doc:"Absent from lists."`
}

func revisionOf(r content.Revision) Revision {
	return Revision{
		Number: r.Number, Reason: r.Reason, BasedOn: r.BasedOn, SchemaVersion: r.SchemaVersion, Slug: r.Slug, Locale: r.Locale,
		AuthorKind: string(r.Author.Kind), AuthorID: r.Author.ID, CreatedAt: r.CreatedAt, Data: r.Data,
	}
}

// ListRevisionsInput pages through revisions.
type ListRevisionsInput struct {
	EntryPath
	PageSize int    `query:"page[size]" doc:"Revisions per page, 1 to 100. Default: 20."`
	After    string `query:"page[after]" doc:"Opaque cursor from the previous page's page.next."`
}

// ListRevisionsOutput is one page of revisions, without their data.
type ListRevisionsOutput struct {
	Body struct {
		Revisions []Revision `json:"revisions"`
		Page      PageInfo   `json:"page"`
	}
}

// ListRevisions lists an entry's revisions, newest first.
func (h *Handlers) ListRevisions(ctx context.Context, in *ListRevisionsInput) (*ListRevisionsOutput, error) {
	if err := h.authorize(ctx, entriesPermission(in.Collection, capability.Read)); err != nil {
		return nil, err
	}
	before, err := revisionCursor(in.After)
	if err != nil {
		return nil, Problem(ctx, err)
	}
	all, more, err := h.content.Revisions(ctx, in.Collection, in.ID, before, in.PageSize)
	if err != nil {
		return nil, Problem(ctx, err)
	}
	out := &ListRevisionsOutput{}
	out.Body.Revisions = make([]Revision, 0, len(all))
	for _, r := range all {
		r.Data = nil
		out.Body.Revisions = append(out.Body.Revisions, revisionOf(r))
	}
	if more {
		out.Body.Page.Next = strconv.Itoa(all[len(all)-1].Number)
	}
	return out, nil
}

// revisionCursor reads a revision list's cursor, "" for the first page.
func revisionCursor(after string) (int, error) {
	if after == "" {
		return 0, nil
	}
	before, err := strconv.Atoi(after)
	if err != nil || before < 1 {
		return 0, &content.QueryError{Issues: []content.QueryIssue{
			{Pointer: "/page/after", Code: content.CodeInvalidCursor, Detail: "the cursor is invalid: start again from the first page"},
		}}
	}
	return before, nil
}

// RevisionPath names a revision of an entry.
type RevisionPath struct {
	EntryPath
	Revision int `path:"revision" minimum:"1" doc:"Revision number."`
}

// RevisionOutput returns one revision.
type RevisionOutput struct {
	Body Revision
}

// GetRevision returns a revision with its data.
func (h *Handlers) GetRevision(ctx context.Context, in *RevisionPath) (*RevisionOutput, error) {
	if err := h.authorize(ctx, entriesPermission(in.Collection, capability.Read)); err != nil {
		return nil, err
	}
	r, err := h.content.Revision(ctx, in.Collection, in.ID, in.Revision)
	if err != nil {
		return nil, Problem(ctx, err)
	}
	return &RevisionOutput{Body: revisionOf(r)}, nil
}

// CompareRevisionInput names the two versions.
type CompareRevisionInput struct {
	RevisionPath
	Against string `query:"against" doc:"current (default), published, or a revision number."`
}

// Difference is one value that differs between two versions.
type Difference struct {
	Pointer string          `json:"pointer" doc:"JSON Pointer, such as /data/title or /slug."`
	Op      string          `json:"op" doc:"added, removed or changed."`
	From    json.RawMessage `json:"from,omitempty"`
	To      json.RawMessage `json:"to,omitempty"`
}

// CompareRevisionOutput is two versions side by side.
type CompareRevisionOutput struct {
	Body struct {
		From    Revision     `json:"from"`
		To      Revision     `json:"to"`
		Changes []Difference `json:"changes"`
	}
}

// CompareRevision compares a revision with another version of the entry.
func (h *Handlers) CompareRevision(ctx context.Context, in *CompareRevisionInput) (*CompareRevisionOutput, error) {
	if err := h.authorize(ctx, entriesPermission(in.Collection, capability.Read)); err != nil {
		return nil, err
	}
	c, err := h.content.Compare(ctx, in.Collection, in.ID, in.Revision, in.Against)
	if err != nil {
		return nil, Problem(ctx, err)
	}
	out := &CompareRevisionOutput{}
	out.Body.From, out.Body.To = revisionOf(c.From), revisionOf(c.To)
	out.Body.Changes = make([]Difference, len(c.Changes))
	for i, d := range c.Changes {
		out.Body.Changes[i] = Difference(d)
	}
	return out, nil
}

// RestoreRevision writes a revision to the working copy. The style guard of ADR 0042 applies as to any
// write, so a restore cannot bring back values the caller may not write.
func (h *Handlers) RestoreRevision(ctx context.Context, in *RevisionPath) (*EntryOutput, error) {
	if err := h.authorize(ctx, entriesPermission(in.Collection, capability.Update)); err != nil {
		return nil, err
	}
	return entryOutput(ctx)(h.content.Restore(ctx, in.Collection, in.ID, in.Revision, h.checkStyles))
}

// AutosaveInput is the unsaved work of an editor.
type AutosaveInput struct {
	EntryPath
	Body struct {
		EntryBody
		Revision int `json:"revision,omitempty" minimum:"1" doc:"The revision the work started from. Default: the current one."`
	}
}

// AutosaveEntry keeps unsaved work, one autosave per author, without changing the entry.
func (h *Handlers) AutosaveEntry(ctx context.Context, in *AutosaveInput) (*RevisionOutput, error) {
	if err := h.authorize(ctx, entriesPermission(in.Collection, capability.Update)); err != nil {
		return nil, err
	}
	stored, err := h.content.Entry(ctx, in.Collection, in.ID)
	if err != nil {
		return nil, Problem(ctx, err)
	}
	if err := h.checkStyles(ctx, stored.Data, in.Body.Data); err != nil {
		return nil, err
	}
	r, err := h.content.Autosave(ctx, content.Entry{
		Collection: in.Collection, ID: in.ID, Slug: in.Body.Slug, Locale: in.Body.Locale, Data: in.Body.Data,
	}, in.Body.Revision)
	if err != nil {
		return nil, Problem(ctx, err)
	}
	return &RevisionOutput{Body: revisionOf(r)}, nil
}
