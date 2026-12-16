package wpimport

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// Spec: F-IMP-01, F-IMP-02, ADR-0084: WordPress content, with or without Gutenberg's block comments,
// becomes Rubrel blocks. Core blocks are mapped; what has no equivalent stays visible, flagged, with its
// source, and is listed in the notes.

// tree writes blocks on one line: type(attrs){children}, text in quotes with its marks.
func tree(blocks []Block) string {
	var parts []string
	for _, b := range blocks {
		s := b.Type
		if b.Type == "text" {
			s = fmt.Sprintf("%q", b.Text)
			for _, m := range b.Marks {
				s += "+" + m.Type
			}
		}
		s += attrsOf(b.Attrs)
		if len(b.Content) > 0 {
			s += "{" + tree(b.Content) + "}"
		}
		parts = append(parts, s)
	}
	return strings.Join(parts, " ")
}

// attrsOf lists the attributes that are set, in order: "[level=2]".
func attrsOf(attrs map[string]any) string {
	var keys []string
	for k, v := range attrs {
		if v != "" && v != false {
			keys = append(keys, fmt.Sprintf("%s=%v", k, v))
		}
	}
	if len(keys) == 0 {
		return ""
	}
	sortStrings(keys)
	return "[" + strings.Join(keys, ",") + "]"
}

// checkConversion converts each input and compares the tree and the notes.
func checkConversion(t *testing.T, tests []conversion) {
	t.Helper()
	for _, tc := range tests {
		c := &Converter{Media: fakeMedia}
		if got := tree(c.Convert(tc.in)); got != tc.want {
			t.Errorf("%s:\n got  %s\n want %s", tc.name, got, tc.want)
		}
		if fmt.Sprint(c.Notes) != fmt.Sprint(tc.notes) && (len(c.Notes) != 0 || len(tc.notes) != 0) {
			t.Errorf("%s: notes = %v, want %v", tc.name, c.Notes, tc.notes)
		}
	}
}

type conversion struct {
	name, in, want string
	notes          []Note
}

func sortStrings(s []string) {
	for i := range s {
		for j := i + 1; j < len(s); j++ {
			if s[j] < s[i] {
				s[i], s[j] = s[j], s[i]
			}
		}
	}
}

// fakeMedia knows two attachments, by ID and by address.
func fakeMedia(ref MediaRef) (Asset, bool) {
	switch {
	case ref.ID == "7", strings.HasSuffix(ref.URL, "/seven.jpg"):
		return Asset{ID: "asset-7", Alt: "Seven"}, true
	case strings.HasSuffix(ref.URL, "/movie.mp4"), strings.HasSuffix(ref.URL, "/doc.pdf"):
		return Asset{ID: "asset-file"}, true
	}
	return Asset{}, false
}

