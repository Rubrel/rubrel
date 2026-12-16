package botauth

import (
	"context"
	"crypto/ed25519"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Why a request that claimed a signature was not verified. They are the words of the log, so they are
// a short fixed list: nothing a sender wrote ends in it.
const (
	ReasonMalformed   = "malformed"
	ReasonUnsupported = "unsupported"
	ReasonExpired     = "expired"
	ReasonNotYetValid = "not-yet-valid"
	ReasonLifetime    = "lifetime-too-long"
	ReasonNoNonce     = "no-nonce"
	ReasonNotCovered  = "not-covered"
	ReasonUnknownKey  = "unknown-key"
	ReasonDirectory   = "directory-unavailable"
	ReasonSignature   = "bad-signature"
	ReasonReplay      = "replay"
	ReasonUnchecked   = "not-checked"
)

// Tag is the signature tag of Web Bot Auth (draft-meunier-webbotauth-httpsig-protocol).
const Tag = "web-bot-auth"

const (
	// defaultSkew is how far clocks may disagree: the signer's created may be this far in the future, and
	// its expires this far in the past.
	defaultSkew = 60 * time.Second
	// maxLifetime is the longest a signature may live, the draft's recommendation: the nonces of a
	// longer life would have to be kept for as long.
	maxLifetime = 24 * time.Hour
	// A stranger picks the directory, so a nonce cache has limits per directory and in all.
	maxNoncesPerAgent = 5_000
	maxNonces         = 100_000
)

// Request is what the signature of a request covers. The authority and scheme are the site's own, never
// what the request says about itself: a signature made for another site then does not verify here.
type Request struct {
	Method    string
	Scheme    string
	Authority string
	Path      string
	// Query is the raw query, without the question mark.
	Query  string
	Header http.Header
}

// Result is what verification found.
type Result struct {
	// Claimed says the request carried signature headers.
	Claimed bool
	// Verified says a key of the agent's directory signed the request, freshly and once.
	Verified bool
	// Agent is the origin of the directory the key was found in, set when Verified.
	Agent string
	// Reason is why a claim was not verified, set otherwise.
	Reason string
}

// KeySource finds the public key a directory publishes under a thumbprint.
type KeySource interface {
	Key(ctx context.Context, origin, keyID string, now time.Time) (ed25519.PublicKey, error)
}

// Verifier checks the Web Bot Auth signature of a request (draft-meunier-webbotauth-httpsig-protocol,
// RFC 9421). It is safe for concurrent use.
type Verifier struct {
	Keys KeySource
	// Skew defaults to a minute.
	Skew    time.Duration
	replays replayCache
}

// NewVerifier returns a verifier that looks keys up in keys.
func NewVerifier(keys KeySource) *Verifier {
	return &Verifier{Keys: keys, replays: replayCache{seen: map[string]nonce{}, per: map[string]int{}}}
}

type component struct {
	name string
	// key selects a member of a dictionary field: signature-agent;key="sig1".
	key string
}

type signature struct {
	label            string
	covered          []component
	paramsRaw        string
	created, expires int64
	keyID, nonce     string
	value            []byte
}

// Verify checks a request. now is the time the request arrived.
func (v *Verifier) Verify(ctx context.Context, req Request, now time.Time) Result {
	inputs, signatures := req.Header.Values("Signature-Input"), req.Header.Values("Signature")
	if len(inputs) == 0 && len(signatures) == 0 {
		return Result{}
	}
	fail := func(reason string) Result { return Result{Claimed: true, Reason: reason} }
	sig, agent, reason := v.parse(req, strings.Join(inputs, ", "), strings.Join(signatures, ", "))
	if reason != "" {
		return fail(reason)
	}
	if reason = v.check(sig, now); reason != "" {
		return fail(reason)
	}
	key, err := v.Keys.Key(ctx, agent, sig.keyID, now)
	switch {
	case errors.Is(err, ErrUnknownKey):
		return fail(ReasonUnknownKey)
	case err != nil:
		return fail(ReasonDirectory)
	}
	base, err := signatureBase(req, sig)
	if err != nil {
		return fail(ReasonUnsupported)
	}
	if !ed25519.Verify(key, []byte(base), sig.value) {
		return fail(ReasonSignature)
	}
	// Only a signature that verified is remembered: the cache holds what strangers cannot make up.
	if !v.replays.add(agent, sig.keyID+" "+sig.nonce, time.Unix(sig.expires, 0).Add(v.skew()), now) {
		return fail(ReasonReplay)
	}
	return Result{Claimed: true, Verified: true, Agent: agent}
}

func (v *Verifier) skew() time.Duration {
	if v.Skew > 0 {
		return v.Skew
	}
	return defaultSkew
}

// parse reads the signature that carries the Web Bot Auth tag, and the agent whose directory holds its
// key. Only the first such signature is tried: nobody can make the server verify many.
func (v *Verifier) parse(req Request, inputHeader, signatureHeader string) (signature, string, string) {
	inputs, err := parseDictionary(inputHeader)
	if err != nil {
		return signature{}, "", ReasonMalformed
	}
	signatures, err := parseDictionary(signatureHeader)
	if err != nil {
		return signature{}, "", ReasonMalformed
	}
	var chosen *member
	for i := range inputs {
		if tag, ok := paramOf(inputs[i].params, "tag"); ok && inputs[i].inner && tag.kind == kString && tag.str == Tag {
			chosen = &inputs[i]
			break
		}
	}
	if chosen == nil {
		return signature{}, "", ReasonUnsupported
	}
	sig := signature{label: chosen.key, paramsRaw: chosen.raw}
	for _, m := range signatures {
		if m.key == chosen.key && !m.inner && m.value.kind == kBytes {
			sig.value = m.value.bytes
		}
	}
	if len(sig.value) != ed25519.SignatureSize {
		return signature{}, "", ReasonMalformed
	}
	if reason := readParams(&sig, chosen); reason != "" {
		return signature{}, "", reason
	}
	agent, reason := agentOf(req.Header.Values("Signature-Agent"), sig)
	return sig, agent, reason
}

// readParams reads the covered components and the parameters of the signature.
func readParams(sig *signature, m *member) string {
	for _, it := range m.items {
		c, ok := componentOf(it)
		if !ok {
			return ReasonUnsupported
		}
		if c.name != strings.ToLower(c.name) || it.value.kind != kString {
			return ReasonMalformed
		}
		sig.covered = append(sig.covered, c)
	}
	created, okCreated := paramOf(m.params, "created")
	expires, okExpires := paramOf(m.params, "expires")
	id, okID := paramOf(m.params, "keyid")
	if !okCreated || !okExpires || !okID || created.kind != kInteger || expires.kind != kInteger || id.kind != kString {
		return ReasonMalformed
	}
	if alg, ok := paramOf(m.params, "alg"); ok && (alg.kind != kString || alg.str != "ed25519") {
		return ReasonUnsupported
	}
	sig.created, sig.expires, sig.keyID = created.num, expires.num, id.str
	n, ok := paramOf(m.params, "nonce")
	if ok && (n.kind != kString || n.str == "" || len(n.str) > 256) {
		return ReasonMalformed
	}
	sig.nonce = n.str
	return ""
}

// componentOf reads a covered component; false when it has a parameter other than the dictionary key of
// a header field, which the server does not rebuild.
func componentOf(it item) (component, bool) {
	c := component{name: it.value.str}
	for _, p := range it.params {
		if p.key != "key" || p.value.kind != kString || strings.HasPrefix(c.name, "@") {
			return c, false
		}
		c.key = p.value.str
	}
	return c, true
}

// check applies the rules that need no key: the lifetime, the nonce, and what the signature covers.
func (v *Verifier) check(sig signature, now time.Time) string {
	created, expires := time.Unix(sig.created, 0), time.Unix(sig.expires, 0)
	switch {
	case !expires.After(created) || expires.Sub(created) > maxLifetime:
		return ReasonLifetime
	case created.After(now.Add(v.skew())):
		return ReasonNotYetValid
	case expires.Add(v.skew()).Before(now):
		return ReasonExpired
	case sig.nonce == "":
		// A signature that can be sent twice proves nothing the second time.
		return ReasonNoNonce
	case !covers(sig, "@authority", "") && !covers(sig, "@target-uri", ""):
		return ReasonNotCovered
	case !validThumbprint(sig.keyID):
		return ReasonMalformed
	}
	return ""
}

func covers(sig signature, name, key string) bool {
	for _, c := range sig.covered {
		if c.name == name && c.key == key {
			return true
		}
	}
	return false
}

// agentOf finds the directory the signature's key is looked up in. The Signature-Agent field must be
// covered: otherwise anybody could swap it for the address of a directory of their own. The dictionary
// form names a member by the signature's label; the legacy form is a single string.
func agentOf(values []string, sig signature) (string, string) {
	if len(values) == 0 {
		return "", ReasonNotCovered
	}
	whole := strings.TrimSpace(strings.Join(values, ", "))
	read := agentMember
	if strings.HasPrefix(whole, `"`) {
		read = legacyAgent
	}
	address, reason := read(whole, sig)
	if reason != "" {
		return "", reason
	}
	origin, ok := Origin(address)
	if !ok {
		return "", ReasonUnsupported
	}
	return origin, ""
}

// legacyAgent reads the field as a single string, which the signature covers whole.
func legacyAgent(whole string, sig signature) (string, string) {
	r := &reader{s: whole}
	it, err := r.item()
	if err != nil || !r.eof() || it.value.kind != kString || !covers(sig, "signature-agent", "") {
		return "", ReasonNotCovered
	}
	return it.value.str, ""
}

// agentMember reads the member of the signature's label from the dictionary.
func agentMember(whole string, sig signature) (string, string) {
	members, err := parseDictionary(whole)
	if err != nil {
		return "", ReasonMalformed
	}
	for _, m := range members {
		if m.key != sig.label {
			continue
		}
		if t, ok := paramOf(m.params, "type"); ok && (t.kind != kString || t.str != "directory") {
			return "", ReasonUnsupported
		}
		if m.inner || m.value.kind != kString || !covers(sig, "signature-agent", sig.label) {
			return "", ReasonNotCovered
		}
		return m.value.str, ""
	}
	return "", ReasonNotCovered
}

// Origin reads the address of an agent's directory: an https origin, and nothing else (no data: URL, no
// user name, no path, query or fragment). It returns the origin in its canonical form.
func Origin(address string) (string, bool) {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Opaque != "" || len(address) > 253 ||
		(u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery {
		return "", false
	}
	return "https://" + strings.ToLower(u.Host), true
}

// signatureBase writes the signature base of RFC 9421, section 2.5.
func signatureBase(req Request, sig signature) (string, error) {
	var b strings.Builder
	for _, c := range sig.covered {
		value, err := req.value(c)
		if err != nil {
			return "", err
		}
		b.WriteString(quote(c.name))
		if c.key != "" {
			b.WriteString(";key=" + quote(c.key))
		}
		b.WriteString(": " + value + "\n")
	}
	b.WriteString(`"@signature-params": ` + sig.paramsRaw)
	return b.String(), nil
}

var errComponent = errors.New("botauth: a component the server cannot rebuild")

func (r Request) value(c component) (string, error) {
	path := r.Path
	if path == "" {
		path = "/"
	}
	target := path
	if r.Query != "" {
		target += "?" + r.Query
	}
	switch c.name {
	case "@method":
		return r.Method, nil
	case "@authority":
		return r.Authority, nil
	case "@scheme":
		return r.Scheme, nil
	case "@path":
		return path, nil
	case "@query":
		return "?" + r.Query, nil
	case "@request-target":
		return target, nil
	case "@target-uri":
		return r.Scheme + "://" + r.Authority + target, nil
	}
	values := r.Header.Values(c.name)
	if strings.HasPrefix(c.name, "@") || len(values) == 0 {
		return "", errComponent
	}
	joined := joinValues(values)
	if c.key == "" {
		return joined, nil
	}
	members, err := parseDictionary(joined)
	if err != nil {
		return "", err
	}
	for _, m := range members {
		if m.key == c.key {
			return m.raw, nil
		}
	}
	return "", errComponent
}

func joinValues(values []string) string {
	trimmed := make([]string, len(values))
	for i, v := range values {
		trimmed[i] = strings.Trim(v, " \t")
	}
	return strings.Join(trimmed, ", ")
}

type nonce struct {
	agent string
	until time.Time
}

// replayCache remembers the nonces of verified signatures until the signatures expire. It is per
// instance: with several instances behind one address a replay to another instance is not seen
// (ADR 0085).
type replayCache struct {
	mu   sync.Mutex
	seen map[string]nonce
	per  map[string]int
}

// add remembers a nonce and says whether it was new. A full cache, for the agent or in all, refuses:
// failing closed costs a verified request its name, never a replay its pass.
func (c *replayCache) add(agent, id string, until, now time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	key := agent + " " + id
	if old, ok := c.seen[key]; ok && old.until.After(now) {
		return false
	}
	if len(c.seen) >= maxNonces || c.per[agent] >= maxNoncesPerAgent {
		c.sweep(now)
		if len(c.seen) >= maxNonces || c.per[agent] >= maxNoncesPerAgent {
			return false
		}
	}
	if _, ok := c.seen[key]; !ok {
		c.per[agent]++
	}
	c.seen[key] = nonce{agent: agent, until: until}
	return true
}

func (c *replayCache) sweep(now time.Time) {
	for k, n := range c.seen {
		if !n.until.After(now) {
			delete(c.seen, k)
			if c.per[n.agent]--; c.per[n.agent] <= 0 {
				delete(c.per, n.agent)
			}
		}
	}
}
