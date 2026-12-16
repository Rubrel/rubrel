package media

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/audit"
)

// Spec: F-MED-02, F-MED-05, F-MED-06, ADR-0090: a repository that cannot answer is reported, never read
// as "nothing there".

var errDown = errors.New("the database is down")

// failing answers errDown to the calls it names, and passes the others on.
type failing struct {
	*MemoryRepository
	down map[string]bool
}

func (f failing) err(call string) error {
	if f.down[call] {
		return errDown
	}
	return nil
}

func (f failing) Library(ctx context.Context, handle string) (Library, error) {
	if err := f.err("library"); err != nil {
		return Library{}, err
	}
	return f.MemoryRepository.Library(ctx, handle)
}

func (f failing) Libraries(ctx context.Context) ([]Library, error) {
	if err := f.err("libraries"); err != nil {
		return nil, err
	}
	return f.MemoryRepository.Libraries(ctx)
}

func (f failing) SavedSearches(ctx context.Context) ([]SavedSearch, error) {
	if err := f.err("searches"); err != nil {
		return nil, err
	}
	return f.MemoryRepository.SavedSearches(ctx)
}

func (f failing) ClaimExpiring(context.Context, time.Time, int, audit.Event) ([]string, error) {
	return nil, errDown
}

func TestLibraryFailuresAreReported(t *testing.T) {
	store, err := NewLocalStorage(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	repo := failing{MemoryRepository: NewMemoryRepository(), down: map[string]bool{}}
	svc, err := NewService(repo, store, DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	a, err := svc.Ingest(ctx, upload("a.png", pngImage(t, 2, 2)))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := svc.Library(ctx, DefaultLibrary); err != nil || got.Handle != DefaultLibrary {
		t.Fatalf("Library() = %+v, %v", got, err)
	}
	if _, err := svc.Library(as(t, "u", nil), DefaultLibrary); !errors.Is(err, ErrForbidden) {
		t.Errorf("Library() without the permission = %v", err)
	}
	repo.down["library"], repo.down["libraries"], repo.down["searches"] = true, true, true
	other := "press"
	_, ingest := svc.Ingest(ctx, upload("b.png", pngImage(t, 2, 2)))
	for name, err := range map[string]error{
		"upload":   ingest,
		"create":   errOf(svc.CreateLibrary(ctx, Library{Handle: "h", Name: "n"})),
		"move":     errOf(svc.Describe(ctx, a.ID, Description{Library: &other})),
		"metadata": errOf(svc.Describe(ctx, a.ID, Description{Data: []byte(`{}`)})),
		"save":     errOf(svc.SaveSearch(ctx, "n", Filter{})),
		"alerts":   svc.AlertExpiring(ctx),
	} {
		if !errors.Is(err, errDown) {
			t.Errorf("%s = %v, want the repository's error", name, err)
		}
	}
}

func TestLibrariesAndSmartCollectionsAreBounded(t *testing.T) {
	f := newFixture(t, DefaultLimits())
	ctx := t.Context()
	for i := range MaxLibraries - 1 {
		handle := "l" + string(rune('a'+i/26)) + string(rune('a'+i%26))
		if _, err := f.svc.CreateLibrary(ctx, Library{Handle: handle, Name: handle}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.svc.CreateLibrary(ctx, Library{Handle: "one-more", Name: "n"}); !errors.Is(err, ErrInvalid) {
		t.Errorf("a library over the limit = %v", err)
	}
	for range MaxSavedSearches {
		if _, err := f.svc.SaveSearch(ctx, "n", Filter{}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.svc.SaveSearch(ctx, "n", Filter{}); !errors.Is(err, ErrInvalid) {
		t.Errorf("a smart collection over the limit = %v", err)
	}
	// An update is checked like a creation, and a blueprint the schema refuses is invalid.
	if _, err := f.svc.UpdateLibrary(ctx, Library{Handle: "laa", Name: ""}); !errors.Is(err, ErrInvalid) {
		t.Errorf("an update without a name = %v", err)
	}
}
