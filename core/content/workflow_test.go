package content_test

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/content/postgres"
	"github.com/rubrel/rubrel/core/database"
	"github.com/rubrel/rubrel/core/database/databasetest"
	"github.com/rubrel/rubrel/core/permission"
	"github.com/rubrel/rubrel/core/validation"
)

// The publication workflow (F-EDIT-03, F-EDIT-04, ADR 0044) on PostgreSQL, with the permissions of
// ADR 0013 applied to the principal of the context.

type flow struct {
	t       *testing.T
	service *content.Service
	db      *database.Pool
	now     time.Time
	changes []content.Change
}

func newFlow(t *testing.T) *flow {
	t.Helper()
	db := databasetest.Open(t)
	if err := database.Migrate(t.Context(), db); err != nil {
		t.Fatalf("Migrate() = %v", err)
	}
	f := &flow{t: t, db: db, now: time.Now().UTC().Truncate(time.Second)}
	f.service = content.NewService(postgres.NewRepository(db),
		content.WithClock(func() time.Time { return f.now }),
		content.WithOnChange(func(_ context.Context, c content.Change) { f.changes = append(f.changes, c) }))
	schema := json.RawMessage(`{"type": "object", "required": ["title"], "properties": {"title": {"type": "string"}}}`)
	if _, err := f.service.CreateCollection(t.Context(), content.Collection{Handle: "news", Name: "News"}, schema); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *flow) create(ctx context.Context, slug, title string) content.Entry {
	f.t.Helper()
	e, err := f.service.CreateEntry(ctx, content.Entry{Collection: "news", Slug: slug, Data: doc(title)})
	if err != nil {
		f.t.Fatalf("CreateEntry(%s) = %v", slug, err)
	}
	return e
}

func (f *flow) edit(ctx context.Context, e content.Entry, title string) content.Entry {
	f.t.Helper()
	out, err := f.service.UpdateEntry(ctx, content.Entry{Collection: "news", ID: e.ID, Data: doc(title)})
	if err != nil {
		f.t.Fatalf("UpdateEntry() = %v", err)
	}
	return out
}

func (f *flow) must(e content.Entry, err error) content.Entry {
	f.t.Helper()
	if err != nil {
		f.t.Fatal(err)
	}
	return e
}

// F-EXT-03, ADR 0100: the guard of publications is asked before an entry goes online, now or later, and for
// nothing else; refusing leaves no trace, and a scheduled publication was guarded when it was scheduled.
func TestTheGuardOfPublications(t *testing.T) {
	f := newFlow(t)
	ctx := t.Context()
	errNo := errors.New("not today")
	var asked []string
	refuses := true
	content.WithPublicationGuard(func(_ context.Context, e content.Entry, tr content.Transition, publish func() error) error {
		asked = append(asked, fmt.Sprintf("%s %s %t", e.Slug, title(e.Data), tr.PublishAt.IsZero()))
		if refuses {
			return errNo
		}
		return publish()
	})(f.service)
	e := f.create(ctx, "a", "One")
	before := len(f.audited())
	later := content.Transition{PublishAt: f.now.Add(time.Hour)}
	for name, publish := range map[string]func() (content.Entry, error){
		"publish":  func() (content.Entry, error) { return f.service.Publish(ctx, "news", e.ID, content.Transition{}) },
		"schedule": func() (content.Entry, error) { return f.service.Schedule(ctx, "news", e.ID, later) },
	} {
		if _, err := publish(); !errors.Is(err, errNo) {
			t.Errorf("%s = %v", name, err)
		}
	}
	if got := f.must(f.service.Entry(ctx, "news", e.ID)); !state(got, content.Draft, 0) || len(f.audited()) != before || len(asked) != 2 {
		t.Errorf("after two refusals: %+v, asked %v", got, asked)
	}
	refuses = false
	f.must(f.service.Submit(ctx, "news", e.ID, content.Transition{}))
	f.must(f.service.Schedule(ctx, "news", e.ID, later))
	f.now = later.PublishAt
	if n, err := f.service.RunDue(ctx); n != 1 || err != nil || f.online(e.ID) != "One" {
		t.Errorf("RunDue() = %d, %v; online %q", n, err, f.online(e.ID))
	}
	f.must(f.service.Unpublish(ctx, "news", e.ID, content.Transition{}))
	if len(asked) != 3 || asked[2] != "a One false" {
		t.Errorf("asked %v", asked)
	}
}

// online is the title of the published copy, "" while the entry is offline.
func (f *flow) online(id string) string {
	f.t.Helper()
	page, err := f.service.PublishedEntries(f.t.Context(), "news", content.QueryParams{Filter: `{"id": "` + id + `"}`})
	if err != nil {
		f.t.Fatal(err)
	}
	if len(page.Entries) == 0 {
		return ""
	}
	return title(page.Entries[0].Data)
}

func (f *flow) audited() []string {
	f.t.Helper()
	rows, err := f.db.Query(f.t.Context(), `SELECT action FROM audit_log ORDER BY id`)
	if err != nil {
		f.t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var action string
		if err := rows.Scan(&action); err != nil {
			f.t.Fatal(err)
		}
		out = append(out, action)
	}
	return out
}

func doc(title string) json.RawMessage {
	b, _ := json.Marshal(map[string]string{"title": title})
	return b
}

func title(data json.RawMessage) string {
	var d struct{ Title string }
	_ = json.Unmarshal(data, &d)
	return d.Title
}

