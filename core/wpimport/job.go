package wpimport

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/media"
	"github.com/rubrel/rubrel/core/outbound"
)

// dryAsset stands for a file a dry run would have imported.
const dryAsset = "00000000-0000-4000-8000-000000000000"

// job is one run in progress. It is used by one goroutine.
type job struct {
	s      *Service
	ctx    context.Context
	by     auth.Session
	run    Run
	src    Source
	site   string
	opts   Options
	dry    bool
	userID string
	report *Report

	authors map[string]Author
	terms   []Term
	attach  map[string]Item
	byURL   map[string]string
	// seen counts what the source holds, by post type.
	seen    map[string]*typeSeen
	taxSeen map[string]bool
	// ignored counts the items that are no content, by post type.
	ignored map[string]int

	types map[string]*target
	taxes map[string]*target

	termIDs  map[string]string
	media    map[string]mediaResult
	hashes   map[string]string
	parents  []parentFix
	termFix  []parentFix
	gaps     map[string]int
	canRedir bool
	// noLibrary is set once the report said the server has no media library.
	noLibrary bool
	itemSeen  int
	lastSave  time.Time
}

type typeSeen struct {
	count        int
	hierarchical bool
	taxonomies   []string
	// samples holds the first value of each ACF field, which decides the field of a collection made here.
	samples map[string]any
	order   []string
}

type mediaResult struct {
	asset Asset
	ok    bool
}

// parentFix is a parent to set once everything is in: the parent may come after its child.
type parentFix struct {
	collection, entry, parent string
	kind                      string
}

func newJob(s *Service, ctx context.Context, by auth.Session, run Run, src Source) *job {
	return &job{
		s: s, ctx: ctx, by: by, run: run, src: src, site: run.Site, opts: run.Options, dry: run.DryRun,
		userID: by.Principal.UserID(), report: run.Report,
		authors: map[string]Author{}, attach: map[string]Item{}, byURL: map[string]string{}, seen: map[string]*typeSeen{}, taxSeen: map[string]bool{}, ignored: map[string]int{},
		types: map[string]*target{}, taxes: map[string]*target{}, termIDs: map[string]string{}, media: map[string]mediaResult{},
		hashes: map[string]string{}, gaps: map[string]int{},
	}
}

func (j *job) phase(name string) {
	j.report.Phase = name
	j.save(true)
}

// save stores the report so far, at most every two seconds unless forced.
func (j *job) save(force bool) {
	if !force && time.Since(j.lastSave) < 2*time.Second {
		return
	}
	j.lastSave = time.Now()
	_ = j.s.Store.Progress(context.WithoutCancel(j.ctx), j.run.ID, j.report) // the end of the run stores it again
}

// process reads the source, plans where everything goes, then brings it in.
func (j *job) process() error {
	j.phase("reading")
	if err := j.gather(); err != nil {
		return err
	}
	j.phase("planning")
	if err := j.plan(); err != nil {
		return err
	}
	j.canRedir = !j.opts.SkipRedirects && j.can(capability.Permission{Resource: "settings", Action: capability.Manage})
	if !j.opts.SkipRedirects && !j.canRedir {
		j.report.skip("redirect", "", "", "settings.manage is needed to add redirects, and the person who started the run does not have it")
	}
	for _, kind := range sortedKeysOf(j.ignored) {
		c := j.report.count("item:" + kind)
		c.Read, c.Skipped = j.ignored[kind], j.ignored[kind]
		j.report.line(Line{Outcome: Skipped, Kind: "item:" + kind, Reason: "it is not content (menus, templates and the like): rebuild it in Rubrel by hand"})
	}
	j.phase("terms")
	if err := j.importTerms(); err != nil {
		return err
	}
	j.phase("items")
	if err := j.importItems(); err != nil {
		return err
	}
	if j.opts.Media == "all" {
		j.phase("media")
		j.importAllMedia()
	}
	j.phase("finishing")
	j.fixParents()
	j.reportGaps()
	return j.ctx.Err()
}

func (j *job) can(p capability.Permission) bool { return j.by.Principal.Allows(p) }

// gather is the first pass: authors, terms, the media the export lists, and what each post type holds.
func (j *job) gather() error {
	return j.src.Walk(j.ctx, Visitor{
		Author: func(a Author) error {
			j.authors[a.Login] = a
			return nil
		},
		Term: func(t Term) error {
			j.terms = append(j.terms, t)
			j.taxSeen[t.Taxonomy] = true
			return nil
		},
		Item: j.gatherItem,
	})
}

