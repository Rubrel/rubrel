package media

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/model"
	"github.com/rubrel/rubrel/core/permission"
)

// Spec: F-MED-02, F-MED-05, F-MED-06, ADR-0090: libraries with a blueprint, smart collections,
// near-duplicates and rights alerts.

var press = Library{Handle: "press", Name: "Press", Fields: []model.Field{
	{Key: "agency", Type: model.Text, Label: "Agency", Required: true},
	{Key: "year", Type: model.Number, Integer: true},
}}

func TestALibraryValidatesItsFilesMetadataAgainstItsBlueprint(t *testing.T) {
	f := newFixture(t, DefaultLimits())
	ctx := t.Context()
	created, err := f.svc.CreateLibrary(ctx, press)
	if err != nil || created.Schema == nil {
		t.Fatalf("CreateLibrary() = %+v, %v", created, err)
	}
	if _, err := f.svc.CreateLibrary(ctx, press); !errors.Is(err, ErrTaken) {
		t.Errorf("a taken handle = %v", err)
	}
	u := upload("a.png", pngImage(t, 4, 4))
	u.Library = "press"
	a, err := f.svc.Ingest(ctx, u)
	if err != nil || a.Library != "press" {
		t.Fatalf("Ingest() = %+v, %v", a, err)
	}
	u.Library = "nowhere"
	if _, err := f.svc.Ingest(ctx, u); !errors.Is(err, ErrInvalid) {
		t.Errorf("Ingest() into no library = %v", err)
	}
	for name, data := range map[string]string{
		"a missing required field": `{"year": 2026}`, "a wrong type": `{"agency": "AFP", "year": "new"}`,
		"an unknown key": `{"agency": "AFP", "secret": 1}`, "not an object": `[]`,
	} {
		if _, err := f.svc.Describe(ctx, a.ID, Description{Data: []byte(data)}); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s = %v, want ErrInvalid", name, err)
		}
	}
	savesAndMoves(t, f, a)
}

// savesAndMoves goes on with a file of the press library: its values are kept, and go with it.
func savesAndMoves(t *testing.T, f fixture, a Asset) {
	t.Helper()
	ctx := t.Context()
	got, err := f.svc.Describe(ctx, a.ID, Description{Data: []byte(`{"agency": "AFP", "year": 2026}`)})
	if err != nil || string(got.Data) != `{"agency": "AFP", "year": 2026}` {
		t.Fatalf("Describe() = %s, %v", got.Data, err)
	}
	if got, err = f.svc.Describe(ctx, a.ID, Description{}); err != nil || got.Data == nil {
		t.Errorf("a change without data lost it: %s, %v", got.Data, err)
	}
	if err := f.svc.DeleteLibrary(ctx, "press"); !errors.Is(err, ErrKept) {
		t.Errorf("deleting a library with files = %v", err)
	}
	renamed := press
	renamed.Name = "Press kit"
	if l, err := f.svc.UpdateLibrary(ctx, renamed); err != nil || l.Name != "Press kit" {
		t.Errorf("UpdateLibrary() = %+v, %v", l, err)
	}
	if err := f.svc.DeleteLibrary(ctx, "nowhere"); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleting no library = %v", err)
	}
	main, missing := DefaultLibrary, "nowhere"
	if _, err := f.svc.Describe(ctx, a.ID, Description{Library: &missing}); !errors.Is(err, ErrInvalid) {
		t.Errorf("moving to no library = %v", err)
	}
	if _, err := f.svc.Describe(ctx, a.ID, Description{Library: &main, Data: []byte(`{}`)}); !errors.Is(err, ErrInvalid) {
		t.Errorf("metadata in a library without fields = %v", err)
	}
	if got, err = f.svc.Describe(ctx, a.ID, Description{Library: &main}); err != nil || got.Library != DefaultLibrary || got.Data == nil {
		t.Fatalf("move = %+v, %v; the values go with the file", got, err)
	}
	if err := f.svc.DeleteLibrary(ctx, "press"); err != nil {
		t.Fatalf("DeleteLibrary() = %v", err)
	}
	if err := f.svc.DeleteLibrary(ctx, DefaultLibrary); !errors.Is(err, ErrKept) {
		t.Errorf("deleting the default library = %v", err)
	}
}

