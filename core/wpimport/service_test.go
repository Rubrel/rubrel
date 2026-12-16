package wpimport

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/auth/accounts"
	"github.com/rubrel/rubrel/core/auth/accountshttp"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/content"
	contentpg "github.com/rubrel/rubrel/core/content/postgres"
	"github.com/rubrel/rubrel/core/database"
	"github.com/rubrel/rubrel/core/database/databasetest"
	"github.com/rubrel/rubrel/core/media"
	mediapg "github.com/rubrel/rubrel/core/media/postgres"
	"github.com/rubrel/rubrel/core/model"
	"github.com/rubrel/rubrel/core/outbound"
	"github.com/rubrel/rubrel/core/permission"
	"github.com/rubrel/rubrel/core/render"
)

// Spec: F-IMP-01, F-IMP-02, ADR-0084: an import brings a WordPress site in as drafts, as the person who
// asked and within what they may do; it can be tried first, repeated safely, and says what it left.

// files is the old site's uploads, which the import fetches through the guarded client.
type files struct {
	mu    sync.Mutex
	files map[string]outbound.Response
	asked []string
	// block makes every request wait until the context ends.
	block bool
}

func (f *files) Do(ctx context.Context, r outbound.Request) (outbound.Response, error) {
	f.mu.Lock()
	f.asked = append(f.asked, r.URL)
	f.mu.Unlock()
	if f.block {
		<-ctx.Done()
		return outbound.Response{}, ctx.Err()
	}
	if res, ok := f.files[r.URL]; ok {
		return res, nil
	}
	if strings.HasPrefix(r.URL, "http://127.") {
		return outbound.Response{}, outbound.ErrBlocked
	}
	return outbound.Response{Status: http.StatusNotFound}, nil
}

func (f *files) askedFor() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.asked)
}

func picture(t testing.TB, kind string) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 8, 6))
	var b bytes.Buffer
	var err error
	if kind == "png" {
		err = png.Encode(&b, img)
	} else {
		err = jpeg.Encode(&b, img, nil)
	}
	if err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

const uploads = "https://old.example.org/wp-content/uploads/2024/03/"

