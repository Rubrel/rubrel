package postgres

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/media"
	"github.com/rubrel/rubrel/core/model"
)

// Spec: F-MED-02, F-MED-05, F-MED-06, ADR-0090: migration 0022 and its queries.

func TestLibrariesOnPostgres(t *testing.T) {
	_, r := open(t)
	ctx := t.Context()
	l := media.Library{Handle: "press", Name: "Press", Fields: []model.Field{{Key: "agency", Type: model.Text}}, Schema: []byte(`{"type": "object"}`)}
	if _, err := r.CreateLibrary(ctx, l, line); err != nil {
		t.Fatal(err)
	}
	if _, err := r.CreateLibrary(ctx, l, line); !errors.Is(err, media.ErrTaken) {
		t.Errorf("a taken handle = %v", err)
	}
	got, err := r.Library(ctx, "press")
	if err != nil || len(got.Fields) != 1 || got.Fields[0].Key != "agency" || got.Schema == nil {
		t.Fatalf("Library() = %+v, %v", got, err)
	}
	all, err := r.Libraries(ctx)
	if err != nil || len(all) != 2 || all[0].Handle != media.DefaultLibrary || all[0].Fields != nil || all[0].Schema != nil {
		t.Fatalf("Libraries() = %+v, %v; want the default one first, empty", all, err)
	}
	l.Name, l.Fields, l.Schema = "Press kit", nil, nil
	if got, err = r.UpdateLibrary(ctx, l, line); err != nil || got.Name != "Press kit" || got.Schema != nil {
		t.Fatalf("UpdateLibrary() = %+v, %v", got, err)
	}
}

func TestFilesOfALibraryOnPostgres(t *testing.T) {
	_, r := open(t)
	ctx := t.Context()
	press := media.Library{Handle: "press", Name: "Press"}
	if _, err := r.CreateLibrary(ctx, press, line); err != nil {
		t.Fatal(err)
	}
	a := create(t, r, "originals/1.png", "a.png", 10)
	a.Library = press.Handle
	if _, err := r.Update(ctx, a, line); err != nil {
		t.Fatal(err)
	}
	create(t, r, "originals/2.png", "b.png", 10)
	page, err := r.Assets(ctx, media.Query{Library: press.Handle, Limit: 10})
	if err != nil || len(page.Assets) != 1 || page.Assets[0].ID != a.ID {
		t.Fatalf("Assets(library) = %+v, %v", page, err)
	}
	if err := r.DeleteLibrary(ctx, press.Handle, line); !errors.Is(err, media.ErrKept) {
		t.Errorf("deleting a library with files = %v", err)
	}
	if err := r.Delete(ctx, a.ID, line); err != nil {
		t.Fatal(err)
	}
	if err := r.DeleteLibrary(ctx, press.Handle, line); err != nil {
		t.Fatalf("DeleteLibrary() = %v", err)
	}
	_, read := r.Library(ctx, press.Handle)
	_, update := r.UpdateLibrary(ctx, press, line)
	for name, err := range map[string]error{"read": read, "update": update, "delete": r.DeleteLibrary(ctx, press.Handle, line)} {
		if !errors.Is(err, media.ErrNotFound) {
			t.Errorf("%s of a deleted library = %v", name, err)
		}
	}
}

func TestSmartCollectionsOnPostgres(t *testing.T) {
	_, r := open(t)
	ctx := t.Context()
	filter := media.Filter{Search: "sea", Kind: media.KindImage, Library: "default", Expiring: true, Duplicates: true}
	saved, err := r.CreateSavedSearch(ctx, media.SavedSearch{Name: "Sea", Filter: filter, CreatedBy: "u1"}, line)
	if err != nil || saved.ID == "" {
		t.Fatalf("CreateSavedSearch() = %+v, %v", saved, err)
	}
	all, err := r.SavedSearches(ctx)
	if err != nil || len(all) != 1 || all[0].Filter != filter || all[0].CreatedBy != "u1" {
		t.Fatalf("SavedSearches() = %+v, %v", all, err)
	}
	if err := r.DeleteSavedSearch(ctx, saved.ID, line); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{saved.ID, "nope"} {
		if err := r.DeleteSavedSearch(ctx, id, line); !errors.Is(err, media.ErrNotFound) {
			t.Errorf("DeleteSavedSearch(%q) = %v", id, err)
		}
	}
}

