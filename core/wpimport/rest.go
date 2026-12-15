package wpimport

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/rubrel/rubrel/core/outbound"
)

// Fetcher sends a request to an address somebody else chose. It is core/outbound's client, which
// refuses internal addresses, bounds the wait and the size of the answer; nothing here opens a connection.
type Fetcher interface {
	Do(ctx context.Context, r outbound.Request) (outbound.Response, error)
}

// REST reads a site's public REST API (/wp-json/wp/v2): what a visitor may read, with no credential. A
// draft or a private item is not there to read; export the site for those.
type REST struct {
	base   *url.URL
	fetch  Fetcher
	limits Limits
	// plain is set when the site has no pretty permalinks and answers at ?rest_route= only.
	plain bool
}

// NewREST returns a source reading the site at address, such as https://example.org.
func NewREST(address string, f Fetcher, limits Limits) (*REST, error) {
	u, err := url.Parse(strings.TrimSpace(address))
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, fmt.Errorf("%w: %q is not the address of a site", ErrInvalid, address)
	}
	// The site's root, whatever page of it was copied.
	if i := strings.Index(u.Path, "/wp-json"); i >= 0 {
		u.Path = u.Path[:i]
	}
	u.Path, u.RawQuery, u.Fragment, u.User = strings.TrimSuffix(u.Path, "/"), "", "", nil
	return &REST{base: u, fetch: f, limits: limits}, nil
}

// Site implements Source.
func (r *REST) Site() string { return strings.ToLower(r.base.Hostname()) }

func (r *REST) address(route string, query url.Values) string {
	u := *r.base
	if r.plain {
		query.Set("rest_route", "/wp/v2"+route)
	} else {
		u.Path += "/wp-json/wp/v2" + route
	}
	u.RawQuery = query.Encode()
	return u.String()
}

// get reads one answer. It returns the headers too: the number of pages is one of them.
func (r *REST) get(ctx context.Context, route string, query url.Values) ([]byte, http.Header, int, error) {
	res, err := r.fetch.Do(ctx, outbound.Request{URL: r.address(route, query), Header: http.Header{"Accept": {"application/json"}}})
	switch {
	case err != nil:
		return nil, nil, 0, fmt.Errorf("%w: %s could not be read: %w", ErrInvalid, route, err)
	case res.Truncated || int64(len(res.Body)) > r.limits.MaxPage:
		return nil, nil, 0, fmt.Errorf("%w: an answer of %s is larger than %d bytes", ErrInvalid, route, r.limits.MaxPage)
	}
	return res.Body, res.Header, res.Status, nil
}

// pages reads every page of a listing, handing each element to each.
func (r *REST) pages(ctx context.Context, route string, each func(json.RawMessage) error) error {
	for page := 1; page <= r.limits.MaxPages; page++ {
		list, last, err := r.page(ctx, route, page)
		if err != nil {
			return err
		}
		for _, raw := range list {
			if err := each(raw); err != nil {
				return err
			}
		}
		if last {
			return nil
		}
	}
	return fmt.Errorf("%w: %s has more than %d pages", ErrInvalid, route, r.limits.MaxPages)
}

// page reads one page of a listing; last says there is no page after it.
func (r *REST) page(ctx context.Context, route string, page int) (list []json.RawMessage, last bool, err error) {
	query := url.Values{"per_page": {"100"}, "page": {strconv.Itoa(page)}, "context": {"view"}}
	body, header, status, err := r.get(ctx, route, query)
	if err != nil {
		return nil, false, err
	}
	if status == http.StatusBadRequest && page > 1 {
		return nil, true, nil // asked for a page past the last
	}
	if status != http.StatusOK {
		return nil, false, fmt.Errorf("%w: %s answered %d", ErrInvalid, route, status)
	}
	if err := json.Unmarshal(body, &list); err != nil {
		return nil, false, fmt.Errorf("%w: %s did not answer with a list", ErrInvalid, route)
	}
	// Without the number of pages, a page that is not full is the last.
	total, _ := strconv.Atoi(header.Get("X-WP-TotalPages"))
	return list, len(list) == 0 || total > 0 && page >= total || total == 0 && len(list) < 100, nil
}

// notContent are the post types that are not content: menus, templates, reusable parts, fonts. The REST
// reader does not list them; an export holds them, and the import counts them as left out.
var notContent = []string{"nav_menu_item", "wp_block", "wp_template", "wp_template_part", "wp_navigation",
	"wp_global_styles", "wp_font_family", "wp_font_face", "revision", "customize_changeset", "oembed_cache", "user_request"}

