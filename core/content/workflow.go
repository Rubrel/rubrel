package content

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/validation"
)

// The publication workflow (F-EDIT-03, ADR 0044). The status describes where the working copy stands;
// whether the public sees the entry is told by its published copy, which only the transitions below
// change. A published entry can therefore be edited, reviewed and scheduled again while its published
// copy stays online.
const (
	Draft     = "draft"
	InReview  = "in_review"
	Scheduled = "scheduled"
	Published = "published"
	Archived  = "archived"
)

// Publication is what is online and what is planned for an entry.
type Publication struct {
	// PublishedRevision is the revision the public sees, 0 when the entry is offline.
	PublishedRevision int
	PublishedAt       *time.Time
	// PublishedSlug and PublishedLocale are where the published copy is, read from the repository.
	PublishedSlug, PublishedLocale string
	// ScheduledRevision is the revision that goes online at PublishAt.
	ScheduledRevision int
	PublishAt         *time.Time
	UnpublishAt       *time.Time
	// ScheduledBy is who planned PublishAt or UnpublishAt: the audit log names them when it happens.
	ScheduledBy audit.Actor
}

// Live reports whether the entry has a published copy.
func (e Entry) Live() bool { return e.Publication.PublishedRevision != 0 }

// HasUnpublishedChanges reports a published entry whose working copy moved on.
func (e Entry) HasUnpublishedChanges() bool {
	return e.Live() && e.Publication.PublishedRevision != e.Revision
}

// Transition names a change of an entry's workflow state.
type Transition struct {
	// Revision, when not 0, is the revision the caller looked at: the transition is refused with
	// ErrConflict if the entry changed since, so nobody approves what they have not seen.
	Revision int
	// PublishAt is when Schedule puts the entry online.
	PublishAt time.Time
	// UnpublishAt takes the entry offline at that time. Zero keeps what was planned.
	UnpublishAt time.Time
}

// step is one transition: the permission it needs and the change it makes to a locked entry.
type step struct {
	action string
	needs  func(e Entry) capability.Action
	apply  func(e *Entry, t Transition, now time.Time) error
}

func needs(a capability.Action) func(Entry) capability.Action {
	return func(Entry) capability.Action { return a }
}

func refuse(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrConflict}, args...)...)
}

// restingStatus is the status of an entry with nothing under way.
func restingStatus(e Entry) string {
	if e.Live() && !e.HasUnpublishedChanges() {
		return Published
	}
	return Draft
}

func takeOffline(e *Entry) {
	e.Publication.PublishedRevision, e.Publication.PublishedAt = 0, nil
}

func clearPublishAt(e *Entry) {
	e.Publication.PublishAt, e.Publication.ScheduledRevision = nil, 0
}

// planUnpublish sets the end of publication, which must be after after. A zero time keeps the planned
// one, which must still be after it: an end date is never dropped or passed by silently.
func planUnpublish(e *Entry, at, after time.Time) error {
	if at.IsZero() {
		if planned := e.Publication.UnpublishAt; planned != nil && !planned.After(after) {
			return fmt.Errorf("%w: the planned unpublishing comes first: cancel it or choose a later one", ErrInvalid)
		}
		return nil
	}
	if !at.After(after) {
		return fmt.Errorf("%w: unpublish_at must be later than the publication", ErrInvalid)
	}
	e.Publication.UnpublishAt = &at
	return nil
}

