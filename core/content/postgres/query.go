package postgres

import (
	"encoding/json"
	"strconv"
	"strings"

	"github.com/rubrel/rubrel/core/content"
)

// The typed query of ADR 0011 compiles to parameterized SQL. The SQL text is assembled from the
// constant fragments of this file only: field names, JSON paths and values are always bound as
// parameters ($n), never written into the text (harness rule go-sql-injection).

// column is a system field: its SQL expression and the type its parameters are cast to.
type column struct {
	expr, cast string
}

var columns = map[string]column{
	"id":         {"e.id", "uuid"},
	"slug":       {"e.slug", "text"},
	"locale":     {"e.locale", "text"},
	"status":     {"e.status", "text"},
	"created_at": {"e.created_at", "timestamptz"},
	"updated_at": {"e.updated_at", "timestamptz"},
	positionKey:  {"e.sort_position", "integer"},
}

var comparisons = map[content.Operator]string{
	content.Eq: " = ", content.Ne: " <> ", content.Gt: " > ", content.Gte: " >= ", content.Lt: " < ", content.Lte: " <= ",
}

// sqlBuilder accumulates constant SQL fragments and the parameters they reference.
type sqlBuilder struct {
	text strings.Builder
	args []any
}

func (b *sqlBuilder) write(fragments ...string) {
	for _, f := range fragments {
		b.text.WriteString(f)
	}
}

// param binds a value and returns its placeholder.
func (b *sqlBuilder) param(v any) string {
	b.args = append(b.args, v)
	return "$" + strconv.Itoa(len(b.args))
}

// findEntries compiles a query to SQL.
func findEntries(q content.EntryQuery) (string, []any) {
	b := &sqlBuilder{}
	handle := b.param(q.Collection)
	tree := len(q.Sort) == 1 && q.Sort[0].Field == treeKey
	if tree {
		b.treeOrder(q.Published, handle)
	}
	from := entriesFrom
	if q.Published {
		from = publishedFrom
	}
	b.write(from)
	if tree {
		b.write(` JOIN tree ON tree.id = e.id`)
	}
	// The collection is also named by its ID, which the planner reads as a constant: the join on the
	// handle alone keeps it from using an index that starts with the collection (ADR 0078).
	b.write(` WHERE e.deleted_at IS NULL AND d.kind = 'collection' AND d.handle = `, handle,
		` AND e.collection_id = (SELECT x.id FROM schema_definitions x WHERE x.kind = 'collection' AND x.handle = `, handle, `)`)
	if q.AuthorID != "" {
		b.write(` AND e.author_id = `, b.param(q.AuthorID))
	}
	if q.Locale != "" {
		b.write(` AND e.locale = `, b.param(q.Locale))
	}
	if q.Filter != nil {
		b.write(` AND `)
		b.filter(*q.Filter)
	}
	if q.After != nil {
		b.write(` AND `)
		b.after(q.Sort, q.After)
	}
	b.write(` ORDER BY `)
	if tree {
		b.write(treePath, `, `)
	}
	for _, key := range q.Sort {
		if key.Field != treeKey {
			expr, _ := b.sortTerm(key.Field)
			b.write(expr, direction(key.Descending), `, `)
		}
	}
	b.write(`e.id LIMIT `, b.param(q.Limit))
	if q.Offset > 0 {
		b.write(` OFFSET `, b.param(q.Offset))
	}
	return b.text.String(), b.args
}

// treeKey and positionKey name the sort keys of manual and tree order, as in the query grammar.
const (
	treeKey     = "_tree"
	positionKey = "_position"
	// treePath is the order of the tree: C collation, so that a parent comes before its children and
	// every level compares the fixed-width keys of treeOrder byte by byte.
	treePath = `tree.path COLLATE "C"`
)