func TestConvertsHTML(t *testing.T) {
	tests := []conversion{
		{"a paragraph with marks", `<p>One <strong>two <em>three</em></strong> <code>four</code> <a href="https://e.org/x">five</a></p>`,
			`paragraph{"One " "two "+bold "three"+bold+italic " " "four"+code " " "five"+link}`, nil},
		{"headings", `<h1>A</h1><h3>B <i>c</i></h3><h2> </h2>`, `heading[level=1]{"A"} heading[level=3]{"B " "c"+italic}`, nil},
		{"a link that is not safe loses its mark", `<p><a href="javascript:alert(1)">bad</a> <a href=" data:text/html,x">worse</a> <a>none</a></p>`, `paragraph{"bad worse none"}`, nil},
		{"code takes no other mark", `<p><a href="https://e.org"><code>x</code></a></p>`, `paragraph{"x"+code}`, nil},
		{"lists nest", `<ol><li>One<ul><li>Sub</li></ul></li><li><p>Two</p><p>more</p></li><li></li></ol>`,
			`orderedList{listItem{paragraph{"One"} bulletList{listItem{paragraph{"Sub"}}}} listItem{paragraph{"Two"} paragraph{"more"}}}`, nil},
		{"an empty list is nothing", `<ul></ul><ul><li></li></ul>`, ``, nil},
		{"a quote and its cite", `<blockquote><p>Said</p><cite>Who</cite></blockquote><blockquote></blockquote>`, `blockquote{paragraph{"Said"} paragraph{"Who"+italic}}`, nil},
		{"preformatted text keeps its lines", "<pre><code>a\n  b</code></pre><pre> </pre>", `codeBlock{"a\n  b"}`, nil},
		{"a rule", `<hr/>`, `horizontalRule`, nil},
		{"loose text is paragraphs split on blank lines", "One\nstill one\n\nTwo <b>bold</b>\n\n\n  \nThree", `paragraph{"One still one"} paragraph{"Two " "bold"+bold} paragraph{"Three"}`, nil},
		{"line breaks are spaces", `<p>a<br>b<br/>c</p>`, `paragraph{"a b c"}`, nil},
		{"unknown inline tags keep their text", `<p><span class="x">a</span><u>b</u><sup>2</sup><mark>c</mark></p>`, `paragraph{"ab2c"}`, nil},
		{"a div is its children", `<div class="x"><section><p>In</p></section></div>`, `paragraph{"In"}`, nil},
		{"an image of the library", `<p>Before <img src="https://s.org/up/seven.jpg" alt="Mine"> after</p>`, `paragraph{"Before"} image[alt=Mine,asset=asset-7] paragraph{"after"}`, nil},
		{"an image without text of its own takes the library's", `<img src="https://s.org/up/seven.jpg">`, `image[alt=Seven,asset=asset-7]`, nil},
		{"a linked image", `<a href="https://s.org/x"><img src="https://s.org/up/seven.jpg" alt="A"></a>`, `image[alt=A,asset=asset-7]`, nil},
		{"a figure with a caption", `<figure><img src="https://s.org/up/seven.jpg" alt="A"><figcaption>The  <b>seven</b></figcaption></figure>`, `image[alt=A,asset=asset-7,caption=The seven]`, nil},
		{"an image that cannot come keeps its caption", `<figure><img src="https://s.org/other.jpg"><figcaption>Under it</figcaption></figure>`,
			`blockquote{paragraph{"To rework: the file https://s.org/other.jpg was not imported."}} paragraph{"Under it"}`, []Note{{"media", "https://s.org/other.jpg"}}},
		{"a classic caption", `[caption id="a" width="3"]<img src="https://s.org/up/seven.jpg" alt="A"> The seven[/caption]`, `image[alt=A,asset=asset-7,caption=The seven]`, nil},
		{"a figure without a picture", `<figure><p>Text</p></figure>`, `paragraph{"Text"}`, nil},
		{"an image with no source is nothing", `<img alt="x">`, ``, nil},
		{"a lazy loaded image", `<img data-src="https://s.org/up/seven.jpg">`, `image[alt=Seven,asset=asset-7]`, nil},
		{"a table", `<table><caption>Cap</caption><thead><tr><th>A</th><th>B</th></tr></thead><tbody><tr><td><b>1</b></td><td></td></tr></tbody><tfoot><tr><td>f</td></tr></tfoot></table><table></table>`,
			`table[caption=Cap,headerRow=true]{tableRow{tableCell{"A"} tableCell{"B"}} tableRow{tableCell{"1"+bold} tableCell{" "}} tableRow{tableCell{"f"}}}`, nil},
		{"a table whose first row is made of headings", `<table><tr><th>A</th></tr><tr><td>b</td></tr></table>`, `table[headerRow=true]{tableRow{tableCell{"A"}} tableRow{tableCell{"b"}}}`, nil},
		{"details", `<details open><summary>More</summary><p>Hidden</p></details>`, `details[open=true,summary=More]{paragraph{"Hidden"}}`, nil},
		{"video and audio are files", `<video src="https://s.org/movie.mp4"></video><audio><source src="https://s.org/doc.pdf"></audio><video src="https://s.org/none.mp4"></video><video></video>`,
			`file[asset=asset-file] file[asset=asset-file] blockquote{paragraph{"To rework: the file https://s.org/none.mp4 was not imported."}}`, []Note{{"media", "https://s.org/none.mp4"}}},
		{"an iframe is a link", `<iframe src="https://player.example.com/v/1"></iframe><iframe src="javascript:x"></iframe>`,
			`paragraph{"https://player.example.com/v/1"+link} blockquote{paragraph{"To rework: the embedded content iframe was not converted."} codeBlock{"javascript:x"}}`,
			[]Note{{"embed", "iframe"}, {"embed", "iframe"}}},
		{"scripts and styles are removed and noted", `<p>Safe</p><script>alert(1)</script><style>p{}</style><svg><text>x</text></svg><noscript>no</noscript>`, `paragraph{"Safe"}`,
			[]Note{{"script", "script"}, {"script", "style"}, {"script", "svg"}}},
		{"a form is kept as code", `<form action="/x"><input name="a"></form>`, `blockquote{paragraph{"To rework: custom HTML (form) was kept as code."} codeBlock{"<form action=\"/x\"><input name=\"a\"/></form>"}}`, []Note{{"html", "form"}}},
		{"a shortcode alone is a placeholder", `<p>[contact-form id="3"]</p>`, `blockquote{paragraph{"To rework: the shortcode contact-form was not converted."} codeBlock{"[contact-form id=\"3\"]"}}`, []Note{{"shortcode", "contact-form"}}},
		{"shortcodes inside text are kept and noted", `<p>See [gallery ids="1"] and [sic] and [1] and [b]x[/b].</p>`, `paragraph{"See [gallery ids=\"1\"] and [sic] and [1] and [b]x[/b]."}`,
			[]Note{{"shortcode", "gallery"}, {"shortcode", "b"}}},
		{"comments that are not blocks are ignored", `<!-- a note --><p>x</p><!--more-->`, `paragraph{"x"}`, nil},
	}
	checkConversion(t, tests)
}

