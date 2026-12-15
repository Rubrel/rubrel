package wpimport

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/model"
)

// Spec: F-IMP-01, ADR-0084: slugs, uploaded files and custom fields are made to fit before they are written.

func TestSlugs(t *testing.T) {
	for in, want := range map[string]string{
		"hello-garden":           "hello-garden",
		"caf%c3%a9-society":      "cafe-society",
		"Œuvres & Æther_ß 2":     "oeuvres-aether-ss-2",
		"  --Spaced  out--  ":    "spaced-out",
		"%zz bad escape":         "zz-bad-escape",
		"日本語":                    "",
		"":                       "",
		strings.Repeat("a", 200): strings.Repeat("a", 120),
	} {
		if got := slugify(in); got != want {
			t.Errorf("slugify(%q) = %q, want %q", in, got, want)
		}
	}
	if got := slugify(strings.Repeat("ab-", 60)); strings.HasSuffix(got, "-") || len(got) > 120 {
		t.Errorf("a cut slug ends in a hyphen: %q", got)
	}
}

func TestUploads(t *testing.T) {
	now := time.Now()
	u := &Uploads{Dir: filepath.Join(t.TempDir(), "in"), Max: 10, Now: func() time.Time { return now }}
	id, size, err := u.Save(strings.NewReader("<rss/>"))
	if err != nil || size != 6 || len(id) != 32 {
		t.Fatalf("Save() = %q, %d, %v", id, size, err)
	}
	f, err := u.Open(id)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(f)
	_ = f.Close()
	if string(got) != "<rss/>" {
		t.Errorf("read %q", got)
	}
	if info, _ := os.Stat(filepath.Join(u.Dir, id+".xml")); info.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v", info.Mode())
	}
	if _, _, err := u.Save(strings.NewReader("0123456789ab")); !errors.Is(err, ErrTooLarge) {
		t.Errorf("Save(too large) = %v", err)
	}
	if _, _, err := u.Save(strings.NewReader("")); !errors.Is(err, ErrInvalid) {
		t.Errorf("Save(empty) = %v", err)
	}
	if entries, _ := os.ReadDir(u.Dir); len(entries) != 1 {
		t.Errorf("%d files kept, want only the first", len(entries))
	}
	// A name that is not one this made never reaches the file system.
	for _, bad := range []string{"../../etc/passwd", "", strings.Repeat("g", 32), id + "/x", strings.ToUpper(id)} {
		if _, err := u.Open(bad); !errors.Is(err, ErrInvalid) {
			t.Errorf("Open(%q) = %v", bad, err)
		}
	}
	if _, err := u.Open(strings.Repeat("0", 32)); !errors.Is(err, ErrInvalid) {
		t.Errorf("Open(missing) = %v", err)
	}
	sweepsByAge(t, u, id, &now)
	saveFailures(t)
}

func sweepsByAge(t *testing.T, u *Uploads, id string, now *time.Time) {
	t.Helper()
	u.Sweep(time.Hour)
	if _, err := u.Open(id); err != nil {
		t.Errorf("a new file was swept: %v", err)
	}
	*now = now.Add(2 * time.Hour)
	u.Sweep(time.Hour)
	if _, err := u.Open(id); !errors.Is(err, ErrInvalid) {
		t.Errorf("an old file was kept: %v", err)
	}
}

func saveFailures(t *testing.T) {
	t.Helper()
	(&Uploads{Dir: filepath.Join(t.TempDir(), "none")}).Sweep(time.Hour)
	if _, _, err := (&Uploads{Dir: filepath.Join(t.TempDir(), "f", "g"), Max: 1}).Save(bytes.NewReader([]byte("x"))); err != nil {
		t.Errorf("Save(new directory) = %v", err)
	}
	blocker := filepath.Join(t.TempDir(), "file")
	_ = os.WriteFile(blocker, nil, 0o600)
	if _, _, err := (&Uploads{Dir: blocker, Max: 1}).Save(strings.NewReader("x")); err == nil {
		t.Error("Save(into a file) succeeded")
	}
}

