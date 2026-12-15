package help

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/permission"
)

// Override is what a site wrote for one key in one locale.
type Override struct {
	Key, Locale string
	Entry
	UpdatedBy string
	UpdatedAt time.Time
}

// Store keeps what sites wrote and the tours people have seen. A change of an override is written with
// its audit line in one transaction.
type Store interface {
	// Overrides returns what was written for the locales, whatever the key.
	Overrides(ctx context.Context, locales []string) ([]Override, error)
	// Put writes or replaces the override of a key and locale.
	Put(ctx context.Context, o Override, e audit.Event) error
	// Reset removes it; permission.ErrNotFound when there was none.
	Reset(ctx context.Context, key, locale string, e audit.Event) error
	// Seen returns the tours a user has finished or dismissed.
	Seen(ctx context.Context, userID string) ([]string, error)
	// See remembers a tour for a user, and Unsee forgets it so that it starts again.
	See(ctx context.Context, userID, tour string) error
	Unsee(ctx context.Context, userID, tour string) error
	// Record appends a line of the audit log: a refusal.
	Record(ctx context.Context, e audit.Event) error
}

// Collection is what the help takes from the schema of a collection the caller may read.
type Collection struct {
	Handle string
	Fields []Field
}

// Field is a field of a collection; Path joins the keys of the groups that hold it with dots.
type Field struct {
	Path string
	// Help is the field's own help, from the schema (model.Field.Help): the default of its hint.
	Help string
}

// Schema lists the collections the caller may read with their fields: the help of a field is derived
// from the schema, never copied from it (AGENTS.md, rule 1).
type Schema interface {
	Collections(ctx context.Context, by auth.Session) ([]Collection, error)
}

// Service serves the help and lets a site override it. It is safe for concurrent use.
type Service struct {
	Registry *Registry
	Store    Store
	// Schema may be nil: the help then holds what modules declare.
	Schema Schema
	Now    func() time.Time
}

var manage = capability.Permission{Resource: "help", Action: capability.Manage}

// Catalog is the help one person sees, for one locale.
type Catalog struct {
	Locale string `json:"locale"`
	// Entries holds the keys that say something, by key.
	Entries map[string]Entry `json:"entries"`
	// Seen are the tours this person has finished or dismissed.
	Seen []string `json:"seen"`
}

// Row is one key in the screen where a site administrator edits the help.
type Row struct {
	Key  string `json:"key"`
	Kind string `json:"kind"`
	// Source is the module that declared the key, "schema" for what only the schema has, or "site" for
	// an override whose key nothing declares any more.
	Source string `json:"source"`
	// Shipped is the help without the site's changes; Site what the site wrote; Effective what is served.
	Shipped   Entry `json:"shipped"`
	Site      Entry `json:"site"`
	Effective Entry `json:"effective"`
	// Orphan marks an override whose key is no longer declared: it can only be reset.
	Orphan bool `json:"orphan,omitempty"`
}

// known is what exists to describe: each key with where it comes from and what the schema says of it.
type known map[string]origin

type origin struct {
	source string
	schema Entry
}

func (s *Service) known(ctx context.Context, by auth.Session) (known, error) {
	all := known{}
	for _, key := range s.Registry.Keys() {
		all[key] = origin{source: s.Registry.Module(key)}
	}
	if s.Schema == nil {
		return all, nil
	}
	collections, err := s.Schema.Collections(ctx, by)
	if err != nil {
		return nil, err
	}
	for _, c := range collections {
		if key := CollectionKey(c.Handle); all[key].source == "" {
			all[key] = origin{source: "schema"}
		}
		for _, f := range c.Fields {
			key := FieldKey(c.Handle, f.Path)
			entry := all[key]
			if entry.source == "" {
				entry.source = "schema"
			}
			entry.schema = Entry{Hint: f.Help}
			all[key] = entry
		}
	}
	return all, nil
}

// shipped is a key's help before the site's changes: the schema's, then what a module declared on top.
func (s *Service) shipped(locale, key string, from known) Entry {
	e := from[key].schema
	if declared, _, ok := s.Registry.Declared(locale, key); ok {
		e = e.Over(declared)
	}
	return e
}

// written indexes the overrides of a locale chain by key, the most specific locale winning.
func (s *Service) written(ctx context.Context, locale string) (map[string]Override, error) {
	chain := Chain(locale)
	all, err := s.Store.Overrides(ctx, chain)
	if err != nil {
		return nil, err
	}
	by := map[string]Override{}
	for _, o := range all {
		if had, ok := by[o.Key]; !ok || slices.Index(chain, o.Locale) < slices.Index(chain, had.Locale) {
			by[o.Key] = o
		}
	}
	return by, nil
}

// Catalog returns the help for a locale to anyone signed in: everything that says something, and the
// tours the caller has seen.
func (s *Service) Catalog(ctx context.Context, by auth.Session, locale string) (Catalog, error) {
	locale, err := NormalizeLocale(locale)
	if err != nil {
		return Catalog{}, err
	}
	from, err := s.known(ctx, by)
	if err != nil {
		return Catalog{}, err
	}
	site, err := s.written(ctx, locale)
	if err != nil {
		return Catalog{}, err
	}
	seen, err := s.Store.Seen(ctx, by.Principal.UserID())
	if err != nil {
		return Catalog{}, err
	}
	out := Catalog{Locale: locale, Entries: map[string]Entry{}, Seen: append([]string{}, seen...)}
	for key := range from {
		if e := s.shipped(locale, key, from).Over(site[key].Entry); !e.Empty() {
			out.Entries[key] = e
		}
	}
	return out, nil
}