func TestConvertsBlocks(t *testing.T) {
	tests := []conversion{
		{"core blocks of text", `<!-- wp:paragraph {"align":"center"} --><p class="has-text-align-center">Hi</p><!-- /wp:paragraph --><!-- wp:core/heading {"level":4} --><h4>H</h4><!-- /wp:core/heading -->`,
			`paragraph{"Hi"} heading[level=4]{"H"}`, nil},
		{"an image by its ID", `<!-- wp:image {"id":7} --><figure class="wp-block-image"><img src="https://s.org/x.jpg" alt="Alt"/><figcaption>Cap</figcaption></figure><!-- /wp:image -->`, `image[alt=Alt,asset=asset-7,caption=Cap]`, nil},
		{"an image block with no image", `<!-- wp:image --><figure></figure><!-- /wp:image -->`, ``, nil},
		{"a gallery", `<!-- wp:gallery --><figure><!-- wp:image {"id":7} --><figure><img src="https://s.org/seven.jpg" alt="A"/></figure><!-- /wp:image --></figure><!-- /wp:gallery -->`, `gallery{image[alt=A,asset=asset-7]}`, nil},
		{"an old gallery", `<!-- wp:gallery --><ul class="blocks-gallery-grid"><li><figure><img src="https://s.org/seven.jpg"/></figure></li><li><img src="https://s.org/missing.jpg"/></li></ul><!-- /wp:gallery -->`, `gallery{image[alt=Seven,asset=asset-7]}`, []Note{{"media", "https://s.org/missing.jpg"}}},
		{"a gallery of nothing that came", `<!-- wp:gallery --><figure><img src="https://s.org/missing.jpg"/></figure><!-- /wp:gallery -->`, `blockquote{paragraph{"To rework: the file https://s.org/missing.jpg was not imported."}}`, []Note{{"media", "https://s.org/missing.jpg"}}},
		{"a file", `<!-- wp:file --><div class="wp-block-file"><a href="https://s.org/doc.pdf">The doc</a><a class="wp-block-file__button" href="https://s.org/doc.pdf" download>Download</a></div><!-- /wp:file -->`, `file[asset=asset-file,label=The doc]`, nil},
		{"a file that did not come", `<!-- wp:file --><div><a href="https://s.org/gone.pdf">Gone</a></div><!-- /wp:file -->`, `blockquote{paragraph{"To rework: the file https://s.org/gone.pdf was not imported."}}`, []Note{{"media", "https://s.org/gone.pdf"}}},
		{"a file with no link", `<!-- wp:file --><div></div><!-- /wp:file -->`, ``, nil},
		{"columns", `<!-- wp:columns --><div class="wp-block-columns"><!-- wp:column {"width":"25%"} --><div><p>A</p></div><!-- /wp:column --><!-- wp:column {"width":50} --><div></div><!-- /wp:column --><!-- wp:column {"width":"10%"} --><div><p>C</p></div><!-- /wp:column --></div><!-- /wp:columns -->`,
			`columns[stackOnMobile=true]{column[width=1/4]{paragraph{"A"}} column[width=1/2]{paragraph} column[width=auto]{paragraph{"C"}}}`, nil},
		{"a single column is its content", `<!-- wp:columns --><div><!-- wp:column --><div><p>Only</p></div><!-- /wp:column --></div><!-- /wp:columns -->`, `paragraph{"Only"}`, nil},
		{"more than four columns", `<!-- wp:columns --><div>` + strings.Repeat(`<!-- wp:column --><div><p>c</p></div><!-- /wp:column -->`, 5) + `</div><!-- /wp:columns -->`, `group{paragraph{"c"} paragraph{"c"} paragraph{"c"} paragraph{"c"} paragraph{"c"}}`, nil},
		{"empty columns", `<!-- wp:columns --><div></div><!-- /wp:columns -->`, ``, nil},
		{"a group and its cover", `<!-- wp:group --><div class="wp-block-group"><!-- wp:paragraph --><p>In</p><!-- /wp:paragraph --></div><!-- /wp:group --><!-- wp:cover --><div><p>Over</p></div><!-- /wp:cover --><!-- wp:group --><div></div><!-- /wp:group -->`, `group{paragraph{"In"}} group{paragraph{"Over"}}`, nil},
		{"buttons", `<!-- wp:buttons --><div class="wp-block-buttons"><!-- wp:button --><div class="wp-block-button"><a class="wp-block-button__link" href="https://e.org">Go</a></div><!-- /wp:button --><!-- wp:button --><div><a href="javascript:x">Bad</a></div><!-- /wp:button --><!-- wp:button --><div>no link</div><!-- /wp:button --></div><!-- /wp:buttons -->`,
			`buttons{button[url=https://e.org]{"Go"}}`, []Note{{"block", "button"}}},
		{"buttons without a button", `<!-- wp:buttons --><div></div><!-- /wp:buttons -->`, ``, nil},
		{"details", `<!-- wp:details {"showContent":true} --><details><summary>S</summary><!-- wp:paragraph --><p>Body</p><!-- /wp:paragraph --></details><!-- /wp:details --><!-- wp:details --><p>no element</p><!-- /wp:details -->`, `details[open=true,summary=S]{paragraph{"Body"}}`, nil},
		{"embeds", `<!-- wp:embed {"url":"https://vimeo.com/1","providerNameSlug":"vimeo"} --><figure></figure><!-- /wp:embed --><!-- wp:core-embed/twitter {"url":"javascript:x"} --><figure></figure><!-- /wp:core-embed/twitter -->`,
			`paragraph{"https://vimeo.com/1"+link} blockquote{paragraph{"To rework: the embedded content twitter was not converted."} codeBlock{"javascript:x"}}`, []Note{{"embed", "vimeo"}, {"embed", "twitter"}}},
		{"video block", `<!-- wp:video --><figure><video src="https://s.org/movie.mp4"></video></figure><!-- /wp:video -->`, `file[asset=asset-file]`, nil},
		{"markers are dropped", `<!-- wp:more --><!--more--><!-- /wp:more --><!-- wp:nextpage --><!--nextpage--><!-- /wp:nextpage --><!-- wp:spacer {"height":"20px"} --><div class="wp-block-spacer"></div><!-- /wp:spacer --><!-- wp:paragraph /-->`, ``, nil},
		{"a block that closes late or never", `<!-- wp:paragraph --><p>Never closed</p>`, `paragraph{"Never closed"}`, nil},
		{"nested blocks of one name", `<!-- wp:group --><div><!-- wp:group --><div><p>Inner</p></div><!-- /wp:group --><p>After</p></div><!-- /wp:group -->`, `group{group{paragraph{"Inner"}} paragraph{"After"}}`, nil},
		{"a dynamic block", `<!-- wp:latest-posts {"postsToShow":3} /--><!-- wp:core/block {"ref":12} /-->`,
			`blockquote{paragraph{"To rework: the block latest-posts was not converted."}} blockquote{paragraph{"To rework: the block block was not converted."}}`, []Note{{"block", "latest-posts"}, {"block", "block"}}},
		{"an unknown block keeps its source", `<!-- wp:acme/map {"lat":1} --><div class="map">Paris</div><!-- /wp:acme/map -->`, `blockquote{paragraph{"To rework: the block acme/map was not converted."} codeBlock{"<div class=\"map\">Paris</div>"}}`, []Note{{"block", "acme/map"}}},
		{"custom html", `<!-- wp:html --><p onclick="x()">hi</p><!-- /wp:html -->`, `blockquote{paragraph{"To rework: custom HTML (block) was kept as code."} codeBlock{"<p onclick=\"x()\">hi</p>"}}`, []Note{{"html", "block"}}},
		{"a shortcode block", `<!-- wp:shortcode -->[slider id=3]<!-- /wp:shortcode --><!-- wp:shortcode -->plain<!-- /wp:shortcode -->`,
			`blockquote{paragraph{"To rework: the shortcode slider was not converted."} codeBlock{"[slider id=3]"}} blockquote{paragraph{"To rework: the shortcode shortcode was not converted."} codeBlock{"plain"}}`, []Note{{"shortcode", "slider"}, {"shortcode", "shortcode"}}},
		{"malformed attributes are ignored", `<!-- wp:heading {not json} --><h2>H</h2><!-- /wp:heading -->`, `heading[level=2]{"H"}`, nil},
		{"the classic block", `<!-- wp:freeform --><p>Classic</p><!-- /wp:freeform -->`, `paragraph{"Classic"}`, nil},
	}
	checkConversion(t, tests)
}