var (
	submit = step{action: "entries.submit", needs: needs(capability.Update), apply: func(e *Entry, _ Transition, _ time.Time) error {
		if e.Status != Draft && (e.Status != Published || !e.HasUnpublishedChanges()) {
			return refuse("only a draft, or a published entry with changes, can be sent to review")
		}
		e.Status = InReview
		return nil
	}}
	sendBack = backToDraft("entries.return", InReview, "the entry is not in review")
	publish  = step{action: "entries.publish", needs: needs(capability.Publish), apply: func(e *Entry, t Transition, now time.Time) error {
		if e.Status == Archived {
			return refuse("unarchive the entry first")
		}
		if err := planUnpublish(e, t.UnpublishAt, now); err != nil {
			return err
		}
		clearPublishAt(e)
		e.Status = Published
		e.Publication.PublishedRevision, e.Publication.PublishedAt = e.Revision, &now
		return nil
	}}
	schedule = step{action: "entries.schedule", needs: needs(capability.Publish), apply: func(e *Entry, t Transition, now time.Time) error {
		if e.Status == Archived {
			return refuse("unarchive the entry first")
		}
		if !t.PublishAt.After(now) {
			return fmt.Errorf("%w: publish_at must be in the future", ErrInvalid)
		}
		if err := planUnpublish(e, t.UnpublishAt, t.PublishAt); err != nil {
			return err
		}
		e.Status = Scheduled
		e.Publication.PublishAt, e.Publication.ScheduledRevision = &t.PublishAt, e.Revision
		return nil
	}}
	unpublish = step{action: "entries.unpublish", needs: needs(capability.Publish), apply: func(e *Entry, _ Transition, _ time.Time) error {
		if !e.Live() {
			return refuse("the entry is not published")
		}
		takeOffline(e)
		clearPublishAt(e)
		e.Publication.UnpublishAt = nil
		e.Status = Draft
		return nil
	}}
	scheduleUnpublish = step{action: "entries.scheduleUnpublish", needs: needs(capability.Publish), apply: func(e *Entry, t Transition, now time.Time) error {
		after := now
		switch {
		case e.Publication.PublishAt != nil:
			after = *e.Publication.PublishAt
		case !e.Live():
			return refuse("the entry is neither published nor scheduled")
		}
		if t.UnpublishAt.IsZero() {
			return fmt.Errorf("%w: unpublish_at is required", ErrInvalid)
		}
		return planUnpublish(e, t.UnpublishAt, after)
	}}
	cancelSchedule = step{action: "entries.cancelSchedule", needs: needs(capability.Publish), apply: func(e *Entry, _ Transition, _ time.Time) error {
		if e.Publication.PublishAt == nil && e.Publication.UnpublishAt == nil {
			return refuse("nothing is scheduled")
		}
		clearPublishAt(e)
		e.Publication.UnpublishAt = nil
		if e.Status == Scheduled {
			e.Status = restingStatus(*e)
		}
		return nil
	}}
	archive = step{action: "entries.archive", needs: func(e Entry) capability.Action {
		// Archiving takes offline: doing that to anything online or planned is publishing.
		if e.Live() || e.Publication.PublishAt != nil {
			return capability.Publish
		}
		return capability.Update
	}, apply: func(e *Entry, _ Transition, _ time.Time) error {
		if e.Status == Archived {
			return refuse("the entry is already archived")
		}
		takeOffline(e)
		clearPublishAt(e)
		e.Publication.UnpublishAt = nil
		e.Status = Archived
		return nil
	}}
	unarchive = backToDraft("entries.unarchive", Archived, "the entry is not archived")
)

// backToDraft is a step, open to whoever may update, from one status back to draft.
func backToDraft(action, from, refusal string) step {
	return step{action: action, needs: needs(capability.Update), apply: func(e *Entry, _ Transition, _ time.Time) error {
		if e.Status != from {
			return refuse("%s", refusal)
		}
		e.Status = Draft
		return nil
	}}
}

// goesOnline tells the steps that put the working copy online, now or later.
func (st step) goesOnline() bool { return st.action == publish.action || st.action == schedule.action }

// take makes the change of a step, behind the guard of publications. The guard comes last, once the
// caller may publish and the entry can be: it can only refuse more. A scheduled publication is guarded
// when it is scheduled, and goes online as it was then.
func (s *Service) take(ctx context.Context, st step, e *Entry, t Transition) error {
	change := func() error { return st.apply(e, t, s.now()) }
	if s.guard == nil || !st.goesOnline() {
		return change()
	}
	return s.guard(ctx, *e, t, change)
}

