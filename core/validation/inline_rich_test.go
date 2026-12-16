package validation_test

import (
	"encoding/json"
	"errors"
	"os"
	"testing"

	"github.com/rubrel/rubrel/core/richtext"
	"github.com/rubrel/rubrel/core/validation"
)

// Spec: ADR-0040.
const richProps = `{
	"type": "object",
	"properties": {
		"intro": {"$ref": "urn:rubrel:schema:inline-rich", "minLength": 2, "maxLength": 5, "x-rubrel-inline": "rich"},
		"note": {"$ref": "urn:rubrel:schema:inline-rich", "x-rubrel-inline": "rich"}
	},
	"required": ["note"]
}`

func TestRichSchemaAcceptsTheSharedCorpus(t *testing.T) {
	raw, err := os.ReadFile("../richtext/testdata/corpus.json")
	if err != nil {
		t.Fatal(err)
	}
	var corpus struct {
		Cases []struct {
			Name  string          `json:"name"`
			Value json.RawMessage `json:"value"`
			Valid bool            `json:"valid"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &corpus); err != nil {
		t.Fatal(err)
	}
	schema, err := validation.Compile([]byte(`{"$ref": "urn:rubrel:schema:inline-rich"}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range corpus.Cases {
		if err := schema.Validate(c.Value); (err == nil) != c.Valid {
			t.Errorf("%s: Validate() = %v, want valid %v", c.Name, err, c.Valid)
		}
	}
}

func TestRichLengthsAndRequiredCountThePlainText(t *testing.T) {
	schema, err := validation.Compile([]byte(richProps))
	if err != nil {
		t.Fatal(err)
	}
	const note = `"note": [{"type": "text", "text": "n"}]`
	for doc, want := range map[string]validation.FieldError{
		`{"intro": [{"type":"text","text":"世界"},{"type":"text","text":"abc","marks":[{"type":"bold"}]}], ` + note + `}`: {},
		`{"intro": [{"type":"text","text":"abcdef"}], ` + note + `}`:                                                    {Path: "/intro", Code: "maxLength"},
		`{"intro": [], ` + note + `}`:    {Path: "/intro", Code: "minLength"},
		`{"intro": "abc", ` + note + `}`: {Path: "/intro", Code: "type"},
		`{"note": []}`:                   {Path: "/note", Code: "required"},
		`{}`:                             {Path: "/note", Code: "required"},
	} {
		err := schema.Validate([]byte(doc))
		var invalid *validation.Error
		if want.Path == "" {
			if err != nil {
				t.Errorf("Validate(%s) = %v, want nil", doc, err)
			}
			continue
		}
		if !errors.As(err, &invalid) || invalid.Fields[0].Path != want.Path || invalid.Fields[0].Code != want.Code {
			t.Errorf("Validate(%s) = %v, want %s %s", doc, err, want.Path, want.Code)
		}
	}
	// A value that is no object has nothing required in it.
	untyped, err := validation.Compile([]byte(`{"required": ["a"], "properties": {"a": {"$ref": "urn:rubrel:schema:inline-rich", "x-rubrel-inline": "rich"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := untyped.Validate([]byte(`[]`)); err != nil {
		t.Errorf("Validate([]) = %v, want nil", err)
	}
}

func TestRichPropDeclarationsAreChecked(t *testing.T) {
	for name, property := range map[string]string{
		"no ref":    `{"type": "array", "x-rubrel-inline": "rich"}`,
		"with type": `{"type": "array", "$ref": "urn:rubrel:schema:inline-rich", "x-rubrel-inline": "rich"}`,
		"widget":    `{"$ref": "urn:rubrel:schema:inline-rich", "x-rubrel-widget": "textarea", "x-rubrel-inline": "rich"}`,
	} {
		if _, err := validation.Compile([]byte(`{"properties": {"a": ` + property + `}}`)); !errors.Is(err, validation.ErrInvalidSchema) {
			t.Errorf("%s: Compile() = %v, want ErrInvalidSchema", name, err)
		}
	}
}

// The schema's href pattern is what guards writes through the API: it accepts an address exactly when
// SafeURL does and the address is already in its stored (trimmed) form.
func checkHref(t testing.TB, schema *validation.Schema, href string) {
	t.Helper()
	doc, err := json.Marshal([]richtext.Node{{Type: "text", Text: "x", Marks: []richtext.Mark{{Type: "link", Attrs: &richtext.Attrs{Href: href}}}}})
	if err != nil {
		t.Fatal(err)
	}
	// Invalid UTF-8 does not survive encoding: judge what the validator really reads.
	var sent []richtext.Node
	if err := json.Unmarshal(doc, &sent); err != nil {
		t.Fatal(err)
	}
	href = sent[0].Marks[0].Attrs.Href
	stored, safe := richtext.SafeURL(href)
	want := safe && stored == href
	if err := schema.Validate(doc); (err == nil) != want {
		t.Errorf("Validate(href %q) = %v, want valid %v", href, err, want)
	}
}

func urlCorpus(t testing.TB) []string {
	t.Helper()
	raw, err := os.ReadFile("../richtext/testdata/corpus.json")
	if err != nil {
		t.Fatal(err)
	}
	var corpus struct {
		URLs [][2]any `json:"urls"`
	}
	if err := json.Unmarshal(raw, &corpus); err != nil {
		t.Fatal(err)
	}
	urls := []string{"/docs ", "/a b", " #a", "#a ", "#a "}
	for _, c := range corpus.URLs {
		url, _ := c[0].(string)
		urls = append(urls, url)
	}
	return urls
}

func richOnly(t testing.TB) *validation.Schema {
	t.Helper()
	schema, err := validation.Compile([]byte(`{"$ref": "urn:rubrel:schema:inline-rich"}`))
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

func TestRichSchemaHoldsLinksToSafeURL(t *testing.T) {
	schema := richOnly(t)
	for _, url := range urlCorpus(t) {
		checkHref(t, schema, url)
	}
}

func FuzzRichSchemaHref(f *testing.F) {
	for _, url := range urlCorpus(f) {
		f.Add(url)
	}
	schema := richOnly(f)
	f.Fuzz(func(t *testing.T, href string) { checkHref(t, schema, href) })
}
