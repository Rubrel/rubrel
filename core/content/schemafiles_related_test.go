package content_test

import (
	"strings"
	"testing"
)

// Spec: F-RECH-03, F-CONT-09, ADR-0093, ADR-0094: whether a collection shows related entries travels with
// its file, both ways.
func TestTheRelatedEntriesSettingTravelsAsAFile(t *testing.T) {
	f := complete(t)
	const path = "collections/topics.json"
	off := f.export()
	on := replaced(t, off, path, `"icon": "tag"`, `"icon": "tag", "related": true`)
	for _, step := range []struct {
		name string
		on   bool
	}{{"on", true}, {"off", false}} {
		files := off
		if step.on {
			files = on
		}
		if report := f.load(files); strings.Join(report.Changed, " ") != path {
			t.Errorf("%s: changed = %v", step.name, report.Changed)
		}
		topics, err := f.service.Collection(t.Context(), "topics")
		if err != nil || topics.Related != step.on {
			t.Errorf("%s: related = %v, %v", step.name, topics.Related, err)
		}
		// An export is imported again without a change.
		if report := f.load(f.export()); len(report.Changed) != 0 {
			t.Errorf("%s: importing the export changed %v", step.name, report.Changed)
		}
	}
}