func TestABlueprintTakesSinglePlainValuesOnly(t *testing.T) {
	f := newFixture(t, DefaultLimits())
	for name, l := range map[string]Library{
		"bad handle":      {Handle: "Press Photos", Name: "p"},
		"no name":         {Handle: "p", Name: " "},
		"a reference":     {Handle: "p", Name: "p", Fields: []model.Field{{Key: "a", Type: model.Reference, To: []string{"x"}}}},
		"a list":          {Handle: "p", Name: "p", Fields: []model.Field{{Key: "a", Type: model.Select, Multiple: true, Options: []model.Option{{Value: "x"}}}}},
		"a condition":     {Handle: "p", Name: "p", Fields: []model.Field{{Key: "a", Type: model.Text, When: &model.Condition{Field: "b"}}}},
		"a repeated key":  {Handle: "p", Name: "p", Fields: []model.Field{{Key: "a", Type: model.Text}, {Key: "a", Type: model.Text}}},
		"too many fields": {Handle: "p", Name: "p", Fields: make([]model.Field, maxBlueprintFields+1)},
	} {
		if _, err := f.svc.CreateLibrary(t.Context(), l); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s = %v, want ErrInvalid", name, err)
		}
	}
	if _, err := f.svc.UpdateLibrary(t.Context(), Library{Handle: "none", Name: "n"}); !errors.Is(err, ErrNotFound) {
		t.Errorf("updating no library = %v", err)
	}
}

// F-USR-01: blueprints take the permission that changes content models, smart collections the one that
// changes every file.
func TestWhoMayChangeLibrariesAndSmartCollections(t *testing.T) {
	f := newFixture(t, DefaultLimits())
	read := grant("assets", "", capability.Read, permission.All)
	editor := as(t, "u", []permission.Grant{read, grant("assets", "", capability.Update, permission.All)})
	author := as(t, "u", []permission.Grant{read, grant("assets", "", capability.Update, permission.Own)})
	admin := as(t, "u", []permission.Grant{read, grant("schema", "", capability.Manage, permission.All)})

	if _, err := f.svc.CreateLibrary(editor, press); !errors.Is(err, ErrForbidden) {
		t.Errorf("an editor creating a library = %v", err)
	}
	if _, err := f.svc.UpdateLibrary(editor, press); !errors.Is(err, ErrForbidden) {
		t.Errorf("an editor changing a library = %v", err)
	}
	if err := f.svc.DeleteLibrary(editor, "press"); !errors.Is(err, ErrForbidden) {
		t.Errorf("an editor deleting a library = %v", err)
	}
	if _, err := f.svc.CreateLibrary(admin, press); err != nil || !f.svc.CanManageLibraries(admin) || f.svc.CanManageLibraries(editor) {
		t.Errorf("CreateLibrary() = %v", err)
	}
	sharedSearches(t, f, editor, author)
}

func sharedSearches(t *testing.T, f fixture, editor, author context.Context) {
	t.Helper()
	if _, err := f.svc.SaveSearch(author, "Mine", Filter{}); !errors.Is(err, ErrForbidden) {
		t.Errorf("an own-files grant saving a shared search = %v", err)
	}
	saved, err := f.svc.SaveSearch(editor, " Rights ending ", Filter{Expiring: true})
	if err != nil || saved.Name != "Rights ending" || saved.CreatedBy != "u" {
		t.Fatalf("SaveSearch() = %+v, %v", saved, err)
	}
	if all, err := f.svc.SavedSearches(author); err != nil || len(all) != 1 {
		t.Errorf("SavedSearches() = %v, %v", all, err)
	}
	for name, err := range map[string]error{
		"list without the permission":   errOf(f.svc.SavedSearches(as(t, "u", nil))),
		"libraries without it":          errOf(f.svc.Libraries(as(t, "u", nil))),
		"delete with an own-files only": f.svc.DeleteSearch(author, saved.ID),
		"similar without it":            errOf(f.svc.Similar(as(t, "u", nil), "asset-1")),
	} {
		if !errors.Is(err, ErrForbidden) {
			t.Errorf("%s = %v, want ErrForbidden", name, err)
		}
	}
	for name, err := range map[string]error{
		"no name":      errOf(f.svc.SaveSearch(editor, "", Filter{})),
		"unknown kind": errOf(f.svc.SaveSearch(editor, "a", Filter{Kind: "audio"})),
		"long search":  errOf(f.svc.SaveSearch(editor, "a", Filter{Search: strings.Repeat("a", maxSearchLength+1)})),
	} {
		if !errors.Is(err, ErrInvalid) {
			t.Errorf("%s = %v, want ErrInvalid", name, err)
		}
	}
	if err := f.svc.DeleteSearch(editor, saved.ID); err != nil {
		t.Errorf("DeleteSearch() = %v", err)
	}
	if err := f.svc.DeleteSearch(editor, saved.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleting it again = %v", err)
	}
}

func errOf[T any](_ T, err error) error { return err }

// scene draws the same picture at any size: bands of different greys in two directions.
func scene(w, h int, turned bool) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			u, v := x*9/w, y*8/h
			if turned {
				u, v = v, u
			}
			grey := uint8((u*u*37 + v*53 + u*v*11) % 251) //nolint:gosec // under 251
			img.Set(x, y, color.RGBA{R: grey, G: grey, B: grey, A: 255})
		}
	}
	return img
}

