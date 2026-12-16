package content

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// The query grammar of ADR 0011: every surface (REST, MCP, admin) hands the raw parameters to the
// service, which parses them once into an EntryQuery checked against the collection's JSON Schema.

// Cost limits of ADR 0011: every query has a bounded cost.
const (
	DefaultPageSize = 20
	MaxPageSize     = 100
	MaxConditions   = 20
	MaxSortKeys     = 3
	MaxIncludeDepth = 3
	// MaxIncludePaths bounds the relation paths of one query, and MaxIncluded the entries they load.
	MaxIncludePaths = 10
	MaxIncluded     = 1000
	maxInValues     = 100
	maxFilterBytes  = 8 << 10
)

// ErrInvalidQuery reports a malformed query; errors.As the error to *QueryError for the details.
var ErrInvalidQuery = errors.New("invalid query")

// Stable codes of query issues, part of the v1 contract (ADR 0011).
const (
	CodeMalformed           = "malformed"
	CodeUnknownField        = "unknown_field"
	CodeUnsupportedOperator = "unsupported_operator"
	CodeInvalidValue        = "invalid_value"
	CodeTooManyConditions   = "too_many_conditions"
	CodeNotSortable         = "not_sortable"
	CodeTooManySortKeys     = "too_many_sort_keys"
	CodeUnknownRelation     = "unknown_relation"
	CodeIncludeTooDeep      = "include_too_deep"
	CodeIncludeTooLarge     = "include_too_large"
	CodePageSizeOutOfRange  = "page_size_out_of_range"
	CodeInvalidCursor       = "invalid_cursor"
)

// QueryIssue is one problem in a query. Pointer is a JSON Pointer into the parameters, such as
// "/filter/title/gt" or "/sort/1".
type QueryIssue struct {
	Pointer string
	Code    string
	Detail  string
}

// QueryError lists every problem found in a query.
type QueryError struct {
	Issues []QueryIssue
}

func (e *QueryError) Error() string {
	parts := make([]string, len(e.Issues))
	for i, issue := range e.Issues {
		parts[i] = issue.Pointer + ": " + issue.Detail
	}
	return ErrInvalidQuery.Error() + ": " + strings.Join(parts, "; ")
}

// Is makes errors.Is(err, ErrInvalidQuery) true.
func (e *QueryError) Is(target error) bool { return target == ErrInvalidQuery }

func (e *QueryError) add(pointer, code, format string, args ...any) {
	e.Issues = append(e.Issues, QueryIssue{Pointer: pointer, Code: code, Detail: fmt.Sprintf(format, args...)})
}

func (e *QueryError) orNil() error {
	if len(e.Issues) == 0 {
		return nil
	}
	return e
}

// QueryParams are the raw parameters of an entry list, as a surface receives them. Empty means default.
type QueryParams struct {
	// Filter is a JSON object: {"field": {"op": value}}, with "and", "or" and "not" combinators.
	Filter string
	// Fields is a comma-separated sparse fieldset.
	Fields string
	// Sort is a comma-separated list of sortable fields, "-" first for descending order.
	Sort string
	// Include is a comma-separated list of relation paths.
	Include string
	// Locale is a BCP 47 tag.
	Locale string
	// Resolve is a comma-separated list of what to compute beyond the stored data: "styles".
	Resolve string
	// Published asks for published copies only, whoever calls. No surface takes it from a client.
	Published bool
	// PageSize is the number of entries per page, 0 for the default.
	PageSize int
	// After is the opaque cursor of the previous page.
	After string
	// Offset skips that many entries: the numbered pages of the public index. No surface takes it
	// from a client.
	Offset int
}

// Operator is a filter operator of ADR 0011.
type Operator string

// The operators of ADR 0011.
const (
	Eq       Operator = "eq"
	Ne       Operator = "ne"
	In       Operator = "in"
	Contains Operator = "contains"
	Gt       Operator = "gt"
	Gte      Operator = "gte"
	Lt       Operator = "lt"
	Lte      Operator = "lte"
	Between  Operator = "between"
	Near     Operator = "near"
	Exists   Operator = "exists"
)

