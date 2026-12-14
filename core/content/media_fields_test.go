package content_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/model"
	"github.com/rubrel/rubrel/core/validation"
)

// Spec: F-CONT-04, F-CONT-08, F-MED-01: a media field holds files of the library.

const (
	photoID = "11111111-1111-1111-1111-111111111111"
	paperID = "22222222-2222-2222-2222-222222222222"
	goneID  = "33333333-3333-3333-3333-333333333333"
)

func theLibrary(_ context.Context, id string) (content.File, bool, error) {
	switch id {
	case photoID:
		return content.File{Image: true}, true, nil
	case paperID:
		return content.File{}, true, nil
	}
	return content.File{}, false, nil
}

func albums(t *testing.T) *flow {
	t.Helper()
	f := newFlow(t)
	schema, err := f.service.CompileModel(t.Context(), shape(titleField,
		model.Field{Key: "cover", Type: model.Media, Accept: model.AcceptImage},
		model.Field{Key: "files", Type: model.Media, Multiple: true}))
	if err == nil {
		_, err = f.service.CreateCollection(t.Context(), content.Collection{Handle: "albums", Name: "Albums"}, schema)
	}
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func album(f *flow, slug, data string) (content.Entry, error) {
	return f.service.CreateEntry(f.t.Context(), content.Entry{Collection: "albums", Slug: slug, Data: json.RawMessage(data)})
}

func TestAMediaFieldTakesTheFilesItMayHold(t *testing.T) {
	f := albums(t)
	if _, err := album(f, "no-library", `{"title": "A", "cover": "`+photoID+`"}`); !errors.Is(err, content.ErrInvalid) {
		t.Fatalf("without a media library: %v, want ErrInvalid", err)
	}
	f.service.SetFiles(theLibrary)
	for name, data := range map[string]string{
		"a file that does not exist":   `{"title": "A", "cover": "` + goneID + `"}`,
		"a document in an image field": `{"title": "A", "cover": "` + paperID + `"}`,
		"a missing file in a list":     `{"title": "A", "files": ["` + photoID + `", "` + goneID + `"]}`,
		"not an ID":                    `{"title": "A", "cover": "harbour.png"}`,
	} {
		_, err := album(f, "bad", data)
		var fields *validation.Error
		if !errors.Is(err, content.ErrInvalid) || !errors.As(err, &fields) {
			t.Errorf("%s: %v, want a validation error", name, err)
		}
	}
	e, err := album(f, "good", `{"title": "A", "cover": "`+photoID+`", "files": ["`+photoID+`", "`+paperID+`"]}`)
	if err != nil {
		t.Fatal(err)
	}
	// A file already stored stays, even once it left the library.
	f.service.SetFiles(func(context.Context, string) (content.File, bool, error) { return content.File{}, false, nil })
	f.edit2(t.Context(), "albums", e.ID, `{"title": "B", "cover": "`+photoID+`"}`)
}

func TestAnUnreadableLibraryFailsTheWrite(t *testing.T) {
	f := albums(t)
	down := errors.New("the library is down")
	f.service.SetFiles(func(context.Context, string) (content.File, bool, error) { return content.File{}, false, down })
	if _, err := album(f, "a", `{"title": "A", "cover": "`+photoID+`"}`); !errors.Is(err, down) {
		t.Fatalf("CreateEntry() = %v, want the library's error", err)
	}
}