func state(e content.Entry, status string, online int) bool {
	return e.Status == status && e.Publication.PublishedRevision == online
}

func TestADraftIsOnlineOnlyOncePublished(t *testing.T) {
	f := newFlow(t)
	ctx := t.Context()
	e := f.create(ctx, "a", "One")
	if e.Status != content.Draft || e.Revision != 1 || e.Live() || f.online(e.ID) != "" {
		t.Fatalf("a new entry = %+v, want an offline draft at revision 1", e)
	}
	e = f.must(f.service.Submit(ctx, "news", e.ID, content.Transition{}))
	e = f.must(f.service.SendBack(ctx, "news", e.ID, content.Transition{}))
	e = f.must(f.service.Submit(ctx, "news", e.ID, content.Transition{}))
	e = f.must(f.service.Publish(ctx, "news", e.ID, content.Transition{Revision: 1}))
	if !state(e, content.Published, 1) || f.online(e.ID) != "One" || e.HasUnpublishedChanges() {
		t.Fatalf("published = %+v", e)
	}

	e = f.edit(ctx, e, "Two")
	if !state(e, content.Published, 1) || !e.HasUnpublishedChanges() || f.online(e.ID) != "One" {
		t.Fatalf("an edit must not reach the public: %+v, online %q", e, f.online(e.ID))
	}
	if _, err := f.service.Publish(ctx, "news", e.ID, content.Transition{Revision: 1}); !errors.Is(err, content.ErrConflict) {
		t.Fatalf("publishing a revision that is no longer current = %v, want ErrConflict", err)
	}
	e = f.must(f.service.Submit(ctx, "news", e.ID, content.Transition{}))
	if !state(e, content.InReview, 1) || f.online(e.ID) != "One" {
		t.Fatalf("a published entry in review stays online: %+v", e)
	}
	e = f.must(f.service.Publish(ctx, "news", e.ID, content.Transition{}))
	if f.online(e.ID) != "Two" {
		t.Fatalf("online %q, want Two", f.online(e.ID))
	}
	takeOfflineAndArchive(f, ctx, e)
}

// Unpublishing purges, archiving and unarchiving bring the entry back as a draft, all audited.
func takeOfflineAndArchive(f *flow, ctx context.Context, e content.Entry) {
	t := f.t
	t.Helper()
	f.changes = nil
	e = f.must(f.service.Unpublish(ctx, "news", e.ID, content.Transition{}))
	if !state(e, content.Draft, 0) || f.online(e.ID) != "" {
		t.Fatalf("unpublished = %+v", e)
	}
	want := content.Change{Collection: "news", EntryID: e.ID, Slug: "a", Locale: "en", Listing: true, Action: "entries.unpublish", Offline: true}
	if !slices.Equal(f.changes, []content.Change{want}) {
		t.Fatalf("changes %+v, want %+v", f.changes, want)
	}
	e = f.must(f.service.Archive(ctx, "news", e.ID, content.Transition{}))
	e = f.must(f.service.Unarchive(ctx, "news", e.ID, content.Transition{}))
	if e.Status != content.Draft {
		t.Fatalf("unarchived = %+v", e)
	}
	got := f.audited()
	for _, action := range []string{"entries.create", "entries.submit", "entries.return", "entries.publish", "entries.update", "entries.unpublish", "entries.archive", "entries.unarchive"} {
		if !slices.Contains(got, action) {
			t.Errorf("no audit line for %s in %v", action, got)
		}
	}
}

func TestTransitionsThatMakeNoSenseAreRefused(t *testing.T) {
	f := newFlow(t)
	ctx := t.Context()
	draft := f.create(ctx, "a", "A")
	archived := f.create(ctx, "b", "B")
	f.must(f.service.Archive(ctx, "news", archived.ID, content.Transition{}))
	review := f.create(ctx, "c", "C")
	f.must(f.service.Submit(ctx, "news", review.ID, content.Transition{}))
	online := f.create(ctx, "d", "D")
	f.must(f.service.Publish(ctx, "news", online.ID, content.Transition{}))
	later := f.now.Add(time.Hour)

	type transition func(context.Context, string, string, content.Transition) (content.Entry, error)
	s := f.service
	cases := []struct {
		name string
		do   transition
		id   string
		t    content.Transition
		want error
	}{
		{"return a draft", s.SendBack, draft.ID, content.Transition{}, content.ErrConflict},
		{"submit twice", s.Submit, review.ID, content.Transition{}, content.ErrConflict},
		{"submit without changes", s.Submit, online.ID, content.Transition{}, content.ErrConflict},
		{"publish archived", s.Publish, archived.ID, content.Transition{}, content.ErrConflict},
		{"schedule archived", s.Schedule, archived.ID, content.Transition{PublishAt: later}, content.ErrConflict},
		{"archive twice", s.Archive, archived.ID, content.Transition{}, content.ErrConflict},
		{"unarchive a draft", s.Unarchive, draft.ID, content.Transition{}, content.ErrConflict},
		{"unpublish a draft", s.Unpublish, draft.ID, content.Transition{}, content.ErrConflict},
		{"cancel nothing", s.CancelSchedule, draft.ID, content.Transition{}, content.ErrConflict},
		{"end what is not online", s.ScheduleUnpublish, draft.ID, content.Transition{UnpublishAt: later}, content.ErrConflict},
		{"end without a date", s.ScheduleUnpublish, online.ID, content.Transition{}, content.ErrInvalid},
		{"end in the past", s.ScheduleUnpublish, online.ID, content.Transition{UnpublishAt: f.now}, content.ErrInvalid},
		{"schedule in the past", s.Schedule, draft.ID, content.Transition{PublishAt: f.now}, content.ErrInvalid},
		{"end before the start", s.Schedule, draft.ID, content.Transition{PublishAt: later, UnpublishAt: later}, content.ErrInvalid},
		{"publish with a past end", s.Publish, draft.ID, content.Transition{UnpublishAt: f.now}, content.ErrInvalid},
		{"unknown entry", s.Publish, "not-an-id", content.Transition{}, content.ErrNotFound},
	}
	for _, tc := range cases {
		if _, err := tc.do(ctx, "news", tc.id, tc.t); !errors.Is(err, tc.want) {
			t.Errorf("%s = %v, want %v", tc.name, err, tc.want)
		}
	}
}

