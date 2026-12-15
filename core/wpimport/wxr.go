package wpimport

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
	"time"
)

// WXR reads a WordPress eXtended RSS export (Tools, Export). The file is untrusted: it is read as a
// stream of tokens, never as a tree, so memory follows the biggest item and not the file; a document type
// declaration is refused, so no entity is defined or fetched (encoding/xml resolves none besides the five
// of XML anyway); and the depth of elements, the text of an item and the length of the file are bounded.
type WXR struct {
	open   func() (io.ReadCloser, error)
	limits Limits
}

// NewWXR returns a source that reads the file open returns, as many times as it is walked.
func NewWXR(open func() (io.ReadCloser, error), limits Limits) *WXR {
	return &WXR{open: open, limits: limits}
}

// NewWXRBytes reads an export held in memory.
func NewWXRBytes(b []byte, limits Limits) *WXR {
	return NewWXR(func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(b)), nil }, limits)
}

const (
	maxDepth    = 24
	maxSmallTxt = 64 << 10
)

// node is an element read whole, within a budget.
type node struct {
	name     string
	space    string
	attrs    map[string]string
	text     string
	children []*node
}

func (n *node) child(name string) *node {
	for _, c := range n.children {
		if c.name == name {
			return c
		}
	}
	return nil
}

// childText is the text of the first child of the name, "" without one. The prefix of the name in the
// file ("wp:post_id") is not used: exports of every version of the format agree on the local name.
func (n *node) childText(name string) string {
	if c := n.child(name); c != nil {
		return strings.TrimSpace(c.text)
	}
	return ""
}

// reader holds the state of one walk.
type reader struct {
	dec    *xml.Decoder
	budget int
}

func (r *reader) spend(n int) error {
	if r.budget -= n; r.budget < 0 {
		return fmt.Errorf("%w: an element holds more than the limit allows", ErrInvalid)
	}
	return nil
}

// element reads the element that just started, children included.
func (r *reader) element(start xml.StartElement, depth int) (*node, error) {
	if depth > maxDepth {
		return nil, fmt.Errorf("%w: elements nested too deeply", ErrInvalid)
	}
	n := &node{name: start.Name.Local, space: start.Name.Space, attrs: map[string]string{}}
	for _, a := range start.Attr {
		n.attrs[a.Name.Local] = a.Value
		if err := r.spend(len(a.Value)); err != nil {
			return nil, err
		}
	}
	var text strings.Builder
	for {
		tok, err := r.dec.Token()
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
		}
		if _, end := tok.(xml.EndElement); end {
			n.text = text.String()
			return n, nil
		}
		if err := r.inside(n, &text, tok, depth); err != nil {
			return nil, err
		}
	}
}

// inside handles what an open element holds: a child, text, or what is refused.
func (r *reader) inside(n *node, text *strings.Builder, tok xml.Token, depth int) error {
	switch t := tok.(type) {
	case xml.StartElement:
		child, err := r.element(t, depth+1)
		if err != nil {
			return err
		}
		n.children = append(n.children, child)
	case xml.CharData:
		if err := r.spend(len(t)); err != nil {
			return err
		}
		text.Write(t)
	case xml.Directive:
		return fmt.Errorf("%w: a document type declaration", ErrInvalid)
	}
	return nil
}

// Site implements Source. It is read from the file's own address.
func (w *WXR) Site() string {
	var site string
	_ = w.walk(context.Background(), func(n *node) error {
		if n.name == "base_site_url" || n.name == "link" && site == "" {
			site = hostOf(n.text)
		}
		if site != "" && n.name == "base_site_url" {
			return errStop
		}
		return nil
	}, true)
	return site
}

var errStop = errors.New("stop")

// hostOf is the host of an address, lower case, without a port: the identity of a site.
func hostOf(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Hostname())
}

// Walk implements Source.
func (w *WXR) Walk(ctx context.Context, v Visitor) error {
	items := 0
	return w.walk(ctx, func(n *node) error {
		if n.name == "item" {
			if items++; items > w.limits.MaxItems {
				return fmt.Errorf("%w: more than %d items; export a part of the site", ErrInvalid, w.limits.MaxItems)
			}
		}
		return visitNode(v, n)
	}, false)
}

// visitNode hands a child of the channel to the visitor that wants it.
func visitNode(v Visitor, n *node) error {
	switch n.name {
	case "author":
		if v.Author != nil && n.space != "" {
			return v.Author(Author{ID: n.childText("author_id"), Login: n.childText("author_login"), Name: n.childText("author_display_name"), Email: n.childText("author_email")})
		}
	case "category", "tag", "term":
		if v.Term != nil && n.space != "" {
			return v.Term(termOf(n))
		}
	case "item":
		if v.Item != nil {
			return v.Item(itemOf(n))
		}
	}
	return nil
}

// walk hands every direct child of the channel to visit, whole. With headOnly it stops at the first item.
func (w *WXR) walk(ctx context.Context, visit func(*node) error, headOnly bool) error {
	f, err := w.open()
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	dec := xml.NewDecoder(io.LimitReader(f, w.limits.MaxFile+1))
	dec.Strict = true
	s := &stream{w: w, dec: dec, r: &reader{dec: dec}, visit: visit, headOnly: headOnly}
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		tok, err := s.next()
		if err != nil || tok == nil {
			return err
		}
		if done, err := s.token(tok); done || err != nil {
			return err
		}
	}
}

