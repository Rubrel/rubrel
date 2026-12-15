// Package botauth lets a site know who its automated visitors are, and decide what each may do (F-SEO-03,
// ADR 0085, refining ADR 0023).
//
// An agent that signs its requests as the Web Bot Auth drafts describe (RFC 9421 HTTP Message
// Signatures, a Signature-Agent field, a key directory its origin publishes) is recognized by what it
// can prove: a key of that directory signed this request, now, once. Everything else is anonymous
// traffic, with one asymmetry that keeps the design safe: a restriction may rest on what a request
// says about itself (a User-Agent product token), because lying about it only hurts the liar, while a
// favor never does. A verified agent is treated as the anonymous public is, at most; "allow" removes
// nothing and adds nothing.
//
// The key directories are fetched only through core/outbound.
package botauth

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/rubrel/rubrel/core/permission"
)

// Policy is what the administrator decides for an agent.
type Policy string

// The policies. Limit serves an agent at a rate, and answers 429 past it; Block answers 403.
const (
	Allow Policy = "allow"
	Limit Policy = "limit"
	Block Policy = "block"
)

// Class tells what a request is.
const (
	// Verified is a request signed by a key of the directory of an agent.
	Verified = "verified"
	// Claimed is a request that says it comes from a bot: it carries signature headers that did not
	// verify, or a User-Agent that names a known bot.
	Claimed = "claimed"
	// Human is everything else.
	Human = "human"
)

// What became of a request.
const (
	Served    = "served"
	Throttled = "throttled"
	Blocked   = "blocked"
)

// Agent is a rule of the administrator: a policy for an agent known by the origin of its directory, by
// the product token of its User-Agent, or both.
type Agent struct {
	ID   string
	Name string
	// Origin is the https origin of the agent's directory ("https://bot.example"); empty when the rule
	// is for a token only. Only a verified request is matched by it.
	Origin string
	// Token is the product token of the agent's User-Agent ("GPTBot"); empty when the rule is for an
	// origin only. It names the agent in robots.txt, and a restriction applies to whoever claims it.
	Token  string
	Policy Policy
	// Rate is the requests a minute a limited agent may make.
	Rate      int
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Settings are the site's defaults.
type Settings struct {
	// DefaultPolicy and DefaultRate apply to a verified agent no rule names.
	DefaultPolicy Policy
	DefaultRate   int
	// RetentionDays is how long the traffic log is kept.
	RetentionDays int
}

// DefaultSettings are the settings of a site that never changed them.
func DefaultSettings() Settings {
	return Settings{DefaultPolicy: Allow, DefaultRate: 60, RetentionDays: 30}
}

// Rules is what a request is judged by.
type Rules struct {
	Settings Settings
	Agents   []Agent
}

// Count is a number of requests of one kind in one hour. The log holds nothing else of a visit: no
// address, no User-Agent, no path.
type Count struct {
	// Bucket is the start of the hour.
	Bucket   time.Time
	Agent    string
	Class    string
	Decision string
	Reason   string
	Requests int64
}

// Traffic is the log summed over a period.
type Traffic struct {
	Agent, Class, Decision, Reason string
	Requests                       int64
	LastSeen                       time.Time
}

// Limits of the inputs.
const (
	maxName   = 100
	maxRate   = 6_000
	minDays   = 1
	maxDays   = 365
	maxOrigin = 253
)

var tokenPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{1,63}$`)

// browserTokens are in the User-Agent of every browser: a rule for one would turn people away.
var browserTokens = []string{"mozilla", "applewebkit", "khtml", "gecko", "like", "chrome", "chromium", "safari", "firefox", "edge", "opera",
	"windows", "macintosh", "intel", "mac", "linux", "android", "iphone", "ipad", "ubuntu", "x11", "version", "mobile", "compatible"}

// refusal is an input the person must change; the routes answer it as a validation failure.
type refusal struct{ words string }

func (r refusal) Error() string { return r.words }

func (refusal) Unwrap() error { return permission.ErrInvalid }

func invalid(format string, args ...any) error { return refusal{fmt.Sprintf(format, args...)} }

func (p Policy) valid() bool { return p == Allow || p == Limit || p == Block }

// check cleans and validates an agent.
func (a Agent) check() (Agent, error) {
	a.Name, a.Origin, a.Token = strings.TrimSpace(a.Name), strings.TrimSpace(a.Origin), strings.TrimSpace(a.Token)
	switch {
	case a.Name == "" || utf8.RuneCountInString(a.Name) > maxName:
		return a, invalid("the name must have 1 to %d characters", maxName)
	case a.Origin == "" && a.Token == "":
		return a, invalid("give the origin of the agent's directory, its User-Agent token, or both")
	case !a.Policy.valid():
		return a, invalid("the policy is allow, limit or block")
	}
	if a.Origin != "" {
		origin, ok := Origin(a.Origin)
		if !ok || len(a.Origin) > maxOrigin {
			return a, invalid("the origin must be an https address such as https://bot.example, with no path")
		}
		a.Origin = origin
	}
	if a.Token != "" && !tokenPattern.MatchString(a.Token) {
		return a, invalid("the User-Agent token has 2 to 64 letters, digits, dots, hyphens or underscores, such as GPTBot")
	}
	if slices.Contains(browserTokens, strings.ToLower(a.Token)) {
		return a, invalid("%q is in the User-Agent of every browser: a rule for it would turn visitors away", a.Token)
	}
	if a.Policy == Limit && (a.Rate < 1 || a.Rate > maxRate) {
		return a, invalid("a limit is from 1 to %d requests a minute", maxRate)
	}
	if a.Policy != Limit {
		a.Rate = 0
	}
	return a, nil
}

func (s Settings) check() (Settings, error) {
	switch {
	case !s.DefaultPolicy.valid():
		return s, invalid("the default policy is allow, limit or block")
	case s.DefaultPolicy == Limit && (s.DefaultRate < 1 || s.DefaultRate > maxRate):
		return s, invalid("a limit is from 1 to %d requests a minute", maxRate)
	case s.RetentionDays < minDays || s.RetentionDays > maxDays:
		return s, invalid("the log is kept from %d to %d days", minDays, maxDays)
	}
	if s.DefaultPolicy != Limit {
		s.DefaultRate = DefaultSettings().DefaultRate
	}
	return s, nil
}
