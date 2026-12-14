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

// Media is a file ready to print on an "image" or "file" block: every value is computed, so engines
// only write it. Only the view builder writes it, under the node's "media" key.
type Media struct {
	Image bool `json:"image,omitempty"`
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
}

// MediaFormat is an image in another format, offered before the default one.
type MediaFormat struct {
	Type   string `json:"type"`
	Srcset string `json:"srcset"`
}

var assetID = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// ResolveMedia gives the image and file blocks of an entry's documents what they show, after Resolve
// has stripped anything stored under "media". It also returns the IDs of the files the page refers to,
// found or not, for its cache tags. A failing source is an error: a page is never cached without its
// pictures because the database did not answer.
func ResolveMedia(ctx context.Context, source MediaSource, fields json.RawMessage) (json.RawMessage, []string, error) {
	if source == nil || len(bytes.TrimSpace(fields)) == 0 {
		return fields, nil, nil
	}
	r := &mediaResolver{ctx: ctx, source: source}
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
	if (kind != "image" && kind != "file") || r.err != nil {
		return
	}
	attrs, _ := n["attrs"].(map[string]any)
	id, _ := attrs["asset"].(string)
	if !assetID.MatchString(id) {
		return
	}
	id = strings.ToLower(id)
	r.ids = append(r.ids, id)
	ratio, _ := attrs["ratio"].(string)
	m, found, err := r.source.Media(r.ctx, id, ratio)
	switch {
	case err != nil:
		r.err = fmt.Errorf("read the file %s: %w", id, err)
	// An image block shows only an image, a file block only another file.
	case found && m.Image == (kind == "image"):
		n["media"] = m
	}
}