func TestWithoutAMediaLibraryPicturesAreFlagged(t *testing.T) {
	c := &Converter{}
	got := tree(c.Convert(`<p><img src="https://s.org/a.jpg"></p><!-- wp:file --><a href="https://s.org/b.pdf">B</a><!-- /wp:file -->`))
	want := `blockquote{paragraph{"To rework: the file https://s.org/a.jpg was not imported."}} blockquote{paragraph{"To rework: the file https://s.org/b.pdf was not imported."}}`
	if got != want || len(c.Notes) != 2 {
		t.Errorf("got %s, notes %v", got, c.Notes)
	}
}

func TestPlaceholderSourceIsBounded(t *testing.T) {
	c := &Converter{}
	out := c.Convert(`<!-- wp:acme/big --><p>` + strings.Repeat("é", maxSource) + `</p><!-- /wp:acme/big -->`)
	code := out[0].Content[1].Content[0].Text
	if len(code) > maxSource || !strings.HasPrefix(code, "<p>é") || strings.ContainsRune(code, '\ufffd') {
		t.Errorf("the source kept is %d bytes, %q...", len(code), code[:10])
	}
}

func TestDocumentIsTheJSONOfABlocksField(t *testing.T) {
	raw := Document([]Block{{Type: "paragraph", Content: text("Hi", Mark{Type: "link", Attrs: map[string]any{"href": "/x"}})}})
	if string(raw) != `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Hi","marks":[{"type":"link","attrs":{"href":"/x"}}]}]}]}` {
		t.Errorf("Document() = %s", raw)
	}
	var empty map[string]any
	if err := json.Unmarshal(Document(nil), &empty); err != nil || empty["type"] != "doc" {
		t.Errorf("Document(nil) = %v, %v", empty, err)
	}
}