func (j *job) gatherItem(it Item) error {
	switch {
	case slices.Contains(notContent, it.Type):
		j.ignored[it.Type]++
	case it.Type == "attachment":
		j.attach[it.ID] = it
		if it.URL != "" {
			j.byURL[BaseName(stripQuery(it.URL))] = it.ID
			j.byURL[stripQuery(it.URL)] = it.ID
		}
	default:
		for _, t := range it.Terms {
			j.taxSeen[t.Taxonomy] = true
		}
		j.seenType(it).note(it)
	}
	return j.ctx.Err()
}

func (j *job) seenType(it Item) *typeSeen {
	seen := j.seen[it.Type]
	if seen == nil {
		seen = &typeSeen{samples: map[string]any{}}
		j.seen[it.Type] = seen
	}
	return seen
}

// note records what one more item of the type shows: its taxonomies, a parent, a sample of each field.
func (seen *typeSeen) note(it Item) {
	seen.count++
	seen.hierarchical = seen.hierarchical || it.Parent != ""
	for _, t := range it.Terms {
		if !slices.Contains(seen.taxonomies, t.Taxonomy) {
			seen.taxonomies = append(seen.taxonomies, t.Taxonomy)
		}
	}
	for key, value := range it.Fields {
		if _, known := seen.samples[key]; !known && value != nil && value != "" {
			seen.samples[key] = value
			seen.order = append(seen.order, key)
		}
	}
}

func stripQuery(address string) string {
	if i := strings.IndexAny(address, "?#"); i >= 0 {
		return address[:i]
	}
	return address
}

// importTerms creates the terms the source declares, so that items can point to them.
func (j *job) importTerms() error {
	for _, t := range j.terms {
		if err := j.ctx.Err(); err != nil {
			return err
		}
		target := j.taxes[t.Taxonomy]
		kind := "term:" + t.Taxonomy
		j.report.count(kind).Read++
		if !target.ok {
			j.report.skip(kind, t.ID, t.Name, target.reason)
			continue
		}
		if _, err := j.term(t.Taxonomy, t.Slug, t.Name, t.Description, t.ID, t.Parent); err != nil {
			return err
		}
	}
	return nil
}

// term returns the entry of a term, creating it when this run or an earlier one did not.
func (j *job) term(taxonomy, slug, name, description, sourceID, parent string) (string, error) {
	key := taxonomy + "/" + slug
	if id, ok := j.termIDs[key]; ok {
		return id, nil
	}
	target := j.taxes[taxonomy]
	kind := "term:" + taxonomy
	if sourceID == "" {
		// A term only an item named: the source gave no ID, so the slug identifies it.
		sourceID = "slug:" + taxonomy + "/" + slug
	}
	if m, ok := j.mapped("term", sourceID, target.handle); ok {
		j.termIDs[key] = m.TargetID
		j.report.count(kind).Existing++
		return m.TargetID, nil
	}
	if j.dry {
		j.termIDs[key] = dryAsset
		j.report.count(kind).Imported++
		return dryAsset, nil
	}
	data := map[string]any{target.titleKey: cmp.Or(name, slug)}
	if k, ok := target.key(textTypes, "description"); ok && description != "" {
		data[k] = description
	}
	entry, err := j.create(content.Entry{Collection: target.handle, Slug: cmp.Or(slugify(slug), slugify(name), "term"), Locale: j.opts.Locale, Data: mustJSON(data)})
	if skip, err := j.classify(err); err != nil {
		return "", err
	} else if skip != "" {
		j.termIDs[key] = "" // not tried again for each entry that names it
		j.report.count(kind).Skipped++
		j.report.line(Line{Outcome: Skipped, Kind: kind, SourceID: sourceID, Title: name, Reason: skip})
		return "", nil
	}
	if err := j.s.Store.Map(j.ctx, j.site, j.run.ID, Mapping{Kind: "term", SourceID: sourceID, TargetID: entry.ID, Collection: target.handle}); err != nil {
		return "", err
	}
	j.termIDs[key] = entry.ID
	j.report.count(kind).Imported++
	if parent != "" {
		if _, ok := target.fields["parent"]; ok {
			j.termFix = append(j.termFix, parentFix{collection: target.handle, entry: entry.ID, parent: taxonomy + "/" + parent, kind: "term"})
		}
	}
	return entry.ID, nil
}