// next reads a token; it is nil at the end of a document that was an export.
func (s *stream) next() (xml.Token, error) {
	tok, err := s.dec.Token()
	if errors.Is(err, io.EOF) {
		if !s.seenRSS {
			return nil, fmt.Errorf("%w: this is not a WordPress export (no <rss> element)", ErrInvalid)
		}
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	if s.dec.InputOffset() > s.w.limits.MaxFile {
		return nil, fmt.Errorf("%w: the file is larger than %d bytes", ErrInvalid, s.w.limits.MaxFile)
	}
	return tok, nil
}

// stream is the state of one pass over the export: how deep it is, and what it asked to be told.
type stream struct {
	w        *WXR
	dec      *xml.Decoder
	r        *reader
	visit    func(*node) error
	headOnly bool
	depth    int
	seenRSS  bool
}

// token handles one token of the document; done says the pass is over.
func (s *stream) token(tok xml.Token) (done bool, err error) {
	switch t := tok.(type) {
	case xml.Directive:
		return false, fmt.Errorf("%w: a document type declaration", ErrInvalid)
	case xml.StartElement:
		s.depth++
		switch {
		case s.depth == 1 && t.Name.Local != "rss":
			return false, fmt.Errorf("%w: this is not a WordPress export (the root is <%s>)", ErrInvalid, t.Name.Local)
		case s.depth == 1:
			s.seenRSS = true
		case s.depth > 2:
			s.depth--
			return s.child(t)
		}
	case xml.EndElement:
		s.depth--
	}
	return false, nil
}

// child reads a child of the channel whole, within its budget, and gives it to visit.
func (s *stream) child(t xml.StartElement) (done bool, err error) {
	s.r.budget = s.w.limits.MaxItemBytes
	if t.Name.Local != "item" {
		s.r.budget = maxSmallTxt
	}
	n, err := s.r.element(t, 3)
	if err != nil {
		return false, err
	}
	if err := s.visit(n); err != nil {
		if errors.Is(err, errStop) {
			return true, nil
		}
		return false, err
	}
	return s.headOnly && n.name == "item", nil
}

func termOf(n *node) Term {
	switch n.name {
	case "category":
		return Term{ID: n.childText("term_id"), Taxonomy: "category", Slug: n.childText("category_nicename"), Name: n.childText("cat_name"), Parent: n.childText("category_parent"), Description: n.childText("category_description")}
	case "tag":
		return Term{ID: n.childText("term_id"), Taxonomy: "post_tag", Slug: n.childText("tag_slug"), Name: n.childText("tag_name"), Description: n.childText("tag_description")}
	}
	return Term{ID: n.childText("term_id"), Taxonomy: n.childText("term_taxonomy"), Slug: n.childText("term_slug"), Name: n.childText("term_name"), Parent: n.childText("term_parent"), Description: n.childText("term_description")}
}

// encoded is the text of the first <content:encoded> or <excerpt:encoded>, by its namespace.
func encoded(n *node, kind string) string {
	for _, c := range n.children {
		if c.name == "encoded" && strings.Contains(c.space, kind) {
			return c.text
		}
	}
	return ""
}

func itemOf(n *node) Item {
	it := Item{
		ID: n.childText("post_id"), Type: n.childText("post_type"), Status: n.childText("status"),
		Title: strings.TrimSpace(n.childText("title")), Slug: n.childText("post_name"), Link: n.childText("link"),
		Content: encoded(n, "content"), Excerpt: encoded(n, "excerpt"), Parent: zeroIsNone(n.childText("post_parent")),
		Author: n.childText("creator"), Protected: n.childText("post_password") != "", URL: n.childText("attachment_url"),
	}
	it.Date = firstTime(n.childText("post_date_gmt"), n.childText("post_date"), n.childText("pubDate"))
	it.Modified = firstTime(n.childText("post_modified_gmt"), n.childText("post_modified"))
	for _, c := range n.children {
		if c.name == "category" && c.attrs["domain"] != "" && c.attrs["nicename"] != "" {
			it.Terms = append(it.Terms, TermRef{Taxonomy: c.attrs["domain"], Slug: c.attrs["nicename"], Name: strings.TrimSpace(c.text)})
		}
	}
	meta := map[string]string{}
	for _, c := range n.children {
		if c.name == "postmeta" {
			if key := c.childText("meta_key"); key != "" {
				meta[key] = c.child("meta_value").text
			}
		}
	}
	it.Featured, it.Alt = meta["_thumbnail_id"], meta["_wp_attachment_image_alt"]
	it.SEOTitle, it.SEODescription = seoMeta(meta["_yoast_wpseo_title"]), seoMeta(meta["_yoast_wpseo_metadesc"])
	it.Fields = acfFields(meta)
	return it
}

// seoMeta drops a template of the SEO plugin ("%%title%% %%sep%%"): it is not what readers see.
func seoMeta(s string) string {
	if strings.Contains(s, "%%") {
		return ""
	}
	return strings.TrimSpace(s)
}

func zeroIsNone(id string) string {
	if id == "0" {
		return ""
	}
	return id
}

// acfFields finds the ACF fields among the custom fields: ACF stores each value under its name and a
// reference to its definition under the same name with an underscore ("_name" = "field_5f3a...").
func acfFields(meta map[string]string) map[string]any {
	var out map[string]any
	for key, ref := range meta {
		if !strings.HasPrefix(key, "_") || !strings.HasPrefix(ref, "field_") {
			continue
		}
		name := key[1:]
		if value, ok := meta[name]; ok && name != "" {
			if out == nil {
				out = map[string]any{}
			}
			out[name] = value
		}
	}
	return out
}

func firstTime(values ...string) time.Time {
	for _, v := range values {
		v = strings.TrimSpace(v)
		for _, layout := range []string{"2006-01-02 15:04:05", time.RFC1123Z, time.RFC1123} {
			if t, err := time.Parse(layout, v); err == nil && t.Year() > 1 {
				return t
			}
		}
	}
	return time.Time{}
}
