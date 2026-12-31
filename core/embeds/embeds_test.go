package embeds

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/outbound"
	"github.com/rubrel/rubrel/core/render"
)

// Spec: F-EDIT-01, ADR-0102: videos hosted elsewhere.

func TestFind(t *testing.T) {
	const tube, tubePlayer = "https://www.youtube.com/watch?v=aB3_-6789xY", "https://www.youtube-nocookie.com/embed/aB3_-6789xY?autoplay=1&rel=0"
	for address, want := range map[string][2]string{
		"https://www.youtube.com/watch?v=aB3_-6789xY":            {tube, tubePlayer},
		" http://youtube.com/watch?list=x&v=aB3_-6789xY&t=3s ":   {tube, tubePlayer},
		"https://m.youtube.com/shorts/aB3_-6789xY?feature=share": {tube, tubePlayer},
		"https://youtu.be/aB3_-6789xY?si=q":                      {tube, tubePlayer},
		"https://www.youtube-nocookie.com/embed/aB3_-6789xY":     {tube, tubePlayer},
		"https://www.youtube.com/live/aB3_-6789xY":               {tube, tubePlayer},
		"https://vimeo.com/76979871":                             {"https://vimeo.com/76979871", "https://player.vimeo.com/video/76979871?dnt=1&autoplay=1"},
		"https://vimeo.com/76979871/8272103f6e":                  {"https://vimeo.com/76979871/8272103f6e", "https://player.vimeo.com/video/76979871?dnt=1&autoplay=1&h=8272103f6e"},
		"https://player.vimeo.com/video/76979871?h=8272103f6e":   {"https://vimeo.com/76979871/8272103f6e", "https://player.vimeo.com/video/76979871?dnt=1&autoplay=1&h=8272103f6e"},
		"https://vimeo.com/channels/staff-picks/76979871":        {"https://vimeo.com/76979871", "https://player.vimeo.com/video/76979871?dnt=1&autoplay=1"},
	} {
		v, ok := Find(address)
		if !ok || v.Page != want[0] || v.Player != want[1] {
			t.Errorf("%s: %v %+v", address, ok, v)
		}
	}
	for _, address := range []string{
		"", "youtube.com/watch?v=aB3_-6789xY", "javascript:alert(1)", "//youtu.be/aB3_-6789xY", "ftp://youtu.be/aB3_-6789xY",
		"https://youtu.be.evil.example/aB3_-6789xY", "https://evil.example/youtu.be/aB3_-6789xY", "https://youtu.be@evil.example/aB3_-6789xY",
		"https://user@youtu.be/aB3_-6789xY", "https://youtu.be:8443/aB3_-6789xY", "https://www.youtube.com/@channel",
		"https://www.youtube.com/watch?v=aB3_-6789xYtoolong", "https://www.youtube.com/watch?v=short", "https://youtu.be/aB3_-6789%22%3E",
		"https://vimeo.com/about", "https://www.dailymotion.com/video/x7tgad0", "https://%zz",
	} {
		if v, ok := Find(address); ok {
			t.Errorf("%q was read as %+v", address, v)
		}
	}
}

// Whatever is typed, a player is at its provider's own origin, over HTTPS.
func FuzzFind(f *testing.F) {
	f.Add("https://youtu.be/aB3_-6789xY?x=\"><script>")
	f.Add("https://vimeo.com/76979871/8272103f6e#x")
	f.Fuzz(func(t *testing.T, address string) {
		v, ok := Find(address)
		if !ok {
			return
		}
		u, err := url.Parse(v.Player)
		if err != nil || u.Scheme+"://"+u.Host != v.Provider.Origin || strings.ContainsAny(v.Player+v.Page, "\"'<> \t\r\n") {
			t.Errorf("%q: player %q, page %q", address, v.Player, v.Page)
		}
	})
}

type store struct {
	value json.RawMessage
	event audit.Event
	err   error
}

func (s *store) Settings(context.Context) (json.RawMessage, error) { return s.value, s.err }
func (s *store) SaveSettings(_ context.Context, v json.RawMessage, ev audit.Event) error {
	if s.err == nil {
		s.value, s.event = v, ev
	}
	return s.err
}

const tour = "https://youtu.be/aB3_-6789xY"