// classify sorts the error of a write. A write the services refuse is a line of the report, and the run
// goes on; anything else (the database, the server stopping) ends the run.
func (j *job) classify(err error) (skip string, fatal error) {
	switch {
	case err == nil:
		return "", nil
	case j.ctx.Err() != nil:
		return "", j.ctx.Err()
	case errors.Is(err, content.ErrForbidden):
		return "not allowed: " + reason(err), nil
	case errors.Is(err, content.ErrInvalid), errors.Is(err, content.ErrConflict):
		return reason(err), nil
	}
	return "", err
}

func mustJSON(v any) json.RawMessage {
	raw, _ := json.Marshal(v) // maps of plain values always encode
	return raw
}

// create makes an entry, finding a free slug when the one it wants is taken.
func (j *job) create(e content.Entry) (content.Entry, error) {
	base := e.Slug
	var created content.Entry
	var err error
	for i := 1; i <= 25; i++ {
		if i > 1 {
			e.Slug = fmt.Sprintf("%s-%d", base, i)
		}
		if created, err = j.s.Entries.CreateEntry(j.ctx, e); !errors.Is(err, content.ErrConflict) {
			break
		}
	}
	return created, err
}

// mapped finds what an earlier run made of a source item, if it is still there: an entry someone deleted
// is brought again.
func (j *job) mapped(kind, sourceID, collection string) (Mapping, bool) {
	m, found, err := j.s.Store.Mapped(j.ctx, j.site, kind, sourceID)
	if err != nil || !found {
		return Mapping{}, false
	}
	switch kind {
	case "media":
		if _, err := j.s.Library.Asset(j.ctx, m.TargetID); errors.Is(err, media.ErrNotFound) {
			return Mapping{}, false
		}
	default:
		if _, err := j.s.Entries.Entry(j.ctx, cmp.Or(m.Collection, collection), m.TargetID); errors.Is(err, content.ErrNotFound) {
			return Mapping{}, false
		}
	}
	return m, true
}

// importItems is the second pass: every post, page and custom post, as a draft.
func (j *job) importItems() error {
	return j.src.Walk(j.ctx, Visitor{Item: func(it Item) error {
		if it.Type == "attachment" || slices.Contains(notContent, it.Type) {
			return nil
		}
		if j.itemSeen++; j.itemSeen%20 == 0 {
			j.save(false)
		}
		return j.importItem(it)
	}})
}

// skippedStatuses are items that are no content: the trash, a draft WordPress made by itself.
var skippedStatuses = []string{"trash", "auto-draft", "inherit", "revision"}

func (j *job) importItem(it Item) error {
	kind := "item:" + it.Type
	count := j.report.count(kind)
	count.Read++
	// A type that was not there when the run began, if the source changed under it, has no place.
	target := cmp.Or(j.types[it.Type], &target{reason: "this post type appeared after the run began"})
	switch {
	case slices.Contains(skippedStatuses, it.Status):
		j.report.skip(kind, it.ID, it.Title, "its status is "+it.Status)
		return nil
	case !target.ok:
		j.report.skip(kind, it.ID, it.Title, target.reason)
		return nil
	}
	fingerprint := fingerprint(it)
	if m, ok := j.mapped("item", it.ID, target.handle); ok {
		count.Existing++
		if m.Fingerprint != "" && m.Fingerprint != fingerprint {
			j.report.line(Line{Outcome: Changed, Kind: kind, SourceID: it.ID, Title: it.Title, Reason: "changed at the source since it was imported; the entry was left as it is"})
		}
		return nil
	}
	conv := &Converter{Media: j.resolveMedia}
	body := conv.Convert(it.Content)
	data, gaps := j.data(target, it, body, conv)
	for _, g := range gaps {
		j.report.rework(kind, it.ID, it.Title, g)
	}
	slug := cmp.Or(slugify(it.Slug), slugify(it.Title), "item-"+it.ID)
	if j.dry {
		count.Imported++
		j.afterItem(kind, it, conv, len(gaps) > 0)
		return nil
	}
	entry, err := j.create(content.Entry{Collection: target.handle, Slug: slug, Locale: j.opts.Locale, Data: mustJSON(data)})
	if skip, err := j.classify(err); err != nil {
		return err
	} else if skip != "" {
		j.report.skip(kind, it.ID, it.Title, skip)
		return nil
	}
	if err := j.s.Store.Map(j.ctx, j.site, j.run.ID, Mapping{Kind: "item", SourceID: it.ID, TargetID: entry.ID, Collection: target.handle, Fingerprint: fingerprint}); err != nil {
		return err
	}
	count.Imported++
	if parent := it.Parent; parent != "" {
		if _, ok := target.fields["parent"]; ok {
			j.parents = append(j.parents, parentFix{collection: target.handle, entry: entry.ID, parent: parent, kind: "item"})
		}
	}
	j.afterItem(kind, it, conv, len(gaps) > 0)
	if j.canRedir {
		j.redirect(it, target, entry)
	}
	return nil
}