// Combinator joins filters.
type Combinator string

// The combinators of ADR 0011.
const (
	And Combinator = "and"
	Or  Combinator = "or"
	Not Combinator = "not"
)

// Filter is a node of the filter tree: either a combinator over Filters, or a single Condition.
type Filter struct {
	Combinator Combinator
	Filters    []Filter
	Condition  Condition
}

// Condition tests one field. Field is a system field or a path into the entry data, dot-separated.
type Condition struct {
	Field string
	Op    Operator
	Value json.RawMessage
	// Kind is the field's type, resolved from the collection's schema by the service.
	Kind FieldKind
}

// Path returns the data path of the condition's field.
func (c Condition) Path() []string { return strings.Split(c.Field, ".") }

// SortKey is one sort key.
type SortKey struct {
	Field      string
	Descending bool
}

// EntryQuery is a parsed, checked entry query, ready for the repository.
type EntryQuery struct {
	Collection string
	// Filter is nil when every entry matches.
	Filter *Filter
	// Sort always has at least one key; the entry ID breaks ties, in ascending order.
	Sort   []SortKey
	Locale string
	// Published reads the published copies, and only those.
	Published bool
	// AuthorID, when not empty, keeps that author's entries only.
	AuthorID string
	// Resolve is what the response computes beyond the stored data.
	Resolve Resolve
	// Limit is the number of entries to return.
	Limit int
	// After is the position of the last entry of the previous page, nil on the first page.
	After *Cursor
	// Offset is the number of matching entries to skip.
	Offset int
	// Include is the relation paths to load with the page, each a list of reference field keys. The
	// repository does not read it: the service loads them after the page (F-CONT-08).
	Include [][]string
}

// The sort keys that order entries by hand and as a tree. Their names start with an underscore, which
// no data field can (the key pattern of the content model), so they never shadow a field.
const (
	positionKey = "_position"
	treeKey     = "_tree"
)

// defaultSorts is the order of a collection's entries when the query names none (F-CONT-01): newest
// first, the order of the editors' placement, or the tree.
var defaultSorts = map[SortMode][]SortKey{
	SortByDate: {{Field: "created_at", Descending: true}},
	SortManual: {{Field: positionKey}, {Field: "created_at"}},
	SortAsTree: {{Field: treeKey}},
}

func defaultSort(mode SortMode) []SortKey {
	if keys, ok := defaultSorts[mode]; ok {
		return keys
	}
	return defaultSorts[SortByDate]
}

// parseQuery checks raw parameters against a collection's fields.
func parseQuery(collection string, mode SortMode, fields schemaFields, relations relationLookup, p QueryParams, cursors cursorSigner) (EntryQuery, Fields, error) {
	q := EntryQuery{Collection: collection, Locale: p.Locale, Limit: p.PageSize}
	problems := &QueryError{}
	q.Filter = parseFilter(p.Filter, fields, problems)
	q.Sort = parseSort(p.Sort, mode, fields, problems)
	projection := parseFields(p.Fields, fields, problems)
	q.Include = parseInclude(p.Include, collection, relations, problems)
	checkLocale(p.Locale, problems)
	q.Resolve = parseResolve(p.Resolve, problems)
	q.Limit = pageSize(p.PageSize, problems)
	if p.After != "" && len(problems.Issues) == 0 {
		after, err := cursors.decode(p.After, q.Sort)
		if err != nil {
			problems.add("/page/after", CodeInvalidCursor, "the cursor is invalid or stale: start again from the first page")
		}
		q.After = after
	}
	return q, projection, problems.orNil()
}

// Resolve says what a response computes beyond the stored data (ADR 0011 amended by ADR 0042). Stored
// data is always returned as it is; resolving only adds.
type Resolve struct {
	// Styles adds, for each block of the entry's documents, the classes, the HTML id and the CSS values
	// the theme resolves from its style attributes.
	Styles bool
}

