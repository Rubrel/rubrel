package botauth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

type fixedRules struct {
	rules Rules
	err   error
}

func (f fixedRules) Rules(context.Context) (Rules, error) { return f.rules, f.err }

// harness is a guard in front of a site that says what it served.
type harness struct {
	t       *testing.T
	guard   *Guard
	handler http.Handler
	store   *memoryStore
	clock   time.Time
	agent   signer
	nonce   int
}

func newHarness(t *testing.T, rules Rules) *harness {
	t.Helper()
	h := &harness{t: t, store: newMemoryStore(), clock: epoch, agent: newSigner(t, "https://bot.example")}
	h.guard = &Guard{
		Verifier: NewVerifier(hold(h.agent)), Rules: fixedRules{rules: rules}, Traffic: &Recorder{Sink: h.store},
		Scheme: "https", Authority: "example.com", Now: func() time.Time { return h.clock },
	}
	h.handler = h.guard.Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Header().Set("X-Page", r.URL.Path) }))
	return h
}

// get sends a request; sign makes it signed by the agent.
func (h *harness) get(path, userAgent string, sign bool) *httptest.ResponseRecorder {
	r := httptest.NewRequest("GET", "https://example.com"+path, nil)
	r.Host = "example.com"
	if userAgent != "" {
		r.Header.Set("User-Agent", userAgent)
	}
	if sign {
		h.nonce++
		signed := h.agent.sign(h.t, Request{Method: "GET", Scheme: "https", Authority: "example.com", Path: path}, h.clock, options{nonce: "n" + strconv.Itoa(h.nonce)})
		r.Header = signed.Header.Clone()
		if userAgent != "" {
			r.Header.Set("User-Agent", userAgent)
		}
	}
	w := httptest.NewRecorder()
	h.handler.ServeHTTP(w, r)
	return w
}

func (h *harness) flush(t *testing.T) { t.Helper(); h.guard.Traffic.Flush(t.Context()) }

func rulesOf(agents ...Agent) Rules { return Rules{Settings: DefaultSettings(), Agents: agents} }

func TestARobotsFileIsAlwaysServed(t *testing.T) {
	h := newHarness(t, rulesOf(Agent{Name: "Model", Token: "GPTBot", Policy: Block}))
	if w := h.get("/robots.txt", "GPTBot/1.0", false); w.Code != 200 {
		t.Fatalf("robots.txt for a blocked bot = %d", w.Code)
	}
	if w := h.get("/page", "GPTBot/1.0", false); w.Code != 403 || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("a page for a blocked bot = %d %v", w.Code, w.Header())
	}
}

func TestPeopleAreServedAndCounted(t *testing.T) {
	h := newHarness(t, rulesOf())
	for _, ua := range []string{"", "Mozilla/5.0 (Macintosh) Safari/605.1.15"} {
		if w := h.get("/a", ua, false); w.Code != 200 || w.Header().Get("X-Page") != "/a" {
			t.Fatalf("a visitor with %q = %d %v", ua, w.Code, w.Header())
		}
	}
	h.flush(t)
	if h.store.total("", Human, Served) != 2 {
		t.Errorf("counts = %v", h.store.counts)
	}
}

func TestAVerifiedAgentIsServedAsThePublicIs(t *testing.T) {
	h := newHarness(t, rulesOf())
	w := h.get("/article", "Someone/1", true)
	if w.Code != 200 || w.Header().Get("X-Page") != "/article" {
		t.Fatalf("a verified agent = %d", w.Code)
	}
	h.flush(t)
	if h.store.total("https://bot.example", Verified, Served) != 1 {
		t.Errorf("counts = %v", h.store.counts)
	}
}