// publishable refuses to put online, now or later, images that say nothing to those who cannot see
// them (F-MED-03). Saving a draft is never refused.
func publishable(st step, e Entry) error {
	if !st.goesOnline() {
		return nil
	}
	if err := validation.Alternatives(e.Data); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	return nil
}

// Submit sends a draft to review.
func (s *Service) Submit(ctx context.Context, collection, id string, t Transition) (Entry, error) {
	return s.transition(ctx, collection, id, submit, t)
}

// SendBack returns an entry in review to draft.
func (s *Service) SendBack(ctx context.Context, collection, id string, t Transition) (Entry, error) {
	return s.transition(ctx, collection, id, sendBack, t)
}

// Publish puts the working copy online now.
func (s *Service) Publish(ctx context.Context, collection, id string, t Transition) (Entry, error) {
	return s.transition(ctx, collection, id, publish, t)
}

// Schedule puts the working copy, as it is now, online at t.PublishAt.
func (s *Service) Schedule(ctx context.Context, collection, id string, t Transition) (Entry, error) {
	return s.transition(ctx, collection, id, schedule, t)
}

// Unpublish takes the entry offline now, and cancels what was scheduled.
func (s *Service) Unpublish(ctx context.Context, collection, id string, t Transition) (Entry, error) {
	return s.transition(ctx, collection, id, unpublish, t)
}

// ScheduleUnpublish takes the entry offline at t.UnpublishAt.
func (s *Service) ScheduleUnpublish(ctx context.Context, collection, id string, t Transition) (Entry, error) {
	return s.transition(ctx, collection, id, scheduleUnpublish, t)
}

// CancelSchedule drops the planned publication and unpublishing.
func (s *Service) CancelSchedule(ctx context.Context, collection, id string, t Transition) (Entry, error) {
	return s.transition(ctx, collection, id, cancelSchedule, t)
}

// Archive takes the entry offline and out of the way.
func (s *Service) Archive(ctx context.Context, collection, id string, t Transition) (Entry, error) {
	return s.transition(ctx, collection, id, archive, t)
}

// Unarchive makes an archived entry a draft again.
func (s *Service) Unarchive(ctx context.Context, collection, id string, t Transition) (Entry, error) {
	return s.transition(ctx, collection, id, unarchive, t)
}

// transition runs a step on the entry while the repository holds it locked, so that the permission,
// the expected revision and the change are all about the same state.
func (s *Service) transition(ctx context.Context, collection, id string, st step, t Transition) (Entry, error) {
	if _, err := s.Entry(ctx, collection, id); err != nil {
		return Entry{}, err
	}
	refused := false // recorded once the locked transaction has ended
	var wasLive bool
	e, err := s.repo.ChangeEntry(ctx, id, func(e Entry) (Entry, audit.Event, error) {
		wasLive = e.Live()
		if err := permit(ctx, e.Collection, st.needs(e), e.AuthorID); err != nil {
			refused = st.needs(e) == capability.Publish
			return e, audit.Event{}, err
		}
		if t.Revision != 0 && t.Revision != e.Revision {
			return e, audit.Event{}, refuse("the entry is at revision %d, not %d: read it again", e.Revision, t.Revision)
		}
		if err := publishable(st, e); err != nil {
			return e, audit.Event{}, err
		}
		if err := s.take(ctx, st, &e, t); err != nil {
			return e, audit.Event{}, err
		}
		e.Publication.ScheduledBy = audit.Actor{}
		if e.Publication.PublishAt != nil || e.Publication.UnpublishAt != nil {
			e.Publication.ScheduledBy = actorOf(ctx)
		}
		return e, event(ctx, st.action, e.Collection, e.ID, detailOf(e)), nil
	})
	if refused {
		s.Refused(ctx, collection, id, st.action)
	}
	return rulesOf(ctx, collection).entry(e), s.visibilityChanged(ctx, err, e, st.action, wasLive)
}