func TestScheduledPublicationAndUnpublishing(t *testing.T) {
	f := newFlow(t)
	ctx := t.Context()
	e := f.create(ctx, "a", "Approved")
	at, end := f.now.Add(time.Hour), f.now.Add(2*time.Hour)
	e = f.must(f.service.Schedule(ctx, "news", e.ID, content.Transition{PublishAt: at, UnpublishAt: end}))
	// An edit after the approval does not go online with it.
	e = f.edit(ctx, e, "Later edit")
	if e.Status != content.Scheduled || e.Publication.ScheduledRevision != 1 {
		t.Fatalf("scheduled and edited = %+v", e)
	}
	if n, err := f.service.RunDue(ctx); n != 0 || err != nil || f.online(e.ID) != "" {
		t.Fatalf("RunDue() before the time = %d, %v", n, err)
	}
	f.now = at
	if n, err := f.service.RunDue(ctx); n != 1 || err != nil {
		t.Fatalf("RunDue() = %d, %v", n, err)
	}
	e = f.must(f.service.Entry(ctx, "news", e.ID))
	if !state(e, content.Published, 1) || f.online(e.ID) != "Approved" || !e.HasUnpublishedChanges() {
		t.Fatalf("after its time = %+v, online %q", e, f.online(e.ID))
	}
	f.now = end
	if n, err := f.service.RunDue(ctx); n != 1 || err != nil {
		t.Fatalf("RunDue() at the end = %d, %v", n, err)
	}
	e = f.must(f.service.Entry(ctx, "news", e.ID))
	if !state(e, content.Draft, 0) || e.Publication.UnpublishAt != nil || f.online(e.ID) != "" {
		t.Fatalf("after its end = %+v", e)
	}
	if got := f.audited(); !slices.Contains(got, "entries.publish") || got[len(got)-1] != "entries.unpublish" {
		t.Fatalf("audit %v", got)
	}

}

func TestAPublicationMissedEntirelyEndsOffline(t *testing.T) {
	f := newFlow(t)
	ctx := t.Context()
	e := f.create(ctx, "a", "A")
	e = f.must(f.service.Schedule(ctx, "news", e.ID, content.Transition{PublishAt: f.now.Add(time.Minute), UnpublishAt: f.now.Add(time.Hour)}))
	f.now = f.now.Add(24 * time.Hour)
	if n, err := f.service.RunDue(ctx); n != 1 || err != nil || f.online(e.ID) != "" {
		t.Fatalf("RunDue() past both times = %d, %v", n, err)
	}
}

func TestPlannedEndsAreKeptUntilCancelled(t *testing.T) {
	f := newFlow(t)
	ctx := t.Context()
	e := f.create(ctx, "a", "A")
	end := f.now.Add(2 * time.Hour)
	f.must(f.service.Publish(ctx, "news", e.ID, content.Transition{}))
	f.must(f.service.ScheduleUnpublish(ctx, "news", e.ID, content.Transition{UnpublishAt: end}))
	e = f.edit(ctx, e, "B")
	e = f.must(f.service.Publish(ctx, "news", e.ID, content.Transition{}))
	if e.Publication.UnpublishAt == nil || !e.Publication.UnpublishAt.Equal(end) {
		t.Fatalf("republishing dropped the planned end: %+v", e.Publication)
	}
	if _, err := f.service.Schedule(ctx, "news", e.ID, content.Transition{PublishAt: end.Add(time.Hour)}); !errors.Is(err, content.ErrInvalid) {
		t.Fatalf("scheduling past the planned end = %v, want ErrInvalid", err)
	}
	e = f.must(f.service.Schedule(ctx, "news", e.ID, content.Transition{PublishAt: f.now.Add(time.Hour)}))
	f.must(f.service.ScheduleUnpublish(ctx, "news", e.ID, content.Transition{UnpublishAt: end.Add(time.Hour)}))
	e = f.must(f.service.CancelSchedule(ctx, "news", e.ID, content.Transition{}))
	if !state(e, content.Published, e.Revision) || e.Publication.PublishAt != nil || e.Publication.UnpublishAt != nil || e.Publication.ScheduledBy.ID != "" {
		t.Fatalf("cancelled = %+v", e)
	}
	// Unpublishing also drops a scheduled update, which would bring the entry back.
	f.must(f.service.Schedule(ctx, "news", e.ID, content.Transition{PublishAt: f.now.Add(time.Hour)}))
	e = f.must(f.service.Unpublish(ctx, "news", e.ID, content.Transition{}))
	if e.Publication.PublishAt != nil || e.Status != content.Draft {
		t.Fatalf("unpublished = %+v", e)
	}
}

