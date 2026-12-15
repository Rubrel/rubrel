package botauth

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"
)

var epoch = time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)

// RFC 9421, appendix B.2.6: the signature base and the signature of the specification's own example,
// made with its Ed25519 test key. A test that signs and verifies with the same code would pass
// whatever that code did to the base.
func TestTheSignatureBaseIsRFC9421s(t *testing.T) {
	header := http.Header{}
	header.Set("Date", "Tue, 20 Apr 2021 02:07:55 GMT")
	header.Set("Content-Type", "application/json")
	header.Set("Content-Length", "18")
	req := Request{Method: "POST", Scheme: "https", Authority: "example.com", Path: "/foo", Query: "param=Value&Pet=dog", Header: header}
	members, err := parseDictionary(`sig-b26=("date" "@method" "@path" "@authority" "content-type" "content-length");created=1618884473;keyid="test-key-ed25519"`)
	if err != nil {
		t.Fatal(err)
	}
	sig := signature{label: "sig-b26", paramsRaw: members[0].raw}
	for _, it := range members[0].items {
		sig.covered = append(sig.covered, component{name: it.value.str})
	}
	base, err := signatureBase(req, sig)
	want := `"date": Tue, 20 Apr 2021 02:07:55 GMT
"@method": POST
"@path": /foo
"@authority": example.com
"content-type": application/json
"content-length": 18
"@signature-params": ("date" "@method" "@path" "@authority" "content-type" "content-length");created=1618884473;keyid="test-key-ed25519"`
	if err != nil || base != want {
		t.Fatalf("signature base = %q, %v", base, err)
	}
	x, _ := base64.RawURLEncoding.DecodeString(rfc9421Example)
	value, _ := base64.StdEncoding.DecodeString("wqcAqbmYJ2ji2glfAMaRy4gruYYnx2nEFN2HN6jrnDnQCK1u02Gb04v9EDgwUPiu4A0w6vuQv5lIp5WPpBKRCw==")
	if !ed25519.Verify(x, []byte(base), value) {
		t.Fatal("the specification's signature does not verify over this base")
	}
}

func TestOtherDerivedComponents(t *testing.T) {
	req := Request{Method: "GET", Scheme: "https", Authority: "example.com", Path: "", Query: "a=1", Header: http.Header{}}
	for name, want := range map[string]string{
		"@scheme": "https", "@query": "?a=1", "@request-target": "/?a=1", "@target-uri": "https://example.com/?a=1", "@path": "/",
	} {
		if got, err := req.value(component{name: name}); err != nil || got != want {
			t.Errorf("%s = %q, %v; want %q", name, got, err, want)
		}
	}
	if got, _ := (Request{Path: "/x"}).value(component{name: "@request-target"}); got != "/x" {
		t.Errorf("@request-target without a query = %q", got)
	}
	for _, c := range []component{{name: "@query-param"}, {name: "x-absent"}, {name: "x-dict", key: "k"}} {
		if _, err := req.value(c); !errors.Is(err, errComponent) {
			t.Errorf("%+v: value error = %v", c, err)
		}
	}
	req.Header.Add("X-Dict", "a=1, k=(1 2)")
	req.Header.Add("X-Dict", " b=2 ")
	if got, err := req.value(component{name: "x-dict", key: "k"}); err != nil || got != "(1 2)" {
		t.Errorf("a dictionary member = %q, %v", got, err)
	}
	if got, _ := req.value(component{name: "x-dict"}); got != "a=1, k=(1 2), b=2" {
		t.Errorf("a field of two lines = %q", got)
	}
	req.Header.Set("X-Dict", "A=1")
	if _, err := req.value(component{name: "x-dict", key: "k"}); err == nil {
		t.Error("a dictionary that does not parse was read")
	}
}

// signer is a test agent: it signs as the drafts describe.
type signer struct {
	pub    ed25519.PublicKey
	priv   ed25519.PrivateKey
	origin string
}

func newSigner(t testing.TB, origin string) signer {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return signer{pub, priv, origin}
}

func (s signer) keyID() string { return Thumbprint(base64.RawURLEncoding.EncodeToString(s.pub)) }

// options changes what a test signature says.
type options struct {
	created, expires time.Time
	nonce            string
	tag              string
	covered          string
	agentHeader      string
	extra            string
	label            string
	keyID            string
	// headers are sent with the request and may be covered.
	headers http.Header
}

