package embeds

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/outbound"
	"github.com/rubrel/rubrel/core/render"
)

var (
	// ErrUnknownProvider reports settings that name a provider Rubrel does not know.
	ErrUnknownProvider = errors.New("unknown provider")
	// ErrUnknownAddress reports an address that is no provider's video.
	ErrUnknownAddress = errors.New("no provider has this address")
)

// Store keeps the settings, one JSON value.
type Store interface {
	Settings(ctx context.Context) (json.RawMessage, error)
	SaveSettings(ctx context.Context, settings json.RawMessage, ev audit.Event) error
}

// Fetcher reads a provider's oEmbed document; *outbound.Client does, and is the only one that should.
type Fetcher interface {
	Do(ctx context.Context, r outbound.Request) (outbound.Response, error)
}

// settings is the stored value.
type settings struct {
	Providers []string `json:"providers"`
}

// Service reads and writes the settings, and says what an embed shows. It does not check permissions:
// its callers do (core/api).
type Service struct {
	Store Store
	// Fetch reads oEmbed documents; without it a video has no title of its own.
	Fetch Fetcher
	// OnChange is called after a change of settings has committed, to purge the pages with embeds.
	OnChange func()
	// Now is the clock, for tests.
	Now func() time.Time

	mu     sync.Mutex
	titles map[string]cachedTitle
}

// Enabled returns the names of the providers turned on, in the order of Providers. None is by default.
func (s *Service) Enabled(ctx context.Context) ([]string, error) {
	raw, err := s.Store.Settings(ctx)
	if err != nil || len(raw) == 0 {
		return nil, err
	}
	var stored settings
	if err := json.Unmarshal(raw, &stored); err != nil {
		return nil, fmt.Errorf("read the stored settings of embeds: %w", err)
	}
	return known(stored.Providers), nil
}

// known keeps the providers Rubrel has, once each, in its order: one that a later version drops is off.
func known(names []string) []string {
	var out []string
	for _, p := range Providers {
		if slices.Contains(names, p.Name) {
			out = append(out, p.Name)
		}
	}
	return out
}

// Enable replaces the providers turned on.
func (s *Service) Enable(ctx context.Context, names []string) error {
	kept := known(names)
	for _, name := range names {
		if !slices.Contains(kept, name) {
			return fmt.Errorf("%w: %q", ErrUnknownProvider, name)
		}
	}
	stored, _ := json.Marshal(settings{Providers: append([]string{}, kept...)}) // strings always encode
	event := audit.New(ctx, content.ActorOf(ctx), "embeds.settings", "settings/embeds")
	event.Detail = stored
	if err := s.Store.SaveSettings(ctx, stored, event); err != nil {
		return err
	}
	if s.OnChange != nil {
		s.OnChange()
	}
	return nil
}

// Embeds implements render.EmbedSource: what the embeds of a page show, with the settings as they are now.
func (s *Service) Embeds(ctx context.Context) (func(address string) (render.Embed, bool), error) {
	enabled, err := s.Enabled(ctx)
	if err != nil {
		return nil, err
	}
	return func(address string) (render.Embed, bool) {
		video, ok := Find(address)
		if !ok {
			// A page of another site stays a link: an address no provider has is never framed.
			u, ok := parse(address)
			if !ok {
				return render.Embed{}, false
			}
			return render.Embed{Page: u.String(), Provider: u.Hostname()}, true
		}
		out := render.Embed{Page: video.Page, Provider: video.Provider.Title}
		if slices.Contains(enabled, video.Provider.Name) {
			out.Player, out.Origin = video.Player, video.Provider.Origin
		}
		return out, true
	}, nil
}

// Description is what an editor is told of an address.
type Description struct {
	Video
	// Enabled is whether visitors get a player, or a link.
	Enabled bool
	// Title is the video's, as its provider gives it; "" when it does not.
	Title string
}

// Describe reads an address for an editor. Only a provider that is turned on is asked anything.
func (s *Service) Describe(ctx context.Context, address string) (Description, error) {
	video, ok := Find(address)
	if !ok {
		return Description{}, ErrUnknownAddress
	}
	enabled, err := s.Enabled(ctx)
	if err != nil {
		return Description{}, err
	}
	out := Description{Video: video, Enabled: slices.Contains(enabled, video.Provider.Name)}
	if out.Enabled {
		out.Title = s.title(ctx, video)
	}
	return out, nil
}

// How long a title is kept, how long a provider that gave none is left alone, and how many are kept.
const (
	titleTTL   = 24 * time.Hour
	failureTTL = time.Minute
	maxTitles  = 512
	// maxTitle is the longest title kept, the length of the block's prop.
	maxTitle = 200
)

type cachedTitle struct {
	title string
	until time.Time
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// title is the video's title. A provider that fails gives none: it is a help, never an error.
func (s *Service) title(ctx context.Context, v Video) string {
	if s.Fetch == nil {
		return ""
	}
	s.mu.Lock()
	kept, ok := s.titles[v.Page]
	s.mu.Unlock()
	if ok && s.now().Before(kept.until) {
		return kept.title
	}
	title := s.fetchTitle(ctx, v)
	if ctx.Err() != nil {
		return title // the editor left: this says nothing of the provider
	}
	ttl := titleTTL
	if title == "" {
		ttl = failureTTL
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.titles == nil || len(s.titles) >= maxTitles {
		s.titles = map[string]cachedTitle{}
	}
	s.titles[v.Page] = cachedTitle{title, s.now().Add(ttl)}
	return title
}

func (s *Service) fetchTitle(ctx context.Context, v Video) string {
	query := url.Values{"format": {"json"}, "url": {v.Page}}
	res, err := s.Fetch.Do(ctx, outbound.Request{URL: v.Provider.oembed + "?" + query.Encode()})
	if err != nil || res.Status != 200 || res.Truncated {
		return ""
	}
	// Only the title is read: the HTML that comes with it is a stranger's.
	var doc struct {
		Title string `json:"title"`
	}
	if json.Unmarshal(res.Body, &doc) != nil {
		return ""
	}
	return cleanTitle(doc.Title)
}

// cleanTitle keeps one line of text of a bounded length.
func cleanTitle(raw string) string {
	text := strings.Join(strings.FieldsFunc(raw, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }), " ")
	if runes := []rune(text); len(runes) > maxTitle {
		text = strings.TrimSpace(string(runes[:maxTitle-1])) + "…"
	}
	return text
}
