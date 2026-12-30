package content

import (
	_ "embed"
	"encoding/json"
)

// SEOField is the entry field that holds what search engines and agents are told about an entry
// (F-SEO-01, ADR 0051). Being part of the data, it follows the publication workflow: it is revised,
// published and restricted by field rules like any other field. A collection whose schema declares a
// property of that name keeps its own meaning of it.
const SEOField = "seo"

//go:embed seo.schema.json
var seoSchemaJSON []byte

var seoSchema = mustCompile(seoSchemaJSON)

// SEO is what an entry says of itself to search engines and agents. An empty value means the default.
type SEO struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	Canonical   string `json:"canonical"`
	NoIndex     bool   `json:"noindex"`
}

// SEOOf reads the SEO field of an entry's data. Data without one, or with a collection's own "seo"
// of another shape, gives the zero value.
func SEOOf(data json.RawMessage) SEO { return coreValue[SEO](data, SEOField, seoSchema) }