func TestAScheduleThatCannotBeAppliedIsDroppedAndDoesNotBlockOthers(t *testing.T) {
	f := newFlow(t)
	ctx := t.Context()
	first := f.create(ctx, "taken", "First")
	f.must(f.service.Publish(ctx, "news", first.ID, content.Transition{}))
	if _, err := f.service.UpdateEntry(ctx, content.Entry{Collection: "news", ID: first.ID, Slug: "moved", Data: doc("First")}); err != nil {
		t.Fatal(err)
	}
	second := f.create(ctx, "taken", "Second")
	other := f.create(ctx, "free", "Other")
	at := content.Transition{PublishAt: f.now.Add(time.Minute)}
	f.must(f.service.Schedule(ctx, "news", second.ID, at))
	f.must(f.service.Schedule(ctx, "news", other.ID, at))
	f.now = f.now.Add(time.Hour)
	n, err := f.service.RunDue(ctx)
	if n != 1 || !errors.Is(err, content.ErrConflict) || !strings.Contains(err.Error(), second.ID) {
		t.Fatalf("RunDue() = %d, %v; want one published and the conflict of the other", n, err)
	}
	got := f.must(f.service.Entry(ctx, "news", second.ID))
	if got.Status != content.Draft || got.Publication.PublishAt != nil {
		t.Fatalf("the failed schedule = %+v, want a draft", got)
	}
	if !slices.Contains(f.audited(), "entries.schedule.failed") {
		t.Errorf("audit %v", f.audited())
	}
	if n, err := f.service.RunDue(ctx); n != 0 || err != nil {
		t.Fatalf("RunDue() again = %d, %v", n, err)
	}
	// Publishing by hand reports the same conflict.
	if _, err := f.service.Publish(ctx, "news", second.ID, content.Transition{}); !errors.Is(err, content.ErrConflict) {
		t.Fatalf("Publish() on a taken slug = %v", err)
	}
}

// ADR 0012: a scheduled revision goes online at its own slug, which caches must forget.
func TestAScheduledPublicationPurgesThePublishedSlug(t *testing.T) {
	f := newFlow(t)
	ctx := t.Context()
	e := f.create(ctx, "approved", "A")
	f.must(f.service.Schedule(ctx, "news", e.ID, content.Transition{PublishAt: f.now.Add(time.Minute)}))
	if _, err := f.service.UpdateEntry(ctx, content.Entry{Collection: "news", ID: e.ID, Slug: "renamed", Data: doc("B")}); err != nil {
		t.Fatal(err)
	}
	f.now, f.changes = f.now.Add(time.Hour), nil
	if n, err := f.service.RunDue(ctx); n != 1 || err != nil {
		t.Fatalf("RunDue() = %d, %v", n, err)
	}
	if len(f.changes) != 1 || f.changes[0].Slug != "approved" {
		t.Fatalf("changes %+v, want the published slug", f.changes)
	}
}

// ADR 0077: a change names what it did, which webhooks tell; archiving what was online is offline too.
func TestChangesNameWhatTheyDid(t *testing.T) {
	f := newFlow(t)
	ctx := t.Context()
	e := f.create(ctx, "a", "A")
	f.changes = nil
	e = f.must(f.service.Submit(ctx, "news", e.ID, content.Transition{}))
	e = f.must(f.service.SendBack(ctx, "news", e.ID, content.Transition{}))
	e = f.must(f.service.Publish(ctx, "news", e.ID, content.Transition{}))
	f.must(f.service.Archive(ctx, "news", e.ID, content.Transition{}))
	var got []string
	for _, c := range f.changes {
		got = append(got, c.Action+fmt.Sprint(c.Offline))
	}
	if want := []string{"entries.submitfalse", "entries.returnfalse", "entries.publishfalse", "entries.archivetrue"}; !slices.Equal(got, want) {
		t.Errorf("actions %v, want %v", got, want)
	}
	// A scheduled unpublishing is told as what it is.
	e = f.must(f.service.Unarchive(ctx, "news", e.ID, content.Transition{}))
	e = f.must(f.service.Publish(ctx, "news", e.ID, content.Transition{}))
	f.must(f.service.ScheduleUnpublish(ctx, "news", e.ID, content.Transition{UnpublishAt: f.now.Add(time.Minute)}))
	f.now, f.changes = f.now.Add(time.Hour), nil
	if n, err := f.service.RunDue(ctx); n != 1 || err != nil {
		t.Fatalf("RunDue() = %d, %v", n, err)
	}
	if len(f.changes) != 1 || f.changes[0].Action != "entries.unpublish" || !f.changes[0].Offline {
		t.Errorf("changes %+v, want a scheduled unpublishing", f.changes)
	}
}

