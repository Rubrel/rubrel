package foundation

import (
	"log/slog"
	"strings"
	"testing"
)

func TestRoutableKeepsPrefixesAndAddsNone(t *testing.T) {
	for path, want := range map[string]string{
		"": "/", "/": "/", "*": "/*", "/a": "/a", "/a/": "/a/_", "//a": "/_/a", "/a//b": "/a/_/b",
		"/a/../b": "/a/_/b", "/./a": "/_/a", "/a/.": "/a/_", "/a/...": "/a/...", "//": "/_/_",
	} {
		if got := routable(path); got != want {
			t.Errorf("routable(%q) = %q, want %q", path, got, want)
		}
	}
}

func FuzzRoutable(f *testing.F) {
	for _, seed := range []string{"/", "//a/../b/", "/api/v1/./x"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, path string) {
		got := routable(path)
		segments := strings.Split(strings.TrimPrefix(got, "/"), "/")
		for _, segment := range segments {
			if got != "/" && (segment == "" || segment == "." || segment == "..") {
				t.Fatalf("routable(%q) = %q has a segment the router would redirect", path, got)
			}
		}
		// Segment for segment, the path is the one that was sent.
		sent := strings.Split(strings.TrimPrefix(path, "/"), "/")
		if got != "/" && len(segments) != len(sent) {
			t.Fatalf("routable(%q) = %q changes the number of segments", path, got)
		}
	})
}

func TestTheQuietHandlerStaysQuietWhenDerived(t *testing.T) {
	var out strings.Builder
	h := quiet{slog.NewTextHandler(&out, &slog.HandlerOptions{Level: slog.LevelDebug})}
	logger := slog.New(h).With("a", 1).WithGroup("g")
	logger.Debug("hidden")
	logger.Info("shown", "b", 2)
	if got := out.String(); strings.Contains(got, "hidden") || !strings.Contains(got, "msg=shown a=1 g.b=2") {
		t.Fatal(got)
	}
}