func TestFieldConversion(t *testing.T) {
	j := &job{media: map[string]mediaResult{}, attach: map[string]Item{}, byURL: map[string]string{}, report: newReport(true), opts: Options{Media: "none"}}
	max := 5
	tests := []struct {
		name  string
		field model.Field
		in    any
		want  any
		fail  bool
	}{
		{"text", model.Field{Type: model.Text}, "hi", "hi", false},
		{"a number as text", model.Field{Type: model.Text}, 4.5, "4.5", false},
		{"a boolean as text", model.Field{Type: model.Textarea}, true, "true", false},
		{"text too long", model.Field{Type: model.Text, MaxLength: &max}, "too long", nil, true},
		{"a list as text", model.Field{Type: model.Text}, []any{1.0}, nil, true},
		{"a number", model.Field{Type: model.Number}, " 4.5 ", 4.5, false},
		{"a number that is not", model.Field{Type: model.Number}, "four", nil, true},
		{"an integer", model.Field{Type: model.Number, Integer: true}, 4.0, 4.0, false},
		{"a fraction for an integer", model.Field{Type: model.Number, Integer: true}, "4.5", nil, true},
		{"a boolean", model.Field{Type: model.Boolean}, "1", true, false},
		{"a false boolean", model.Field{Type: model.Boolean}, "0", false, false},
		{"a real boolean", model.Field{Type: model.Boolean}, false, false, false},
		{"a number as boolean", model.Field{Type: model.Boolean}, 1.0, true, false},
		{"not a boolean", model.Field{Type: model.Boolean}, []any{}, nil, true},
		{"an ACF date", model.Field{Type: model.Date}, "20240131", "2024-01-31", false},
		{"a date", model.Field{Type: model.Date}, "2024-01-31 10:00:00", "2024-01-31", false},
		{"not a date", model.Field{Type: model.Date}, "soon", nil, true},
		{"a datetime", model.Field{Type: model.DateTime}, "2024-01-31 10:30:00", "2024-01-31T10:30:00Z", false},
		{"not a datetime", model.Field{Type: model.DateTime}, "", nil, true},
		{"a choice", model.Field{Type: model.Select, Options: []model.Option{{Value: "a"}, {Value: "b"}}}, "b", "b", false},
		{"not a choice", model.Field{Type: model.Select, Options: []model.Option{{Value: "a"}}}, "z", nil, true},
		{"several choices", model.Field{Type: model.Select, Multiple: true, Options: []model.Option{{Value: "a"}}}, "a", nil, true},
		{"a link", model.Field{Type: model.Link}, map[string]any{"url": "https://e.org", "title": "E"}, map[string]any{"url": "https://e.org", "label": "E"}, false},
		{"a bare link", model.Field{Type: model.Link}, "/about", map[string]any{"url": "/about"}, false},
		{"an unsafe link", model.Field{Type: model.Link}, "javascript:alert(1)", nil, true},
		{"a protocol relative link", model.Field{Type: model.Link}, "//evil.example", nil, true},
		{"JSON text", model.Field{Type: model.JSON}, `{"a":1}`, map[string]any{"a": 1.0}, false},
		{"JSON that is not", model.Field{Type: model.JSON}, `{nope`, `{nope`, false},
		{"JSON as it is", model.Field{Type: model.Custom}, 3.0, 3.0, false},
		{"a field with no equivalent", model.Field{Type: model.Geolocation}, "1,2", nil, true},
		{"a file that is not imported", model.Field{Type: model.Media}, 12.0, nil, true},
		{"a file named by nothing", model.Field{Type: model.Media}, true, nil, true},
		{"a list for one file", model.Field{Type: model.Media}, []any{1.0}, nil, true},
		{"one file for a list", model.Field{Type: model.Media, Multiple: true}, 1.0, nil, true},
		{"a list of files that are not imported", model.Field{Type: model.Media, Multiple: true}, []any{1.0}, nil, true},
	}
	for _, tc := range tests {
		got, why := j.convertField(tc.field, tc.in)
		if (why != "") != tc.fail || !equalJSON(got, tc.want) {
			t.Errorf("%s: convertField() = %v, %q; want %v (fail %v)", tc.name, got, why, tc.want, tc.fail)
		}
	}
}

