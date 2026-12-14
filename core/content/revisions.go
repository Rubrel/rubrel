package content

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"time"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/capability"
)

// Why a revision exists (F-EDIT-04).
const (
	RevisionCreate    = "create"
	RevisionUpdate    = "update"
	RevisionRestore   = "restore"
	RevisionMigration = "migration"
	RevisionAutosave  = "autosave"
)

// Revision is an entry's working copy as it was saved once. An autosave is the exception: it is work
// in progress kept aside, one per author, which the entry itself never received.
type Revision struct {
	Number        int
	SchemaVersion int
	Slug          string
	Locale        string
	Data          json.RawMessage
	Reason        string
	// BasedOn is the revision an autosave was made from, 0 otherwise.
	BasedOn int
	// Author is who wrote it: a person, a token or an agent (ADR 0024).
	Author    audit.Actor
	CreatedAt time.Time
}

// Autosave keeps a caller's unsaved work on an entry. It changes neither the entry nor what is
// online, and does not validate against the schema: half-written work must not be lost. Restoring it,
// or saving it, validates it like any write.
func (s *Service) Autosave(ctx context.Context, e Entry, basedOn int) (Revision, error) {
	stored, err := s.writable(ctx, e.Collection, e.ID)
	if err != nil {
		return Revision{}, err
	}
	var object map[string]json.RawMessage
	if json.Unmarshal(e.Data, &object) != nil || object == nil {
		return Revision{}, fmt.Errorf("%w: data must be a JSON object", ErrInvalid)
	}
	rules := rulesOf(ctx, e.Collection)
	if e.Data, err = rules.merge(stored.Data, e.Data); err != nil {
		return Revision{}, err
	}
	r := Revision{
		SchemaVersion: stored.SchemaVersion, Slug: cmp.Or(e.Slug, stored.Slug), Locale: cmp.Or(e.Locale, stored.Locale),
		Data: e.Data, Reason: RevisionAutosave, BasedOn: cmp.Or(basedOn, stored.Revision), Author: actorOf(ctx),
	}
	saved, err := s.repo.SaveAutosave(ctx, e.ID, r, event(ctx, "entries.autosave", e.Collection, e.ID, nil))
	return rules.revision(saved), err
}

// writable returns an entry the caller may update.
func (s *Service) writable(ctx context.Context, collection, id string) (Entry, error) {
	e, err := s.workingCopy(ctx, collection, id)
	if err != nil {
		return Entry{}, err
	}
	return e, permit(ctx, collection, capability.Update, e.AuthorID)
}

// workingCopy returns an entry's working copy, which callers limited to published content never see.
func (s *Service) workingCopy(ctx context.Context, collection, id string) (Entry, error) {
	if PublishedOnly(ctx) {
		return Entry{}, ErrNotFound
	}
	return s.entry(ctx, collection, id)
}

// Revisions lists an entry's revisions, newest first: at most size of them, numbered below before (0
// for the newest). more tells whether older ones remain.
func (s *Service) Revisions(ctx context.Context, collection, id string, before, size int) (revisions []Revision, more bool, err error) {
	if size == 0 {
		size = DefaultPageSize
	}
	if size < 1 || size > MaxPageSize {
		problems := &QueryError{}
		problems.add("/page/size", CodePageSizeOutOfRange, "the page size must be between 1 and %d", MaxPageSize)
		return nil, false, problems
	}
	if _, err := s.workingCopy(ctx, collection, id); err != nil {
		return nil, false, err
	}
	all, err := s.repo.Revisions(ctx, id, before, size+1)
	rules := rulesOf(ctx, collection)
	for i := range all {
		all[i] = rules.revision(all[i])
	}
	if len(all) > size {
		return all[:size], true, err
	}
	return all, false, err
}

// Revision returns one revision of an entry.
func (s *Service) Revision(ctx context.Context, collection, id string, number int) (Revision, error) {
	if _, err := s.workingCopy(ctx, collection, id); err != nil {
		return Revision{}, err
	}
	r, err := s.repo.Revision(ctx, id, number)
	return rulesOf(ctx, collection).revision(r), err
}

// WriteGuard is a check a surface runs on the data a write is about to store, against what is stored
// now, such as the theme's block styles (ADR 0042).
type WriteGuard func(ctx context.Context, stored, next json.RawMessage) error