// show is what a page shows of an address now.
func show(t *testing.T, s *Service, address string) (render.Embed, bool) {
	t.Helper()
	read, err := s.Embeds(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return read(address)
}

func TestProvidersAreOffUntilTurnedOn(t *testing.T) {
	st, purges := &store{}, 0
	s := &Service{Store: st, OnChange: func() { purges++ }}
	if e, ok := show(t, s, tour); !ok || e != (render.Embed{Page: "https://www.youtube.com/watch?v=aB3_-6789xY", Provider: "YouTube"}) {
		t.Errorf("off: %v %+v", ok, e)
	}
	if err := s.Enable(t.Context(), []string{"vimeo", "youtube", "vimeo"}); err != nil {
		t.Fatal(err)
	}
	if string(st.value) != `{"providers":["youtube","vimeo"]}` || purges != 1 || st.event.Action != "embeds.settings" || string(st.event.Detail) != string(st.value) {
		t.Errorf("stored %s, %d purges, %+v", st.value, purges, st.event)
	}
	if e, _ := show(t, s, tour); e.Player == "" || e.Origin != "https://www.youtube-nocookie.com" {
		t.Errorf("on: %+v", e)
	}
	if err := s.Enable(t.Context(), []string{"evil"}); !errors.Is(err, ErrUnknownProvider) || purges != 1 {
		t.Errorf("unknown provider: %v", err)
	}
}

// Another site is a link; what is no web address is nothing.
func TestAnAddressNoProviderHas(t *testing.T) {
	s := &Service{Store: &store{}}
	if e, ok := show(t, s, "https://news.example/a"); !ok || e != (render.Embed{Page: "https://news.example/a", Provider: "news.example"}) {
		t.Errorf("another site: %v %+v", ok, e)
	}
	if e, ok := show(t, s, "javascript:alert(1)"); ok {
		t.Errorf("not a web address: %+v", e)
	}
	if _, err := s.Describe(t.Context(), "https://news.example/a"); !errors.Is(err, ErrUnknownAddress) {
		t.Errorf("described: %v", err)
	}
}

func TestStoredSettings(t *testing.T) {
	// A provider that a later version drops is off.
	st := &store{value: json.RawMessage(`{"providers":["gone","vimeo"]}`)}
	s := &Service{Store: st, OnChange: func() { t.Error("a failed save purged the pages") }}
	if on, err := s.Enabled(t.Context()); err != nil || !slices.Equal(on, []string{"vimeo"}) {
		t.Errorf("%v %v", on, err)
	}
	st.value = json.RawMessage(`[]`)
	if _, err := s.Embeds(t.Context()); err == nil {
		t.Error("settings that cannot be read were ignored")
	}
	if _, err := s.Describe(t.Context(), tour); err == nil {
		t.Error("settings that cannot be read were ignored")
	}
	st.err = errors.New("database down")
	if err := s.Enable(t.Context(), nil); err == nil {
		t.Error("a failed save was reported as done")
	}
}

type provider struct {
	asked  []string
	answer outbound.Response
	err    error
}

func (p *provider) Do(_ context.Context, r outbound.Request) (outbound.Response, error) {
	p.asked = append(p.asked, r.URL)
	return p.answer, p.err
}

// describer is a service with a provider turned on, and a clock.
type describer struct {
	*Service
	*provider
	clock time.Time
}

func newDescriber(t *testing.T, answer string) *describer {
	d := &describer{provider: &provider{answer: outbound.Response{Status: 200, Body: []byte(answer)}}, clock: time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)}
	d.Service = &Service{Store: &store{value: json.RawMessage(`{"providers":["youtube"]}`)}, Fetch: d.provider, Now: func() time.Time { return d.clock }}
	return d
}

func (d *describer) title(t *testing.T, address string) string {
	t.Helper()
	got, err := d.Describe(t.Context(), address)
	if err != nil || !got.Enabled {
		t.Fatalf("%+v %v", got, err)
	}
	return got.Title
}

func TestDescribeAsksOnceForATitle(t *testing.T) {
	d := newDescriber(t, `{"title":" A \u0007tour\n of <b> ","html":"<iframe src=evil>"}`)
	for range 2 {
		if got := d.title(t, tour); got != "A tour of <b>" {
			t.Errorf("%q", got)
		}
	}
	if want := "https://www.youtube.com/oembed?format=json&url=https%3A%2F%2Fwww.youtube.com%2Fwatch%3Fv%3DaB3_-6789xY"; !slices.Equal(d.asked, []string{want}) {
		t.Errorf("asked %v", d.asked)
	}
	d.clock = d.clock.Add(titleTTL)
	d.answer.Body = []byte(`{"title":"` + strings.Repeat("é", 300) + `"}`)
	if got := d.title(t, tour); len([]rune(got)) != maxTitle || !strings.HasSuffix(got, "…") {
		t.Errorf("a long title: %q", got)
	}
	// The titles kept are bounded.
	for i := range maxTitles + 1 {
		d.titles[string(rune(i))] = cachedTitle{}
	}
	if d.title(t, "https://youtu.be/bbbbbbbbbbb"); len(d.titles) != 1 {
		t.Errorf("%d titles kept", len(d.titles))
	}
	d.Fetch, d.Now = nil, nil
	if got := d.title(t, "https://youtu.be/ccccccccccc"); got != "" {
		t.Errorf("without a client: %q", got)
	}
}

func TestDescribeAsksNothingOfAProviderThatIsOff(t *testing.T) {
	d := newDescriber(t, `{"title":"x"}`)
	got, err := d.Describe(t.Context(), "https://vimeo.com/76979871")
	if err != nil || got.Enabled || got.Title != "" || got.Provider.Title != "Vimeo" || len(d.asked) != 0 {
		t.Errorf("%+v %v, asked %v", got, err, d.asked)
	}
}

// What a provider does wrong gives no title, and it is left alone for a minute.
func TestDescribeWithoutATitle(t *testing.T) {
	d := newDescriber(t, "")
	for name, broken := range map[string]provider{
		"down":     {err: errors.New("timeout")},
		"refused":  {answer: outbound.Response{Status: 401, Body: []byte(`{"title":"x"}`)}},
		"too long": {answer: outbound.Response{Status: 200, Body: []byte(`{"title":"x"}`), Truncated: true}},
		"not JSON": {answer: outbound.Response{Status: 200, Body: []byte(`<html>`)}},
	} {
		d.clock, *d.provider = d.clock.Add(titleTTL), broken
		if first, again := d.title(t, tour), d.title(t, tour); first != "" || again != "" || len(d.asked) != 1 {
			t.Errorf("%s: %q, %q, asked %d times", name, first, again, len(d.asked))
		}
	}
	// A request that was given up says nothing of the provider.
	left, cancel := context.WithCancel(t.Context())
	cancel()
	d.clock = d.clock.Add(titleTTL)
	if _, err := d.Describe(left, tour); err != nil {
		t.Fatal(err)
	}
	*d.provider = provider{answer: outbound.Response{Status: 200, Body: []byte(`{"title":"Back"}`)}}
	if got := d.title(t, tour); got != "Back" {
		t.Errorf("after a request given up: %q", got)
	}
}