func TestBaseNameDropsTheSizeOfACopy(t *testing.T) {
	for in, want := range map[string]string{
		"https://s.org/up/photo-300x200.jpg": "https://s.org/up/photo.jpg",
		"https://s.org/up/photo-1x1.PNG":     "https://s.org/up/photo.PNG",
		"https://s.org/up/photo.jpg":         "https://s.org/up/photo.jpg",
		"https://s.org/up/a-b-300x200":       "https://s.org/up/a-b-300x200",
	} {
		if got := BaseName(in); got != want {
			t.Errorf("BaseName(%q) = %q, want %q", in, got, want)
		}
	}
}

// FuzzBlocks: whatever the content, the conversion ends with blocks that encode as JSON.
func FuzzBlocks(f *testing.F) {
	for _, s := range []string{
		`<!-- wp:paragraph --><p>x</p><!-- /wp:paragraph -->`, `<!-- wp:columns --><div><!-- wp:column --><!-- /wp:column --></div><!-- /wp:columns -->`,
		`<table><tr><td>a</td></tr></table>`, `[caption]<img src=x>[/caption][a b=c]`, `<!-- wp:x {"a":` + strings.Repeat("[", 50) + ` /-->`,
		`<ul><li><ul><li>a</li></ul></li></ul>`, `<figure><img><figcaption>c</figcaption></figure><details><summary>s</summary></details>`,
		string(fixture(f)),
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, in string) {
		c := &Converter{Media: fakeMedia}
		blocks := c.Convert(in)
		if _, err := json.Marshal(blocks); err != nil {
			t.Fatal(err)
		}
		_ = plainText(in)
	})
}
