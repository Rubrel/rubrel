package media

import (
	"context"
	"maps"
	"slices"
	"strconv"
	"sync"
	"time"
)

// MemoryRepository is a Repository kept in process memory, for tests and examples. The PostgreSQL
// repository (assets table, Technical.md) follows the same contract.
type MemoryRepository struct {
	mu     sync.Mutex
	assets map[string]Asset
	order  []string // creation order, oldest first
	nextID int
}

// NewMemoryRepository returns an empty MemoryRepository.
func NewMemoryRepository() *MemoryRepository {
	return &MemoryRepository{assets: map[string]Asset{}}
}

func (m *MemoryRepository) Create(_ context.Context, a Asset) (Asset, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.nextID++
	a.ID = "asset-" + strconv.Itoa(m.nextID)
	a.CreatedAt = time.Now().UTC()
	a.UpdatedAt = a.CreatedAt
	m.assets[a.ID] = clone(a)
	m.order = append(m.order, a.ID)
	return clone(a), nil
}

func (m *MemoryRepository) Asset(_ context.Context, id string) (Asset, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.assets[id]
	if !ok {
		return Asset{}, ErrNotFound
	}
	return clone(a), nil
}

func (m *MemoryRepository) Assets(_ context.Context) ([]Asset, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	all := make([]Asset, 0, len(m.order))
	for _, id := range slices.Backward(m.order) {
		all = append(all, clone(m.assets[id]))
	}
	return all, nil
}

func (m *MemoryRepository) Update(_ context.Context, a Asset) (Asset, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	stored, ok := m.assets[a.ID]
	if !ok {
		return Asset{}, ErrNotFound
	}
	stored.FocalPoint = a.FocalPoint
	stored.Crops = maps.Clone(a.Crops)
	stored.Alt = a.Alt
	stored.Data = slices.Clone(a.Data)
	stored.UpdatedAt = time.Now().UTC()
	m.assets[a.ID] = stored
	return clone(stored), nil
}

func (m *MemoryRepository) Delete(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.assets[id]; !ok {
		return ErrNotFound
	}
	delete(m.assets, id)
	m.order = slices.DeleteFunc(m.order, func(other string) bool { return other == id })
	return nil
}

// clone copies the maps and slices of an asset, so callers never share them with the repository.
func clone(a Asset) Asset {
	a.Crops = maps.Clone(a.Crops)
	a.Data = slices.Clone(a.Data)
	a.Provenance = slices.Clone(a.Provenance)
	return a
}