// Restore makes a revision the working copy again, as a new revision. What is online stays: publishing
// is a separate step. The data must still fit the collection's current schema, and pass guard (nil for
// none), which sees the very data that is written.
func (s *Service) Restore(ctx context.Context, collection, id string, number int, guard WriteGuard) (Entry, error) {
	r, err := s.Revision(ctx, collection, id, number)
	if err != nil {
		return Entry{}, err
	}
	// Fields the caller may not write are not restored: they keep their current value.
	rules := rulesOf(ctx, collection)
	r.Data = rules.unrestricted(r.Data)
	if guard != nil {
		e, err := s.Entry(ctx, collection, id)
		if err == nil {
			err = guard(ctx, rules.unrestricted(e.Data), r.Data)
		}
		if err != nil {
			return Entry{}, err
		}
	}
	return s.update(ctx, Entry{Collection: collection, ID: id, Slug: r.Slug, Locale: r.Locale, Data: r.Data},
		RevisionRestore, "entries.restoreRevision", Expect{})
}

// The operations of a difference.
const (
	DiffAdded   = "added"
	DiffRemoved = "removed"
	DiffChanged = "changed"
)

// Difference is one value that differs between two versions of an entry.
type Difference struct {
	// Pointer is a JSON Pointer such as "/data/title" or "/slug".
	Pointer string
	Op      string
	From    json.RawMessage
	To      json.RawMessage
}

// Comparison is two versions of an entry side by side (F-EDIT-04).
type Comparison struct {
	From, To Revision
	Changes  []Difference
}

// What a revision can be compared with, besides a revision number.
const (
	AgainstCurrent   = "current"
	AgainstPublished = "published"
)

// Compare returns revision number, the version it is compared against ("current", the default,
// "published" or a revision number) and what differs going from the first to the second.
func (s *Service) Compare(ctx context.Context, collection, id string, number int, against string) (Comparison, error) {
	e, err := s.workingCopy(ctx, collection, id)
	if err != nil {
		return Comparison{}, err
	}
	other, err := againstRevision(e, against)
	if err != nil {
		return Comparison{}, err
	}
	var c Comparison
	if c.From, err = s.repo.Revision(ctx, id, number); err != nil {
		return Comparison{}, err
	}
	if c.To, err = s.repo.Revision(ctx, id, other); err != nil {
		return Comparison{}, err
	}
	rules := rulesOf(ctx, collection)
	c.From, c.To = rules.revision(c.From), rules.revision(c.To)
	c.Changes = differences(c.From, c.To)
	return c, nil
}

func againstRevision(e Entry, against string) (int, error) {
	switch against {
	case "", AgainstCurrent:
		return e.Revision, nil
	case AgainstPublished:
		if !e.Live() {
			return 0, ErrNotFound
		}
		return e.Publication.PublishedRevision, nil
	}
	n, err := strconv.Atoi(against)
	if err != nil || n < 1 {
		problems := &QueryError{}
		problems.add("/against", CodeInvalidValue, "compare against current, published or a revision number")
		return 0, problems
	}
	return n, nil
}

func differences(from, to Revision) []Difference {
	out := []Difference{}
	for _, f := range [][3]string{{"/slug", from.Slug, to.Slug}, {"/locale", from.Locale, to.Locale}} {
		if f[1] != f[2] {
			a, _ := json.Marshal(f[1]) // strings always encode
			b, _ := json.Marshal(f[2])
			out = append(out, Difference{Pointer: f[0], Op: DiffChanged, From: a, To: b})
		}
	}
	return diffValues(out, "/data", from.Data, to.Data)
}

// diffValues walks objects key by key; arrays and scalars that differ are reported whole.
func diffValues(out []Difference, pointer string, from, to json.RawMessage) []Difference {
	a, b := object(from), object(to)
	if a == nil || b == nil {
		if !sameJSON(from, to) {
			out = append(out, Difference{Pointer: pointer, Op: DiffChanged, From: from, To: to})
		}
		return out
	}
	keys := slices.Collect(maps.Keys(a))
	for k := range b {
		if _, ok := a[k]; !ok {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	for _, k := range keys {
		child := pointer + "/" + escapePointer(k)
		x, inFrom := a[k]
		y, inTo := b[k]
		switch {
		case !inFrom:
			out = append(out, Difference{Pointer: child, Op: DiffAdded, To: y})
		case !inTo:
			out = append(out, Difference{Pointer: child, Op: DiffRemoved, From: x})
		default:
			out = diffValues(out, child, x, y)
		}
	}
	return out
}

// object returns the members of a JSON object, nil for anything else.
func object(raw json.RawMessage) map[string]json.RawMessage {
	var m map[string]json.RawMessage
	if !bytes.HasPrefix(bytes.TrimSpace(raw), []byte("{")) || json.Unmarshal(raw, &m) != nil {
		return nil
	}
	return m
}

// sameJSON compares two values as written, numbers included: large integers keep every digit.
func sameJSON(a, b json.RawMessage) bool {
	x, okA := decodeExact(a)
	y, okB := decodeExact(b)
	return okA && okB && reflect.DeepEqual(x, y)
}

func decodeExact(raw json.RawMessage) (any, bool) {
	var v any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	return v, decoder.Decode(&v) == nil
}