// afterItem lists what a person must look at in the item.
func (j *job) afterItem(kind string, it Item, conv *Converter, gapped bool) {
	notes := distinct(conv.Notes)
	for _, n := range notes {
		j.report.Flagged[n.String()]++
		j.report.rework(kind, it.ID, it.Title, n.describe())
	}
	if it.Protected {
		j.report.rework(kind, it.ID, it.Title, "it was behind a password at the source; the draft has no protection")
		gapped = true
	}
	if len(notes) > 0 || gapped {
		j.report.count(kind).Rework++
	}
	j.report.author(it.Author)
}

func fingerprint(it Item) string {
	h := sha256.New()
	for _, s := range []string{it.Title, it.Content, it.Excerpt, it.Modified.UTC().Format(time.RFC3339)} {
		_, _ = io.WriteString(h, s)
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))[:32]
}

// redirect sends the old address of an imported item to its new one.
func (j *job) redirect(it Item, target *target, entry content.Entry) {
	count := j.report.count("redirect")
	from, ok := oldPath(it.Link)
	if !ok {
		return // no address: the source did not say, or it was a ?p=12 link
	}
	count.Read++
	to, ok := j.s.PathOf(target.collection.URLPattern, entry.Slug, cmp.Or(entry.Locale, content.DefaultLocale))
	if !ok {
		j.report.skip("redirect", it.ID, it.Title, "the collection has no page of its own, so there is nowhere to send "+from)
		return
	}
	if strings.TrimSuffix(from, "/") == strings.TrimSuffix(to, "/") {
		count.Skipped++ // the address did not change
		return
	}
	if err := j.s.Redirects.AddRedirect(j.ctx, from, to); err != nil {
		j.report.skip("redirect", it.ID, it.Title, from+": "+reason(err))
		return
	}
	count.Imported++
}

// oldPath is the path of a WordPress address, when it is one a redirect can start from.
func oldPath(link string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(link))
	if err != nil || u.RawQuery != "" || u.Path == "" || u.Path == "/" {
		return "", false
	}
	return u.EscapedPath(), true
}

// fixParents sets the parents that were not yet known when their child came.
func (j *job) fixParents() {
	if j.dry {
		return
	}
	for _, f := range append(j.termFix, j.parents...) {
		if j.ctx.Err() != nil {
			return
		}
		if parent := j.parentOf(f); parent != "" {
			j.setParent(f, parent)
		}
	}
}

// parentOf is the entry a fix-up's parent became, "" if it did not become one.
func (j *job) parentOf(f parentFix) string {
	if f.kind == "item" {
		if m, ok := j.mapped("item", f.parent, ""); ok {
			return m.TargetID
		}
	}
	return j.termIDs[f.parent]
}

func (j *job) setParent(f parentFix, parent string) {
	e, err := j.s.Entries.Entry(j.ctx, f.collection, f.entry)
	data := map[string]any{}
	if err != nil || json.Unmarshal(e.Data, &data) != nil {
		return
	}
	data["parent"] = parent
	e.Data = mustJSON(data)
	if _, err := j.s.Entries.UpdateEntry(j.ctx, e); err != nil {
		j.report.rework("item", f.entry, "", "its parent could not be set: "+reason(err))
	}
}

// reportGaps lists the custom fields that had no field to go to.
func (j *job) reportGaps() {
	for _, key := range sortedGapKeys(j.gaps) {
		j.report.rework("field", "", "", fmt.Sprintf("%s: %d items", key, j.gaps[key]))
	}
}

