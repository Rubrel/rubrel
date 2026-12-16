package media

import (
	"cmp"
	"context"
	"math/bits"
	"slices"
	"strconv"
	"time"

	"github.com/rubrel/rubrel/core/audit"
)

// The libraries, smart collections, near-duplicates and alerts of the MemoryRepository.

func (m *MemoryRepository) Similar(_ context.Context, a Asset, distance, limit int) ([]Asset, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	apart := func(other Asset) int { return bits.OnesCount64(*other.PerceptualHash ^ *a.PerceptualHash) }
	var out []Asset
	for _, id := range m.order {
		other := m.assets[id]
		if id != a.ID && other.PerceptualHash != nil && other.SHA256 != a.SHA256 && apart(other) <= distance {
			out = append(out, clone(m.withDuplicates(other)))
		}
	}
	slices.SortStableFunc(out, func(x, y Asset) int { return cmp.Compare(apart(x), apart(y)) })
	return out[:min(limit, len(out))], nil
}

func (m *MemoryRepository) ClaimExpiring(_ context.Context, day time.Time, limit int, e audit.Event) ([]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var claimed []string
	for _, id := range m.order {
		a := m.assets[id]
		if len(claimed) < limit && a.ExpiresOn != nil && a.ExpiresOn.Before(day) && !m.alerted[id].Equal(*a.ExpiresOn) {
			m.alerted[id] = *a.ExpiresOn
			claimed = append(claimed, id)
			line := e
			line.Target += id
			m.Events = append(m.Events, line)
		}
	}
	return claimed, nil
}

func (m *MemoryRepository) Libraries(context.Context) ([]Library, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Library
	for _, l := range m.libraries {
		out = append(out, l)
	}
	slices.SortFunc(out, func(x, y Library) int { return cmp.Or(cmp.Compare(x.Name, y.Name), cmp.Compare(x.Handle, y.Handle)) })
	return out, nil
}

func (m *MemoryRepository) Library(_ context.Context, handle string) (Library, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	l, ok := m.libraries[handle]
	if !ok {
		return Library{}, ErrNotFound
	}
	return l, nil
}

func (m *MemoryRepository) CreateLibrary(_ context.Context, l Library, e audit.Event) (Library, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, taken := m.libraries[l.Handle]; taken {
		return Library{}, ErrTaken
	}
	l.CreatedAt = time.Now().UTC()
	l.UpdatedAt = l.CreatedAt
	m.libraries[l.Handle] = l
	m.Events = append(m.Events, e)
	return l, nil
}

func (m *MemoryRepository) UpdateLibrary(_ context.Context, l Library, e audit.Event) (Library, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	stored, ok := m.libraries[l.Handle]
	if !ok {
		return Library{}, ErrNotFound
	}
	l.CreatedAt, l.UpdatedAt = stored.CreatedAt, time.Now().UTC()
	m.libraries[l.Handle] = l
	m.Events = append(m.Events, e)
	return l, nil
}

func (m *MemoryRepository) DeleteLibrary(_ context.Context, handle string, e audit.Event) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.libraries[handle]; !ok {
		return ErrNotFound
	}
	for _, a := range m.assets {
		if a.Library == handle {
			return ErrKept
		}
	}
	delete(m.libraries, handle)
	m.Events = append(m.Events, e)
	return nil
}

func (m *MemoryRepository) SavedSearches(context.Context) ([]SavedSearch, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := slices.Clone(m.searches)
	slices.SortStableFunc(out, func(x, y SavedSearch) int { return cmp.Compare(x.Name, y.Name) })
	return out, nil
}

func (m *MemoryRepository) CreateSavedSearch(_ context.Context, s SavedSearch, e audit.Event) (SavedSearch, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.nextID++
	s.ID, s.CreatedAt = "search-"+strconv.Itoa(m.nextID), time.Now().UTC()
	m.searches = append(m.searches, s)
	e.Target += s.ID
	m.Events = append(m.Events, e)
	return s, nil
}

func (m *MemoryRepository) DeleteSavedSearch(_ context.Context, id string, e audit.Event) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	at := slices.IndexFunc(m.searches, func(s SavedSearch) bool { return s.ID == id })
	if at < 0 {
		return ErrNotFound
	}
	m.searches = slices.Delete(m.searches, at, at+1)
	m.Events = append(m.Events, e)
	return nil
}
