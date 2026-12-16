package media

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/rubrel/rubrel/core/audit"
)

// MemoryRepository is a Repository kept in process memory, for tests and examples. The PostgreSQL
// repository (package postgres) follows the same contract.
type MemoryRepository struct {
	mu        sync.Mutex
	assets    map[string]Asset
	order     []string // creation order, oldest first
	nextID    int
	libraries map[string]Library
	searches  []SavedSearch
	alerted   map[string]time.Time
	// Used lists, per asset ID, the entries a test says refer to it.
	Used map[string][]Usage
	// Events is the audit log.
	Events []audit.Event
}

// NewMemoryRepository returns an empty MemoryRepository.
func NewMemoryRepository() *MemoryRepository {
	return &MemoryRepository{
		assets:    map[string]Asset{},
		libraries: map[string]Library{DefaultLibrary: {Handle: DefaultLibrary, Name: "Main library"}},
		alerted:   map[string]time.Time{},
	}
}

func (m *MemoryRepository) Create(_ context.Context, a Asset, e audit.Event) (Asset, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.nextID++
	a.ID = "asset-" + strconv.Itoa(m.nextID)
	a.CreatedAt = time.Now().UTC()
	a.UpdatedAt = a.CreatedAt
	duplicates := m.withDuplicates(a).Duplicates
	m.assets[a.ID] = clone(a)
	m.order = append(m.order, a.ID)
	e.Target += a.ID
	m.Events = append(m.Events, e)
	a.Duplicates = duplicates
	return clone(a), nil
}

func (m *MemoryRepository) Asset(_ context.Context, id string) (Asset, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.assets[id]
	if !ok {
		return Asset{}, ErrNotFound
	}
	return clone(m.withDuplicates(a)), nil
}

func (m *MemoryRepository) Assets(_ context.Context, q Query) (Page, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	start := len(m.order)
	if q.After != "" {
		_, id, err := ParseCursor(q.After)
		if err != nil {
			return Page{}, err
		}
		start = slices.Index(m.order, id)
	}
	var page Page
	for i := start - 1; i >= 0; i-- {
		a := m.withDuplicates(m.assets[m.order[i]])
		if !matches(a, q) {
			continue
		}
		if len(page.Assets) == q.Limit && q.Limit > 0 {
			page.Next = Cursor(page.Assets[len(page.Assets)-1])
			break
		}
		page.Assets = append(page.Assets, clone(a))
	}
	return page, nil
}

func matches(a Asset, q Query) bool {
	text := strings.ToLower(a.Filename + "\n" + a.Alt + "\n" + a.Credit)
	switch {
	case q.Library != "" && a.Library != q.Library:
		return false
	case !strings.Contains(text, strings.ToLower(q.Search)):
		return false
	case q.Kind != "" && (q.Kind == KindImage) != a.IsImage():
		return false
	case q.DuplicatesOnly && len(a.Duplicates) == 0:
		return false
	case q.ExpiringBefore != nil:
		return a.ExpiresOn != nil && a.ExpiresOn.Before(*q.ExpiringBefore)
	}
	return true
}

// withDuplicates sets the IDs of the other assets that hold the same bytes, oldest first.
func (m *MemoryRepository) withDuplicates(a Asset) Asset {
	a.Duplicates = nil
	for _, id := range m.order {
		if other := m.assets[id]; id != a.ID && other.SHA256 == a.SHA256 && len(a.Duplicates) < MaxDuplicates {
			a.Duplicates = append(a.Duplicates, id)
		}
	}
	return a
}

func (m *MemoryRepository) Update(_ context.Context, a Asset, e audit.Event) (Asset, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	stored, ok := m.assets[a.ID]
	if !ok {
		return Asset{}, ErrNotFound
	}
	stored.Library = cmp.Or(a.Library, stored.Library)
	stored.FocalPoint, stored.Crops = a.FocalPoint, maps.Clone(a.Crops)
	stored.Alt, stored.Credit, stored.License, stored.ExpiresOn = a.Alt, a.Credit, a.License, a.ExpiresOn
	stored.Data = slices.Clone(a.Data)
	stored.UpdatedAt = time.Now().UTC()
	m.assets[a.ID] = stored
	m.Events = append(m.Events, e)
	return clone(m.withDuplicates(stored)), nil
}

func (m *MemoryRepository) Delete(_ context.Context, id string, e audit.Event) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.assets[id]; !ok {
		return ErrNotFound
	}
	delete(m.assets, id)
	m.order = slices.DeleteFunc(m.order, func(other string) bool { return other == id })
	m.Events = append(m.Events, e)
	return nil
}

func (m *MemoryRepository) Usages(_ context.Context, id string) ([]Usage, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.Used[id]), nil
}

// clone copies the maps and slices of an asset, so callers never share them with the repository.
func clone(a Asset) Asset {
	a.Crops = maps.Clone(a.Crops)
	a.Data = slices.Clone(a.Data)
	a.Provenance = slices.Clone(a.Provenance)
	return a
}