func TestPublishDueAppliesWhatIsDueAndSurvivesAFailure(t *testing.T) {
	f := newFlow(t)
	ctx := t.Context()
	e := f.create(ctx, "a", "A")
	f.must(f.service.Schedule(ctx, "news", e.ID, content.Transition{PublishAt: f.now.Add(time.Minute)}))
	f.now = f.now.Add(time.Hour)
	if err := f.service.PublishDue(ctx); err != nil || f.online(e.ID) == "" {
		t.Fatalf("PublishDue() = %v, the entry is online as %q", err, f.online(e.ID))
	}
	// A database that is gone is logged, not fatal.
	f.db.Close()
	if err := f.service.PublishDue(ctx); err != nil {
		t.Fatalf("PublishDue() without a database = %v, want it logged", err)
	}
	if _, err := f.service.RunDue(ctx); err == nil {
		t.Fatal("RunDue() without a database succeeded")
	}
}

func TestRevisionsAreListedComparedAndRestored(t *testing.T) {
	f := newFlow(t)
	ctx := t.Context()
	e := f.create(ctx, "a", "One")
	f.must(f.service.Publish(ctx, "news", e.ID, content.Transition{}))
	if _, err := f.service.UpdateEntry(ctx, content.Entry{Collection: "news", ID: e.ID, Slug: "b",
		Data: json.RawMessage(`{"title": "Two", "tags": ["x"], "seo": {"description": "d"}}`)}); err != nil {
		t.Fatal(err)
	}
	c, err := f.service.Compare(ctx, "news", e.ID, 1, "")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, d := range c.Changes {
		got = append(got, d.Op+" "+d.Pointer)
	}
	want := []string{"changed /slug", "added /data/seo", "added /data/tags", "changed /data/title"}
	if !slices.Equal(got, want) || c.From.Number != 1 || c.To.Number != 2 {
		t.Fatalf("changes %v, want %v", got, want)
	}
	if c, err = f.service.Compare(ctx, "news", e.ID, 2, content.AgainstPublished); err != nil || c.To.Number != 1 {
		t.Fatalf("Compare(published) = %+v, %v", c.To, err)
	}
	if c.Changes[1].Op != content.DiffRemoved {
		t.Fatalf("changes %+v", c.Changes)
	}
	if c, err = f.service.Compare(ctx, "news", e.ID, 2, "2"); err != nil || len(c.Changes) != 0 {
		t.Fatalf("Compare(itself) = %+v, %v", c.Changes, err)
	}
	for against, want := range map[string]error{"x": content.ErrInvalidQuery, "9": content.ErrNotFound} {
		if _, err := f.service.Compare(ctx, "news", e.ID, 1, against); !errors.Is(err, want) {
			t.Errorf("Compare(%s) = %v, want %v", against, err, want)
		}
	}
	if _, err := f.service.Compare(ctx, "news", e.ID, 9, ""); !errors.Is(err, content.ErrNotFound) {
		t.Errorf("Compare(9, current) = %v", err)
	}

	restoreAndList(f, ctx, e)
}

// A restore is a new revision of the working copy; the published copy stays.
func restoreAndList(f *flow, ctx context.Context, e content.Entry) {
	t := f.t
	t.Helper()
	f.now = f.now.Add(time.Minute)
	refused := errors.New("refused by the guard")
	if _, err := f.service.Restore(ctx, "news", e.ID, 1, func(context.Context, json.RawMessage, json.RawMessage) error { return refused }); !errors.Is(err, refused) {
		t.Fatalf("Restore() past its guard = %v", err)
	}
	restored := f.must(f.service.Restore(ctx, "news", e.ID, 1, nil))
	if restored.Revision != 3 || restored.Slug != "a" || title(restored.Data) != "One" || f.online(e.ID) != "One" {
		t.Fatalf("restored = %+v", restored)
	}
	if _, err := f.service.Restore(ctx, "news", e.ID, 9, nil); !errors.Is(err, content.ErrNotFound) {
		t.Errorf("Restore(9) = %v", err)
	}
	all, more, err := f.service.Revisions(ctx, "news", e.ID, 0, 2)
	if err != nil || !more || len(all) != 2 || all[0].Reason != content.RevisionRestore || all[1].Number != 2 {
		t.Fatalf("Revisions() = %+v, %v, %v", all, more, err)
	}
	all, more, err = f.service.Revisions(ctx, "news", e.ID, all[1].Number, 0)
	if err != nil || more || len(all) != 1 || all[0].Reason != content.RevisionCreate || all[0].Author.ID != "system" {
		t.Fatalf("older revisions = %+v, %v, %v", all, more, err)
	}
	if _, _, err := f.service.Revisions(ctx, "news", e.ID, 0, 1000); !errors.Is(err, content.ErrInvalidQuery) {
		t.Errorf("Revisions(size 1000) = %v", err)
	}
	if _, _, err := f.service.Revisions(ctx, "news", "nope", 0, 0); !errors.Is(err, content.ErrNotFound) {
		t.Errorf("Revisions(nope) = %v", err)
	}
	if _, err := f.service.Revision(ctx, "news", "nope", 1); !errors.Is(err, content.ErrNotFound) {
		t.Errorf("Revision(nope) = %v", err)
	}
}

func TestARevisionMustFitWhatItIsUsedFor(t *testing.T) {
	f := newFlow(t)
	ctx := t.Context()
	e := f.create(ctx, "a", "One")
	// Never published: there is nothing to compare with.
	other := f.create(ctx, "c", "C")
	if _, err := f.service.Compare(ctx, "news", other.ID, 1, content.AgainstPublished); !errors.Is(err, content.ErrNotFound) {
		t.Errorf("Compare(published) of a draft = %v", err)
	}
	// Restored data must still fit the schema.
	tighten(t, f.db, "news", 1, `{"type": "object", "required": ["summary"]}`)
	if _, err := f.service.Restore(ctx, "news", e.ID, 1, nil); !errors.Is(err, content.ErrInvalid) {
		t.Errorf("Restore() against a newer schema = %v, want ErrInvalid", err)
	}
}