type restType struct {
	Slug     string `json:"slug"`
	RestBase string `json:"rest_base"`
}

type restTaxonomy struct {
	RestBase string `json:"rest_base"`
	Slug     string `json:"slug"`
}

// Walk implements Source. Authors come first, then terms, then the media, then the items of each type.
func (r *REST) Walk(ctx context.Context, v Visitor) error {
	if _, _, status, err := r.get(ctx, "/types", url.Values{}); err != nil {
		return err
	} else if status == http.StatusNotFound {
		r.plain = true
	}
	authors, err := r.authors(ctx, v)
	if err != nil {
		return err
	}
	slugs, bases, err := r.taxonomies(ctx, v)
	if err != nil {
		return err
	}
	if err := r.media(ctx, v); err != nil {
		return err
	}
	return r.items(ctx, v, authors, slugs, bases)
}

// taxonomies hands the terms of every taxonomy to the visitor. It answers the slug of each term by taxonomy
// (by REST base) and the taxonomy of each REST base.
func (r *REST) taxonomies(ctx context.Context, v Visitor) (slugs map[string]map[int]string, bases map[string]string, err error) {
	taxonomies, err := r.object(ctx, "/taxonomies")
	if err != nil {
		return nil, nil, err
	}
	slugs = map[string]map[int]string{}
	bases = map[string]string{}
	for _, name := range sortedKeys(taxonomies) {
		var t restTaxonomy
		if json.Unmarshal(taxonomies[name], &t) != nil || t.RestBase == "" {
			continue
		}
		bases[t.RestBase] = cmp.Or(t.Slug, name)
		if slugs[t.RestBase], err = r.terms(ctx, v, t); err != nil {
			return nil, nil, err
		}
	}
	return slugs, bases, nil
}

