package foundation

import (
	"net/http"
	"slices"
	"testing"
)

// The router holds Rubrel's routes and no other: one the framework added would be more specific than the
// catch-all of the site, and would answer in its place.
func TestTheRouterHoldsOnlyTheRoutesGiven(t *testing.T) {
	h := http.NotFoundHandler()
	app, err := New(Config{Routes: []Route{{Pattern: "GET /health", Handler: h}, {Pattern: "/{path...}", Handler: h}}})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, route := range app.app.Routes() {
		got = append(got, route.URI)
	}
	slices.Sort(got)
	if want := []string{"/health", "/{path...}"}; !slices.Equal(got, want) {
		t.Fatalf("routes %q, want %q", got, want)
	}
}