func TestAutosaveKeepsWorkWithoutTouchingTheEntry(t *testing.T) {
	f := newFlow(t)
	ctx := t.Context()
	e := f.create(ctx, "a", "Saved")
	f.must(f.service.Publish(ctx, "news", e.ID, content.Transition{}))
	// Half-written work does not fit the schema, and is kept all the same.
	r, err := f.service.Autosave(ctx, content.Entry{Collection: "news", ID: e.ID, Data: json.RawMessage(`{"body": "half"}`)}, 0)
	if err != nil || r.Number != 2 || r.BasedOn != 1 || r.Reason != content.RevisionAutosave {
		t.Fatalf("Autosave() = %+v, %v", r, err)
	}
	r, err = f.service.Autosave(ctx, content.Entry{Collection: "news", ID: e.ID, Slug: "b", Data: json.RawMessage(`{"body": "more"}`)}, 1)
	if err != nil || r.Number != 2 || r.Slug != "b" {
		t.Fatalf("second Autosave() = %+v, %v", r, err)
	}
	got := f.must(f.service.Entry(ctx, "news", e.ID))
	if got.Revision != 1 || title(got.Data) != "Saved" || f.online(e.ID) != "Saved" {
		t.Fatalf("the entry after autosaves = %+v", got)
	}
	if n := len(slices.DeleteFunc(f.audited(), func(a string) bool { return a != "entries.autosave" })); n != 1 {
		t.Errorf("%d audit lines for autosaves, want the first only", n)
	}
	// The next save is numbered after the autosave.
	if got = f.edit(ctx, got, "Next"); got.Revision != 3 {
		t.Fatalf("revision after an autosave = %d, want 3", got.Revision)
	}
	for _, data := range []string{`[1]`, `null`, `{`} {
		if _, err := f.service.Autosave(ctx, content.Entry{Collection: "news", ID: e.ID, Data: json.RawMessage(data)}, 0); !errors.Is(err, content.ErrInvalid) {
			t.Errorf("Autosave(%s) = %v, want ErrInvalid", data, err)
		}
	}
	if _, err := f.service.Autosave(ctx, content.Entry{Collection: "news", ID: "nope", Data: doc("x")}, 0); !errors.Is(err, content.ErrNotFound) {
		t.Errorf("Autosave(nope) = %v", err)
	}
}

func TestDeletingAnEntryTakesItOffline(t *testing.T) {
	f := newFlow(t)
	ctx := t.Context()
	e := f.create(ctx, "a", "A")
	f.must(f.service.Publish(ctx, "news", e.ID, content.Transition{}))
	if err := f.service.DeleteEntry(ctx, "news", e.ID); err != nil {
		t.Fatal(err)
	}
	if f.online(e.ID) != "" {
		t.Fatal("a deleted entry is still online")
	}
	if err := f.service.DeleteEntry(ctx, "news", e.ID); !errors.Is(err, content.ErrNotFound) {
		t.Fatalf("DeleteEntry() twice = %v", err)
	}
}

// callers authenticates principals of each kind through the token service, as a request would.
type callers struct{ sets map[string]*permission.Set }

func (c callers) For(_ context.Context, userID string) (*permission.Set, error) {
	return c.sets[userID], nil
}
func (callers) RolesOf(context.Context, string) ([]permission.Role, error) { return nil, nil }

type oneToken struct {
	auth.TokenStore
	credential auth.Credential
}

func (o oneToken) CredentialByHash(context.Context, []byte) (auth.Credential, error) {
	return o.credential, nil
}
func (oneToken) UseToken(context.Context, string, time.Time, netip.Addr, audit.Event) error {
	return nil
}

func grants(scope permission.Scope, actions ...capability.Action) *permission.Set {
	role := permission.Role{Handle: "r", Name: "R"}
	for _, a := range actions {
		role.Grants = append(role.Grants, permission.Grant{Permission: capability.Permission{Resource: "entries", Qualifier: "news", Action: a}, Scope: scope})
	}
	return permission.Compile(role)
}

func user(ctx context.Context, id string, set *permission.Set) context.Context {
	return auth.WithPrincipal(ctx, auth.UserPrincipal(id, set))
}

// token returns ctx carrying a token of kind owned by a user holding set.
func token(t *testing.T, ctx context.Context, kind auth.Kind, owner string, set *permission.Set) context.Context {
	t.Helper()
	// A well-formed token, and the hash the store would hold for it.
	raw := "rbl_" + string(kind) + "_" + strings.Repeat("a", 52)
	hash := sha256.Sum256([]byte(raw))
	store := oneToken{credential: auth.Credential{Token: auth.Token{ID: "t-" + string(kind), Kind: kind, OwnerID: owner}, Hash: hash[:]}}
	service := auth.NewService(store, callers{sets: map[string]*permission.Set{owner: set}})
	p, err := service.Authenticate(ctx, raw, netip.Addr{})
	if err != nil {
		t.Fatalf("Authenticate() = %v", err)
	}
	return auth.WithPrincipal(ctx, p)
}

var everything = []capability.Action{capability.Read, capability.Create, capability.Update, capability.Publish, capability.Delete}

