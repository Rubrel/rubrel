package render

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// MediaSource reads the files pages show (ADR 0049).
type MediaSource interface {
	// Media returns what a page shows of the file in a format ("square", "wide", "portrait", or
	// anything else for the whole image); false when there is no such file.
	Media(ctx context.Context, id, ratio string) (Media, bool, error)
}

// Media is a file ready to print on an "image", "file", "video" or "audio" block: every value is computed, so engines
// only write it. Only the view builder writes it, under the node's "media" key.
type Media struct {
	Image bool `json:"image,omitempty"`
	// Type is the MIME type of a file that is not an image.
	Type string `json:"type,omitempty"`
	// Src is the image's default rendition, or the file's download address.
	Src     string        `json:"src"`
	Srcset  string        `json:"srcset,omitempty"`
	Sizes   string        `json:"sizes,omitempty"`
	Width   int           `json:"width,omitempty"`
	Height  int           `json:"height,omitempty"`
	Sources []MediaFormat `json:"sources,omitempty"`
	// Alt is the file's own alternative text, for a block without one.
	Alt      string `json:"alt,omitempty"`
	Filename string `json:"filename,omitempty"`
	// Detail says what a download is, such as "PDF, 1.2 MB".
	Detail string `json:"detail,omitempty"`
	// Poster and Captions are the addresses of a video's still image and WebVTT file; Lang is the page's
	// language, which is the captions'.
	Poster   string `json:"poster,omitempty"`
	Captions string `json:"captions,omitempty"`
	Lang     string `json:"lang,omitempty"`
}

// fits reports whether a block of this type shows the file: an image block an image, a player what it
// plays, a file block anything but an image.
func (m Media) fits(block string) bool {
	switch block {
	case "image":
		return m.Image
	case "captions":
		return m.Type == "text/vtt"
	case "file":
		return !m.Image
	}
	return strings.HasPrefix(m.Type, block+"/")
}

// MediaFormat is an image in another format, offered before the default one.
type MediaFormat struct {
	Type   string `json:"type"`
	Srcset string `json:"srcset"`
}

var assetID = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// ResolveMedia gives the image, file, video and audio blocks of an entry's documents what they show, after Resolve
// has stripped anything stored under "media". It also returns the IDs of the files the page refers to,
// found or not, for its cache tags. A failing source is an error: a page is never cached without its
// pictures because the database did not answer. locale is the page's language.
func ResolveMedia(ctx context.Context, source MediaSource, locale string, fields json.RawMessage) (json.RawMessage, []string, error) {
	if source == nil || len(bytes.TrimSpace(fields)) == 0 {
		return fields, nil, nil
	}
	r := &mediaResolver{ctx: ctx, source: source, locale: locale}
	out, err := mapFields(fields, func(raw json.RawMessage) (json.RawMessage, error) {
		return mapDocument(raw, r.children)
	})
	if err != nil {
		return nil, nil, err
	}
	return out, r.ids, r.err
}

type mediaResolver struct {
	ctx    context.Context
	source MediaSource
	locale string
	ids    []string
	err    error
}

func (r *mediaResolver) children(content any, depth int) {
	nodes, _ := content.([]any)
	if depth > maxStyleDepth {
		return
	}
	for _, n := range nodes {
		if node, ok := n.(map[string]any); ok {
			r.node(node)
			r.children(node["content"], depth+1)
		}
	}
}

func (r *mediaResolver) node(n map[string]any) {
	kind, _ := n["type"].(string)
	attrs, _ := n["attrs"].(map[string]any)
	switch kind {
	case "image", "file", "video", "audio":
	default:
		return
	}
	ratio, _ := attrs["ratio"].(string)
	m, ok := r.file(attrs["asset"], kind, ratio)
	if !ok {
		return
	}
	if kind == "video" {
		if poster, ok := r.file(attrs["poster"], "image", ""); ok {
			m.Poster = poster.Src
		}
		if captions, ok := r.file(attrs["captions"], "captions", ""); ok {
			m.Captions, m.Lang = captions.Src, r.locale
		}
	}
	n["media"] = m
}

// file reads the file a prop names, and records its ID. It is false without a file that fits.
func (r *mediaResolver) file(prop any, kind, ratio string) (Media, bool) {
	id, _ := prop.(string)
	if r.err != nil || !assetID.MatchString(id) {
		return Media{}, false
	}
	id = strings.ToLower(id)
	r.ids = append(r.ids, id)
	m, found, err := r.source.Media(r.ctx, id, ratio)
	if err != nil {
		r.err = fmt.Errorf("read the file %s: %w", id, err)
		return Media{}, false
	}
	return m, found && m.fits(kind)
}