// items hands the entries of every post type that is content to the visitor.
func (r *REST) items(ctx context.Context, v Visitor, authors map[int]string, slugs map[string]map[int]string, bases map[string]string) error {
	types, err := r.object(ctx, "/types")
	if err != nil {
		return err
	}
	for _, name := range sortedKeys(types) {
		var t restType
		if json.Unmarshal(types[name], &t) != nil || t.RestBase == "" || t.RestBase == "media" || slices.Contains(notContent, cmp.Or(t.Slug, name)) {
			continue
		}
		err := r.pages(ctx, "/"+t.RestBase, func(raw json.RawMessage) error {
			if v.Item == nil {
				return nil
			}
			it, err := itemOfREST(raw, cmp.Or(t.Slug, name), authors, slugs, bases)
			if err != nil {
				return err
			}
			return v.Item(it)
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func sortedKeys(m map[string]json.RawMessage) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// object reads an answer that is an object of objects, such as the list of types.
func (r *REST) object(ctx context.Context, route string) (map[string]json.RawMessage, error) {
	body, _, status, err := r.get(ctx, route, url.Values{})
	if err != nil {
		return nil, err
	}
	var out map[string]json.RawMessage
	if status != http.StatusOK || json.Unmarshal(body, &out) != nil {
		return nil, fmt.Errorf("%w: %s did not answer: is this a WordPress site with its REST API on?", ErrInvalid, route)
	}
	return out, nil
}

// authors reads the public users. Many sites keep them private: then items name no author.
func (r *REST) authors(ctx context.Context, v Visitor) (map[int]string, error) {
	names := map[int]string{}
	err := r.pages(ctx, "/users", func(raw json.RawMessage) error {
		var u struct {
			ID   int    `json:"id"`
			Name string `json:"name"`
			Slug string `json:"slug"`
		}
		if json.Unmarshal(raw, &u) != nil {
			return nil
		}
		names[u.ID] = u.Name
		if v.Author != nil {
			return v.Author(Author{ID: strconv.Itoa(u.ID), Login: u.Slug, Name: u.Name})
		}
		return nil
	})
	// A site that keeps its users private answers 401 or 403: items then name no author.
	if err != nil && (strings.Contains(err.Error(), "answered 401") || strings.Contains(err.Error(), "answered 403")) {
		return names, nil
	}
	return names, err
}

func (r *REST) terms(ctx context.Context, v Visitor, t restTaxonomy) (map[int]string, error) {
	type termJSON struct {
		ID          int    `json:"id"`
		Name        string `json:"name"`
		Slug        string `json:"slug"`
		Parent      int    `json:"parent"`
		Description string `json:"description"`
	}
	var all []termJSON
	slugs := map[int]string{}
	err := r.pages(ctx, "/"+t.RestBase, func(raw json.RawMessage) error {
		var term termJSON
		if json.Unmarshal(raw, &term) == nil {
			all = append(all, term)
			slugs[term.ID] = term.Slug
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for _, term := range all {
		if v.Term == nil {
			break
		}
		if err := v.Term(Term{ID: strconv.Itoa(term.ID), Taxonomy: cmp.Or(t.Slug, t.RestBase), Slug: term.Slug, Name: term.Name, Description: term.Description, Parent: slugs[term.Parent]}); err != nil {
			return nil, err
		}
	}
	return slugs, nil
}

func (r *REST) media(ctx context.Context, v Visitor) error {
	return r.pages(ctx, "/media", func(raw json.RawMessage) error {
		var m struct {
			ID    int    `json:"id"`
			Slug  string `json:"slug"`
			URL   string `json:"source_url"`
			Alt   string `json:"alt_text"`
			MIME  string `json:"mime_type"`
			Title struct {
				Rendered string `json:"rendered"`
			} `json:"title"`
		}
		if json.Unmarshal(raw, &m) != nil || v.Item == nil {
			return nil
		}
		return v.Item(Item{ID: strconv.Itoa(m.ID), Type: "attachment", Status: "inherit", Title: m.Title.Rendered, Slug: m.Slug, URL: m.URL, Alt: m.Alt, MIME: m.MIME})
	})
}

type restRendered struct {
	Rendered  string `json:"rendered"`
	Protected bool   `json:"protected"`
}

func itemOfREST(raw json.RawMessage, kind string, authors map[int]string, slugs map[string]map[int]string, bases map[string]string) (Item, error) {
	var j struct {
		ID            int             `json:"id"`
		DateGMT       string          `json:"date_gmt"`
		Date          string          `json:"date"`
		ModifiedGMT   string          `json:"modified_gmt"`
		Slug          string          `json:"slug"`
		Status        string          `json:"status"`
		Link          string          `json:"link"`
		Parent        int             `json:"parent"`
		Author        int             `json:"author"`
		FeaturedMedia int             `json:"featured_media"`
		Title         restRendered    `json:"title"`
		Content       restRendered    `json:"content"`
		Excerpt       restRendered    `json:"excerpt"`
		ACF           json.RawMessage `json:"acf"`
		Yoast         struct {
			Title       string `json:"title"`
			Description string `json:"description"`
		} `json:"yoast_head_json"`
	}
	if err := json.Unmarshal(raw, &j); err != nil {
		return Item{}, fmt.Errorf("%w: an item is not what the REST API answers", ErrInvalid)
	}
	it := Item{ID: strconv.Itoa(j.ID), Type: kind, Status: j.Status, Title: strings.TrimSpace(j.Title.Rendered), Slug: j.Slug,
		Content: j.Content.Rendered, Excerpt: j.Excerpt.Rendered, Link: j.Link, Author: authors[j.Author],
		Protected: j.Content.Protected, SEOTitle: j.Yoast.Title, SEODescription: j.Yoast.Description}
	it.Date, it.Modified = firstTime(isoTime(j.DateGMT), isoTime(j.Date)), firstTime(isoTime(j.ModifiedGMT))
	if j.Parent != 0 {
		it.Parent = strconv.Itoa(j.Parent)
	}
	if j.FeaturedMedia != 0 {
		it.Featured = strconv.Itoa(j.FeaturedMedia)
	}
	if trimmed := bytes.TrimSpace(j.ACF); len(trimmed) > 0 && trimmed[0] == '{' {
		_ = json.Unmarshal(trimmed, &it.Fields) // a value that is not an object is no field
	}
	// Each taxonomy lists its terms by ID under its REST base: "categories", "tags".
	var terms map[string]json.RawMessage
	_ = json.Unmarshal(raw, &terms) // the item decoded above, so this does too
	for base, taxonomy := range bases {
		var ids []int
		if json.Unmarshal(terms[base], &ids) != nil {
			continue
		}
		for _, id := range ids {
			if slug := slugs[base][id]; slug != "" {
				it.Terms = append(it.Terms, TermRef{Taxonomy: taxonomy, Slug: slug})
			}
		}
	}
	slices.SortFunc(it.Terms, func(a, b TermRef) int { return strings.Compare(a.Taxonomy+"/"+a.Slug, b.Taxonomy+"/"+b.Slug) })
	return it, nil
}

// isoTime turns 2024-01-31T10:00:00 into the layout the WXR reader knows.
func isoTime(s string) string {
	if t, err := time.Parse("2006-01-02T15:04:05", s); err == nil {
		return t.Format("2006-01-02 15:04:05")
	}
	return ""
}
