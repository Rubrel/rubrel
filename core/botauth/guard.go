package botauth

import (
	"context"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// RulesSource gives the rules a request is judged by.
type RulesSource interface {
	Rules(ctx context.Context) (Rules, error)
}

// knownBots are the User-Agent product tokens of well-known crawlers and AI agents. They only name a
// request "claimed" in the log, and name nobody in a favor: whatever a request calls itself, it is the
// anonymous public until a signature says otherwise.
var knownBots = []string{
	"GPTBot", "ChatGPT-User", "OAI-SearchBot", "ClaudeBot", "Claude-User", "Claude-SearchBot", "anthropic-ai",
	"PerplexityBot", "Perplexity-User", "Googlebot", "Google-Extended", "GoogleOther", "Bingbot", "CCBot", "Bytespider",
	"Applebot", "Amazonbot", "DuckDuckBot", "Meta-ExternalAgent", "YandexBot", "Baiduspider", "Cohere-ai", "MistralAI-User",
}

// Guard classifies the requests of the public site and applies the policy of the agents. It never
// stands in front of the API, the admin or the preview.
type Guard struct {
	// Verifier checks signatures; nil checks none (the site has no public address).
	Verifier *Verifier
	Rules    RulesSource
	Traffic  *Recorder
	// Scheme and Authority are the site's, from its public address.
	Scheme, Authority string
	Now               func() time.Time

	mu      sync.Mutex
	buckets map[string]*bucket
}

type bucket struct {
	limiter *rate.Limiter
	seen    time.Time
}

const maxBuckets = 2_000

func (g *Guard) now() time.Time {
	if g.Now != nil {
		return g.Now()
	}
	return time.Now()
}

// Wrap puts the guard in front of the site. robots.txt is always served: a blocked agent learns it is
// blocked there.
func (g *Guard) Wrap(site http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			site.ServeHTTP(w, r)
			return
		}
		now := g.now()
		rules, err := g.Rules.Rules(r.Context())
		if err != nil {
			// Without the rules the site stays open: a fault of ours must not close it.
			slog.ErrorContext(r.Context(), "agent rules unavailable", "error", err)
			rules = Rules{Settings: DefaultSettings()}
		}
		c := g.classify(r, now, rules)
		decision, retry := g.decide(c, rules, now)
		g.Traffic.Add(now, c.agent, c.class, decision, c.reason)
		switch decision {
		case Blocked:
			w.Header().Set("Cache-Control", "no-store")
			http.Error(w, "Forbidden", http.StatusForbidden)
		case Throttled:
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Retry-After", strconv.Itoa(retry))
			http.Error(w, "Too many requests", http.StatusTooManyRequests)
		default:
			site.ServeHTTP(w, r)
		}
	})
}

type classified struct {
	class string
	// agent names who the log counts it for: the verified origin, or a token.
	agent  string
	reason string
	// origin is set when verified; token when the User-Agent names a bot.
	origin, token string
}

// classify tells what a request is. A signature decides alone: the User-Agent only matters to a request
// that is not verified, and then to restrict.
func (g *Guard) classify(r *http.Request, now time.Time, rules Rules) classified {
	token := tokenOf(r.UserAgent(), rules)
	claimsSignature := r.Header.Get("Signature-Input") != "" || r.Header.Get("Signature") != ""
	if !claimsSignature && token == "" {
		return classified{class: Human}
	}
	c := classified{class: Claimed, agent: token, token: token, reason: ReasonUnchecked}
	if !claimsSignature || g.Verifier == nil {
		return c
	}
	res := g.Verifier.Verify(r.Context(), Request{Method: r.Method, Scheme: g.Scheme, Authority: g.Authority,
		Path: r.URL.EscapedPath(), Query: r.URL.RawQuery, Header: r.Header}, now)
	if res.Verified {
		// The token stays: a restriction by name applies to a verified agent as to any other.
		return classified{class: Verified, agent: res.Agent, origin: res.Agent, token: token}
	}
	c.reason = res.Reason
	return c
}