func equalJSON(a, b any) bool {
	return string(mustJSON(a)) == string(mustJSON(b))
}

func TestInferredFields(t *testing.T) {
	long := strings.Repeat("x", 300)
	for _, tc := range []struct {
		key    string
		sample any
		want   model.Type
		ok     bool
	}{
		{"subtitle", "Short", model.Text, true}, {"body_text", long, model.Textarea, true}, {"multi", "a\nb", model.Textarea, true},
		{"rating", 4.0, model.Number, true}, {"flag", true, model.Boolean, true}, {"data", map[string]any{"a": 1}, model.JSON, true},
		{"gallery", "a:2:{i:0;i:1;}", "", false}, {"_hidden", "x", "", false}, {"has space", "x", "", false}, {"1st", "x", "", false},
	} {
		f, ok := acfField(tc.key, tc.sample)
		if ok != tc.ok || f.Type != tc.want {
			t.Errorf("acfField(%q) = %v, %v", tc.key, f.Type, ok)
		}
	}
	if humanize("event_types-list") != "Event types list" || humanize("") != "Imported" {
		t.Errorf("humanize = %q, %q", humanize("event_types-list"), humanize(""))
	}
	for in, want := range map[string]string{"post": "posts", "category": "categories", "boy": "boys", "news": "news", "y": "ys"} {
		if got := plural(in); got != want {
			t.Errorf("plural(%q) = %q, want %q", in, got, want)
		}
	}
	if got := handles("post_tag"); got[0] != "tags" || got[1] != "tag" {
		t.Errorf("handles(post_tag) = %v", got)
	}
	if got := handles("日本"); got[0] != "imported" {
		t.Errorf("handles(日本) = %v", got)
	}
}

func TestReportLinesAreBounded(t *testing.T) {
	r := newReport(false)
	for i := 0; i < maxLines+5; i++ {
		r.skip("item:post", "1", strings.Repeat("t", 500), strings.Repeat("r", 500))
	}
	if len(r.Lines) != maxLines || r.Dropped != 5 || r.Counts["item:post"].Skipped != maxLines+5 {
		t.Errorf("%d lines, %d dropped, %+v", len(r.Lines), r.Dropped, r.Counts["item:post"])
	}
	if len(r.Lines[0].Reason) > 300 || len(r.Lines[0].Title) > 120 {
		t.Errorf("a line is not cut: %d, %d", len(r.Lines[0].Reason), len(r.Lines[0].Title))
	}
	for range 300 {
		r.author("someone")
	}
	for i := range 300 {
		r.author(strings.Repeat("a", i+1))
	}
	if len(r.Authors) != 200 {
		t.Errorf("%d authors kept", len(r.Authors))
	}
	r.count("media").Imported = 2
	if s := r.Summary(); s["skipped"] != maxLines+5 || s["imported"] != 2 {
		t.Errorf("Summary() = %v", s)
	}
	for _, n := range []Note{{"shortcode", "x"}, {"block", "x"}, {"html", "x"}, {"embed", "x"}, {"media", "x"}, {"script", "x"}, {"other", "x"}} {
		if n.describe() == "" {
			t.Errorf("%v has no description", n)
		}
	}
	if got := distinct([]Note{{"a", "b"}, {"a", "b"}, {"c", "d"}}); len(got) != 2 {
		t.Errorf("distinct() = %v", got)
	}
}