// ParseResolve reads the resolve parameter: a comma-separated list, for now "styles" only. Anything
// else is an invalid value, never ignored.
func ParseResolve(raw string) (Resolve, error) {
	problems := &QueryError{}
	r := parseResolve(raw, problems)
	return r, problems.orNil()
}

func parseResolve(raw string, problems *QueryError) Resolve {
	var r Resolve
	for i, name := range splitList(raw) {
		if name != "styles" {
			problems.add("/resolve/"+strconv.Itoa(i), CodeInvalidValue, "%q cannot be resolved: use styles", name)
			continue
		}
		r.Styles = true
	}
	return r
}

func pageSize(size int, problems *QueryError) int {
	switch {
	case size == 0:
		return DefaultPageSize
	case size < 1 || size > MaxPageSize:
		problems.add("/page/size", CodePageSizeOutOfRange, "the page size must be between 1 and %d", MaxPageSize)
	}
	return size
}

func checkLocale(locale string, problems *QueryError) {
	if locale != "" && !localePattern.MatchString(locale) {
		problems.add("/locale", CodeInvalidValue, "%q is not a language tag", locale)
	}
}

func parseSort(raw string, mode SortMode, fields schemaFields, problems *QueryError) []SortKey {
	names := splitList(raw)
	if len(names) == 0 {
		return defaultSort(mode)
	}
	if len(names) > MaxSortKeys {
		problems.add("/sort", CodeTooManySortKeys, "at most %d sort keys", MaxSortKeys)
		return defaultSort(mode)
	}
	keys := make([]SortKey, 0, len(names))
	seen := map[string]bool{}
	for i, name := range names {
		key := SortKey{Field: strings.TrimPrefix(name, "-"), Descending: strings.HasPrefix(name, "-")}
		pointer := "/sort/" + strconv.Itoa(i)
		switch {
		case seen[key.Field]:
			problems.add(pointer, CodeMalformed, "%q is sorted on twice", key.Field)
		case key.Field == treeKey && len(names) > 1:
			problems.add(pointer, CodeMalformed, "the tree order stands alone: it cannot be combined with another sort key")
		case key.Field == treeKey, key.Field == positionKey, systemFields[key.Field].sortable, fields.sortable(key.Field):
			keys = append(keys, key)
		case fields.has(key.Field):
			problems.add(pointer, CodeNotSortable, "%q is not an indexed field of a single value, so entries cannot be sorted on it", key.Field)
		default:
			problems.add(pointer, CodeUnknownField, "unknown field %q", key.Field)
		}
		seen[key.Field] = true
	}
	return keys
}

// Fields is a sparse fieldset: the fields an entry is returned with.
type Fields struct {
	names map[string]bool // nil means every field
}

// Includes reports whether the field is returned.
func (f Fields) Includes(name string) bool { return f.names == nil || f.names[name] }

// Project removes the data fields that are not returned.
func (f Fields) Project(e Entry) Entry {
	if f.names == nil {
		return e
	}
	var data map[string]json.RawMessage
	if json.Unmarshal(e.Data, &data) != nil {
		return e
	}
	for name := range data {
		if !f.names[name] {
			delete(data, name)
		}
	}
	e.Data, _ = json.Marshal(data) // cannot fail: data was just decoded
	return e
}

func parseFields(raw string, fields schemaFields, problems *QueryError) Fields {
	names := splitList(raw)
	if len(names) == 0 {
		return Fields{}
	}
	projection := Fields{names: map[string]bool{"id": true}}
	for i, name := range names {
		if _, system := systemFields[name]; !system && !fields.hasTopLevel(name) {
			problems.add("/fields/"+strconv.Itoa(i), CodeUnknownField, "unknown field %q", name)
		}
		projection.names[name] = true
	}
	return projection
}