// tokenOf finds the product token of a known or registered bot in a User-Agent.
func tokenOf(userAgent string, rules Rules) string {
	if userAgent == "" {
		return ""
	}
	for _, a := range rules.Agents {
		if a.Token != "" && hasToken(userAgent, a.Token) {
			return a.Token
		}
	}
	for _, token := range knownBots {
		if hasToken(userAgent, token) {
			return token
		}
	}
	return ""
}

// hasToken tells whether a User-Agent names a product token: as a whole word, without regard to case, so
// that a rule for "bot" does not catch "robot".
func hasToken(userAgent, token string) bool {
	ua, token := strings.ToLower(userAgent), strings.ToLower(token)
	for from := 0; ; {
		i := strings.Index(ua[from:], token)
		if i < 0 {
			return false
		}
		start, end := from+i, from+i+len(token)
		if (start == 0 || !isWord(ua[start-1])) && (end == len(ua) || !isWord(ua[end])) {
			return true
		}
		from = start + 1
	}
}

func isWord(c byte) bool { return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' }

// verdict is what one rule says of a request.
type verdict struct {
	policy Policy
	perMin int
	bucket string
}

// verdicts lists what the rules say of a request. A verified agent has the policy of its origin's rule, or
// the default; the rule for the product token in its User-Agent applies too, as to anyone who claims the
// name, so a block by name holds for the agent that signs as well as for the one that only says who it
// is. A rule "allow" favors nobody, so it says nothing here.
func verdicts(c classified, rules Rules) []verdict {
	var all []verdict
	if c.class == Verified {
		v := verdict{policy: rules.Settings.DefaultPolicy, perMin: rules.Settings.DefaultRate, bucket: "origin " + c.origin}
		for _, a := range rules.Agents {
			if a.Origin == c.origin {
				v.policy, v.perMin = a.Policy, a.Rate
			}
		}
		all = append(all, v)
	}
	for _, a := range rules.Agents {
		if c.token != "" && strings.EqualFold(a.Token, c.token) && a.Policy != Allow {
			all = append(all, verdict{policy: a.Policy, perMin: a.Rate, bucket: "token " + strings.ToLower(c.token)})
		}
	}
	return all
}

// decide applies the verdicts: the stricter wins, and a request is served as anonymous ones are unless a
// rule says otherwise.
func (g *Guard) decide(c classified, rules Rules, now time.Time) (string, int) {
	all := verdicts(c, rules)
	if slices.ContainsFunc(all, func(v verdict) bool { return v.policy == Block }) {
		return Blocked, 0
	}
	for _, v := range all {
		if v.policy != Limit {
			continue
		}
		if ok, retry := g.allow(v.bucket, v.perMin, now); !ok {
			return Throttled, retry
		}
	}
	return Served, 0
}

// allow takes a request from the bucket of a key, which holds a minute's worth at most a tenth of a
// minute's rate: the rate is steady, with room for a small burst.
func (g *Guard) allow(key string, perMinute int, now time.Time) (bool, int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.buckets == nil {
		g.buckets = map[string]*bucket{}
	}
	limit, burst := rate.Limit(float64(perMinute)/60), max(1, min(perMinute, 10))
	b, ok := g.buckets[key]
	if !ok {
		if len(g.buckets) >= maxBuckets {
			g.forget(now)
		}
		b = &bucket{limiter: rate.NewLimiter(limit, burst)}
		g.buckets[key] = b
	}
	if b.limiter.Limit() != limit || b.limiter.Burst() != burst {
		b.limiter.SetLimitAt(now, limit)
		b.limiter.SetBurstAt(now, burst)
	}
	b.seen = now
	if b.limiter.AllowN(now, 1) {
		return true, 0
	}
	return false, max(1, int(60/float64(perMinute)+0.999))
}

// forget drops the buckets idle for a minute, and the oldest if that is not enough.
func (g *Guard) forget(now time.Time) {
	oldest, at := "", now
	for k, b := range g.buckets {
		if now.Sub(b.seen) > time.Minute {
			delete(g.buckets, k)
		} else if b.seen.Before(at) || oldest == "" {
			oldest, at = k, b.seen
		}
	}
	if len(g.buckets) >= maxBuckets {
		delete(g.buckets, oldest)
	}
}