func (s signer) sign(t testing.TB, req Request, now time.Time, o options) Request {
	t.Helper()
	if o.created.IsZero() {
		o.created = now
	}
	if o.expires.IsZero() {
		o.expires = now.Add(5 * time.Minute)
	}
	if o.tag == "" {
		o.tag = Tag
	}
	if o.label == "" {
		o.label = "sig1"
	}
	if o.covered == "" {
		o.covered = `"@authority" "signature-agent";key="` + o.label + `"`
	}
	if o.keyID == "" {
		o.keyID = s.keyID()
	}
	params := "(" + o.covered + ");created=" + strconv.FormatInt(o.created.Unix(), 10) + ";expires=" + strconv.FormatInt(o.expires.Unix(), 10) +
		`;keyid="` + o.keyID + `"` + o.extra + `;tag="` + o.tag + `"`
	if o.nonce != "" {
		params += `;nonce="` + o.nonce + `"`
	}
	header := o.headers.Clone()
	if header == nil {
		header = http.Header{}
	}
	header.Set("Signature-Agent", cmpOr(o.agentHeader, o.label+`="`+s.origin+`"`))
	parsed, err := parseDictionary(o.label + "=" + params)
	if err != nil {
		t.Fatalf("test signature: %v", err)
	}
	sig := signature{label: o.label, paramsRaw: params}
	for _, it := range parsed[0].items {
		sig.covered = append(sig.covered, component{name: it.value.str, key: keyOf(it)})
	}
	req.Header = header
	base, err := signatureBase(req, sig)
	if err != nil {
		t.Fatalf("%v: %q", err, o.covered)
	}
	header.Set("Signature-Input", o.label+"="+params)
	header.Set("Signature", o.label+"=:"+base64.StdEncoding.EncodeToString(ed25519.Sign(s.priv, []byte(base)))+":")
	return req
}

