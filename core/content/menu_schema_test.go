package content

import (
	"encoding/json"
	"testing"

	"github.com/rubrel/rubrel/core/validation"
)

// Spec: F-CONT-07, ADR-0055: the fixed schema of a menu, without a database.
func TestTheMenuSchemaAllowsOnlySafeAddresses(t *testing.T) {
	schema, err := validation.Compile(menuSchema)
	if err != nil {
		t.Fatal(err)
	}
	for address, ok := range map[string]bool{
		"/": true, "/a/b?c=1": true, "#top": true, "HTTPS://example.com": true, "http://example.com": true,
		"mailto:a@example.com": true, "tel:+33100000000": true,
		"": false, "javascript:alert(1)": false, "data:text/html,x": false, "//evil.example": false,
		`/\evil.example`: false, "/a\tb": false, "https://a\nb": false, "about": false,
	} {
		data, _ := json.Marshal(map[string]any{"items": []any{map[string]any{"label": "X", "url": address}}})
		if got := schema.Validate(data) == nil; got != ok {
			t.Errorf("%q accepted = %v, want %v", address, got, ok)
		}
	}
}
