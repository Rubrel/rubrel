// Package embeds shows a video hosted by another site without giving that site the page (F-EDIT-01,
// ADR 0102). It holds the providers Rubrel knows, which of them an administrator turned on, and what
// their oEmbed document says of a video.
package embeds

import (
	"net/url"
	"regexp"
	"strings"
)

// Provider is a site whose player can be framed. The list is code: what may be framed is reviewed, and
// nothing an editor or an administrator types reaches a frame.
type Provider struct {
	// Name is what the settings store, Title what people read.
	Name, Title string
	// Origin is the player's, and what the content security policy allows.
	Origin string
	// hosts are the sites its addresses are on, without "www.".
	hosts []string
	// address finds the video in the path of an address, followed by its query ("/watch?v=x").
	address *regexp.Regexp
	// page and player are the addresses of the video, built from its identifier.
	page, player func(id, key string) string
	oembed       string
}

// Video is a video of a provider, read from an address.
type Video struct {
	Provider *Provider
	// Page is where the provider shows it, and Player what a frame loads once a visitor asked for it.
	Page, Player string
}

// Providers are the ones Rubrel knows, in the order the settings show them.
var Providers = []*Provider{
	{
		Name: "youtube", Title: "YouTube", Origin: "https://www.youtube-nocookie.com",
		hosts:   []string{"youtube.com", "m.youtube.com", "music.youtube.com", "youtube-nocookie.com", "youtu.be"},
		address: regexp.MustCompile(`^/(?:watch\?(?:[^#]*&)?v=|embed/|shorts/|live/|v/)?(?P<id>[A-Za-z0-9_-]{11})(?:[/?&]|$)`),
		page:    func(id, _ string) string { return "https://www.youtube.com/watch?v=" + id },
		player:  func(id, _ string) string { return "https://www.youtube-nocookie.com/embed/" + id + "?autoplay=1&rel=0" },
		oembed:  "https://www.youtube.com/oembed",
	},
	{
		Name: "vimeo", Title: "Vimeo", Origin: "https://player.vimeo.com",
		hosts: []string{"vimeo.com", "player.vimeo.com"},
		// An unlisted video has a key after its number.
		address: regexp.MustCompile(`^/(?:video/|channels/[\w-]+/|groups/[\w-]+/videos/)?(?P<id>[0-9]{1,12})(?:(?:/|\?h=)(?P<key>[0-9a-f]{6,20}))?(?:[/?&]|$)`),
		page: func(id, key string) string {
			if key != "" {
				key = "/" + key
			}
			return "https://vimeo.com/" + id + key
		},
		player: func(id, key string) string {
			if key != "" {
				key = "&h=" + key
			}
			return "https://player.vimeo.com/video/" + id + "?dnt=1&autoplay=1" + key
		},
		oembed: "https://vimeo.com/api/oembed.json",
	},
}

// parse reads an address a person typed: an http or https one, with a host and nothing hidden in it.
func parse(address string) (*url.URL, bool) {
	u, err := url.Parse(strings.TrimSpace(address))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil || u.Port() != "" {
		return nil, false
	}
	return u, true
}

// Find reads the video an address names; false when no provider has it.
func Find(address string) (Video, bool) {
	u, ok := parse(address)
	if !ok {
		return Video{}, false
	}
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	path := u.EscapedPath()
	if u.RawQuery != "" {
		path += "?" + u.RawQuery
	}
	for _, p := range Providers {
		for _, h := range p.hosts {
			if h != host {
				continue
			}
			if m := p.address.FindStringSubmatch(path); m != nil {
				id, key := m[1], ""
				if len(m) > 2 {
					key = m[2]
				}
				return Video{Provider: p, Page: p.page(id, key), Player: p.player(id, key)}, true
			}
		}
	}
	return Video{}, false
}