// sortTerm returns the SQL expression of a sort key and the type its cursor value is cast to: a column,
// or, for an indexed data field, the value at its path with "no value" read as JSON null, which sorts
// before every other value. The expression is the one of the index ADR 0078 creates, so the planner
// can read the entries in order from it.
func (b *sqlBuilder) sortTerm(field string) (expr, cast string) {
	if col, system := columns[field]; system {
		return col.expr, col.cast
	}
	return `coalesce(e.data #> ` + b.param([]string{field}) + `::text[], 'null'::jsonb)`, "jsonb"
}

// treeOrder writes the recursive query that gives every entry of the collection the path of its place in
// the tree: the keys of its ancestors and its own, each made of its position, its creation time and its
// ID, so that siblings follow the order editors gave them. An entry whose parent is not in the
// collection (deleted, offline in the published copy, or none) starts a branch of its own.
func (b *sqlBuilder) treeOrder(published bool, handle string) {
	source := `SELECT id, collection_id, data, sort_position, created_at FROM entries WHERE deleted_at IS NULL`
	if published {
		source = `SELECT id, collection_id, published_data AS data, sort_position, created_at FROM entries
			WHERE deleted_at IS NULL AND published_revision IS NOT NULL AND (unpublish_at IS NULL OR unpublish_at > now())`
	}
	b.write(`WITH RECURSIVE src AS (`, source,
		` AND collection_id = (SELECT x.id FROM schema_definitions x WHERE x.kind = 'collection' AND x.handle = `, handle, `)),
	tree (id, path, depth) AS (
		SELECT s.id, `, treeSiblingKey("s"), `, 1 FROM src s
		WHERE coalesce(s.data ->> 'parent', '') = '' OR NOT EXISTS (SELECT 1 FROM src p WHERE p.id::text = s.data ->> 'parent')
		UNION ALL
		SELECT c.id, t.path || '/' || `, treeSiblingKey("c"), `, t.depth + 1 FROM src c JOIN tree t ON c.data ->> 'parent' = t.id::text
		WHERE t.depth < 100)
	`)
}

// treeSiblingKey is the key of an entry among its siblings, of a fixed width so that comparing the text
// compares the position, then the creation time, then the ID.
func treeSiblingKey(alias string) string {
	return `lpad(` + alias + `.sort_position::text, 10, '0') || to_char(` + alias + `.created_at AT TIME ZONE 'UTC', 'YYYYMMDDHH24MISSUS') || ` + alias + `.id::text`
}

func direction(descending bool) string {
	if descending {
		return ` DESC`
	}
	return ` ASC`
}

func (b *sqlBuilder) filter(f content.Filter) {
	switch f.Combinator {
	case content.And, content.Or:
		b.write(`(`)
		for i, operand := range f.Filters {
			if i > 0 {
				b.write(` `, strings.ToUpper(string(f.Combinator)), ` `)
			}
			b.filter(operand)
		}
		b.write(`)`)
	case content.Not:
		b.write(`NOT `)
		b.filter(f.Filters[0])
	default:
		if col, system := columns[f.Condition.Field]; system {
			b.systemCondition(col, f.Condition)
		} else {
			b.dataCondition(f.Condition)
		}
	}
}

// systemCondition compares a column; the service has checked that the operator applies.
func (b *sqlBuilder) systemCondition(col column, c content.Condition) {
	switch c.Op {
	case content.In:
		b.write(col.expr, ` = ANY(`, b.param(stringList(c.Value)), `::`, col.cast, `[])`)
	case content.Between:
		bounds := stringList(c.Value)
		b.write(`(`, col.expr, ` BETWEEN `, b.param(bounds[0]), `::`, col.cast, ` AND `, b.param(bounds[1]), `::`, col.cast, `)`)
	case content.Contains:
		b.write(`strpos(lower(`, col.expr, `), lower(`, b.param(stringOf(c.Value)), `)) > 0`)
	default:
		b.write(col.expr, comparisons[c.Op], b.param(stringOf(c.Value)), `::`, col.cast)
	}
}