func splitList(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	for i, part := range parts {
		parts[i] = strings.TrimSpace(part)
	}
	return parts
}

// parseFilter decodes the filter JSON and checks every condition against the collection's fields.
func parseFilter(raw string, fields schemaFields, problems *QueryError) *Filter {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	if len(raw) > maxFilterBytes {
		problems.add("/filter", CodeMalformed, "the filter is longer than %d bytes", maxFilterBytes)
		return nil
	}
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.UseNumber()
	var node map[string]json.RawMessage
	if err := decoder.Decode(&node); err != nil || decoder.More() {
		problems.add("/filter", CodeMalformed, "the filter must be a JSON object")
		return nil
	}
	p := filterParser{fields: fields, problems: problems}
	f := p.object("/filter", node)
	if p.conditions > MaxConditions {
		problems.add("/filter", CodeTooManyConditions, "at most %d conditions", MaxConditions)
	}
	return &f
}

type filterParser struct {
	fields     schemaFields
	problems   *QueryError
	conditions int
}

// object parses {"a": ..., "or": [...]}: several keys are joined with "and".
func (p *filterParser) object(pointer string, node map[string]json.RawMessage) Filter {
	all := Filter{Combinator: And}
	for _, key := range sortedKeys(node) {
		all.Filters = append(all.Filters, p.member(pointer+"/"+escapePointer(key), key, node[key]))
	}
	if len(all.Filters) == 1 {
		return all.Filters[0]
	}
	return all
}

func (p *filterParser) member(pointer, key string, value json.RawMessage) Filter {
	switch Combinator(key) {
	case And, Or:
		var list []map[string]json.RawMessage
		if json.Unmarshal(value, &list) != nil || len(list) == 0 {
			p.problems.add(pointer, CodeMalformed, "%q takes a non-empty array of filters", key)
			return Filter{}
		}
		f := Filter{Combinator: Combinator(key)}
		for i, item := range list {
			f.Filters = append(f.Filters, p.object(pointer+"/"+strconv.Itoa(i), item))
		}
		return f
	case Not:
		var inner map[string]json.RawMessage
		if json.Unmarshal(value, &inner) != nil || inner == nil {
			p.problems.add(pointer, CodeMalformed, `"not" takes a filter object`)
			return Filter{}
		}
		return Filter{Combinator: Not, Filters: []Filter{p.object(pointer, inner)}}
	}
	return p.field(pointer, key, value)
}

// field parses {"title": "x"} (eq) or {"title": {"op": value, ...}} (several operators joined with "and").
func (p *filterParser) field(pointer, name string, value json.RawMessage) Filter {
	kind, ok := p.fields.kind(name)
	if !ok {
		p.problems.add(pointer, CodeUnknownField, "unknown field %q", name)
		return Filter{}
	}
	var ops map[string]json.RawMessage
	if bytes.HasPrefix(bytes.TrimSpace(value), []byte("{")) && json.Unmarshal(value, &ops) == nil && len(ops) > 0 {
		all := Filter{Combinator: And}
		for _, op := range sortedKeys(ops) {
			all.Filters = append(all.Filters, p.condition(pointer+"/"+escapePointer(op), Condition{Field: name, Op: Operator(op), Value: ops[op], Kind: kind}))
		}
		if len(all.Filters) == 1 {
			return all.Filters[0]
		}
		return all
	}
	return p.condition(pointer, Condition{Field: name, Op: Eq, Value: value, Kind: kind})
}

func (p *filterParser) condition(pointer string, c Condition) Filter {
	p.conditions++
	if err := c.Kind.check(c.Op, c.Value); err != nil {
		code := CodeInvalidValue
		if errors.Is(err, errUnsupportedOperator) {
			code = CodeUnsupportedOperator
		}
		p.problems.add(pointer, code, "%s", err.Error())
	}
	return Filter{Condition: c}
}

func escapePointer(token string) string {
	return strings.ReplaceAll(strings.ReplaceAll(token, "~", "~0"), "/", "~1")
}
