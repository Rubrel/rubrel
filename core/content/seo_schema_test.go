package content_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/content"
)

// Spec: F-SEO-01, ADR-0051: what is told of an entry's data includes the SEO field the core accepts.
func TestSchemaWithCoreFields(t *testing.T) {
	for _, source := range []string{`{"type":"object"}`, `{"type":"object","properties":{"title":{"type":"string"}}}`} {
		out := string(content.SchemaWithCoreFields(json.RawMessage(source), content.SEOField))
		if !strings.Contains(out, `"canonical"`) || strings.Contains(out, `"$id"`) {
			t.Errorf("SchemaWithCoreFields(%s) = %s", source, out)
		}
	}
	for _, source := range []string{`{"type":"object","properties":{"seo":{"type":"string"}}}`, `true`, `null`} {
		if out := string(content.SchemaWithCoreFields(json.RawMessage(source), content.SEOField)); out != source {
			t.Errorf("SchemaWithCoreFields(%s) = %s, want it unchanged", source, out)
		}
	}
}
