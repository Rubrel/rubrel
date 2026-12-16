package api_test

import (
	"net/http"
	"testing"

	"github.com/rubrel/rubrel/core/api"
)

// Spec: F-MED-02, F-MED-05, ADR-0090: libraries, their metadata, smart collections and near-duplicates
// over the API.

func TestMediaLibrariesAndTheirMetadata(t *testing.T) {
	f := newMediaFixture(t, api.AllowAll{})
	f.send("POST", "/asset-libraries", `{"handle":"press","name":"Press","fields":[{"key":"agency","type":"text","label":"Agency"}]}`, http.StatusCreated)
	f.send("POST", "/asset-libraries", `{"handle":"press","name":"Press"}`, http.StatusConflict)
	f.send("POST", "/asset-libraries", `{"handle":"x","name":"X","fields":[{"key":"a","type":"group"}]}`, http.StatusUnprocessableEntity)
	f.send("PUT", "/asset-libraries/none", `{"name":"N"}`, http.StatusNotFound)
	updated := f.send("PUT", "/asset-libraries/press", `{"name":"Press kit","fields":[{"key":"agency","type":"text"}]}`, http.StatusOK)
	if updated["name"] != "Press kit" || updated["schema"] == nil {
		t.Fatalf("library = %v", updated)
	}
	list := f.send("GET", "/asset-libraries", "", http.StatusOK)
	if list["can_manage"] != true || len(list["libraries"].([]any)) != 2 {
		t.Fatalf("libraries = %v", list)
	}

	path := "/assets/" + f.ingest("sea.png", picture(t)).ID
	f.send("PATCH", path, `{"library":"press","data":{"agency":"AFP"}}`, http.StatusOK)
	got := f.send("GET", path, "", http.StatusOK)
	if got["library"] != "press" || got["data"].(map[string]any)["agency"] != "AFP" {
		t.Fatalf("asset = %v", got)
	}
	f.send("PATCH", path, `{"data":{"nope":1}}`, http.StatusUnprocessableEntity)
	if page := f.send("GET", "/assets?library=default", "", http.StatusOK); len(page["assets"].([]any)) != 0 {
		t.Errorf("the default library still lists the moved file: %v", page)
	}
	f.send("DELETE", "/asset-libraries/press", "", http.StatusConflict)
	f.send("DELETE", "/asset-libraries/default", "", http.StatusConflict)
	f.send("DELETE", path, "", http.StatusNoContent)
	f.send("DELETE", "/asset-libraries/press", "", http.StatusNoContent)
}

func TestSmartCollectionsAndSimilarImages(t *testing.T) {
	f := newMediaFixture(t, api.AllowAll{})
	saved := f.send("POST", "/asset-searches", `{"name":"Press images","filter":{"library":"press","kind":"image"}}`, http.StatusCreated)
	searches := f.send("GET", "/asset-searches", "", http.StatusOK)["searches"].([]any)
	if len(searches) != 1 || searches[0].(map[string]any)["filter"].(map[string]any)["library"] != "press" {
		t.Fatalf("searches = %v", searches)
	}
	f.send("POST", "/asset-searches", `{"name":" ","filter":{}}`, http.StatusUnprocessableEntity)
	f.send("DELETE", "/asset-searches/"+saved["id"].(string), "", http.StatusNoContent)
	f.send("DELETE", "/asset-searches/"+saved["id"].(string), "", http.StatusNotFound)

	path := "/assets/" + f.ingest("sea.png", picture(t)).ID
	if similar := f.send("GET", path+"/similar", "", http.StatusOK); len(similar["assets"].([]any)) != 0 {
		t.Errorf("similar = %v", similar)
	}
	f.send("GET", "/assets/none/similar", "", http.StatusNotFound)
}

// A caller refused by the permissions gets nothing from any of the routes.
func TestMediaLibraryRoutesRefuseWhoMayNot(t *testing.T) {
	f := newMediaFixture(t, refuseAll{})
	for _, route := range [][3]string{
		{"GET", "/asset-libraries", ""},
		{"POST", "/asset-libraries", `{"handle":"a","name":"A"}`},
		{"PUT", "/asset-libraries/a", `{"name":"A"}`},
		{"DELETE", "/asset-libraries/a", ""},
		{"GET", "/asset-searches", ""},
		{"POST", "/asset-searches", `{"name":"A","filter":{}}`},
		{"DELETE", "/asset-searches/a", ""},
		{"GET", "/assets/a/similar", ""},
	} {
		want := http.StatusForbidden
		if route[0] == "GET" {
			want = http.StatusNotFound // a read that is refused does not say the thing exists
		}
		f.send(route[0], route[1], route[2], want)
	}
}