// attachmentFor finds the attachment a reference names, by ID or by the address of its file.
func (j *job) attachmentFor(ref MediaRef) (Item, bool) {
	if ref.ID != "" {
		it, ok := j.attach[ref.ID]
		return it, ok
	}
	address := stripQuery(ref.URL)
	for _, key := range []string{address, BaseName(address)} {
		if id, ok := j.byURL[key]; ok {
			return j.attach[id], true
		}
	}
	// A file of the site the export does not list as an attachment, such as a picture an author pasted.
	if u, err := url.Parse(ref.URL); err == nil && strings.EqualFold(u.Hostname(), j.site) {
		return Item{ID: "url:" + BaseName(address), URL: ref.URL}, true
	}
	return Item{}, false
}

// resolveMedia is the Converter's way to a file: the library's asset, brought in when it is not there.
func (j *job) resolveMedia(ref MediaRef) (Asset, bool) {
	att, ok := j.attachmentFor(ref)
	if !ok || j.opts.Media == "none" {
		return Asset{}, false
	}
	if j.s.Library == nil {
		if !j.noLibrary {
			j.noLibrary = true
			j.report.skip("media", "", "", "this server has no media library (RUBREL_MEDIA_DIR is not set): no file was imported")
		}
		return Asset{}, false
	}
	if res, done := j.media[att.ID]; done {
		return res.asset, res.ok
	}
	asset, ok := j.bringMedia(att)
	j.media[att.ID] = mediaResult{asset, ok}
	return asset, ok
}

// importAllMedia brings the files of the export that no content used.
func (j *job) importAllMedia() {
	for _, id := range sortedKeysOf(j.attach) {
		if j.ctx.Err() != nil {
			return
		}
		j.resolveMedia(MediaRef{ID: id})
	}
}

// bringMedia downloads a file through the outgoing guard and gives it to the media service, which sniffs
// its type, decodes an image and applies the limits.
func (j *job) bringMedia(att Item) (Asset, bool) {
	count := j.report.count("media")
	count.Read++
	asset := Asset{Alt: att.Alt}
	skip := func(why string) (Asset, bool) {
		j.report.skip("media", att.ID, cmp.Or(att.Title, path.Base(stripQuery(att.URL))), why)
		return Asset{}, false
	}
	if m, ok := j.mapped("media", att.ID, ""); ok {
		count.Existing++
		asset.ID = m.TargetID
		return asset, true
	}
	if j.dry {
		count.Imported++
		asset.ID = dryAsset
		return asset, true
	}
	res, err := j.s.Fetch.Do(j.ctx, outbound.Request{Method: http.MethodGet, URL: att.URL})
	switch {
	case err != nil:
		return skip("it could not be downloaded: " + reason(err))
	case res.Status != http.StatusOK:
		return skip(fmt.Sprintf("the site answered %d", res.Status))
	case res.Truncated || int64(len(res.Body)) > j.s.Limits.MaxMedia:
		return skip(fmt.Sprintf("it is larger than %d MB", j.s.Limits.MaxMedia>>20))
	case len(res.Body) == 0:
		return skip("it is empty")
	}
	sum := sha256.Sum256(res.Body)
	digest := hex.EncodeToString(sum[:])
	if id, ok := j.hashes[digest]; ok {
		// The same bytes came earlier in this run: one file, not two.
		count.Existing++
		asset.ID = id
		return asset, true
	}
	body := res.Body
	name := path.Base(stripQuery(att.URL))
	if decoded, err := url.PathUnescape(name); err == nil {
		name = decoded
	}
	created, err := j.s.Library.Ingest(j.ctx, media.Upload{Filename: name, Size: int64(len(body)), UploadedBy: j.userID,
		Open: func(context.Context) (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(body)), nil }})
	if err != nil {
		return skip(reason(err))
	}
	if att.Alt != "" {
		alt := att.Alt
		_, _ = j.s.Library.Describe(j.ctx, created.ID, media.Description{Alt: &alt}) // the picture is in; a missing alt is not a failure
	}
	if err := j.s.Store.Map(j.ctx, j.site, j.run.ID, Mapping{Kind: "media", SourceID: att.ID, TargetID: created.ID}); err != nil {
		return skip(reason(err))
	}
	if len(created.Duplicates) > 0 {
		j.report.rework("media", att.ID, name, "the library already held a file with the same bytes ("+created.Duplicates[0]+"); both are kept")
	}
	j.hashes[digest] = created.ID
	count.Imported++
	asset.ID = created.ID
	return asset, true
}