func detailOf(e Entry) map[string]any {
	d := map[string]any{"revision": e.Revision, "status": e.Status}
	if e.Publication.PublishAt != nil {
		d["publish_at"] = e.Publication.PublishAt
	}
	if e.Publication.UnpublishAt != nil {
		d["unpublish_at"] = e.Publication.UnpublishAt
	}
	return d
}

// visibilityChanged purges what showed the entry, and the lists of its collection (ADR 0012).
func (s *Service) visibilityChanged(ctx context.Context, err error, e Entry, action string, wasLive bool) error {
	// The slug that matters is the published copy's: a scheduled one can differ from the working copy's.
	slug, locale := cmp.Or(e.Publication.PublishedSlug, e.Slug), cmp.Or(e.Publication.PublishedLocale, e.Locale)
	return s.changed(ctx, err, Change{Collection: e.Collection, EntryID: e.ID, Slug: slug, Locale: locale, Listing: true,
		Action: action, Offline: wasLive && !e.Live()})
}

// errNotDue ends a scheduled change another instance, or a person, got to first.
var errNotDue = errors.New("not due")

// RunDue applies every scheduled publication and unpublishing whose time has come, and returns how
// many entries changed. One entry that fails does not hold back the others. It is safe to run on
// several instances at once: each entry is checked again while locked.
func (s *Service) RunDue(ctx context.Context) (int, error) {
	ids, err := s.repo.DueEntries(ctx, s.now())
	if err != nil {
		return 0, err
	}
	var done int
	var failures []error
	for _, id := range ids {
		switch err := s.runDue(ctx, id); {
		case err == nil:
			done++
		case !errors.Is(err, errNotDue) && !errors.Is(err, ErrNotFound):
			failures = append(failures, fmt.Errorf("entry %s: %w", id, err))
		}
	}
	return done, errors.Join(failures...)
}

func (s *Service) runDue(ctx context.Context, id string) error {
	err := s.applyDue(ctx, id, s.publishDue)
	if errors.Is(err, ErrConflict) {
		// Another entry is online at this slug. Retrying for ever would help nobody: drop the
		// schedule, say so in the audit log, and leave the entry for a person.
		return errors.Join(err, s.applyDue(ctx, id, dropSchedule))
	}
	return err
}

// dueChange changes a locked entry whose time has come and names what it did.
type dueChange func(e *Entry, now time.Time) (action string, err error)

func (s *Service) applyDue(ctx context.Context, id string, change dueChange) error {
	var did string
	var wasLive bool
	e, err := s.repo.ChangeEntry(ctx, id, func(e Entry) (Entry, audit.Event, error) {
		by := e.Publication.ScheduledBy
		wasLive = e.Live()
		action, err := change(&e, s.now())
		did = action
		if err != nil {
			return e, audit.Event{}, err
		}
		if e.Publication.PublishAt == nil && e.Publication.UnpublishAt == nil {
			e.Publication.ScheduledBy = audit.Actor{}
		}
		ev := event(ctx, action, e.Collection, e.ID, detailOf(e))
		ev.Actor = by
		return e, ev, nil
	})
	return s.visibilityChanged(ctx, err, e, did, wasLive)
}

func (s *Service) publishDue(e *Entry, now time.Time) (string, error) {
	p := &e.Publication
	action := ""
	if p.PublishAt != nil && !p.PublishAt.After(now) {
		action = "entries.publish"
		p.PublishedRevision, p.PublishedAt = p.ScheduledRevision, p.PublishAt
		clearPublishAt(e)
		e.Status = Published
	}
	if p.UnpublishAt != nil && !p.UnpublishAt.After(now) {
		action = "entries.unpublish"
		takeOffline(e)
		p.UnpublishAt = nil
		if e.Status == Published {
			e.Status = Draft
		}
	}
	if action == "" {
		return "", errNotDue
	}
	return action, nil
}

func dropSchedule(e *Entry, _ time.Time) (string, error) {
	if e.Publication.PublishAt == nil {
		return "", errNotDue
	}
	clearPublishAt(e)
	e.Status = Draft
	return "entries.schedule.failed", nil
}
