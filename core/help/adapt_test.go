package help

import (
	"slices"
	"testing"

	"github.com/rubrel/rubrel/core/content"
	contentpg "github.com/rubrel/rubrel/core/content/postgres"
	"github.com/rubrel/rubrel/core/database"
	"github.com/rubrel/rubrel/core/database/databasetest"
	"github.com/rubrel/rubrel/core/model"
)

const talks = `{"type":"object","properties":{
	"title":{"type":"string","title":"Title","description":"What readers see first."},
	"summary":{"type":"string","title":"Summary"}}}`

// F-AIDE-01, AGENTS.md rule 1: the help of a field is derived from the collection's schema, down into its
// groups, for the collections the caller may read.
func TestTheSchemaGivesTheHelpOfFields(t *testing.T) {
	db := databasetest.Open(t)
	if err := database.Migrate(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	contents := content.NewService(contentpg.NewRepository(db))
	for _, handle := range []string{"talks", "secrets"} {
		if _, err := contents.CreateCollection(t.Context(), content.Collection{Handle: handle, Name: handle}, []byte(talks)); err != nil {
			t.Fatal(err)
		}
	}
	got, err := FromContent(contents).Collections(t.Context(), session(t, "entries:talks.read"))
	if err != nil || len(got) != 1 || got[0].Handle != "talks" {
		t.Fatalf("Collections() = %+v, %v", got, err)
	}
	help := map[string]string{}
	for _, f := range got[0].Fields {
		help[f.Path] = f.Help
	}
	if help["title"] != "What readers see first." {
		t.Errorf("fields = %v", help)
	}
	if _, ok := help["summary"]; !ok {
		t.Errorf("fields = %v", help)
	}
}

// Blueprints share fields, a field with no key (a field set not yet expanded) has no help key, and the
// fields of a group have the group's path.
func TestAFieldOfTwoBlueprintsIsListedOnce(t *testing.T) {
	fields := []model.Field{{Key: "title", Help: "A"}, {Type: model.Set, Set: "seo"}, {Key: "title", Help: "B"},
		{Key: "author", Type: model.Group, Fields: []model.Field{{Key: "name", Help: "C"}}}}
	var paths []string
	for _, f := range appendFields(nil, map[string]bool{}, "", fields) {
		paths = append(paths, f.Path+"="+f.Help)
	}
	if want := []string{"title=A", "author=", "author.name=C"}; !slices.Equal(paths, want) {
		t.Errorf("appendFields() = %v, want %v", paths, want)
	}
}