func oldSite(t testing.TB) *files {
	return &files{files: map[string]outbound.Response{
		uploads + "garden.jpg": {Status: 200, Body: picture(t, "jpg")},
		uploads + "shed.png":   {Status: 200, Body: picture(t, "png")},
		uploads + "logo.svg":   {Status: 200, Body: []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`)},
	}}
}

type redirects struct {
	mu    sync.Mutex
	pairs [][2]string
	// refuse names a source address the site will not redirect.
	refuse string
}

func (r *redirects) AddRedirect(_ context.Context, from, to string) error {
	if from == r.refuse {
		return errors.Join(ErrRedirectRefused, errors.New("the server answers that address itself"))
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.pairs = append(r.pairs, [2]string{from, to})
	return nil
}

type fresh bool

func (f fresh) Fresh(auth.Session) bool { return bool(f) }

// env is a server with a database, the content and media services, and an import on top.
type env struct {
	t        *testing.T
	db       *database.Pool
	store    *memoryStore
	content  *content.Service
	library  *media.Service
	imports  *Service
	old      *files
	redirect *redirects
	admin    auth.Session
}

func session(t testing.TB, grants ...string) auth.Session {
	t.Helper()
	var all []permission.Grant
	for _, g := range grants {
		p, err := capability.ParsePermission(g)
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, permission.Grant{Permission: p, Scope: permission.All})
	}
	return auth.Session{Principal: auth.UserPrincipal("user-1", permission.Compile(permission.Role{Handle: "test", Grants: all}))}
}

func administrator() auth.Session {
	return auth.Session{Principal: auth.UserPrincipal("admin-1", permission.Compile(permission.Role{Handle: "technical_admin", Unrestricted: true}))}
}

func newEnv(t *testing.T) *env {
	t.Helper()
	db := databasetest.Open(t)
	if err := database.Migrate(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	storage, err := media.NewLocalStorage(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = storage.Close() })
	library, err := media.NewService(mediapg.NewRepository(db), storage, media.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	entries := content.NewService(contentpg.NewRepository(db))
	// The media fields of entries point to the library, as the server wires them.
	entries.SetFiles(func(ctx context.Context, id string) (content.File, bool, error) {
		asset, err := library.Asset(ctx, id)
		if errors.Is(err, media.ErrNotFound) || errors.Is(err, media.ErrForbidden) {
			return content.File{}, false, nil
		}
		return content.File{Image: asset.IsImage()}, err == nil, err
	})
	store := newMemoryStore()
	e := &env{t: t, db: db, store: store, content: entries, library: library, old: oldSite(t), redirect: &redirects{}, admin: administrator()}
	e.imports = &Service{
		Store: store, Entries: entries, Library: library, Redirects: e.redirect, Fetch: e.old,
		Uploads: &Uploads{Dir: t.TempDir(), Max: 1 << 20}, Sessions: fresh(true), Limits: DefaultLimits(), PathOf: pathOf,
	}
	t.Cleanup(e.imports.Close)
	return e
}

// upload gives the service an export file, as the route does.
func (e *env) upload(by auth.Session, b []byte) string {
	e.t.Helper()
	id, _, err := e.imports.Upload(e.t.Context(), by, bytes.NewReader(b))
	if err != nil {
		e.t.Fatal(err)
	}
	return id
}

// run starts a run and waits for its end.
func (e *env) run(by auth.Session, req Request) Run {
	e.t.Helper()
	started, err := e.imports.Start(e.t.Context(), by, req)
	if err != nil {
		e.t.Fatalf("Start() = %v", err)
	}
	e.imports.Wait()
	run, err := e.imports.Get(e.t.Context(), e.admin, started.ID)
	if err != nil {
		e.t.Fatal(err)
	}
	return run
}

func (e *env) wxr(by auth.Session, o Options, dry bool) Run {
	e.t.Helper()
	return e.run(by, Request{Kind: "wxr", File: e.upload(by, fixture(e.t)), DryRun: dry, Options: o})
}

func (e *env) entries(collection string) []content.Entry {
	e.t.Helper()
	page, err := e.content.Entries(e.t.Context(), collection, content.QueryParams{PageSize: 100})
	if err != nil {
		e.t.Fatalf("Entries(%s) = %v", collection, err)
	}
	return page.Entries
}

func (e *env) bySlug(collection, slug string) (content.Entry, map[string]any) {
	e.t.Helper()
	for _, it := range e.entries(collection) {
		if it.Slug == slug {
			var data map[string]any
			if err := json.Unmarshal(it.Data, &data); err != nil {
				e.t.Fatal(err)
			}
			return it, data
		}
	}
	e.t.Fatalf("no entry %q in %s", slug, collection)
	return content.Entry{}, nil
}

func (e *env) collections() []string {
	all, err := e.content.Collections(e.t.Context())
	if err != nil {
		e.t.Fatal(err)
	}
	var out []string
	for _, c := range all {
		out = append(out, c.Handle)
	}
	slices.Sort(out)
	return out
}

func (e *env) count(table string) int {
	var n int
	if err := e.db.QueryRow(e.t.Context(), `SELECT count(*) FROM `+table).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

func counts(r Run, kind string) Count {
	if c := r.Report.Counts[kind]; c != nil {
		return *c
	}
	return Count{}
}

func (r Run) has(outcome, kind, contains string) bool {
	return slices.ContainsFunc(r.Report.Lines, func(l Line) bool {
		return l.Outcome == outcome && l.Kind == kind && strings.Contains(l.Reason, contains)
	})
}

// A dry run reads, plans and reports, and writes nothing: no collection, no entry, no file, no redirect.
func TestDryRunWritesNothing(t *testing.T) {
	e := newEnv(t)
	run := e.wxr(e.admin, Options{CreateCollections: true}, true)
	if run.Status != Done || !run.DryRun || run.Site != "old.example.org" || run.Kind != "wxr" || run.Error != "" || run.FinishedAt == nil {
		t.Fatalf("run = %+v", run)
	}
	if got := e.collections(); len(got) != 0 {
		t.Errorf("collections made by a dry run: %v", got)
	}
	if e.count("entries") != 0 || len(e.store.mappings) != 0 || len(e.redirect.pairs) != 0 || len(e.old.askedFor()) != 0 {
		t.Errorf("a dry run wrote: %d entries, %d mappings, %v redirects, %v fetches", e.count("entries"), len(e.store.mappings), e.redirect.pairs, e.old.askedFor())
	}
	wantCounts(t, run, map[string]Count{
		"item:post": {Read: 4, Imported: 2, Skipped: 2}, "item:page": {Read: 3, Imported: 3}, "item:event": {Imported: 1},
		"term:category": {Imported: 2}, "media": {Imported: 2},
	})
	actions := map[string]string{}
	for _, c := range run.Report.Collections {
		actions[c.From] = c.Handle + ":" + c.Action
	}
	if actions["post"] != "posts:would create" || actions["taxonomy:category"] != "categories:would create" || actions["taxonomy:post_tag"] != "tags:would create" || actions["event"] != "events:would create" {
		t.Errorf("collections = %v", actions)
	}
	wantLines(t, run, []lineWant{
		{Skipped, "item:post", "its status is trash"},
		{Skipped, "item:post", "its status is auto-draft"},
		{Rework, "item:post", "the block acme/slider has no equivalent"},
		{Rework, "item:post", "the shortcode [contact-form-7] has no equivalent"},
		{Rework, "item:post", "custom HTML"},
		{Rework, "item:post", "an embedded youtube stands as a link"},
		{Rework, "item:post", "the field gallery holds a value PHP serialized"},
		{Rework, "item:page", "behind a password"},
	})
	if run.Report.Flagged["block:acme/slider"] != 1 || run.Report.Flagged["shortcode:gallery"] != 2 || !slices.Contains(run.Report.Authors, "Edith Editor") && !slices.Contains(run.Report.Authors, "editor") {
		t.Errorf("flagged = %v, authors = %v", run.Report.Flagged, run.Report.Authors)
	}
}

// wantCounts checks the counts of a run: a zero in want is not checked.
func wantCounts(t *testing.T, run Run, want map[string]Count) {
	t.Helper()
	for kind, w := range want {
		got := counts(run, kind)
		for name, pair := range map[string][2]int{"read": {got.Read, w.Read}, "imported": {got.Imported, w.Imported}, "existing": {got.Existing, w.Existing}, "skipped": {got.Skipped, w.Skipped}} {
			if pair[1] != 0 && pair[0] != pair[1] {
				t.Errorf("%s %s = %d, want %d (%+v)", kind, name, pair[0], pair[1], got)
			}
		}
	}
}

type lineWant struct{ outcome, kind, text string }

func wantLines(t *testing.T, run Run, want []lineWant) {
	t.Helper()
	for _, w := range want {
		if !run.has(w.outcome, w.kind, w.text) {
			t.Errorf("no %s line for %s about %q", w.outcome, w.kind, w.text)
		}
	}
}

// The real run: drafts only, in the collections it made, with their terms, files, fields and redirects.
func TestImportBringsDraftsOnly(t *testing.T) {
	e := newEnv(t)
	run := e.wxr(e.admin, Options{CreateCollections: true}, false)
	if run.Status != Done || run.DryRun {
		t.Fatalf("run = %+v", run)
	}
	if got := strings.Join(e.collections(), " "); got != "categories events genres pages posts tags" {
		t.Errorf("collections = %s", got)
	}
	for _, c := range []string{"posts", "pages", "events", "categories", "tags", "genres"} {
		for _, it := range e.entries(c) {
			if it.Status != content.Draft || it.Publication.PublishedRevision != 0 {
				t.Errorf("%s/%s is %q, published revision %d: an import creates drafts", c, it.Slug, it.Status, it.Publication.PublishedRevision)
			}
		}
	}
	for collection, n := range map[string]int{"posts": 2, "pages": 3, "events": 1, "categories": 2, "tags": 2} {
		if got := len(e.entries(collection)); got != n {
			t.Fatalf("%d entries in %s, want %d", got, collection, n)
		}
	}
	data := e.checkPost()
	e.checkFiles(data)
	e.checkTerms(data)
	e.checkRedirects(run)
	e.checkAudit()
}

// checkPost looks at the rich post: its fields, its SEO, its blocks.
func (e *env) checkPost() map[string]any {
	e.t.Helper()
	_, data := e.bySlug("posts", "hello-garden")
	if data["title"] != "Hello, garden" || data["excerpt"] != "Spring is here." || data["author_name"] != "editor" || data["rating"] != "4" || data["subtitle"] != "A short subtitle" || data["is_featured"] != "1" {
		e.t.Errorf("data = %v", data)
	}
	if seo, _ := data["seo"].(map[string]any); seo["title"] != "Hello, garden: spring planting" || seo["description"] != "What to plant in spring." {
		e.t.Errorf("seo = %v", data["seo"])
	}
	if _, has := data["gallery"]; has {
		e.t.Errorf("a serialized value was written: %v", data["gallery"])
	}
	body, _ := json.Marshal(data["body"])
	for _, want := range []string{`"type":"image"`, `"type":"gallery"`, `"type":"columns"`, `"type":"buttons"`, `"type":"table"`, "To rework: the block acme/slider", "Rows of young plants"} {
		if !strings.Contains(string(body), want) {
			e.t.Errorf("the body lacks %s", want)
		}
	}
	if _, cafe := e.bySlug("posts", "cafe-society"); cafe["author_name"] != "admin" {
		e.t.Errorf("café = %v", cafe)
	}
	return data
}

// checkFiles: the featured image and the pictures of the body are files of the library, once each.
func (e *env) checkFiles(data map[string]any) {
	e.t.Helper()
	body, _ := json.Marshal(data["body"])
	assets, err := e.library.Assets(e.t.Context(), media.Query{Limit: 50})
	if err != nil || len(assets.Assets) != 2 {
		e.t.Fatalf("assets = %+v, %v", assets, err)
	}
	if id, _ := data["featured_image"].(string); id == "" || !strings.Contains(string(body), id) {
		e.t.Errorf("featured image = %v", data["featured_image"])
	}
	for _, a := range assets.Assets {
		if a.Filename == "garden.jpg" && a.Alt != "Rows of young plants" {
			e.t.Errorf("the alternative text of %s is %q", a.Filename, a.Alt)
		}
		if a.UploadedBy != "admin-1" {
			e.t.Errorf("uploaded by %q", a.UploadedBy)
		}
	}
}

// checkTerms: the terms of the post are term entries, and the children sit under their parents.
func (e *env) checkTerms(data map[string]any) {
	e.t.Helper()
	if cats, _ := data["categories"].([]any); len(cats) != 1 {
		e.t.Errorf("categories of the post = %v", data["categories"])
	}
	if tags, _ := data["tags"].([]any); len(tags) != 2 {
		e.t.Errorf("tags of the post = %v", data["tags"]) // "garden" from the export and "spring", which only the post names
	}
	news, _ := e.bySlug("categories", "news")
	_, localData := e.bySlug("categories", "local")
	about, _ := e.bySlug("pages", "about")
	_, teamData := e.bySlug("pages", "team")
	if localData["parent"] != news.ID || teamData["parent"] != about.ID {
		e.t.Errorf("parents: local news %v (want %s), team %v (want %s)", localData["parent"], news.ID, teamData["parent"], about.ID)
	}
}

// checkRedirects: the old path to the new one; an address that did not change, or has no path, none.
func (e *env) checkRedirects(run Run) {
	e.t.Helper()
	got := e.redirect.pairs
	for _, w := range [][2]string{{"/2024/03/hello-garden/", "/posts/hello-garden"}, {"/cafe-society/", "/posts/cafe-society"}, {"/about/team/", "/team"}} {
		if !slices.Contains(got, w) {
			e.t.Errorf("no redirect %v in %v", w, got)
		}
	}
	for _, p := range got {
		if p[0] == "/about/" || strings.Contains(p[0], "?") || p[0] == "/members/" && p[1] == "/members/" {
			e.t.Errorf("redirect %v should not exist", p)
		}
	}
	if counts(run, "redirect").Imported != len(got) {
		e.t.Errorf("redirects counted %+v, made %d", counts(run, "redirect"), len(got))
	}
}

// checkAudit: each import is a line of the audit log, with its summary and no content.
func (e *env) checkAudit() {
	e.t.Helper()
	var starts, finishes int
	for _, line := range e.store.lines {
		starts += btoi(line.Action == "imports.start")
		finishes += btoi(line.Action == "imports.finish")
		if strings.Contains(string(line.Detail), "Hello, garden") {
			e.t.Errorf("an audit line holds content: %s", line.Detail)
		}
	}
	if starts != 1 || finishes != 1 {
		e.t.Errorf("%d starts and %d finishes in the audit log", starts, finishes)
	}
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// A second run finds everything again and changes nothing; a source that changed since is said, not applied.
func TestARunCanBeRepeated(t *testing.T) {
	e := newEnv(t)
	first := e.wxr(e.admin, Options{CreateCollections: true}, false)
	entries, items, assets, redirects := e.count("entries"), len(e.store.mappings), len(e.store.lines), len(e.redirect.pairs)
	fetches := len(e.old.askedFor())
	second := e.wxr(e.admin, Options{CreateCollections: true}, false)
	if got := e.count("entries"); got != entries {
		t.Errorf("a second run made %d entries", got-entries)
	}
	if len(e.store.mappings) != items || len(e.redirect.pairs) != redirects || len(e.old.askedFor()) != fetches {
		t.Errorf("a second run changed: %d mappings, %d redirects, %d fetches", len(e.store.mappings)-items, len(e.redirect.pairs)-redirects, len(e.old.askedFor())-fetches)
	}
	if c := counts(second, "item:post"); c.Imported != 0 || c.Existing != counts(first, "item:post").Imported {
		t.Errorf("posts = %+v", c)
	}
	if c := counts(second, "term:category"); c.Imported != 0 || c.Existing != 2 {
		t.Errorf("categories = %+v", c)
	}
	if len(e.store.lines) <= assets {
		t.Error("the second run left no line in the audit log")
	}
	// The source changed since: told, and left as it is.
	changed := strings.Replace(string(fixture(t)), "<p>About this place.</p>", "<p>About this changed place.</p>", 1)
	third := e.run(e.admin, Request{Kind: "wxr", File: e.upload(e.admin, []byte(changed)), Options: Options{CreateCollections: true}})
	if !third.has(Changed, "item:page", "changed at the source") {
		t.Errorf("no line about a change: %+v", third.Report.Lines)
	}
	if _, data := e.bySlug("pages", "about"); strings.Contains(string(mustJSON(data["body"])), "changed") {
		t.Error("a changed source overwrote an entry")
	}
	// An entry someone deleted comes back.
	members, _ := e.bySlug("pages", "members")
	if err := e.content.DeleteEntry(t.Context(), "pages", members.ID); err != nil {
		t.Fatal(err)
	}
	fourth := e.wxr(e.admin, Options{CreateCollections: true}, false)
	if c := counts(fourth, "item:page"); c.Imported != 1 || c.Existing != 2 {
		t.Errorf("pages after a deletion = %+v", c)
	}
}

// Existing collections are used as they are: the fields they lack are listed, the types left out are, and
// the mapping can name another collection.
func TestImportIntoExistingCollections(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()
	mk := func(handle string, fields ...model.Field) {
		schema, err := e.content.CompileModel(ctx, model.Model{Blueprints: []model.Blueprint{{Key: "default", Fields: fields}}})
		if err == nil {
			_, err = e.content.CreateCollection(ctx, content.Collection{Handle: handle, Name: handle, URLPattern: "/" + handle + "/{slug}"}, schema)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	short := 12
	mk("articles", model.Field{Key: "title", Type: model.Text, Required: true, MaxLength: &short}, model.Field{Key: "body", Type: model.Blocks},
		model.Field{Key: "rating", Type: model.Number, Integer: true}, model.Field{Key: "subtitle", Type: model.Text, MaxLength: new(int)})
	mk("pages", model.Field{Key: "name", Type: model.Text, Required: true}, model.Field{Key: "summary", Type: model.Textarea})
	mk("notitle", model.Field{Key: "count", Type: model.Number})
	run := e.wxr(e.admin, Options{Types: map[string]string{"post": "articles", "event": "", "page": "notitle"}, Taxonomies: map[string]string{"category": "", "post_tag": ""}}, false)
	// The title of a post is longer than the field allows: cut, not refused. The fields the collection lacks are listed.
	if _, data := e.bySlug("articles", "hello-garden"); data["title"] != "Hello, garde" || data["rating"] != 4.0 || data["excerpt"] != nil {
		t.Errorf("data = %v", data)
	}
	if c := counts(run, "item:event"); c.Skipped != 1 || !run.has(Skipped, "item:event", "you left it out") {
		t.Errorf("events = %+v", c)
	}
	if !run.has(Skipped, "item:page", "no title field") {
		t.Errorf("pages were not refused: %+v", run.Report.Lines)
	}
	if !run.has(Rework, "item:post", "the field subtitle") || !run.has(Rework, "field", "custom field is_featured has no field in articles") {
		t.Errorf("lines = %+v", run.Report.Lines)
	}
	if !run.has(Skipped, "term:category", "you left it out") || len(e.store.mappings) == 0 {
		t.Errorf("terms were not left out: %+v", run.Report.Lines)
	}
	// Without a mapping for pages, the collection named for them is "pages" and its field "name" holds the title.
	again := e.wxr(e.admin, Options{Types: map[string]string{"post": "articles", "event": ""}, Taxonomies: map[string]string{"category": "", "post_tag": "", "genre": ""}}, false)
	if c := counts(again, "item:page"); c.Imported != 3 {
		t.Errorf("pages = %+v; lines %+v", c, again.Report.Lines)
	}
	if _, data := e.bySlug("pages", "about"); data["name"] != "About" {
		t.Errorf("page = %v", data)
	}
}

// What the person may not do, the run does not do: it is refused, and says so in the report.
func TestARunKeepsWithinThePermissionsOfWhoStartedIt(t *testing.T) {
	e := newEnv(t)
	// May import, make nothing: no collection, so every type is reported missing.
	limited := session(t, "imports.manage", "assets.create")
	run := e.wxr(limited, Options{CreateCollections: true}, false)
	if got := e.collections(); len(got) != 0 {
		t.Errorf("collections = %v", got)
	}
	if c := counts(run, "item:post"); c.Imported != 0 || c.Skipped != 4 || !run.has(Skipped, "item:post", "permission to change the schema") {
		t.Errorf("posts = %+v, lines %+v", c, run.Report.Lines)
	}
	// The collections exist, and the person may create entries in two of them, no redirect, no files.
	admin := e.wxr(e.admin, Options{CreateCollections: true}, true)
	_ = admin
	e.wxr(e.admin, Options{CreateCollections: true, SkipRedirects: true}, false)
	for _, slug := range []string{"hello-garden", "cafe-society"} {
		post, _ := e.bySlug("posts", slug)
		if err := e.content.DeleteEntry(t.Context(), "posts", post.ID); err != nil {
			t.Fatal(err)
		}
	}
	members, _ := e.bySlug("pages", "members")
	if err := e.content.DeleteEntry(t.Context(), "pages", members.ID); err != nil {
		t.Fatal(err)
	}
	writer := session(t, "imports.manage", "entries:pages.create", "entries:pages.read", "entries:categories.create", "entries:categories.read", "entries:tags.create")
	again := e.wxr(writer, Options{}, false)
	if c := counts(again, "item:page"); c.Imported != 1 {
		t.Errorf("pages = %+v; lines %+v", c, again.Report.Lines)
	}
	if !again.has(Skipped, "redirect", "settings.manage is needed") {
		t.Errorf("no word about the redirects: %+v", again.Report.Lines)
	}
	if c := counts(again, "item:post"); c.Imported != 0 || !again.has(Skipped, "item:post", "not allowed") {
		t.Errorf("posts = %+v; lines %+v", c, again.Report.Lines)
	}
	// The files of the pages are not asked for without the permission to create assets.
	if c := counts(again, "media"); c.Imported != 0 {
		t.Errorf("media = %+v", c)
	}
}

func TestOnlyWhoManagesImportsStartsThem(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()
	nobody := session(t, "entries:posts.create", "settings.manage", "schema.manage", "webhooks.manage")
	id := e.upload(e.admin, fixture(t))
	calls := map[string]func() error{
		"upload": func() error { _, _, err := e.imports.Upload(ctx, nobody, strings.NewReader("<rss/>")); return err },
		"list":   func() error { _, err := e.imports.Runs(ctx, nobody); return err },
		"get":    func() error { _, err := e.imports.Get(ctx, nobody, "x"); return err },
		"start":  func() error { _, err := e.imports.Start(ctx, nobody, Request{Kind: "wxr", File: id}); return err },
	}
	before := len(e.store.lines)
	for name, call := range calls {
		if err := call(); !errors.Is(err, permission.ErrForbidden) {
			t.Errorf("%s = %v, want a refusal", name, err)
		}
	}
	if got := len(e.store.lines) - before; got != len(calls) {
		t.Errorf("%d refusals recorded for %d refused calls", got, len(calls))
	}
	if last := e.store.lines[len(e.store.lines)-1]; !strings.Contains(string(last.Detail), `"outcome":"refused"`) {
		t.Errorf("refusal line = %s", last.Detail)
	}
	if len(e.store.runs) != 0 {
		t.Error("a refused call made a run")
	}
	// Reading another site asks for a recent proof of identity; reading the runs does not.
	e.imports.Sessions = fresh(false)
	if _, err := e.imports.Start(ctx, e.admin, Request{Kind: "wxr", File: id}); !errors.Is(err, accounts.ErrReauth) {
		t.Errorf("Start(stale) = %v", err)
	}
	if _, err := e.imports.Runs(ctx, e.admin); err != nil {
		t.Errorf("Runs(stale) = %v", err)
	}
}

func TestStartRefusesWhatItCannotRun(t *testing.T) {
	e := newEnv(t)
	good := e.upload(e.admin, fixture(t))
	noSite := e.upload(e.admin, []byte(`<rss><channel><title>x</title></channel></rss>`))
	for name, req := range map[string]Request{
		"no kind":          {},
		"another kind":     {Kind: "csv", File: good},
		"no file":          {Kind: "wxr"},
		"a missing file":   {Kind: "wxr", File: strings.Repeat("0", 32)},
		"a file name":      {Kind: "wxr", File: "../../etc/passwd"},
		"no site in it":    {Kind: "wxr", File: noSite},
		"no address":       {Kind: "rest"},
		"another scheme":   {Kind: "rest", URL: "file:///etc/passwd"},
		"a bad media mode": {Kind: "wxr", File: good, Options: Options{Media: "some"}},
		"a bad handle":     {Kind: "wxr", File: good, Options: Options{Types: map[string]string{"post": "Not A Handle"}}},
		"a bad taxonomy":   {Kind: "wxr", File: good, Options: Options{Taxonomies: map[string]string{"category": "../x"}}},
	} {
		if _, err := e.imports.Start(t.Context(), e.admin, req); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: Start() = %v, want ErrInvalid", name, err)
		}
	}
	if len(e.store.runs) != 0 {
		t.Error("a refused request made a run")
	}
}

func TestOneRunAtATime(t *testing.T) {
	e := newEnv(t)
	e.old.block = true
	site := wordpress()
	site.answers["/media"] = nil
	e.imports.Fetch = &stuck{site}
	started, err := e.imports.Start(t.Context(), e.admin, Request{Kind: "rest", URL: "https://old.example.org"})
	if err != nil {
		t.Fatal(err)
	}
	if started.Status != Running {
		t.Errorf("status = %q", started.Status)
	}
	if _, err := e.imports.Start(t.Context(), e.admin, Request{Kind: "rest", URL: "https://old.example.org"}); !errors.Is(err, ErrBusy) {
		t.Errorf("a second run: %v", err)
	}
	runs, err := e.imports.Runs(t.Context(), e.admin)
	if err != nil || len(runs) != 1 || runs[0].Status != Running || len(runs[0].Report.Lines) != 0 {
		t.Errorf("Runs() = %+v, %v", runs, err)
	}
	// The server stops: the run ends as interrupted, and the next one can start.
	e.imports.Close()
	run, err := e.imports.Get(t.Context(), e.admin, started.ID)
	if err != nil || run.Status != Interrupted || run.FinishedAt == nil {
		t.Errorf("run = %+v, %v", run, err)
	}
	e.imports.Fetch = e.old
}

// stuck answers the first request, and none after it until the run is stopped.
type stuck struct{ site *site }

func (s *stuck) Do(ctx context.Context, r outbound.Request) (outbound.Response, error) {
	if strings.Contains(r.URL, "/types") {
		return s.site.Do(ctx, r)
	}
	<-ctx.Done()
	return outbound.Response{}, ctx.Err()
}

func TestRunsLeftGoingByAStoppedServerAreInterrupted(t *testing.T) {
	e := newEnv(t)
	run, err := e.store.CreateRun(t.Context(), Run{Kind: "wxr", Site: "x.org", Status: Running, Report: newReport(false), StartedBy: "u"}, auditLine())
	if err != nil {
		t.Fatal(err)
	}
	if err := e.imports.Open(t.Context()); err != nil {
		t.Fatal(err)
	}
	got, err := e.store.Run(t.Context(), run.ID)
	if err != nil || got.Status != Interrupted || got.Error == "" {
		t.Errorf("run = %+v, %v", got, err)
	}
	if _, err := e.store.Run(t.Context(), "unknown"); !errors.Is(err, permission.ErrNotFound) {
		t.Errorf("Run(unknown) = %v", err)
	}
}

// Every file comes through the media service, which refuses what it cannot decode and what is not an
// allowed type, and the guard's limits; each refusal is a line.
func TestMedia(t *testing.T) {
	e := newEnv(t)
	e.old.files[uploads+"missing.pdf"] = outbound.Response{Status: 200, Truncated: true, Body: []byte("%PDF")}
	e.old.files[uploads+"shed-copy.png"] = outbound.Response{Status: 200, Body: picture(t, "png")}
	e.old.files[uploads+"broken.png"] = outbound.Response{Status: 200, Body: []byte("\x89PNG\r\n\x1a\nnot really")}
	e.old.files[uploads+"empty.png"] = outbound.Response{Status: 200}
	e.old.files[uploads+"down.png"] = outbound.Response{Status: 500}
	extra := `<item><wp:post_id>201</wp:post_id><wp:status>inherit</wp:status><wp:post_type>attachment</wp:post_type><wp:attachment_url>` + uploads + `shed-copy.png</wp:attachment_url></item>
	<item><wp:post_id>202</wp:post_id><wp:status>inherit</wp:status><wp:post_type>attachment</wp:post_type><wp:attachment_url>` + uploads + `broken.png</wp:attachment_url></item>
	<item><wp:post_id>203</wp:post_id><wp:status>inherit</wp:status><wp:post_type>attachment</wp:post_type><wp:attachment_url>` + uploads + `empty.png</wp:attachment_url></item>
	<item><wp:post_id>204</wp:post_id><wp:status>inherit</wp:status><wp:post_type>attachment</wp:post_type><wp:attachment_url>` + uploads + `down.png</wp:attachment_url></item>
	<item><wp:post_id>206</wp:post_id><wp:status>inherit</wp:status><wp:post_type>attachment</wp:post_type><wp:attachment_url>` + uploads + `nothere.png</wp:attachment_url></item>
	<item><wp:post_id>205</wp:post_id><wp:status>inherit</wp:status><wp:post_type>attachment</wp:post_type><wp:attachment_url>http://127.0.0.1/blocked.png</wp:attachment_url></item></channel>`
	export := strings.Replace(string(fixture(t)), "</channel>", extra, 1)
	run := e.run(e.admin, Request{Kind: "wxr", File: e.upload(e.admin, []byte(export)), Options: Options{CreateCollections: true, Media: "all"}})
	c := counts(run, "media")
	if c.Read != 10 || c.Imported != 2 || c.Existing != 1 || c.Skipped != 7 {
		t.Errorf("media = %+v; lines %+v", c, run.Report.Lines)
	}
	for _, want := range []string{"unreadable image", "larger than", "it is empty", "answered 500", "answered 404", "internal address"} {
		if !run.has(Skipped, "media", want) {
			t.Errorf("no line about %q: %+v", want, run.Report.Lines)
		}
	}
	// The svg is refused by the media service, not by the importer.
	if !slices.ContainsFunc(run.Report.Lines, func(l Line) bool {
		return l.Kind == "media" && l.Title == "logo" && strings.Contains(l.Reason, "unsupported")
	}) {
		t.Errorf("no line for the svg: %+v", run.Report.Lines)
	}
	// "none" imports no file, and the pictures of the content are flagged.
	none := newEnv(t)
	none.old = e.old
	none.imports.Fetch = e.old
	got := none.run(none.admin, Request{Kind: "wxr", File: none.upload(none.admin, fixture(t)), Options: Options{CreateCollections: true, Media: "none"}})
	if c := counts(got, "media"); c.Read != 0 || got.Report.Flagged["media:https://old.example.org/wp-content/uploads/2024/03/garden-1024x768.jpg"] != 1 {
		t.Errorf("media = %+v, flagged %v", c, got.Report.Flagged)
	}
}

func TestWithoutAMediaLibrary(t *testing.T) {
	e := newEnv(t)
	e.imports.Library = nil
	run := e.wxr(e.admin, Options{CreateCollections: true}, false)
	if !run.has(Skipped, "media", "no media library") || len(e.store.mappings) == 0 {
		t.Errorf("lines = %+v", run.Report.Lines)
	}
	if n := len(run.Report.Lines); n == 0 {
		t.Error("no lines")
	}
	if _, data := e.bySlug("posts", "hello-garden"); data["featured_image"] != nil {
		t.Errorf("featured image = %v", data["featured_image"])
	}
}

func TestRedirectsRefusedByTheSiteAreLines(t *testing.T) {
	e := newEnv(t)
	e.redirect.refuse = "/cafe-society/"
	run := e.wxr(e.admin, Options{CreateCollections: true}, false)
	if !run.has(Skipped, "redirect", "/cafe-society/") || counts(run, "redirect").Skipped == 0 {
		t.Errorf("lines = %+v", run.Report.Lines)
	}
}

func TestImportFromTheRESTAPI(t *testing.T) {
	e := newEnv(t)
	site := wordpress()
	e.old.files["https://old.example.org/wp-content/uploads/garden.jpg"] = outbound.Response{Status: 200, Body: picture(t, "jpg")}
	e.imports.Fetch = &combined{site: site, files: e.old}
	run := e.run(e.admin, Request{Kind: "rest", URL: "https://old.example.org/", Options: Options{CreateCollections: true, SkipRedirects: true}})
	if run.Status != Done || run.Site != "old.example.org" || run.Kind != "rest" {
		t.Fatalf("run = %+v", run)
	}
	post, data := e.bySlug("posts", "hello")
	if post.Status != content.Draft || data["title"] != "Hello" || data["rating"] != 4.0 || data["author_name"] != "Edith Editor" || data["featured_image"] == nil {
		t.Errorf("post = %+v, data = %v", post, data)
	}
	if _, about := e.bySlug("pages", "about"); about["title"] != "About" {
		t.Errorf("about = %v", about)
	}
	if len(e.entries("categories")) != 2 || len(e.entries("tags")) != 1 {
		t.Errorf("%d categories, %d tags", len(e.entries("categories")), len(e.entries("tags")))
	}
	// The same site read from an export is the same source: its items are found again.
	again := e.wxr(e.admin, Options{CreateCollections: true, SkipRedirects: true}, true)
	if again.Site != run.Site {
		t.Errorf("sites differ: %q, %q", again.Site, run.Site)
	}
}

// combined answers the REST API from the site and the files from the uploads.
type combined struct {
	site  *site
	files *files
}

func (c *combined) Do(ctx context.Context, r outbound.Request) (outbound.Response, error) {
	if strings.Contains(r.URL, "/wp-json/") {
		return c.site.Do(ctx, r)
	}
	return c.files.Do(ctx, r)
}

func TestARunThatCannotReadItsSourceFails(t *testing.T) {
	e := newEnv(t)
	e.imports.Fetch = failing{}
	run := e.run(e.admin, Request{Kind: "rest", URL: "https://old.example.org"})
	if run.Status != Failed || run.Error == "" || run.FinishedAt == nil {
		t.Errorf("run = %+v", run)
	}
	broken := e.run(e.admin, Request{Kind: "wxr", File: e.upload(e.admin, []byte(`<rss><channel><link>https://x.org</link><item><title>x</item></channel></rss>`))})
	if broken.Status != Failed || !strings.Contains(broken.Error, "invalid") {
		t.Errorf("run = %+v", broken)
	}
	// A refused run leaves no entry and no mapping behind it, and the next one can start.
	if e.count("entries") != 0 || len(e.store.mappings) != 0 {
		t.Error("a failed run left content")
	}
}

// routeCaller calls the signed-in handlers of Routes as the account handler would.
type routeCaller struct {
	t      *testing.T
	routes accountshttp.Extension
}

func (c routeCaller) call(by auth.Session, route, id, contentType string, body []byte) (map[string]any, error) {
	c.t.Helper()
	handler, found := c.routes.SignedIn[route]
	if !found {
		c.t.Fatalf("no route %q", route)
	}
	method, target, _ := strings.Cut(route, " ")
	out, err := handler(newRequest(c.t, method, target, id, contentType, body), by)
	if err != nil || out == nil {
		return nil, err
	}
	raw, _ := json.Marshal(out)
	var view map[string]any
	_ = json.Unmarshal(raw, &view)
	return view, nil
}

const importBase = "/api/v1/admin/import/"

func TestRoutes(t *testing.T) {
	e := newEnv(t)
	routes := Routes(e.imports)
	if routes.Limits["POST "+importBase+"files"] <= e.imports.Uploads.Max {
		t.Errorf("limits = %v", routes.Limits)
	}
	c := routeCaller{t, routes}
	file, err := c.call(e.admin, "POST "+importBase+"files", "", "application/octet-stream", fixture(t))
	if err != nil || file["file"] == "" || file["size"] == nil {
		t.Fatalf("upload = %v, %v", file, err)
	}
	started, err := c.call(e.admin, "POST "+importBase+"runs", "", "application/json", []byte(`{"kind":"wxr","file":"`+file["file"].(string)+`","dry_run":true,"create_collections":true}`))
	if err != nil || started["status"] != Running || started["dry_run"] != true {
		t.Fatalf("start = %v, %v", started, err)
	}
	e.imports.Wait()
	run, err := c.call(e.admin, "GET "+importBase+"runs/{id}", started["id"].(string), "", nil)
	if err != nil || run["status"] != Done || run["report"].(map[string]any)["lines"] == nil {
		t.Fatalf("get = %v, %v", run, err)
	}
	list, err := c.call(e.admin, "GET "+importBase+"runs", "", "", nil)
	if err != nil || len(list["runs"].([]any)) != 1 || list["limits"].(map[string]any)["max_file"] == nil {
		t.Fatalf("list = %v, %v", list, err)
	}
	c.refusals(e)
}

// refusals: what the service refuses is worded for the admin, and a person without the permission is refused.
func (c routeCaller) refusals(e *env) {
	const runs, files = "POST " + importBase + "runs", "POST " + importBase + "files"
	rest := []byte(`{"kind":"rest","url":"https://old.example.org"}`)
	for _, tc := range []struct {
		name, route, contentType, want string
		body                           []byte
	}{
		{"a bad kind", runs, "application/json", "WXR", []byte(`{"kind":"nope"}`)},
		{"a body that is not JSON", runs, "text/plain", "", []byte(`x`)},
		{"a file over the limit", files, "application/octet-stream", "too large", bytes.Repeat([]byte("x"), 2<<20)},
		{"an empty file", files, "application/octet-stream", "", nil},
	} {
		if _, err := c.call(e.admin, tc.route, "", tc.contentType, tc.body); err == nil || !strings.Contains(err.Error(), tc.want) {
			c.t.Errorf("%s: %v", tc.name, err)
		}
	}
	e.old.block = true
	e.imports.Fetch = &stuck{wordpress()}
	if _, err := c.call(e.admin, runs, "", "application/json", rest); err != nil {
		c.t.Fatal(err)
	}
	if _, err := c.call(e.admin, runs, "", "application/json", rest); err == nil || !strings.Contains(err.Error(), "already going") {
		c.t.Errorf("a second run: %v", err)
	}
	if _, err := c.call(session(c.t), "GET "+importBase+"runs", "", "", nil); !errors.Is(err, permission.ErrForbidden) {
		c.t.Errorf("list without the permission = %v", err)
	}
}

// An import never publishes: no code of the package calls the content service to publish, schedule or
// restore, and the entries are written only by CreateEntry and UpdateEntry (the latter only to set a parent).
func TestTheImportHasNoWayToPublish(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatal(err)
	}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(filepath.Clean(f)) //nolint:gosec // G304: names from a glob of this package
		if err != nil {
			t.Fatal(err)
		}
		for _, banned := range []string{".Publish(", ".Unpublish(", ".Schedule(", "Transition{", ".Archive(", ".Restore("} {
			if strings.Contains(string(src), banned) {
				t.Errorf("%s calls %s", f, banned)
			}
		}
	}
	// And the interface the importer is given cannot.
	var _ Entries = (*content.Service)(nil)
	if _, can := any((Entries)(nil)).(interface {
		Publish(context.Context, string, string, content.Transition) (content.Entry, error)
	}); can {
		t.Error("Entries can publish")
	}
}

func TestPlaceholdersCannotCarryAScript(t *testing.T) {
	// Raw HTML is kept as the text of a code block: it is escaped when it is shown, never run.
	c := &Converter{}
	out := c.Convert(`<!-- wp:html --><img src=x onerror=alert(1)><script>steal()</script><!-- /wp:html -->`)
	raw, _ := json.Marshal(out)
	var back []Block
	if err := json.Unmarshal(raw, &back); err != nil || back[0].Content[1].Type != "codeBlock" || back[0].Content[1].Content[0].Type != "text" {
		t.Errorf("placeholder = %s", raw)
	}
	if got := mustJSON(map[string]any{"a": make(chan int)}); got != nil {
		t.Errorf("mustJSON(chan) = %s", got)
	}
}

func newRequest(t *testing.T, method, target, id, contentType string, body []byte) *http.Request {
	t.Helper()
	r, err := http.NewRequestWithContext(t.Context(), method, strings.NewReplacer("{id}", id).Replace(target), bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if contentType != "" {
		r.Header.Set("Content-Type", contentType)
	}
	r.SetPathValue("id", id)
	r.Body = http.MaxBytesReader(nil, r.Body, 1<<20+1<<10)
	return r
}

func auditLine() audit.Event {
	return audit.Event{Actor: audit.Actor{Kind: audit.User, ID: "u"}, Action: "imports.start"}
}

func pathOf(pattern, slug, locale string) (string, bool) {
	return render.PathOf(content.SingleLocale(), pattern, slug, locale)
}