// ADR 0016: an agent never publishes, even granted everything, and what it writes never reaches the
// public by itself.
func TestAnAgentNeverPublishes(t *testing.T) {
	f := newFlow(t)
	editor := user(t.Context(), "editor", grants(permission.All, everything...))
	agent := token(t, t.Context(), auth.Agent, "bot", grants(permission.All, everything...))
	e := f.create(editor, "a", "Human")
	f.must(f.service.Publish(editor, "news", e.ID, content.Transition{}))

	edited := f.edit(agent, e, "Agent")
	if f.online(e.ID) != "Human" || !edited.HasUnpublishedChanges() {
		t.Fatalf("an agent's edit reached the public: %q", f.online(e.ID))
	}
	f.must(f.service.Submit(agent, "news", e.ID, content.Transition{}))
	later := content.Transition{PublishAt: f.now.Add(time.Hour), UnpublishAt: f.now.Add(2 * time.Hour)}
	for name, do := range map[string]func(context.Context, string, string, content.Transition) (content.Entry, error){
		"publish": f.service.Publish, "schedule": f.service.Schedule, "unpublish": f.service.Unpublish,
		"schedule unpublish": f.service.ScheduleUnpublish, "cancel": f.service.CancelSchedule, "archive": f.service.Archive,
	} {
		if _, err := do(agent, "news", e.ID, later); !errors.Is(err, content.ErrForbidden) {
			t.Errorf("an agent's %s = %v, want ErrForbidden", name, err)
		}
	}
	if err := f.service.DeleteEntry(agent, "news", e.ID); !errors.Is(err, content.ErrForbidden) {
		t.Errorf("an agent's delete = %v", err)
	}
	all, _, err := f.service.Revisions(editor, "news", e.ID, 0, 1)
	if err != nil || all[0].Author.Kind != audit.Agent || all[0].Author.ID != "bot" {
		t.Fatalf("the agent's revision = %+v, %v; want it recorded as the agent's", all, err)
	}
}

func TestOwnScopeLimitsAnAuthorToTheirEntries(t *testing.T) {
	f := newFlow(t)
	alice := user(t.Context(), "alice", grants(permission.Own, everything...))
	bob := user(t.Context(), "bob", grants(permission.Own, everything...))
	chief := user(t.Context(), "chief", grants(permission.All, everything...))
	mine := f.create(alice, "a", "A")
	f.create(bob, "b", "B")

	page, err := f.service.Entries(alice, "news", content.QueryParams{})
	if err != nil || len(page.Entries) != 1 || page.Entries[0].AuthorID != "alice" {
		t.Fatalf("alice lists %+v, %v", page.Entries, err)
	}
	if page, _ = f.service.Entries(chief, "news", content.QueryParams{}); len(page.Entries) != 2 {
		t.Fatalf("chief lists %d entries", len(page.Entries))
	}
	if _, err := f.service.Entry(bob, "news", mine.ID); !errors.Is(err, content.ErrNotFound) {
		t.Fatalf("bob reads alice's entry: %v", err)
	}
	// Reading everything and writing only one's own.
	mixed := permission.Compile(
		permission.Role{Handle: "r", Name: "R", Grants: []permission.Grant{
			{Permission: capability.Permission{Resource: "entries", Qualifier: "news", Action: capability.Read}, Scope: permission.All},
			{Permission: capability.Permission{Resource: "entries", Qualifier: "news", Action: capability.Update}, Scope: permission.Own},
		}})
	reader := user(t.Context(), "bob", mixed)
	if _, err := f.service.UpdateEntry(reader, content.Entry{Collection: "news", ID: mine.ID, Data: doc("x")}); !errors.Is(err, content.ErrForbidden) {
		t.Errorf("update of another's entry = %v", err)
	}
	if _, err := f.service.Publish(reader, "news", mine.ID, content.Transition{}); !errors.Is(err, content.ErrForbidden) {
		t.Errorf("publish without the permission = %v", err)
	}
	if err := f.service.DeleteEntry(reader, "news", mine.ID); !errors.Is(err, content.ErrForbidden) {
		t.Errorf("delete without the permission = %v", err)
	}
	if _, err := f.service.CreateEntry(reader, content.Entry{Collection: "news", Slug: "c", Data: doc("C")}); !errors.Is(err, content.ErrForbidden) {
		t.Errorf("create without the permission = %v", err)
	}
	f.must(f.service.Publish(alice, "news", mine.ID, content.Transition{}))
}

