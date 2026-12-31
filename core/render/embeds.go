package render

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
)

// EmbedSource says what a page shows of a video hosted elsewhere (ADR 0102). It is asked once per page.
type EmbedSource interface {
	// Embeds returns what reads an address, with the providers turned on now; false when the address is
	// none a page can show.
	Embeds(ctx context.Context) (func(address string) (Embed, bool), error)
}

// Embed is a video of another site, ready to print: every value is computed, so engines only write it.
// Only the view builder writes it, under the node's "embed" key.
type Embed struct {
	// Page is the address of the video's page, the link every visitor gets.
	Page string `json:"page"`
	// Player is the address a frame loads after a click; "" when the provider is turned off.
	Player string `json:"player,omitempty"`
	// Title names the video, and Label the link: the title, then who hosts it.
	Title string `json:"title"`
	Label string `json:"label"`
	// Image is the address of a still image of the library.
	Image string `json:"image,omitempty"`
	// Provider is who hosts the video, and Origin the player's; the view does not hold them.
	Provider string `json:"-"`
	Origin   string `json:"-"`
}

const (
	// TagEmbeds is on every page with an embed: a change of the providers purges them.
	TagEmbeds = "embeds"
	// frameTag starts the tags that hold the origins of a page's players. They travel with a cached page,
	// so the policy it is served with does too.
	frameTag = "frame:"
)

// ResolveEmbeds gives the embed blocks of an entry's documents what they show, after Resolve has
// stripped anything stored under "embed". It also returns the IDs of the files and the cache tags of the
// page. Without a source embeds show nothing.
func ResolveEmbeds(ctx context.Context, source EmbedSource, media MediaSource, fields json.RawMessage) (json.RawMessage, []string, []string, error) {
	if source == nil || !bytes.Contains(fields, []byte(`"embed"`)) {
		return fields, nil, nil, nil
	}
	read, err := source.Embeds(ctx)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("read the settings of embeds: %w", err)
	}
	r := &embedResolver{read: read, files: mediaResolver{ctx: ctx, source: media}}
	out, err := mapFields(fields, func(raw json.RawMessage) (json.RawMessage, error) {
		return mapDocument(raw, func(content any, depth int) { eachNode(content, depth, r.node) })
	})
	if err != nil {
		return nil, nil, nil, err
	}
	return out, r.files.ids, r.tags.List(), r.files.err
}

type embedResolver struct {
	read  func(address string) (Embed, bool)
	files mediaResolver
	tags  Tags
}

func (r *embedResolver) node(n map[string]any) {
	if n["type"] != "embed" {
		return
	}
	r.tags.Add(TagEmbeds)
	attrs, _ := n["attrs"].(map[string]any)
	address, _ := attrs["url"].(string)
	e, ok := r.read(address)
	if !ok {
		return
	}
	title, _ := attrs["title"].(string)
	if e.Title = strings.TrimSpace(title); e.Title == "" {
		e.Title, e.Label = e.Provider, e.Provider
	} else {
		e.Label = e.Title + " (" + e.Provider + ")"
	}
	if e.Player != "" {
		r.tags.Add(frameTag + e.Origin)
		if image, ok := r.files.file(attrs["poster"], "image", ""); ok {
			e.Image = image.Src
		}
	}
	n["embed"] = e
}

// eachNode calls visit on every node of a document, a parent before its children.
func eachNode(content any, depth int, visit func(map[string]any)) {
	nodes, _ := content.([]any)
	if depth > maxStyleDepth {
		return
	}
	for _, n := range nodes {
		if node, ok := n.(map[string]any); ok {
			visit(node)
			eachNode(node["content"], depth+1, visit)
		}
	}
}

// framesOf are the origins of a page's players, from its tags.
func framesOf(tags []string) []string {
	var out []string
	for _, tag := range tags {
		if origin, ok := strings.CutPrefix(tag, frameTag); ok {
			out = append(out, origin)
		}
	}
	return out
}

// playerScript puts a player in the place of its button once a visitor asks for it, and nothing before.
// The frame cannot navigate the page, open a window, submit a form or start a download; the referrer is
// the site's origin alone. Without scripts the button is not shown, and the link beside it remains.
//
//go:embed player.js
var playerScript string
