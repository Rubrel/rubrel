package render_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/rubrel/rubrel/core/render"
)

type failingMedia struct{}

func (failingMedia) Media(context.Context, string, string) (render.Media, bool, error) {
	return render.Media{}, false, errors.New("database down")
}

// Spec: F-MED-03, ADR-0049, ADR-0012: files are resolved by the view builder, and tagged.
func TestResolveMedia(t *testing.T) {
	id := "AAAAAAAA-0000-0000-0000-000000000001"
	fields := json.RawMessage(`{"body":{"type":"doc","content":[{"type":"image","attrs":{"asset":"` + id + `"}}]},"n":1}`)
	out, ids, err := render.ResolveMedia(t.Context(), nil, "en", fields)
	if err != nil || ids != nil || string(out) != string(fields) {
		t.Errorf("without a library: %s, %v, %v", out, ids, err)
	}
	if _, _, err := render.ResolveMedia(t.Context(), failingMedia{}, "en", fields); err == nil {
		t.Error("a page must not be built without its pictures when the library fails")
	}
	if _, _, err := render.ResolveMedia(t.Context(), failingMedia{}, "en", json.RawMessage(`[1]`)); err == nil {
		t.Error("fields that are no object")
	}
	_, ids, err = render.ResolveMedia(t.Context(), found{}, "en", fields)
	if err != nil || !slices.Equal(ids, []string{"aaaaaaaa-0000-0000-0000-000000000001"}) {
		t.Errorf("ids = %v, %v", ids, err)
	}
}

type found struct{}

func (found) Media(context.Context, string, string) (render.Media, bool, error) {
	return render.Media{Image: true, Src: "/x"}, true, nil
}

// failingAfter answers a video, then fails.
type failingAfter struct{ left *int }

func (f failingAfter) Media(context.Context, string, string) (render.Media, bool, error) {
	if *f.left--; *f.left < 0 {
		return render.Media{}, false, errors.New("database down")
	}
	return render.Media{Type: "video/mp4", Src: "/v"}, true, nil
}

// Spec: F-EDIT-01, ADR-0102: a player's still image and captions are files of the page like any other.
func TestAPlayerNeedsAllItsFiles(t *testing.T) {
	id := "aaaaaaaa-0000-0000-0000-00000000000"
	fields := json.RawMessage(`{"body":{"type":"doc","content":[{"type":"video","attrs":{"asset":"` + id + `1","poster":"` + id + `2","captions":"` + id + `3"}}]}}`)
	for left, failed := range map[int]bool{1: true, 2: true, 3: false} {
		_, ids, err := render.ResolveMedia(t.Context(), failingAfter{&left}, "en", fields)
		if (err != nil) != failed || (!failed && !slices.Equal(ids, []string{id + "1", id + "2", id + "3"})) {
			t.Errorf("%d answers: ids = %v, %v", left, ids, err)
		}
	}
}
