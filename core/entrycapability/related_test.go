package entrycapability_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/permission"
)

// Spec: F-RECH-03, ADR-0093: the choice of related entries is told where it does something, to who may read it.
func TestCollectionsAdvertiseTheRelatedEntries(t *testing.T) {
	f := newFixture(t)
	closed := json.RawMessage(`{"type":"object","additionalProperties":false,"properties":{"title":{"type":"string"}}}`)
	for handle, on := range map[string]bool{"with": true, "without": false} {
		if _, err := f.service.CreateCollection(t.Context(), content.Collection{Handle: handle, Name: handle, Related: on}, closed); err != nil {
			t.Fatal(err)
		}
		err := f.advertised(admin(), handle).Validate(json.RawMessage(`{"title":"T","_related":{"pinned":[]}}`))
		if (err == nil) != on {
			t.Errorf("%s: %v", handle, err)
		}
	}
	hidden := permission.Role{
		Grants:     grants("with", capability.Read),
		FieldRules: []permission.FieldRule{{Collection: "with", Field: content.RelatedField, Access: permission.Hidden}},
	}
	// A schema with hidden fields is open: the name is what must not be told.
	if listed := asJSON(t, f.must(f.as(hidden), "site.listCollections", `{}`)); strings.Contains(listed, content.RelatedField) {
		t.Errorf("a hidden choice is advertised: %s", listed)
	}
}