func TestPoliciesOfVerifiedAgents(t *testing.T) {
	rules := rulesOf(
		Agent{Name: "Blocked", Origin: "https://bot.example", Policy: Block},
	)
	h := newHarness(t, rules)
	if w := h.get("/a", "", true); w.Code != 403 {
		t.Fatalf("blocked verified agent = %d", w.Code)
	}
	// The default applies to a verified agent no rule names.
	rules = Rules{Settings: Settings{DefaultPolicy: Limit, DefaultRate: 60, RetentionDays: 30}}
	h = newHarness(t, rules)
	codes := []int{}
	for range 15 {
		codes = append(codes, h.get("/a", "", true).Code)
	}
	if codes[0] != 200 || codes[len(codes)-1] != 429 {
		t.Fatalf("a limited agent got %v", codes)
	}
	w := h.get("/a", "", true)
	if w.Header().Get("Retry-After") != "1" || w.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("limit headers = %v", w.Header())
	}
	// The bucket refills with time.
	h.clock = h.clock.Add(time.Minute)
	if w := h.get("/a", "", true); w.Code != 200 {
		t.Errorf("after a minute = %d", w.Code)
	}
	// A rule that allows beats a default that blocks.
	rules = Rules{Settings: Settings{DefaultPolicy: Block, DefaultRate: 60, RetentionDays: 30}, Agents: []Agent{{Name: "Friend", Origin: "https://bot.example", Policy: Allow}}}
	h = newHarness(t, rules)
	if w := h.get("/a", "", true); w.Code != 200 {
		t.Fatalf("an allowed agent = %d", w.Code)
	}
	h.flush(t)
	if h.store.total("https://bot.example", Verified, Served) != 1 {
		t.Errorf("counts = %v", h.store.counts)
	}
}

// What a request says about itself never earns it anything: an "allow" rule, a signature that does not
// verify, or a known bot's name leave it as anonymous as anyone.
func TestAClaimNeverEarnsAFavor(t *testing.T) {
	h := newHarness(t, Rules{Settings: Settings{DefaultPolicy: Block, DefaultRate: 1, RetentionDays: 30},
		Agents: []Agent{{Name: "Friend", Origin: "https://bot.example", Token: "FriendBot", Policy: Allow}}})
	// Anonymous people are served whatever the defaults for verified agents are.
	if w := h.get("/a", "Mozilla", false); w.Code != 200 {
		t.Fatalf("a person = %d", w.Code)
	}
	// A request that wears the friend's name is anonymous too, not a verified agent: it is not blocked
	// by the default for verified agents, and not exempt from anything either.
	if w := h.get("/a", "FriendBot/1", false); w.Code != 200 {
		t.Fatalf("a claimed friend = %d", w.Code)
	}
	// A signature that does not verify (a replay) is anonymous, and counted as claimed.
	signed := h.agent.sign(t, Request{Method: "GET", Scheme: "https", Authority: "example.com", Path: "/a"}, h.clock, options{nonce: "dup"})
	for i, want := range []int{200, 200} {
		r := httptest.NewRequest("GET", "https://example.com/a", nil)
		r.Header = signed.Header.Clone()
		w := httptest.NewRecorder()
		h.handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("attempt %d = %d", i, w.Code)
		}
	}
	h.flush(t)
	if h.store.total("", Claimed, Served) != 1 || h.store.total("FriendBot", Claimed, Served) != 1 || h.store.total("https://bot.example", Verified, Served) != 1 {
		t.Errorf("counts = %v", h.store.counts)
	}
}

func TestRestrictionsRestOnTheUserAgent(t *testing.T) {
	h := newHarness(t, rulesOf(
		Agent{Name: "Model", Token: "GPTBot", Policy: Block},
		Agent{Name: "Crawler", Token: "CCBot", Policy: Limit, Rate: 60},
		Agent{Name: "Search", Token: "Googlebot", Policy: Allow},
	))
	if w := h.get("/a", "Mozilla/5.0 (compatible; GPTBot/1.1; +https://openai.com/gptbot)", false); w.Code != 403 {
		t.Errorf("GPTBot = %d", w.Code)
	}
	if w := h.get("/a", "googlebot", false); w.Code != 200 {
		t.Errorf("Googlebot (allowed, so anonymous) = %d", w.Code)
	}
	if w := h.get("/a", "ClaudeBot", false); w.Code != 200 {
		t.Errorf("a known bot with no rule = %d", w.Code)
	}
	limited := 0
	for range 20 {
		if h.get("/a", "CCBot/2.0", false).Code == 429 {
			limited++
		}
	}
	if limited == 0 {
		t.Error("CCBot was never limited")
	}
	h.flush(t)
	if h.store.total("GPTBot", Claimed, Blocked) != 1 || h.store.total("ClaudeBot", Claimed, Served) != 1 {
		t.Errorf("counts = %v", h.store.counts)
	}
}