func hashed(t *testing.T, r *Repository, key, digest string, hash uint64) media.Asset {
	t.Helper()
	a, err := r.Create(t.Context(), media.Asset{Library: media.DefaultLibrary, Filename: key, MIMEType: "image/png", Size: 3,
		SHA256: digest, StorageKey: key, Width: 1, Height: 1, PerceptualHash: &hash}, line)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestSimilarImagesOnPostgres(t *testing.T) {
	_, r := open(t)
	// The high bit set: the hash fills the signed column's sign.
	const hash = uint64(0xf0f0_f0f0_f0f0_f0f0)
	one := hashed(t, r, "a", "1", hash)
	if one.PerceptualHash == nil || *one.PerceptualHash != hash {
		t.Fatalf("hash read back = %v", one.PerceptualHash)
	}
	far := hashed(t, r, "b", "2", hash^0b111)
	near := hashed(t, r, "c", "3", hash^0b1)
	hashed(t, r, "d", "1", hash)        // the same bytes: a duplicate
	hashed(t, r, "e", "4", hash^0x7f)   // seven bits apart
	create(t, r, "originals/f", "f", 1) // no hash
	got, err := r.Similar(t.Context(), one, 6, 10)
	if err != nil || len(got) != 2 || got[0].ID != near.ID || got[1].ID != far.ID {
		t.Fatalf("Similar() = %+v, %v; want the closest first", got, err)
	}
}

func TestAFileIsClaimedForAnAlertOnce(t *testing.T) {
	db, r := open(t)
	ctx := t.Context()
	day := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	var want []string
	for _, key := range []string{"originals/1", "originals/2"} {
		a := create(t, r, key, key, 1)
		a.ExpiresOn = &day
		if _, err := r.Update(ctx, a, line); err != nil {
			t.Fatal(err)
		}
		want = append(want, a.ID)
	}
	claim := func(limit int) []string {
		alert := line
		alert.Action, alert.Target = "assets.rights_expiring", "assets/"
		ids, err := r.ClaimExpiring(ctx, day.AddDate(0, 1, 0), limit, alert)
		if err != nil {
			t.Fatal(err)
		}
		return ids
	}
	first, rest, none := claim(1), claim(10), claim(10)
	ids := slices.Concat(first, rest)
	slices.Sort(ids)
	slices.Sort(want)
	if len(first) != 1 || len(none) != 0 || !slices.Equal(ids, want) {
		t.Fatalf("claims = %v, %v, %v; want each file once", first, rest, none)
	}
	var lines int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM audit_log WHERE action = 'assets.rights_expiring' AND target = 'assets/' || $1`, want[0]).Scan(&lines); err != nil || lines != 1 {
		t.Errorf("audit lines = %d, %v", lines, err)
	}
}

func TestLibraryQueriesReportDatabaseFailures(t *testing.T) {
	db, r := open(t)
	a := hashed(t, r, "a", "1", 1)
	db.Close()
	ctx := t.Context()
	_, similar := r.Similar(ctx, a, 6, 10)
	_, claimed := r.ClaimExpiring(ctx, time.Now(), 1, line)
	_, libraries := r.Libraries(ctx)
	_, library := r.Library(ctx, "default")
	_, created := r.CreateLibrary(ctx, media.Library{Handle: "h", Name: "n"}, line)
	_, searches := r.SavedSearches(ctx)
	_, saved := r.CreateSavedSearch(ctx, media.SavedSearch{Name: "n"}, line)
	for name, err := range map[string]error{"similar": similar, "claim": claimed, "libraries": libraries, "library": library,
		"create": created, "delete": r.DeleteLibrary(ctx, "h", line), "searches": searches, "save": saved,
		"forget": r.DeleteSavedSearch(ctx, a.ID, line)} {
		if err == nil {
			t.Errorf("%s succeeded on a closed database", name)
		}
	}
}

// Spec: F-MED-02, F-MED-05: a text PostgreSQL cannot hold is the caller's mistake, never a server error.
func TestUnstorableTextIsRefusedAsInvalid(t *testing.T) {
	_, r := open(t)
	ctx, nul := t.Context(), "a\x00b"
	_, library := r.Library(ctx, nul)
	_, create := r.CreateLibrary(ctx, media.Library{Handle: "nul", Name: nul}, line)
	_, search := r.CreateSavedSearch(ctx, media.SavedSearch{Name: "n", Filter: media.Filter{Search: nul}, CreatedBy: "u"}, line)
	_, list := r.Assets(ctx, media.Query{Library: nul, Limit: 1})
	for name, err := range map[string]error{"library": library, "create": create, "search": search, "list": list} {
		if !errors.Is(err, media.ErrInvalid) {
			t.Errorf("%s = %v, want ErrInvalid", name, err)
		}
	}
}