// dataCondition tests a JSONB path. Equality uses containment (@>), which the GIN index on data covers.
func (b *sqlBuilder) dataCondition(c content.Condition) {
	if c.Op == content.Eq {
		b.write(`e.data @> `, b.param(nested(c.Path(), c.Value)), `::jsonb`)
		return
	}
	path := b.param(c.Path())
	value := string(c.Value) // a string, not []byte, which pgx would send as bytea
	switch {
	case c.Op == content.Ne:
		b.write(`(e.data #> `, path, `) IS DISTINCT FROM `, b.param(value), `::jsonb`)
	case c.Op == content.In:
		b.write(`(e.data #> `, path, `) IN (SELECT jsonb_array_elements(`, b.param(value), `::jsonb))`)
	case c.Op == content.Exists:
		b.write(`((e.data #> `, path, `) IS NOT NULL) = `, b.param(value == "true"))
	case c.Op == content.Contains && c.Kind == content.KindArray:
		b.write(`(e.data #> `, path, `) @> jsonb_build_array(`, b.param(value), `::jsonb)`)
	case c.Op == content.Contains:
		b.write(`strpos(lower(e.data #>> `, path, `), lower(`, b.param(stringOf(c.Value)), `)) > 0`)
	case c.Op == content.Between:
		var bounds []json.RawMessage
		_ = json.Unmarshal(c.Value, &bounds) // checked by the service
		b.write(`(jsonb_typeof(e.data #> `, path, `) = jsonb_typeof(`, b.param(string(bounds[0])), `::jsonb) AND (e.data #> `, path,
			`) BETWEEN `, b.param(string(bounds[0])), `::jsonb AND `, b.param(string(bounds[1])), `::jsonb)`)
	default:
		// Ranges compare values of the same JSON type only: numbers numerically, strings by collation.
		b.write(`(jsonb_typeof(e.data #> `, path, `) = jsonb_typeof(`, b.param(value), `::jsonb) AND (e.data #> `, path, `)`,
			comparisons[c.Op], b.param(value), `::jsonb)`)
	}
}

// after keeps the entries that come after the cursor in the sort order:
// (k1 > v1) OR (k1 = v1 AND k2 > v2) OR … OR (k1 = v1 AND … AND id > cursor id). The tree order is
// the position of the entry the cursor names.
func (b *sqlBuilder) after(sort []content.SortKey, c *content.Cursor) {
	if sort[0].Field == treeKey {
		b.write(`(`, treePath, ` > (SELECT t.path COLLATE "C" FROM tree t WHERE t.id = `, b.param(c.ID), `::uuid))`)
		return
	}
	b.write(`(`)
	for i := 0; i <= len(sort); i++ {
		if i > 0 {
			b.write(` OR `)
		}
		b.write(`(`)
		for j := 0; j < i; j++ {
			expr, cast := b.sortTerm(sort[j].Field)
			b.write(expr, ` = `, b.param(c.Values[j]), `::`, cast, ` AND `)
		}
		if i < len(sort) {
			expr, cast := b.sortTerm(sort[i].Field)
			op := ` > `
			if sort[i].Descending {
				op = ` < `
			}
			b.write(expr, op, b.param(c.Values[i]), `::`, cast, `)`)
		} else {
			b.write(`e.id > `, b.param(c.ID), `::uuid)`)
		}
	}
	b.write(`)`)
}

// nested wraps a value in objects along a path: ["a", "b"], 1 gives {"a": {"b": 1}}.
func nested(path []string, value json.RawMessage) string {
	doc := []byte(value)
	for i := len(path) - 1; i >= 0; i-- {
		doc, _ = json.Marshal(map[string]json.RawMessage{path[i]: doc}) // valid JSON in, valid JSON out
	}
	return string(doc)
}

func stringOf(v json.RawMessage) string {
	var s string
	_ = json.Unmarshal(v, &s) // checked by the service
	return s
}

func stringList(v json.RawMessage) []string {
	var list []string
	_ = json.Unmarshal(v, &list) // checked by the service
	return list
}