func ingest(t *testing.T, f fixture, name string, img image.Image, lossy bool) Asset {
	t.Helper()
	var buf bytes.Buffer
	encode := func() error { return png.Encode(&buf, img) }
	if lossy {
		encode = func() error { return jpeg.Encode(&buf, img, &jpeg.Options{Quality: 60}) }
	}
	if err := encode(); err != nil {
		t.Fatal(err)
	}
	a, err := f.svc.Ingest(t.Context(), upload(name, buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestAResizedCopyIsSimilarAndAnotherPictureIsNot(t *testing.T) {
	f := newFixture(t, DefaultLimits())
	one := ingest(t, f, "one.png", scene(360, 320, false), false)
	smaller := ingest(t, f, "smaller.jpg", scene(180, 160, false), true)
	ingest(t, f, "other.png", scene(360, 320, true), false)
	ingest(t, f, "one-again.png", scene(360, 320, false), false) // the same bytes: a duplicate, not a lookalike
	flat := ingest(t, f, "flat.png", image.NewRGBA(image.Rect(0, 0, 64, 64)), false)
	ingest(t, f, "flat-too.png", image.NewRGBA(image.Rect(0, 0, 32, 32)), false)

	similar, err := f.svc.Similar(t.Context(), one.ID)
	var names []string
	for _, a := range similar {
		names = append(names, a.Filename)
	}
	if err != nil || !slices.Equal(names, []string{"smaller.jpg"}) {
		t.Fatalf("Similar() = %v, %v; want the resized copy only", names, err)
	}
	if back, err := f.svc.Similar(t.Context(), smaller.ID); err != nil || len(back) != 2 {
		t.Errorf("Similar() of the copy = %d, %v", len(back), err)
	}
	if flat.PerceptualHash != nil {
		t.Error("a plain image has a hash: every plain image would look like it")
	}
	if got, err := f.svc.Similar(t.Context(), flat.ID); err != nil || got != nil {
		t.Errorf("Similar() of a plain image = %v, %v", got, err)
	}
	if _, err := f.svc.Similar(t.Context(), "none"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Similar() of no file = %v", err)
	}
}

// The stored original is the upload byte for byte, so a C2PA manifest (here in a JPEG APP11 segment)
// survives the import (ADR 0024).
func TestAContentCredentialsManifestSurvivesTheImport(t *testing.T) {
	f := newFixture(t, DefaultLimits())
	plain := encoded(t, "jpeg", 32, 32)
	payload := []byte("JP\x02\x11\x00\x00\x00\x01\x00\x00\x00\x1ejumbc2pa-manifest-test")
	segment := binary.BigEndian.AppendUint16([]byte{0xff, 0xeb}, uint16(len(payload)+2)) //nolint:gosec // a few bytes
	signed := slices.Concat(plain[:2], segment, payload, plain[2:])
	a, err := f.svc.Ingest(t.Context(), upload("signed.jpg", signed))
	if err != nil {
		t.Fatal(err)
	}
	if got := original(t, f.svc, a.ID); !bytes.Equal(got, signed) {
		t.Fatal("the original lost or changed its manifest")
	}
}

func TestAlertsAreSentOncePerFileAndExpiryDate(t *testing.T) {
	f := newFixture(t, DefaultLimits())
	ctx := t.Context()
	var actions []string
	f.svc.OnAction(func(action, id string) {
		if action == "assets.rights_expiring" {
			actions = append(actions, id)
		}
	})
	day := func(days int) *string {
		d := time.Now().AddDate(0, 0, days).Format(time.DateOnly)
		return &d
	}
	soon, past, later, never := ingestImage(t, f, 2, 2), ingestImage(t, f, 3, 3), ingestImage(t, f, 4, 4), ingestImage(t, f, 5, 5)
	for id, expires := range map[string]*string{soon.ID: day(10), past.ID: day(-1), later.ID: day(90)} {
		if _, err := f.svc.Describe(ctx, id, Description{ExpiresOn: expires}); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		if err := f.svc.AlertExpiring(ctx); err != nil {
			t.Fatal(err)
		}
	}
	slices.Sort(actions)
	want := []string{soon.ID, past.ID}
	slices.Sort(want)
	if !slices.Equal(actions, want) {
		t.Fatalf("alerts = %v, want one each for %v (not %s or %s)", actions, want, later.ID, never.ID)
	}
	if _, err := f.svc.Describe(ctx, soon.ID, Description{ExpiresOn: day(12)}); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.AlertExpiring(ctx); err != nil || len(actions) != 3 || actions[2] != soon.ID {
		t.Fatalf("after a new date: %v, %v; want one more alert", actions, err)
	}
	if last := f.repo.Events[len(f.repo.Events)-1]; last.Action != "assets.rights_expiring" || last.Target != "assets/"+soon.ID || last.Actor.ID != "system" {
		t.Errorf("audit line = %+v", last)
	}
}