// ADR 0013: a public read token sees published copies and nothing else.
func TestAPublicTokenSeesPublishedContentOnly(t *testing.T) {
	f := newFlow(t)
	editor := user(t.Context(), "editor", grants(permission.All, everything...))
	public := token(t, t.Context(), auth.PublicRead, "editor", grants(permission.All, everything...))
	live := f.create(editor, "a", "Online")
	f.must(f.service.Publish(editor, "news", live.ID, content.Transition{}))
	f.edit(editor, live, "Draft of the next one")
	draft := f.create(editor, "b", "Never published")

	page, err := f.service.Entries(public, "news", content.QueryParams{})
	if err != nil || len(page.Entries) != 1 || title(page.Entries[0].Data) != "Online" || page.Entries[0].AuthorID == "bot" {
		t.Fatalf("public list = %+v, %v", page.Entries, err)
	}
	page, err = f.service.Entries(public, "news", content.QueryParams{Filter: `{"title": {"contains": "draft"}}`})
	if err != nil || len(page.Entries) != 0 {
		t.Fatalf("a filter reaches the working copy: %+v, %v", page.Entries, err)
	}
	for name, query := range map[string]content.QueryParams{
		"status filter": {Filter: `{"status": "draft"}`},
		"draft by slug": {Filter: `{"slug": "b"}`},
	} {
		if page, err := f.service.Entries(public, "news", query); err != nil || len(page.Entries) != 0 {
			t.Errorf("public %s = %+v, %v", name, page.Entries, err)
		}
	}
	got, err := f.service.Entry(public, "news", live.ID)
	if err != nil || title(got.Data) != "Online" || got.Status != content.Published {
		t.Fatalf("public read = %+v, %v", got, err)
	}
	if _, err := f.service.Entry(public, "news", draft.ID); !errors.Is(err, content.ErrNotFound) {
		t.Errorf("public read of a draft = %v", err)
	}
	if _, _, err := f.service.Revisions(public, "news", live.ID, 0, 0); !errors.Is(err, content.ErrNotFound) {
		t.Errorf("public revisions = %v", err)
	}
	if _, err := f.service.Publish(public, "news", live.ID, content.Transition{}); !errors.Is(err, content.ErrForbidden) {
		t.Errorf("public publish = %v", err)
	}
	// Past its unpublish time, an entry is hidden before the scheduler has run.
	f.must(f.service.ScheduleUnpublish(editor, "news", live.ID, content.Transition{UnpublishAt: f.now.Add(time.Hour)}))
	if _, err := f.db.Exec(t.Context(), `UPDATE entries SET unpublish_at = now() - interval '1 second' WHERE id = $1`, live.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.Entry(public, "news", live.ID); !errors.Is(err, content.ErrNotFound) {
		t.Errorf("read past the end = %v", err)
	}
}

func TestTheMigrationCanBeReverted(t *testing.T) {
	f := newFlow(t)
	f.create(t.Context(), "a", "A")
	if _, err := f.db.Exec(t.Context(), `UPDATE entries SET status = 'published', published_revision = 1, published_schema_version = 1,
		published_slug = slug, published_locale = locale, published_data = data, published_at = now()`); err != nil {
		t.Fatal(err)
	}
	if err := database.MigrateDown(t.Context(), f.db); err != nil {
		t.Fatalf("MigrateDown() = %v", err)
	}
	if err := database.Migrate(t.Context(), f.db); err != nil {
		t.Fatalf("Migrate() = %v", err)
	}
}

// Spec: F-MED-03, ADR-0049: no image goes online, now or later, without an alternative.
func TestAnImageWithoutAlternativeCannotBePublished(t *testing.T) {
	f := newFlow(t)
	ctx := t.Context()
	body := `{"title": "T", "body": {"type": "doc", "content": [{"type": "image", "attrs": {"asset": "a"%s}}]}}`
	e, err := f.service.CreateEntry(ctx, content.Entry{Collection: "news", Slug: "img", Data: json.RawMessage(fmt.Sprintf(body, ""))})
	if err != nil {
		t.Fatalf("saving a draft is never refused: %v", err)
	}
	var invalid *validation.Error
	_, err = f.service.Publish(ctx, "news", e.ID, content.Transition{})
	if !errors.Is(err, content.ErrInvalid) || !errors.As(err, &invalid) || invalid.Fields[0].Path != "/data/body/content/0/attrs/alt" {
		t.Fatalf("Publish() = %v", err)
	}
	if _, err := f.service.Schedule(ctx, "news", e.ID, content.Transition{PublishAt: f.now.Add(time.Hour)}); !errors.Is(err, content.ErrInvalid) {
		t.Fatalf("Schedule() = %v", err)
	}
	if _, err := f.service.UpdateEntry(ctx, content.Entry{Collection: "news", ID: e.ID, Data: json.RawMessage(fmt.Sprintf(body, `, "decorative": true`))}); err != nil {
		t.Fatal(err)
	}
	f.must(f.service.Publish(ctx, "news", e.ID, content.Transition{}))
}

// ADR 0078, ADR 0082: the order of a site is an editorial choice, so an agent never places entries,
// even granted everything, and the admin is not offered the controls for it.
func TestAnAgentNeverPlacesEntries(t *testing.T) {
	f := newFlow(t)
	ctx := t.Context()
	if _, err := f.service.UpdateCollection(ctx, content.Collection{Handle: "news", Name: "News", Sort: content.SortManual}); err != nil {
		t.Fatal(err)
	}
	editor := user(ctx, "editor", grants(permission.All, everything...))
	agent := token(t, ctx, auth.Agent, "bot", grants(permission.All, everything...))
	e := f.create(editor, "a", "One")
	c, err := f.service.Collection(ctx, "news")
	if err != nil {
		t.Fatal(err)
	}
	if err := f.service.Reorder(editor, "news", []string{e.ID}); err != nil || !f.service.CanReorder(editor, c) {
		t.Fatalf("an editor places entries: %v, %v", err, f.service.CanReorder(editor, c))
	}
	if err := f.service.Reorder(agent, "news", []string{e.ID}); !errors.Is(err, content.ErrForbidden) || f.service.CanReorder(agent, c) {
		t.Errorf("an agent places entries: %v, %v", err, f.service.CanReorder(agent, c))
	}
}