func TestWithoutAVerifierSignaturesAreOnlyClaims(t *testing.T) {
	h := newHarness(t, rulesOf(Agent{Name: "Friend", Origin: "https://bot.example", Policy: Block}))
	h.guard.Verifier = nil
	if w := h.get("/a", "", true); w.Code != 200 {
		t.Fatalf("a signed request without a verifier = %d", w.Code)
	}
	h.flush(t)
	if h.store.total("", Claimed, Served) != 1 {
		t.Errorf("counts = %v", h.store.counts)
	}
}

func TestTheSiteStaysOpenWhenTheRulesCannotBeRead(t *testing.T) {
	h := newHarness(t, Rules{})
	h.guard.Rules = fixedRules{err: errBroken}
	if w := h.get("/a", "GPTBot", false); w.Code != 200 {
		t.Fatalf("with no rules = %d", w.Code)
	}
}

func TestLimitBucketsAreBounded(t *testing.T) {
	g := &Guard{}
	now := epoch
	for i := range maxBuckets + 10 {
		if ok, _ := g.allow("k"+strconv.Itoa(i), 60, now); !ok {
			t.Fatalf("a first request was refused (%d)", i)
		}
	}
	if len(g.buckets) > maxBuckets {
		t.Fatalf("%d buckets", len(g.buckets))
	}
	// Idle buckets are dropped first.
	if ok, _ := g.allow("fresh", 60, now.Add(5*time.Minute)); !ok || len(g.buckets) > maxBuckets {
		t.Fatalf("after the idle time: %d buckets", len(g.buckets))
	}
	// A change of the rate applies to the bucket that exists.
	for range 20 {
		g.allow("one", 6000, now)
	}
	if ok, _ := g.allow("one", 1, now); ok {
		t.Error("a bucket kept its old rate")
	}
	if _, retry := g.allow("one", 1, now); retry != 60 {
		t.Errorf("Retry-After = %d for one request a minute", retry)
	}
	if g.now().IsZero() {
		t.Error("the clock")
	}
}

func TestTokenMatching(t *testing.T) {
	rules := rulesOf(Agent{Token: "MyBot"})
	for ua, want := range map[string]string{"": "", "Mozilla": "", "x mybot/1": "MyBot", "GPTBot": "GPTBot", "Mozilla/5.0 Claude-User": "Claude-User",
		"a-robot MyBots": "", "xMyBot": "", "my-MyBot-x": "MyBot", "MyBotty MyBot": "MyBot", "MyBot": "MyBot"} {
		if got := tokenOf(ua, rules); got != want {
			t.Errorf("tokenOf(%q) = %q, want %q", ua, got, want)
		}
	}
	if !strings.Contains(strings.Join(knownBots, " "), "GPTBot") {
		t.Error("the known bots")
	}
}

// A block by name holds for the agent that signs as well as for the one that only claims the name.
func TestAVerifiedAgentIsRestrictedByItsName(t *testing.T) {
	h := newHarness(t, rulesOf(Agent{Name: "Model", Token: "GPTBot", Policy: Block}, Agent{Name: "Slow", Token: "CCBot", Policy: Limit, Rate: 60},
		Agent{Name: "Friend", Token: "FriendBot", Policy: Allow}))
	if w := h.get("/a", "GPTBot/1.1", true); w.Code != 403 {
		t.Fatalf("a verified agent that says GPTBot under a block of GPTBot = %d", w.Code)
	}
	limited := 0
	for range 20 {
		if h.get("/a", "CCBot/2", true).Code == 429 {
			limited++
		}
	}
	if limited == 0 {
		t.Error("a verified agent that says CCBot was not limited by name")
	}
	// An allow by name favors nobody: the verified agent is served under the default, as anyone.
	if w := h.get("/a", "FriendBot", true); w.Code != 200 {
		t.Errorf("a verified agent with an allowed name = %d", w.Code)
	}
	h.flush(t)
	if h.store.total("https://bot.example", Verified, Blocked) != 1 {
		t.Errorf("counts = %v", h.store.counts)
	}
	// The stricter of the origin and the name wins.
	h = newHarness(t, rulesOf(Agent{Name: "By origin", Origin: "https://bot.example", Policy: Allow}, Agent{Name: "Model", Token: "GPTBot", Policy: Block}))
	if w := h.get("/a", "GPTBot", true); w.Code != 403 {
		t.Errorf("an allowed origin that says a blocked name = %d", w.Code)
	}
	if w := h.get("/a", "Other", true); w.Code != 200 {
		t.Errorf("an allowed origin = %d", w.Code)
	}
}
