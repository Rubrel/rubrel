package wpimport

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/model"
)

// target is where one post type or taxonomy goes.
type target struct {
	handle     string
	collection content.Collection
	// fields are the top-level fields of the collection's first blueprint.
	fields map[string]model.Field
	ok     bool
	reason string
	// titleKey is the field that holds the title.
	titleKey string
}

var (
	textTypes = []model.Type{model.Text, model.Textarea}
	// serialized is a value PHP wrote with serialize(): ACF's repeaters, galleries and relations in an export.
	serialized = regexp.MustCompile(`^(?:[aO]:\d+:[{"]|s:\d+:")`)
	acfKey     = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]{0,63}$`)
)

// reservedKeys are the fields this import fills itself in a collection it makes.
var reservedKeys = []string{"title", "body", "excerpt", "featured_image", "author_name", "parent", "seo", "description"}

func (t *target) key(types []model.Type, candidates ...string) (string, bool) {
	for _, k := range candidates {
		if f, ok := t.fields[k]; ok && slices.Contains(types, f.Type) {
			return k, true
		}
	}
	return "", false
}

func plural(s string) string {
	switch {
	case strings.HasSuffix(s, "s"):
		return s
	case strings.HasSuffix(s, "y") && len(s) > 1 && !strings.ContainsRune("aeiou", rune(s[len(s)-2])):
		return s[:len(s)-1] + "ies"
	}
	return s + "s"
}

// handles are the collections a type or taxonomy goes to when nobody said: one that exists under its
// name or its plural, else its plural, which would be made.
func handles(name string) []string {
	base := slugify(strings.TrimPrefix(name, "post_"))
	if base == "" {
		return []string{"imported"}
	}
	return []string{plural(base), base}
}

// plan decides where each post type and taxonomy goes, and makes the collections that are missing when
// the person asked and may.
func (j *job) plan() error {
	canSchema := j.can(capability.Permission{Resource: "schema", Action: capability.Manage})
	// Taxonomies first: the collections of items point to them.
	for _, name := range slices.Sorted(maps.Keys(j.taxSeen)) {
		t, err := j.resolve("taxonomy:"+name, name, j.opts.Taxonomies, canSchema, j.taxonomyCollection(name))
		if err != nil {
			return err
		}
		j.taxes[name] = t
	}
	for _, name := range slices.Sorted(maps.Keys(j.seen)) {
		t, err := j.resolve(name, name, j.opts.Types, canSchema, j.typeCollection(name))
		if err != nil {
			return err
		}
		j.types[name] = t
	}
	return nil
}

// makeFunc describes the collection to make for a handle, and its fields.
type makeFunc func(handle string) (content.Collection, []model.Field)

// resolve finds or makes the collection of one name.
func (j *job) resolve(label, name string, chosen map[string]string, canSchema bool, make makeFunc) (*target, error) {
	line := CollectionLine{From: label}
	t := &target{}
	explicit, listed := chosen[name]
	candidates := handles(name)
	if listed {
		if explicit == "" {
			t.reason = "you left it out"
			return t, nil
		}
		candidates = []string{explicit}
	}
	for _, h := range candidates {
		c, err := j.s.Entries.Collection(j.ctx, h)
		if errors.Is(err, content.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		line.Handle, line.Action = h, "existing"
		t.handle, t.collection = h, c
		if err := j.load(t); err != nil {
			return nil, err
		}
		j.report.Collections = append(j.report.Collections, line)
		return t, nil
	}
	line.Handle, line.Action = candidates[0], "missing"
	t.handle, t.reason = candidates[0], fmt.Sprintf("there is no collection %q: make it, or tick \"create the missing collections\"", candidates[0])
	if j.opts.CreateCollections {
		if err := j.makeCollection(t, &line, canSchema, make); err != nil {
			return nil, err
		}
	}
	j.report.Collections = append(j.report.Collections, line)
	return t, nil
}

// makeCollection makes the missing collection of t, or says in t why it was not.
func (j *job) makeCollection(t *target, line *CollectionLine, canSchema bool, make makeFunc) error {
	if !canSchema {
		t.reason = "making a collection needs the permission to change the schema, which the person who started the run does not have"
		return nil
	}
	c, fields := make(t.handle)
	if j.dry {
		line.Action, t.reason = "would create", ""
		t.collection, t.ok, t.titleKey, t.fields = c, true, "title", map[string]model.Field{}
		for _, f := range fields {
			t.fields[f.Key] = f
		}
		return nil
	}
	schema, err := j.s.Entries.CompileModel(j.ctx, model.Model{Blueprints: []model.Blueprint{{Key: "default", Label: "Default", Fields: fields}}})
	if err == nil {
		t.collection, err = j.s.Entries.CreateCollection(j.ctx, c, schema)
	}
	if errors.Is(err, content.ErrInvalid) || errors.Is(err, content.ErrConflict) || errors.Is(err, content.ErrForbidden) {
		t.reason = "the collection could not be made: " + reason(err)
		return nil
	}
	if err != nil {
		return err
	}
	line.Action, t.reason = "created", ""
	return j.load(t)
}

// load reads the fields of a collection and decides whether entries can be written to it.
func (j *job) load(t *target) error {
	def, err := j.s.Entries.Definition(j.ctx, t.handle)
	if err != nil {
		return err
	}
	t.fields = map[string]model.Field{}
	if len(def.Fields.Blueprints) > 0 {
		for _, f := range def.Fields.Blueprints[0].Fields {
			t.fields[f.Key] = f
		}
	}
	t.titleKey, t.ok = t.key(textTypes, "title", "name")
	if !t.ok {
		t.reason = fmt.Sprintf("the collection %q has no title field to put the title in", t.handle)
	}
	return nil
}

func (j *job) taxonomyCollection(taxonomy string) func(string) (content.Collection, []model.Field) {
	return func(handle string) (content.Collection, []model.Field) {
		hierarchical := slices.ContainsFunc(j.terms, func(t Term) bool { return t.Taxonomy == taxonomy && t.Parent != "" })
		fields := []model.Field{
			{Key: "title", Type: model.Text, Label: "Name", Required: true},
			{Key: "description", Type: model.Textarea, Label: "Description"},
		}
		sort := content.SortByDate
		if hierarchical {
			fields = append(fields, model.Field{Key: "parent", Type: model.Reference, Label: "Parent", To: []string{handle}})
			sort = content.SortAsTree
		}
		return content.Collection{Handle: handle, Name: humanize(handle), URLPattern: "/" + handle + "/{slug}", Classification: true, Sort: sort}, fields
	}
}

func (j *job) typeCollection(name string) makeFunc {
	return func(handle string) (content.Collection, []model.Field) {
		seen := j.seen[name]
		fields := []model.Field{
			{Key: "title", Type: model.Text, Label: "Title", Required: true},
			{Key: "body", Type: model.Blocks, Label: "Body"},
			{Key: "excerpt", Type: model.Textarea, Label: "Excerpt"},
			{Key: "featured_image", Type: model.Media, Label: "Featured image", Accept: model.AcceptImage},
			{Key: "author_name", Type: model.Text, Label: "Author (imported)"},
		}
		for _, tax := range seen.taxonomies {
			if t := j.taxes[tax]; t != nil && t.handle != "" {
				fields = append(fields, model.Field{Key: t.handle, Type: model.Reference, Label: humanize(t.handle), To: []string{t.handle}, Multiple: true})
			}
		}
		if seen.hierarchical {
			fields = append(fields, model.Field{Key: "parent", Type: model.Reference, Label: "Parent", To: []string{handle}})
		}
		fields = append(fields, customFields(seen, fields)...)
		url := "/" + handle + "/{slug}"
		if name == "page" {
			url = "/{slug}"
		}
		return content.Collection{Handle: handle, Name: humanize(handle), URLPattern: url}, fields
	}
}

// customFields are the fields the custom fields seen on a type ask for, beyond those it already has.
func customFields(seen *typeSeen, have []model.Field) []model.Field {
	var out []model.Field
	for _, key := range seen.order {
		f, ok := acfField(key, seen.samples[key])
		if ok && !slices.Contains(reservedKeys, key) && !slices.ContainsFunc(have, func(x model.Field) bool { return x.Key == key }) {
			out = append(out, f)
		}
	}
	return out
}

// acfField is the field a collection made here gives a custom field, from the first value seen.
func acfField(key string, sample any) (model.Field, bool) {
	if !acfKey.MatchString(key) {
		return model.Field{}, false
	}
	f := model.Field{Key: key, Label: humanize(key)}
	switch v := sample.(type) {
	case string:
		if serialized.MatchString(v) {
			return model.Field{}, false
		}
		f.Type = model.Text
		if len(v) > 200 || strings.Contains(v, "\n") {
			f.Type = model.Textarea
		}
	case float64:
		f.Type = model.Number
	case bool:
		f.Type = model.Boolean
	default:
		f.Type = model.JSON
	}
	return f, true
}

func humanize(handle string) string {
	words := strings.Fields(strings.NewReplacer("-", " ", "_", " ").Replace(handle))
	if len(words) == 0 {
		return "Imported"
	}
	words[0] = strings.ToUpper(words[0][:1]) + words[0][1:]
	return strings.Join(words, " ")
}

// data builds the data of an entry from what WordPress held, for the fields the collection has. What it
// has no field for is returned as lines for a person.
func (j *job) data(t *target, it Item, body []Block, conv *Converter) (map[string]any, []string) {
	data := map[string]any{}
	var gaps []string
	data[t.titleKey] = t.limit(t.titleKey, cmp.Or(it.Title, it.Slug, "Untitled"))
	if k, ok := t.key([]model.Type{model.Blocks}, "body", "content"); ok {
		data[k] = Document(body)
	} else if len(body) > 0 {
		gaps = append(gaps, "the collection has no blocks field, so the body was not kept")
	}
	if k, ok := t.key(textTypes, "excerpt"); ok && strings.TrimSpace(it.Excerpt) != "" {
		data[k] = t.limit(k, plainText(it.Excerpt))
	}
	if k, ok := t.key(textTypes, "author_name", "author"); ok && it.Author != "" {
		data[k] = t.limit(k, it.Author)
	}
	j.featured(t, it, data, conv)
	j.termRefs(t, it, data, &gaps)
	if _, own := t.fields["seo"]; !own && (it.SEOTitle != "" || it.SEODescription != "") {
		data[content.SEOField] = map[string]any{"title": truncate(it.SEOTitle, 200), "description": truncate(it.SEODescription, 500)}
	}
	for _, key := range slices.Sorted(maps.Keys(it.Fields)) {
		j.customField(t, it, key, it.Fields[key], data, &gaps)
	}
	return data, gaps
}

// limit cuts a text to the length its field allows.
func (t *target) limit(key, s string) string {
	if f := t.fields[key]; f.MaxLength != nil {
		return truncate(s, *f.MaxLength)
	}
	return s
}

// featured sets the featured image, when the collection has a field for one picture.
func (j *job) featured(t *target, it Item, data map[string]any, conv *Converter) {
	if it.Featured == "" {
		return
	}
	if k, ok := t.key([]model.Type{model.Media}, "featured_image", "image", "thumbnail", "cover"); ok && !t.fields[k].Multiple {
		if a, ok := conv.resolveID(j, it.Featured); ok {
			data[k] = a.ID
		}
	}
}

// resolveID is the file of an attachment ID.
func (c *Converter) resolveID(j *job, id string) (Asset, bool) {
	return j.resolveMedia(MediaRef{ID: id})
}

func plainText(s string) string {
	var b Converter
	var out strings.Builder
	for _, block := range b.Convert(s) {
		out.WriteString(blockText(block))
		out.WriteByte(' ')
	}
	return strings.TrimSpace(spaces.ReplaceAllString(out.String(), " "))
}

func blockText(b Block) string {
	var s strings.Builder
	s.WriteString(b.Text)
	for _, c := range b.Content {
		s.WriteString(blockText(c))
		if c.Type != "text" {
			s.WriteByte(' ')
		}
	}
	return s.String()
}

// termRefs points the entry to its terms, in the reference field that leads to their collection.
func (j *job) termRefs(t *target, it Item, data map[string]any, gaps *[]string) {
	byField := map[string][]string{}
	for _, ref := range it.Terms {
		tax := j.taxes[ref.Taxonomy]
		if tax == nil || !tax.ok {
			continue
		}
		key := referenceField(t, tax.handle, ref.Taxonomy)
		if key == "" {
			j.gaps["no field for the "+ref.Taxonomy+" terms in "+t.handle]++
			continue
		}
		id, err := j.term(ref.Taxonomy, ref.Slug, ref.Name, "", "", "")
		if err != nil || id == "" {
			continue
		}
		byField[key] = append(byField[key], id)
	}
	for key, ids := range byField {
		if t.fields[key].Multiple {
			data[key] = slices.Compact(ids)
		} else {
			data[key] = ids[0]
		}
	}
}

// referenceField is the field of a collection that points to the collection of a taxonomy.
func referenceField(t *target, handle, taxonomy string) string {
	for _, k := range []string{handle, taxonomy} {
		if f, ok := t.fields[k]; ok && f.Type == model.Reference && slices.Contains(f.To, handle) {
			return k
		}
	}
	for _, k := range slices.Sorted(maps.Keys(t.fields)) {
		if f := t.fields[k]; f.Type == model.Reference && slices.Contains(f.To, handle) {
			return k
		}
	}
	return ""
}

// customField puts one ACF field in the data, or says why not.
func (j *job) customField(t *target, it Item, key string, value any, data map[string]any, gaps *[]string) {
	if s, isText := value.(string); isText && serialized.MatchString(s) {
		*gaps = append(*gaps, fmt.Sprintf("the field %s holds a value PHP serialized, which is not read: set it by hand", key))
		return
	}
	f, ok := t.fields[key]
	if !ok {
		j.gaps["custom field "+key+" has no field in "+t.handle]++
		return
	}
	converted, why := j.convertField(f, value)
	if why != "" {
		*gaps = append(*gaps, fmt.Sprintf("the field %s: %s", key, why))
		return
	}
	if converted != nil {
		data[key] = converted
	}
}
