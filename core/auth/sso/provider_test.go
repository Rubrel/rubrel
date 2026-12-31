package sso_test

import (
	"crypto"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"maps"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"
)

// acme is a provider written apart from the code under test: it signs its tokens by hand.
type acme struct {
	t      *testing.T
	url    string
	key    *rsa.PrivateKey
	mu     sync.Mutex
	asked  url.Values // the last request to sign in
	hits   map[string]int
	claims map[string]any // over the ordinary ones
	sign   func(signed string) (header, signature string)
	// description and answer change what it says.
	description map[string]any
	answer      func(w http.ResponseWriter) bool
	down        bool
}

const code = "a-code"

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func newAcme(t *testing.T) *acme {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	ok(t, err)
	a := &acme{t: t, key: key, hits: map[string]int{}, claims: map[string]any{}, description: map[string]any{}}
	server := httptest.NewServer(a)
	t.Cleanup(server.Close)
	a.url = server.URL
	return a
}

func (a *acme) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.hits[r.URL.Path]++
	w.Header().Set("Content-Type", "application/json")
	send := func(v any) { _ = json.NewEncoder(w).Encode(v) }
	if a.down {
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	switch r.URL.Path {
	case "/.well-known/openid-configuration":
		said := map[string]any{
			"issuer": a.url, "authorization_endpoint": a.url + "/authorize?tenant=1", "token_endpoint": a.url + "/token", "jwks_uri": a.url + "/keys",
			"id_token_signing_alg_values_supported": []string{"RS256", "HS256", "none"},
		}
		maps.Copy(said, a.description)
		send(said)
	case "/keys":
		send(map[string]any{"keys": []any{map[string]any{
			"kty": "RSA", "kid": "k", "alg": "RS256", "use": "sig", "n": b64(a.key.N.Bytes()), "e": b64(big.NewInt(int64(a.key.E)).Bytes()),
		}}})
	case "/token":
		a.token(w, r, send)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func (a *acme) token(w http.ResponseWriter, r *http.Request, send func(any)) {
	if a.answer != nil && a.answer(w) {
		return
	}
	challenge := sha256.Sum256([]byte(r.PostFormValue("code_verifier")))
	id, secret, basic := r.BasicAuth()
	if !basic {
		id, secret = r.PostFormValue("client_id"), r.PostFormValue("client_secret")
	}
	if r.PostFormValue("code") != code || b64(challenge[:]) != a.asked.Get("code_challenge") || id != "rubrel" || secret != "a-fake-secret" ||
		r.PostFormValue("redirect_uri") != a.asked.Get("redirect_uri") {
		w.WriteHeader(http.StatusBadRequest)
		send(map[string]string{"error": "invalid_grant", "error_description": "private detail"})
		return
	}
	send(map[string]any{"access_token": "unused", "token_type": "Bearer", "refresh_token": "unused", "id_token": a.idToken()})
}

func (a *acme) idToken() string {
	now := time.Now().Unix()
	claims := map[string]any{
		"iss": a.url, "aud": "rubrel", "sub": "ada-at-acme", "nonce": a.asked.Get("nonce"), "iat": now, "exp": now + 300,
		"email": "ada@acme.test", "email_verified": true, "name": "Ada",
	}
	maps.Copy(claims, a.claims)
	payload, err := json.Marshal(claims)
	if err != nil {
		a.t.Error(err)
	}
	header, signature := `{"alg":"RS256","kid":"k"}`, ""
	if a.sign != nil {
		header, signature = a.sign(b64(payload))
	} else {
		sum := sha256.Sum256([]byte(b64([]byte(header)) + "." + b64(payload)))
		made, err := rsa.SignPKCS1v15(rand.Reader, a.key, crypto.SHA256, sum[:])
		if err != nil {
			a.t.Error(err)
		}
		signature = b64(made)
	}
	return b64([]byte(header)) + "." + b64(payload) + "." + signature
}

// set changes what the provider says, between two requests.
func (a *acme) set(change func()) {
	a.mu.Lock()
	defer a.mu.Unlock()
	change()
}

// visit is the person signing in there: it checks the request and returns its state.
func (a *acme) visit(address string) string {
	a.t.Helper()
	u, err := url.Parse(address)
	ok(a.t, err)
	q := u.Query()
	if u.Path != "/authorize" || q.Get("tenant") != "1" || q.Get("response_type") != "code" || q.Get("client_id") != "rubrel" ||
		q.Get("code_challenge_method") != "S256" || q.Get("nonce") == "" || q.Get("max_age") != "600" || q.Get("redirect_uri") != origin+"/admin/" {
		a.t.Fatalf("asked %s", address)
	}
	a.set(func() { a.asked = q })
	return q.Get("state")
}

// The signatures of an attacker who has the public key, and of one who has another key.
func unsigned(string) (header, signature string) { return `{"alg":"none"}`, "" }

func (a *acme) withPublicKey(payload string) (header, signature string) {
	header = `{"alg":"HS256","kid":"k"}`
	mac := hmac.New(sha256.New, a.key.N.Bytes())
	mac.Write([]byte(b64([]byte(header)) + "." + payload))
	return header, b64(mac.Sum(nil))
}

func (a *acme) withAnotherKey(payload string) (header, signature string) {
	header = `{"alg":"RS256","kid":"k"}`
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		a.t.Error(err)
	}
	sum := sha256.Sum256([]byte(b64([]byte(header)) + "." + payload))
	made, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
	if err != nil {
		a.t.Error(err)
	}
	return header, b64(made)
}