func keyOf(it item) string {
	if v, ok := paramOf(it.params, "key"); ok {
		return v.str
	}
	return ""
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

type keys map[string]ed25519.PublicKey

func (k keys) Key(_ context.Context, origin, keyID string, _ time.Time) (ed25519.PublicKey, error) {
	if key, ok := k[origin+" "+keyID]; ok {
		return key, nil
	}
	return nil, ErrUnknownKey
}

func hold(s signer) keys { return keys{s.origin + " " + s.keyID(): s.pub} }

var site = Request{Method: "GET", Scheme: "https", Authority: "example.com", Path: "/articles/a", Query: "x=1"}

func verify(t testing.TB, v *Verifier, req Request, now time.Time) Result {
	t.Helper()
	return v.Verify(t.Context(), req, now)
}

func TestAVerifiedAgent(t *testing.T) {
	agent := newSigner(t, "https://bot.example")
	v := NewVerifier(hold(agent))
	got := verify(t, v, agent.sign(t, site, epoch, options{nonce: "n1"}), epoch)
	if !got.Verified || got.Agent != "https://bot.example" || got.Reason != "" || !got.Claimed {
		t.Fatalf("verify = %+v", got)
	}
	// Covering @target-uri and more components also verifies.
	req := agent.sign(t, site, epoch, options{nonce: "n2", covered: `"@target-uri" "@method" "signature-agent";key="sig1"`})
	if got := verify(t, v, req, epoch); !got.Verified {
		t.Fatalf("with @target-uri: %+v", got)
	}
	// Clocks a little apart are tolerated: a created slightly ahead, an expires slightly behind.
	req = agent.sign(t, site, epoch, options{nonce: "n3", created: epoch.Add(30 * time.Second), expires: epoch.Add(10 * time.Minute)})
	if got := verify(t, v, req, epoch); !got.Verified {
		t.Fatalf("created 30 s ahead: %+v", got)
	}
	req = agent.sign(t, site, epoch, options{nonce: "n4", created: epoch.Add(-10 * time.Minute), expires: epoch.Add(-30 * time.Second)})
	if got := verify(t, v, req, epoch); !got.Verified {
		t.Fatalf("expired 30 s ago: %+v", got)
	}
}

func TestNoSignatureIsNoClaim(t *testing.T) {
	v := NewVerifier(keys{})
	if got := verify(t, v, Request{Header: http.Header{"User-Agent": {"GPTBot"}}}, epoch); got != (Result{}) {
		t.Fatalf("verify = %+v", got)
	}
}

func TestWhatIsNotVerified(t *testing.T) {
	agent := newSigner(t, "https://bot.example")
	other := newSigner(t, "https://other.example")
	v := NewVerifier(hold(agent))
	good := func(o options) Request {
		if o.nonce == "" {
			o.nonce = "n-" + strconv.Itoa(len(o.extra)) + o.tag + o.label
		}
		return agent.sign(t, site, epoch, o)
	}
	// edit changes a header of a correctly signed request.
	edit := func(o options, header, value string) Request {
		req := good(o)
		req.Header.Set(header, value)
		return req
	}
	for name, c := range map[string]struct {
		req    Request
		reason string
	}{
		"expired":                                 {good(options{created: epoch.Add(-time.Hour), expires: epoch.Add(-10 * time.Minute)}), ReasonExpired},
		"not yet valid":                           {good(options{created: epoch.Add(2 * time.Minute), expires: epoch.Add(time.Hour)}), ReasonNotYetValid},
		"a lifetime too long":                     {good(options{expires: epoch.Add(25 * time.Hour)}), ReasonLifetime},
		"expires before created":                  {good(options{expires: epoch.Add(-time.Minute)}), ReasonLifetime},
		"no nonce":                                {agent.sign(t, site, epoch, options{}), ReasonNoNonce},
		"no authority":                            {good(options{covered: `"@method" "signature-agent";key="sig1"`}), ReasonNotCovered},
		"no signature-agent":                      {good(options{covered: `"@authority"`}), ReasonNotCovered},
		"another site":                            {atOurSite(agent.sign(t, Request{Method: "GET", Scheme: "https", Authority: "victim.example", Path: "/"}, epoch, options{nonce: "x"})), ReasonSignature},
		"another path":                            {atOurSite(agent.sign(t, Request{Method: "GET", Scheme: "https", Authority: "example.com", Path: "/other"}, epoch, options{covered: `"@path" "@authority" "signature-agent";key="sig1"`, nonce: "p"})), ReasonSignature},
		"another tag":                             {good(options{tag: "other"}), ReasonUnsupported},
		"an unknown key":                          {good(options{keyID: other.keyID()}), ReasonUnknownKey},
		"a keyid that is not a thumbprint":        {good(options{keyID: "abc"}), ReasonMalformed},
		"an alg other than ed25519":               {good(options{extra: `;alg="rsa-pss-sha512"`}), ReasonUnsupported},
		"an alg that is not a string":             {good(options{extra: `;alg=1`}), ReasonUnsupported},
		"an unknown parameter type":               {edit(options{nonce: "t"}, "Signature-Agent", `sig1="https://bot.example";type="jwks_uri"`), ReasonUnsupported},
		"an agent swapped in":                     {edit(options{nonce: "s"}, "Signature-Agent", `sig1="https://evil.example"`), ReasonUnknownKey},
		"a data: agent":                           {edit(options{nonce: "d"}, "Signature-Agent", `sig1="data:application/json,{}"`), ReasonUnsupported},
		"an http agent":                           {edit(options{nonce: "h"}, "Signature-Agent", `sig1="http://bot.example"`), ReasonUnsupported},
		"an agent with a path":                    {edit(options{nonce: "ph"}, "Signature-Agent", `sig1="https://bot.example/dir"`), ReasonUnsupported},
		"an agent of another label":               {edit(options{nonce: "l"}, "Signature-Agent", `other="https://bot.example"`), ReasonNotCovered},
		"an agent that is not a string":           {edit(options{nonce: "i"}, "Signature-Agent", `sig1=12`), ReasonNotCovered},
		"no Signature-Agent":                      {func() Request { r := good(options{nonce: "na"}); r.Header.Del("Signature-Agent"); return r }(), ReasonNotCovered},
		"a Signature-Agent that does not parse":   {edit(options{nonce: "np"}, "Signature-Agent", "SIG=1"), ReasonMalformed},
		"a bad Signature-Input":                   {edit(options{nonce: "bi"}, "Signature-Input", "SIG=1"), ReasonMalformed},
		"a bad Signature":                         {edit(options{nonce: "bs"}, "Signature", "SIG=1"), ReasonMalformed},
		"a short signature":                       {edit(options{nonce: "ss"}, "Signature", "sig1=:AQID:"), ReasonMalformed},
		"a signature of another label":            {edit(options{nonce: "ol"}, "Signature", "other=:AQID:"), ReasonMalformed},
		"no Signature-Input":                      {func() Request { r := good(options{nonce: "ni"}); r.Header.Del("Signature-Input"); return r }(), ReasonUnsupported},
		"a component that is not lower case":      {good(options{covered: `"@authority" "Signature-Agent";key="sig1"`, nonce: "uc"}), ReasonMalformed},
		"a component that is not a string":        {edit(options{nonce: "ns"}, "Signature-Input", `sig1=(@authority);created=1;expires=2;keyid="x";tag="web-bot-auth";nonce="a"`), ReasonMalformed},
		"a component parameter we cannot rebuild": {good(options{covered: `"@authority";req "signature-agent";key="sig1"`, nonce: "rq"}), ReasonUnsupported},
		"a key on a derived component":            {good(options{covered: `"@authority";key="x" "signature-agent";key="sig1"`, nonce: "kd"}), ReasonUnsupported},
		"a component that is absent": {func() Request {
			r := good(options{covered: `"@authority" "x-present" "signature-agent";key="sig1"`, nonce: "ab", headers: http.Header{"X-Present": {"1"}}})
			r.Header.Del("X-Present")
			return r
		}(), ReasonUnsupported},
		"no created":                 {edit(options{nonce: "nc"}, "Signature-Input", `sig1=("@authority" "signature-agent";key="sig1");expires=2;keyid="x";tag="web-bot-auth";nonce="a"`), ReasonMalformed},
		"a nonce that is a number":   {edit(options{nonce: "nn"}, "Signature-Input", `sig1=("@authority" "signature-agent";key="sig1");created=1;expires=2;keyid="x";tag="web-bot-auth";nonce=1`), ReasonMalformed},
		"an empty nonce":             {edit(options{nonce: "en"}, "Signature-Input", `sig1=("@authority" "signature-agent";key="sig1");created=1;expires=2;keyid="x";tag="web-bot-auth";nonce=""`), ReasonMalformed},
		"a tag that is not a string": {edit(options{nonce: "tn"}, "Signature-Input", `sig1=("@authority");created=1;expires=2;keyid="x";tag=web-bot-auth`), ReasonUnsupported},
	} {
		got := verify(t, v, c.req, epoch)
		if got.Verified || !got.Claimed || got.Reason != c.reason || got.Agent != "" {
			t.Errorf("%s: verify = %+v, want reason %q", name, got, c.reason)
		}
	}
}

// atOurSite is what the site receives: the request it was made for, whatever the signer thought.
func atOurSite(r Request) Request {
	r.Method, r.Scheme, r.Authority, r.Path, r.Query = site.Method, site.Scheme, site.Authority, site.Path, site.Query
	return r
}

func TestATamperedSignatureAndMessage(t *testing.T) {
	agent := newSigner(t, "https://bot.example")
	v := NewVerifier(hold(agent))
	req := agent.sign(t, site, epoch, options{nonce: "tamper"})
	raw, _ := base64.StdEncoding.DecodeString(strings.TrimSuffix(strings.TrimPrefix(req.Header.Get("Signature"), "sig1=:"), ":"))
	raw[10] ^= 1
	req.Header.Set("Signature", "sig1=:"+base64.StdEncoding.EncodeToString(raw)+":")
	if got := verify(t, v, req, epoch); got.Verified || got.Reason != ReasonSignature {
		t.Fatalf("a tampered signature: %+v", got)
	}
}

func TestAReplayIsRefused(t *testing.T) {
	agent := newSigner(t, "https://bot.example")
	v := NewVerifier(hold(agent))
	req := agent.sign(t, site, epoch, options{nonce: "once"})
	if got := verify(t, v, req, epoch); !got.Verified {
		t.Fatalf("first: %+v", got)
	}
	if got := verify(t, v, req, epoch.Add(time.Second)); got.Verified || got.Reason != ReasonReplay {
		t.Fatalf("second: %+v", got)
	}
	// Once the signature has expired (and the skew has passed) its nonce is forgotten, and it is refused
	// as expired.
	if got := verify(t, v, req, epoch.Add(time.Hour)); got.Reason != ReasonExpired {
		t.Fatalf("later: %+v", got)
	}
	// The same nonce under another key or another agent is another signature.
	other := newSigner(t, "https://other.example")
	v2 := NewVerifier(keys{agent.origin + " " + agent.keyID(): agent.pub, other.origin + " " + other.keyID(): other.pub})
	if !verify(t, v2, agent.sign(t, site, epoch, options{nonce: "same"}), epoch).Verified || !verify(t, v2, other.sign(t, site, epoch, options{nonce: "same"}), epoch).Verified {
		t.Fatal("two agents that used the same nonce")
	}
}

func TestTheNonceCacheIsBounded(t *testing.T) {
	c := &replayCache{seen: map[string]nonce{}, per: map[string]int{}}
	until := epoch.Add(time.Hour)
	for i := range maxNoncesPerAgent {
		if !c.add("a", strconv.Itoa(i), until, epoch) {
			t.Fatalf("nonce %d refused", i)
		}
	}
	if c.add("a", "more", until, epoch) {
		t.Fatal("an agent past its share was served")
	}
	if !c.add("b", "x", until, epoch) {
		t.Fatal("another agent was refused for the first one's nonces")
	}
	// The expired are swept to make room.
	if !c.add("a", "later", until.Add(2*time.Hour), epoch.Add(2*time.Hour)) || c.per["a"] != 1 {
		t.Fatalf("after the sweep: %d", c.per["a"])
	}
	// The whole cache is bounded too.
	all := &replayCache{seen: map[string]nonce{}, per: map[string]int{}}
	for i := range maxNonces {
		all.seen[strconv.Itoa(i)] = nonce{agent: strconv.Itoa(i / 10), until: until}
	}
	if all.add("z", "x", until, epoch) {
		t.Fatal("a full cache took a nonce")
	}
}

type brokenKeys struct{ err error }

func (b brokenKeys) Key(context.Context, string, string, time.Time) (ed25519.PublicKey, error) {
	return nil, b.err
}

func TestADirectoryThatCannotBeRead(t *testing.T) {
	agent := newSigner(t, "https://bot.example")
	v := NewVerifier(brokenKeys{ErrDirectory})
	if got := verify(t, v, agent.sign(t, site, epoch, options{nonce: "d"}), epoch); got.Verified || got.Reason != ReasonDirectory {
		t.Fatalf("verify = %+v", got)
	}
}

func TestSkewDefaultsAndOverride(t *testing.T) {
	if (&Verifier{}).skew() != defaultSkew || (&Verifier{Skew: time.Second}).skew() != time.Second {
		t.Error("skew")
	}
}

func TestTheLegacySignatureAgentForm(t *testing.T) {
	agent := newSigner(t, "https://bot.example")
	v := NewVerifier(hold(agent))
	req := agent.sign(t, site, epoch, options{nonce: "l1", covered: `"@authority" "signature-agent"`, agentHeader: `"https://bot.example"`})
	if got := verify(t, v, req, epoch); !got.Verified {
		t.Fatalf("legacy: %+v", got)
	}
	// A legacy field that the signature does not cover, or that holds more than a string, is refused.
	req = agent.sign(t, site, epoch, options{nonce: "l2", covered: `"@authority"`, agentHeader: `"https://bot.example"`})
	if got := verify(t, v, req, epoch); got.Verified || got.Reason != ReasonNotCovered {
		t.Fatalf("legacy, not covered: %+v", got)
	}
	req = agent.sign(t, site, epoch, options{nonce: "l3", covered: `"@authority" "signature-agent"`, agentHeader: `"https://bot.example", "x"`})
	if got := verify(t, v, req, epoch); got.Verified || got.Reason != ReasonNotCovered {
		t.Fatalf("legacy, two values: %+v", got)
	}
}

func TestOrigin(t *testing.T) {
	for in, want := range map[string]string{
		"https://Bot.Example": "https://bot.example", "https://bot.example/": "https://bot.example", "https://bot.example:8443": "https://bot.example:8443",
	} {
		if got, ok := Origin(in); !ok || got != want {
			t.Errorf("Origin(%q) = %q, %v", in, got, ok)
		}
	}
	for _, in := range []string{"", "http://bot.example", "data:,x", "https://", "https://u@bot.example", "https://bot.example/a", "https://bot.example?x", "https://bot.example/?",
		"https://bot.example#f", "%", "https://" + strings.Repeat("a", 300), "mailto:a@b"} {
		if got, ok := Origin(in); ok {
			t.Errorf("Origin(%.40q) = %q", in, got)
		}
	}
}