// action is one thing a caller asks for, as the audit log names it.
type action struct{ name, target string }

// run checks the permission, does the action, and records a refusal.
func (s *Service) run(ctx context.Context, by auth.Session, a action, do func() error) error {
	scope, ok := by.Principal.Scope(manage)
	if !ok || scope != permission.All {
		err := fmt.Errorf("%s required: %w", manage, permission.ErrForbidden)
		e := audit.New(ctx, by.Principal.AuditActor(), a.name, a.target)
		e.Detail, _ = json.Marshal(map[string]string{"outcome": "refused", "reason": "permission"}) // strings always encode
		if lost := s.Store.Record(context.WithoutCancel(ctx), e); lost != nil {
			return errors.Join(err, lost)
		}
		return err
	}
	return do()
}

// Rows lists every key with what is shipped and what the site wrote, for a locale.
func (s *Service) Rows(ctx context.Context, by auth.Session, locale string) (rows []Row, err error) {
	locale, err = NormalizeLocale(locale)
	if err != nil {
		return nil, err
	}
	err = s.run(ctx, by, action{name: "help.list"}, func() error {
		from, err := s.known(ctx, by)
		if err != nil {
			return err
		}
		site, err := s.written(ctx, locale)
		if err != nil {
			return err
		}
		for key, k := range from {
			shipped := s.shipped(locale, key, from)
			rows = append(rows, Row{Key: key, Kind: KindOf(key), Source: k.source, Shipped: shipped, Site: site[key].Entry, Effective: shipped.Over(site[key].Entry)})
		}
		for key, o := range site {
			if _, ok := from[key]; !ok {
				rows = append(rows, Row{Key: key, Kind: KindOf(key), Source: "site", Site: o.Entry, Effective: o.Entry, Orphan: true})
			}
		}
		slices.SortFunc(rows, func(a, b Row) int { return strings.Compare(a.Key, b.Key) })
		return nil
	})
	return rows, err
}

func (s *Service) line(ctx context.Context, by auth.Session, name, key string, detail map[string]any) audit.Event {
	e := audit.New(ctx, by.Principal.AuditActor(), name, key)
	e.Detail, _ = json.Marshal(detail) // strings and lists of strings always encode
	return e
}

// Override writes the site's help for a key and locale. A level left empty keeps the shipped text.
func (s *Service) Override(ctx context.Context, by auth.Session, key, locale string, in Entry) error {
	return s.run(ctx, by, action{name: "help.override", target: key}, func() error {
		locale, err := NormalizeLocale(locale)
		if err != nil {
			return err
		}
		from, err := s.known(ctx, by)
		if err != nil {
			return err
		}
		if _, ok := from[key]; !ok {
			return ErrUnknownKey
		}
		if in, err = in.Check(); err != nil {
			return err
		}
		switch {
		case in.Empty():
			return invalid("write at least one level, or reset the key to the shipped text")
		case KindOf(key) == KindTour && (in.Hint != "" || in.Tooltip != "" || in.Panel != ""):
			return invalid("a tour has steps and nothing else")
		case KindOf(key) != KindTour && len(in.Steps) > 0:
			return invalid("only a tour has steps")
		}
		return s.Store.Put(ctx, Override{Key: key, Locale: locale, Entry: in, UpdatedBy: by.Principal.UserID(), UpdatedAt: s.now()},
			s.line(ctx, by, "help.override", key, map[string]any{"locale": locale, "levels": in.Levels()}))
	})
}

// Reset gives a key back its shipped help. A key that nothing declares any more can be reset too.
func (s *Service) Reset(ctx context.Context, by auth.Session, key, locale string) error {
	return s.run(ctx, by, action{name: "help.reset", target: key}, func() error {
		locale, err := NormalizeLocale(locale)
		if err != nil {
			return err
		}
		return s.Store.Reset(ctx, key, locale, s.line(ctx, by, "help.reset", key, map[string]any{"locale": locale}))
	})
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// tour checks that a tour exists, and gives its key.
func (s *Service) tour(name string) (string, error) {
	key := TourKey(name)
	if !ValidKey(key) || !slices.Contains(s.Registry.Keys(), key) {
		return "", ErrUnknownKey
	}
	return key, nil
}

// Finish remembers that the caller has seen a tour, finished or dismissed, so it does not start again.
func (s *Service) Finish(ctx context.Context, by auth.Session, name string) error {
	return s.remember(ctx, by, name, s.Store.See)
}

// Restart forgets it, so the tour starts again at the next first use.
func (s *Service) Restart(ctx context.Context, by auth.Session, name string) error {
	return s.remember(ctx, by, name, s.Store.Unsee)
}

func (s *Service) remember(ctx context.Context, by auth.Session, name string, change func(ctx context.Context, userID, tour string) error) error {
	key, err := s.tour(name)
	if err != nil {
		return err
	}
	return change(ctx, by.Principal.UserID(), key)
}
