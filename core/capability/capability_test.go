package capability

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
)

// The fixture capabilities used across the tests (F-IA-06, ADR 0014).

type draftInput struct {
	Collection string `json:"collection"`
	Title      string `json:"title"`
}

type draft struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

const draftInputSchema = `{
	"type": "object",
	"properties": {
		"collection": {"type": "string", "minLength": 1},
		"title": {"type": "string", "minLength": 1}
	},
	"required": ["collection", "title"],
	"additionalProperties": false
}`

const draftSchema = `{
	"type": "object",
	"properties": {"id": {"type": "string", "minLength": 1}, "title": {"type": "string"}},
	"required": ["id", "title"]
}`

func createDraft(_ context.Context, in draftInput) (draft, error) {
	return draft{ID: in.Collection + "-1", Title: in.Title}, nil
}

func validDraft(id string) *Builder[draftInput, draft] {
	return New[draftInput, draft](id, "entries:articles.create").
		Title("Create a draft").
		Description("Create a draft entry in a collection.").
		Input(draftInputSchema).
		Output(draftSchema).
		Expose(MCP, Palette, Agents).
		Handle(createDraft)
}

func fixtureRegistry(t *testing.T) *Registry {
	t.Helper()
	r := NewRegistry()
	defs := []Definition{
		validDraft("entries.createDraft"),
		New[struct{}, draft]("assets.listRecent", "assets.read").
			Title("List recent media").
			Description("List the most recently uploaded media items.").
			Input(`{"type": "object"}`).
			Output(`{"type": "object", "properties": {"items": {"type": "array"}}}`).
			Expose(MCP, API).
			Handle(func(context.Context, struct{}) (draft, error) { return draft{}, nil }),
		New[draftInput, draft]("entries.publish", "entries:articles.publish").
			Title("Publish an article").
			Description("Publish the latest draft of an article.").
			Input(draftInputSchema).
			Output(draftSchema).
			Expose(Palette, API, Palette).
			Destructive().
			Handle(createDraft),
	}
	for _, d := range defs {
		if err := r.Register(d); err != nil {
			t.Fatal(err)
		}
	}
	return r
}

// F-IA-06: a declaration is rejected unless it is complete, well-formed and allowed on its surfaces.
func TestRegisterRejectsInvalidDeclarations(t *testing.T) {
	cases := map[string]struct {
		def  Definition
		want string
	}{
		"bad id":              {validDraft("entries.create-draft"), "camelCase"},
		"id without domain":   {validDraft("createDraft"), "camelCase"},
		"id too long":         {validDraft("entries." + strings.Repeat("a", 60)), "camelCase"},
		"no title":            {validDraft("entries.a").Title(""), "missing title"},
		"no description":      {validDraft("entries.a").Description(""), "missing description"},
		"no handler":          {validDraft("entries.a").Handle(nil), "missing handler"},
		"no permission":       {New[draftInput, draft]("entries.a", "").Title("T").Description("D").Handle(createDraft), "permission"},
		"no surface":          {New[draftInput, draft]("entries.a", "entries:articles.read").Title("T").Description("D").Handle(createDraft), "no surface"},
		"unknown surface":     {validDraft("entries.a").Expose("email"), "unknown surface"},
		"publish via MCP":     {New[draftInput, draft]("entries.a", "entries:articles.publish").Title("T").Description("D").Handle(createDraft).Expose(MCP), "ADR 0013"},
		"settings via agents": {New[draftInput, draft]("entries.a", "settings.update").Title("T").Description("D").Handle(createDraft).Expose(Agents), "ADR 0013"},
		"input not JSON":      {validDraft("entries.a").Input(`{`), "input schema: not valid JSON"},
		"input not object":    {validDraft("entries.a").Input(`{"type": "string"}`), "input schema: the root"},
		"input invalid":       {validDraft("entries.a").Input(`{"type": "object", "minProperties": -1}`), "input schema"},
		"input external ref":  {validDraft("entries.a").Input(`{"type": "object", "$ref": "file:///etc/passwd"}`), "self-contained"},
		"output missing":      {validDraft("entries.a").Output(""), "output schema"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			err := NewRegistry().Register(tc.def)
			if !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Register() = %v, want ErrInvalid mentioning %q", err, tc.want)
			}
		})
	}
}

// F-IA-06: an identifier is declared once.
func TestRegisterRejectsDuplicates(t *testing.T) {
	r := fixtureRegistry(t)
	if err := r.Register(validDraft("entries.createDraft")); !errors.Is(err, ErrDuplicate) {
		t.Fatalf("Register() = %v, want ErrDuplicate", err)
	}
}

// ADR 0014: generation reads the registry in a stable order, whatever the registration order.
func TestListingIsSortedByID(t *testing.T) {
	r := NewRegistry()
	for _, id := range []string{"entries.b", "assets.z", "entries.a"} {
		if err := r.Register(validDraft(id)); err != nil {
			t.Fatal(err)
		}
	}
	var ids []string
	for _, c := range r.All() {
		ids = append(ids, c.ID())
	}
	if want := []string{"assets.z", "entries.a", "entries.b"}; !slices.Equal(ids, want) {
		t.Fatalf("All() = %v, want %v", ids, want)
	}
}

func TestCapabilityAccessors(t *testing.T) {
	r := fixtureRegistry(t)
	c, ok := r.Lookup("entries.publish")
	if !ok {
		t.Fatal("Lookup() found nothing")
	}
	if _, ok := r.Lookup("entries.missing"); ok {
		t.Fatal("Lookup() found a capability that was never registered")
	}
	checks := map[string][2]string{
		"ID":             {c.ID(), "entries.publish"},
		"Title":          {c.Title(), "Publish an article"},
		"Description":    {c.Description(), "Publish the latest draft of an article."},
		"TitleKey":       {c.TitleKey(), "capabilities.entries.publish.title"},
		"DescriptionKey": {c.DescriptionKey(), "capabilities.entries.publish.description"},
		"Permission":     {c.Permission().String(), "entries:articles.publish"},
		"OutputSchema":   {string(c.OutputSchema())[:16], `{"type":"object"`},
	}
	for name, got := range checks {
		if got[0] != got[1] {
			t.Errorf("%s() = %q, want %q", name, got[0], got[1])
		}
	}
	if got := c.Surfaces(); !slices.Equal(got, []Surface{API, Palette}) {
		t.Errorf("Surfaces() = %v, want sorted and without duplicates", got)
	}
	if c.ExposedTo(MCP) {
		t.Error("a publishing capability is exposed to MCP")
	}
	if !c.Destructive() {
		t.Error("a capability declared Destructive() is not")
	}
	if other, _ := r.Lookup("entries.createDraft"); other.Destructive() {
		t.Error("a capability that was not declared Destructive() is")
	}
}
