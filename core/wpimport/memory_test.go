package wpimport

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/permission"
)

// memoryStore is a Store kept in process memory; package postgres tests the real one.
type memoryStore struct {
	mu       sync.Mutex
	runs     []Run
	mappings map[string]Mapping
	lines    []audit.Event
}

func newMemoryStore() *memoryStore { return &memoryStore{mappings: map[string]Mapping{}} }

func (m *memoryStore) CreateRun(_ context.Context, r Run, e audit.Event) (Run, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r.ID = fmt.Sprintf("00000000-0000-4000-8000-%012d", len(m.runs)+1)
	r.CreatedAt = time.Now()
	r.Report = snapshot(r.Report)
	m.runs = append(m.runs, r)
	e.Target = r.ID
	m.lines = append(m.lines, e)
	r.Report = snapshot(r.Report) // what is returned is the caller's, not the store's
	return r, nil
}

func (m *memoryStore) find(id string) *Run {
	for i := range m.runs {
		if m.runs[i].ID == id {
			return &m.runs[i]
		}
	}
	return nil
}

func (m *memoryStore) Progress(_ context.Context, id string, report *Report) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if r := m.find(id); r != nil {
		r.Report = snapshot(report)
	}
	return nil
}

func (m *memoryStore) Finish(_ context.Context, id, status, failure string, report *Report, e audit.Event) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if r := m.find(id); r != nil {
		now := time.Now()
		r.Status, r.Error, r.Report, r.FinishedAt = status, failure, snapshot(report), &now
	}
	m.lines = append(m.lines, e)
	return nil
}

func (m *memoryStore) Run(_ context.Context, id string) (Run, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if r := m.find(id); r != nil {
		out := *r
		out.Report = snapshot(r.Report)
		return out, nil
	}
	return Run{}, permission.ErrNotFound
}

func (m *memoryStore) Runs(_ context.Context, limit int) ([]Run, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := slices.Clone(m.runs)
	slices.Reverse(out)
	for i := range out {
		out[i].Report = snapshot(out[i].Report)
	}
	return out[:min(limit, len(out))], nil
}

func (m *memoryStore) Interrupt(context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.runs {
		if m.runs[i].Status == Running {
			m.runs[i].Status, m.runs[i].Error = Interrupted, "The server stopped."
		}
	}
	return nil
}

func key(site, kind, id string) string { return site + "|" + kind + "|" + id }

func (m *memoryStore) Mapped(_ context.Context, site, kind, id string) (Mapping, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	got, ok := m.mappings[key(site, kind, id)]
	return got, ok, nil
}

func (m *memoryStore) Map(_ context.Context, site, _ string, mapping Mapping) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.mappings[key(site, mapping.Kind, mapping.SourceID)] = mapping
	return nil
}

func (m *memoryStore) Record(_ context.Context, e audit.Event) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.lines = append(m.lines, e)
	return nil
}

// snapshot copies a report the way a database would: what a run goes on writing is not shared.
func snapshot(r *Report) *Report {
	if r == nil {
		return nil
	}
	raw, _ := json.Marshal(r)
	var out Report
	_ = json.Unmarshal(raw, &out)
	return &out
}
