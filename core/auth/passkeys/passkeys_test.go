package passkeys_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/fxamacker/cbor/v2"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/auth/accounts"
	"github.com/rubrel/rubrel/core/auth/accountshttp"
	"github.com/rubrel/rubrel/core/auth/passkeys"
	authpg "github.com/rubrel/rubrel/core/auth/postgres"
	"github.com/rubrel/rubrel/core/database"
	"github.com/rubrel/rubrel/core/database/databasetest"
	"github.com/rubrel/rubrel/core/permission"
	"github.com/rubrel/rubrel/core/server"
)

const (
	origin = "http://localhost:8104"
	rpID   = "localhost"
)

var encode = base64.RawURLEncoding.EncodeToString

// device is a software authenticator: one ES256 credential, "none" attestation.
type device struct {
	key      *ecdsa.PrivateKey
	id       []byte
	user     string
	count    uint32
	origin   string
	verified bool
}

func newDevice(t *testing.T) *device {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	ok(t, err)
	id := make([]byte, 16)
	_, _ = rand.Read(id)
	return &device{key: key, id: id, origin: origin, verified: true}
}

func (d *device) data(extra []byte) []byte {
	rp := sha256.Sum256([]byte(rpID))
	flags := byte(0x01) // user present
	if d.verified {
		flags |= 0x04
	}
	if extra != nil {
		flags |= 0x40 // attested credential data follows
	}
	d.count++
	out := append(rp[:], flags)
	out = binary.BigEndian.AppendUint32(out, d.count)
	return append(out, extra...)
}

func (d *device) client(kind, challenge string) []byte {
	raw, _ := json.Marshal(map[string]string{"type": kind, "challenge": challenge, "origin": d.origin})
	return raw
}

func (d *device) credential(response map[string]string) string {
	raw, _ := json.Marshal(map[string]any{"id": encode(d.id), "rawId": encode(d.id), "type": "public-key", "response": response})
	return string(raw)
}

// create answers a registration's options.
func (d *device) create(t *testing.T, options map[string]any) string {
	t.Helper()
	handle, err := base64.RawURLEncoding.DecodeString(options["user"].(map[string]any)["id"].(string))
	ok(t, err)
	d.user = string(handle)
	point, err := d.key.PublicKey.Bytes() // 0x04, x, y
	ok(t, err)
	key, err := cbor.Marshal(map[int]any{1: 2, 3: -7, -1: 1, -2: point[1:33], -3: point[33:]})
	ok(t, err)
	attested := make([]byte, 16)                           // no model
	attested = binary.BigEndian.AppendUint16(attested, 16) // the length of the ID
	attested = append(append(attested, d.id...), key...)
	object, err := cbor.Marshal(map[string]any{"fmt": "none", "attStmt": map[string]any{}, "authData": d.data(attested)})
	ok(t, err)
	return d.credential(map[string]string{
		"clientDataJSON":    encode(d.client("webauthn.create", options["challenge"].(string))),
		"attestationObject": encode(object),
	})
}

// get answers a sign-in's options.
func (d *device) get(t *testing.T, options map[string]any) string {
	t.Helper()
	client := d.client("webauthn.get", options["challenge"].(string))
	data := d.data(nil)
	sum := sha256.Sum256(client)
	digest := sha256.Sum256(append(append([]byte{}, data...), sum[:]...))
	signature, err := ecdsa.SignASN1(rand.Reader, d.key, digest[:])
	ok(t, err)
	return d.credential(map[string]string{"clientDataJSON": encode(client), "authenticatorData": encode(data),
		"signature": encode(signature), "userHandle": encode([]byte(d.user))})
}

type app struct {
	t     *testing.T
	url   string
	db    *database.Pool
	token string
}

type browser struct {
	app          *app
	cookie, csrf string
}

func ok(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func newApp(t *testing.T, at string) *app {
	t.Helper()
	db := databasetest.Open(t)
	ctx := t.Context()
	ok(t, database.Migrate(ctx, db))
	store := authpg.NewStore(db)
	roles := permission.NewService(store)
	tokens := auth.NewService(store, roles)
	sessions := auth.NewSessions(tokens, store)
	service := accounts.NewService(accounts.Config{
		Store: store, Roles: store, Permissions: roles, Tokens: tokens, Issued: store, Sessions: sessions,
	})
	var keys *passkeys.Service
	if at != "" {
		var err error
		keys, err = passkeys.New(at, store, sessions)
		ok(t, err)
	}
	id, err := store.CreateUser(ctx, "owner@example.test", "Olive")
	ok(t, err)
	admin, err := store.RoleByHandle(ctx, "technical_admin")
	ok(t, err)
	ok(t, store.SetUserRoles(ctx, id, []int64{admin.ID}, audit.New(ctx, audit.Actor{Kind: audit.User, ID: id}, "roles.assign", id)))
	set, err := roles.For(ctx, id)
	ok(t, err)
	_, secret, err := tokens.CreateToken(ctx, auth.UserPrincipal(id, set), auth.NewToken{Kind: auth.Personal, Name: "first",
		ExpiresAt: time.Now().Add(30 * 24 * time.Hour)})
	ok(t, err)
	srv := httptest.NewServer(server.Handler(server.Config{
		Authenticate: server.Authentication(tokens), Authorizer: server.Authorizer(), Sessions: sessions,
		Accounts: accountshttp.New(service, sessions, passkeys.Routes(keys)),
	}))
	t.Cleanup(srv.Close)
	return &app{t: t, url: srv.URL, db: db, token: secret.Reveal()}
}

// do sends a request as b, or as nobody, and checks the status.
func (a *app) do(b *browser, method, path, body string, want int) (map[string]any, []*http.Cookie) {
	a.t.Helper()
	req, err := http.NewRequestWithContext(a.t.Context(), method, a.url+"/api/v1"+path, strings.NewReader(body))
	ok(a.t, err)
	req.Header.Set("Content-Type", "application/json")
	if b != nil {
		req.Header.Set("Cookie", b.cookie)
		req.Header.Set("X-CSRF-Token", b.csrf)
	}
	res, err := http.DefaultClient.Do(req)
	ok(a.t, err)
	defer func() { _ = res.Body.Close() }()
	raw, err := io.ReadAll(res.Body)
	ok(a.t, err)
	if res.StatusCode != want {
		a.t.Fatalf("%s %s = %d %s, want %d", method, path, res.StatusCode, raw, want)
	}
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	return out, res.Cookies()
}

func (a *app) browser(cookies []*http.Cookie) *browser {
	a.t.Helper()
	if len(cookies) != 1 {
		a.t.Fatalf("cookies = %v", cookies)
	}
	b := &browser{app: a, cookie: cookies[0].Name + "=" + cookies[0].Value}
	view, _ := a.do(b, "GET", "/session", "", 200)
	b.csrf = view["csrf_token"].(string)
	return b
}

func (a *app) signInWithToken(token string) *browser {
	a.t.Helper()
	_, cookies := a.do(nil, "POST", "/session", `{"token":"`+token+`"}`, 200)
	return a.browser(cookies)
}

// challenge begins a ceremony and returns its handle and options.
func (a *app) challenge(b *browser, path string) (string, map[string]any) {
	a.t.Helper()
	body, _ := a.do(b, "POST", path, "{}", 200)
	return body["ceremony"].(string), body["options"].(map[string]any)
}

func answer(ceremony, credential string) string {
	return fmt.Sprintf(`{"ceremony":%q,"credential":%s}`, ceremony, credential)
}

func (a *app) add(b *browser, d *device, name string, want int) map[string]any {
	a.t.Helper()
	ceremony, options := a.challenge(b, "/admin/passkeys/options")
	body := fmt.Sprintf(`{"ceremony":%q,"name":%q,"credential":%s}`, ceremony, name, d.create(a.t, options))
	out, _ := a.do(b, "POST", "/admin/passkeys", body, want)
	return out
}

func (a *app) signInWithPasskey(d *device, want int) []*http.Cookie {
	a.t.Helper()
	ceremony, options := a.challenge(nil, "/auth/passkey/options")
	_, cookies := a.do(nil, "POST", "/auth/passkey", answer(ceremony, d.get(a.t, options)), want)
	return cookies
}

func (a *app) stale() {
	a.t.Helper()
	_, err := a.db.Exec(a.t.Context(), `UPDATE sessions SET reauthenticated_at = now() - interval '1 hour'`)
	ok(a.t, err)
}

func codes(body map[string]any) []string {
	list, _ := body["recovery_codes"].([]any)
	out := make([]string, len(list))
	for i, c := range list {
		out[i] = c.(string)
	}
	return out
}

// ADR 0052: a passkey is added from a session with full access, signs in to a session without a token,
// confirms an identity, and ends with its sessions when removed.
func TestAPasskeyFromAddingToRemoving(t *testing.T) {
	a := newApp(t, origin)
	owner := a.signInWithToken(a.token)
	if on, _ := a.do(nil, "POST", "/auth/methods", "{}", 200); on["passkeys"] != true {
		t.Fatalf("enabled = %v", on)
	}
	a.do(owner, "POST", "/admin/reauth/passkey/options", "{}", 403) // none yet
	a.do(owner, "POST", "/admin/recovery-codes", "{}", 422)
	laptop, phone := newDevice(t), newDevice(t)
	recovery := codes(a.add(owner, laptop, "Laptop", 200))
	if len(recovery) != 10 {
		t.Fatalf("codes = %d", len(recovery))
	}
	if again := codes(a.add(owner, phone, "Phone", 200)); len(again) != 0 {
		t.Fatal("a second passkey replaced the codes")
	}

	session := a.browser(a.signInWithPasskey(laptop, 204))
	me, _ := a.do(session, "GET", "/admin/me", "", 200)
	if me["full_access"] != true {
		t.Fatalf("me = %v", me)
	}
	// The passkey session does what a person does, and confirms itself with a passkey.
	a.stale()
	a.do(session, "POST", "/admin/passkeys/options", "{}", 403)
	ceremony, options := a.challenge(session, "/admin/reauth/passkey/options")
	a.do(session, "POST", "/admin/reauth/passkey", answer(ceremony, laptop.get(t, options)), 204)
	fresh, _ := a.do(session, "POST", "/admin/recovery-codes", "{}", 200)
	if len(codes(fresh)) != 10 {
		t.Fatalf("new codes = %v", fresh)
	}

	list, _ := a.do(session, "GET", "/admin/users/me/passkeys", "", 200)
	keys := list["passkeys"].([]any)
	first := keys[0].(map[string]any)
	if len(keys) != 2 || first["name"] != "Laptop" || first["last_used_at"] == nil {
		t.Fatalf("passkeys = %v", keys)
	}
	a.do(owner, "DELETE", "/admin/users/me/passkeys/"+first["id"].(string), "", 403) // stale
	ceremony, options = a.challenge(owner, "/admin/reauth/passkey/options")
	a.do(owner, "POST", "/admin/reauth/passkey", answer(ceremony, phone.get(t, options)), 204)
	a.do(owner, "DELETE", "/admin/users/me/passkeys/"+first["id"].(string), "", 204)
	a.do(session, "GET", "/admin/me", "", 401) // the removed passkey's session
	a.signInWithPasskey(laptop, 403)
	a.do(owner, "DELETE", "/admin/users/me/passkeys/"+first["id"].(string), "", 404)
}

// ADR 0052: a recovery code signs in once, like a sign-in code, and not for a disabled account.
func TestRecoveryCodes(t *testing.T) {
	a := newApp(t, origin)
	owner := a.signInWithToken(a.token)
	recovery := codes(a.add(owner, newDevice(t), "Key", 200))
	body := `{"code":"` + recovery[0] + `"}`
	token, _ := a.do(nil, "POST", "/auth/invitation", body, 200)
	a.signInWithToken(token["token"].(string))
	a.do(nil, "POST", "/auth/invitation", body, 401)
	_, err := a.db.Exec(t.Context(), `UPDATE users SET disabled_at = now()`)
	ok(t, err)
	a.do(nil, "POST", "/auth/invitation", `{"code":"`+recovery[1]+`"}`, 401)
	var left int
	ok(t, a.db.QueryRow(t.Context(), `SELECT count(*) FROM recovery_codes`).Scan(&left))
	if left != 9 {
		t.Fatalf("%d codes left", left)
	}
}

// ADR 0052: an answer that is not the one asked for is refused: from another origin, without user
// verification, or from an unknown or copied authenticator.
func TestAnswersRefused(t *testing.T) {
	wrong := map[string]func(d *device){
		"origin":     func(d *device) { d.origin = "https://evil.example" },
		"unverified": func(d *device) { d.verified = false },
		"copied":     func(d *device) { d.count = 0 },
		"unknown":    func(d *device) { d.id = []byte("another credential") },
		"nobody":     func(d *device) { d.user = "00000000-0000-0000-0000-000000000000" },
	}
	for name, change := range wrong {
		t.Run(name, func(t *testing.T) {
			a, owner, key := withKey(t)
			a.browser(a.signInWithPasskey(key, 204))
			copied := *key
			change(&copied)
			a.signInWithPasskey(&copied, 403)
			if name == "nobody" { // a confirmation is for the session's own account
				return
			}
			ceremony, options := a.challenge(owner, "/admin/reauth/passkey/options")
			a.do(owner, "POST", "/admin/reauth/passkey", answer(ceremony, copied.get(t, options)), 403)
		})
	}
}

func withKey(t *testing.T) (*app, *browser, *device) {
	t.Helper()
	a := newApp(t, origin)
	owner := a.signInWithToken(a.token)
	key := newDevice(t)
	a.add(owner, key, "Key", 200)
	return a, owner, key
}

// ADR 0052: a challenge is answered once, and only with an answer; a disabled account is not let in.
func TestChallengesRefused(t *testing.T) {
	a, owner, key := withKey(t)
	ceremony, options := a.challenge(nil, "/auth/passkey/options")
	good := answer(ceremony, key.get(t, options))
	a.do(nil, "POST", "/auth/passkey", good, 204)
	a.do(nil, "POST", "/auth/passkey", good, 403)
	a.do(nil, "POST", "/auth/passkey", answer("made up", "{}"), 403)
	ceremony, _ = a.challenge(nil, "/auth/passkey/options")
	a.do(nil, "POST", "/auth/passkey", answer(ceremony, "{}"), 403)
	ceremony, _ = a.challenge(owner, "/admin/reauth/passkey/options")
	a.do(owner, "POST", "/admin/reauth/passkey", answer(ceremony, "{}"), 403)
	_, err := a.db.Exec(t.Context(), `UPDATE users SET disabled_at = now()`)
	ok(t, err)
	a.signInWithPasskey(key, 403)
}

// ADR 0052: what a registration refuses, and the rate limit of a sign-in that is never completed.
func TestRegistrationAndLimits(t *testing.T) {
	a := newApp(t, origin)
	owner := a.signInWithToken(a.token)
	key := newDevice(t)
	a.add(owner, key, " ", 422)
	a.add(owner, key, "Key", 200)
	a.add(owner, key, "Twice", 409)
	other := newDevice(t)
	other.origin = "https://evil.example"
	a.add(owner, other, "Elsewhere", 403)
	ceremony, _ := a.challenge(owner, "/admin/passkeys/options")
	a.do(owner, "POST", "/admin/passkeys", `{"ceremony":"`+ceremony+`","name":"x","credential":{}}`, 403)
	a.do(owner, "POST", "/admin/passkeys", `{"ceremony":"made up","name":"x","credential":{}}`, 403)
	for _, path := range []string{"/admin/passkeys", "/admin/reauth/passkey"} {
		a.do(owner, "POST", path, "nope", 400)
	}
	a.do(nil, "POST", "/auth/passkey", "nope", 400)

	// A session narrowed by its token adds no passkey.
	narrow, _ := a.do(owner, "POST", "/admin/tokens", `{"kind":"pat","name":"read","expires_at":"`+
		time.Now().Add(time.Hour).Format(time.RFC3339)+`","actions":["read"]}`, 200)
	limited := a.signInWithToken(narrow["secret"].(string))
	a.do(limited, "POST", "/admin/passkeys/options", "{}", 403)
	a.do(limited, "POST", "/admin/recovery-codes", "{}", 403)
	a.stale()
	a.do(owner, "POST", "/admin/passkeys/options", "{}", 403)
	// Each refusal leaves its line, which the log's "refused" filter finds.
	for reason, want := range map[string]int{"permission": 2, "reauthentication": 1} {
		var n int
		ok(t, a.db.QueryRow(t.Context(), `SELECT count(*) FROM audit_log WHERE action LIKE 'passkeys.%'
			AND detail @> jsonb_build_object('outcome', 'refused', 'reason', $1::text)`, reason).Scan(&n))
		if n != want {
			t.Errorf("%d lines refused for %s, want %d", n, reason, want)
		}
	}

	status := 200
	for range 30 {
		req, err := http.NewRequestWithContext(t.Context(), "POST", a.url+"/api/v1/auth/passkey/options", strings.NewReader("{}"))
		ok(t, err)
		req.Header.Set("Content-Type", "application/json")
		res, err := http.DefaultClient.Do(req)
		ok(t, err)
		_ = res.Body.Close()
		if status = res.StatusCode; status != 200 {
			break
		}
	}
	if status != http.StatusTooManyRequests {
		t.Fatalf("status = %d", status)
	}
	// Confirming with a passkey counts against the same limit.
	a.do(owner, "POST", "/admin/reauth/passkey", answer("made up", "{}"), 429)
}

// ADR 0052: passkeys are off without an origin, and the origin is https, or localhost.
func TestTheOriginIsConfigured(t *testing.T) {
	a := newApp(t, "")
	owner := a.signInWithToken(a.token)
	if off, _ := a.do(owner, "POST", "/auth/methods", "{}", 200); off["passkeys"] != false {
		t.Fatalf("enabled = %v", off)
	}
	a.do(nil, "POST", "/auth/passkey/options", "{}", 404)
	for _, bad := range []string{"", "example.org", "http://example.org", "https://example.org/admin", "https://u@example.org",
		"ftp://localhost", "https://exa mple.org"} {
		if _, err := passkeys.New(bad, nil, nil); err == nil {
			t.Errorf("New(%q) accepted", bad)
		}
	}
	_, err := passkeys.New("https://cms.example.org", nil, nil)
	ok(t, err)
}

var errStore = errors.New("store down")

// failing is a store where one method fails.
type failing struct {
	passkeys.Store
	method string
}

func (f failing) err(method string) error {
	if f.method == method {
		return errStore
	}
	return nil
}

func (f failing) PasskeyUser(ctx context.Context, id string) (passkeys.User, error) {
	u, err := f.Store.PasskeyUser(ctx, id)
	if f.method == "broken" {
		u.Passkeys = []passkeys.Passkey{{Credential: []byte("not JSON")}}
	}
	return u, errors.Join(err, f.err("user"))
}

func (f failing) SaveCeremony(ctx context.Context, c passkeys.Ceremony, now time.Time) error {
	return errors.Join(f.Store.SaveCeremony(ctx, c, now), f.err("save"))
}

func (f failing) TakeCeremony(ctx context.Context, hash []byte, purpose string, now time.Time) (passkeys.Ceremony, error) {
	c, err := f.Store.TakeCeremony(ctx, hash, purpose, now)
	if f.method == "take" {
		return c, errStore
	}
	return c, err
}

func (f failing) RenewRecoveryCodes(context.Context, string, [][]byte, audit.Event) error {
	return errStore
}

func (f failing) Append(context.Context, audit.Event) error { return errStore }

// A failing store is reported, never taken for a refusal or a success.
func TestStoreFailures(t *testing.T) {
	db := databasetest.Open(t)
	ctx := t.Context()
	ok(t, database.Migrate(ctx, db))
	store := authpg.NewStore(db)
	id, err := store.CreateUser(ctx, "owner@example.test", "Olive")
	ok(t, err)
	roles := permission.NewService(store)
	sessions := auth.NewSessions(auth.NewService(store, roles), store)
	_, err = store.AddPasskey(ctx, passkeys.Passkey{UserID: id, Name: "Key", CredentialID: []byte("k"), Credential: []byte(`{}`)},
		nil, audit.New(ctx, audit.Actor{Kind: audit.User, ID: id}, "passkeys.add", id))
	ok(t, err)
	by := auth.Session{Principal: auth.UserPrincipal(id, &permission.Set{}), ReauthenticatedAt: time.Now()}
	from := netip.MustParseAddr("192.0.2.1")
	unlogged, err := passkeys.New(origin, failing{Store: store, method: "append"}, sessions)
	ok(t, err)
	stale := auth.Session{Principal: by.Principal}
	if _, err := unlogged.NewRecoveryCodes(ctx, stale); !errors.Is(err, errStore) || !errors.Is(err, auth.ErrReauth) {
		t.Errorf("a refusal that is not recorded = %v", err)
	}
	calls := map[string]func(s *passkeys.Service) error{
		"register begin": func(s *passkeys.Service) error { _, _, err := s.BeginRegistration(ctx, by); return err },
		"register":       func(s *passkeys.Service) error { _, err := s.Register(ctx, by, "x", "x", nil); return err },
		"codes":          func(s *passkeys.Service) error { _, err := s.NewRecoveryCodes(ctx, by); return err },
		"sign in begin":  func(s *passkeys.Service) error { _, _, err := s.BeginSignIn(ctx, from); return err },
		"sign in":        func(s *passkeys.Service) error { _, _, err := s.SignIn(ctx, "x", nil, from); return err },
		"reauth begin":   func(s *passkeys.Service) error { _, _, err := s.BeginReauth(ctx, by); return err },
		"reauth":         func(s *passkeys.Service) error { return s.Reauthenticate(ctx, by, "x", nil, from) },
	}
	for call, methods := range map[string][]string{
		"register begin": {"user", "save", "broken"}, "register": {"user", "take"}, "codes": {"user", "codes"},
		"sign in begin": {"save"}, "sign in": {"take", "append"}, "reauth begin": {"user"}, "reauth": {"user", "take", "append"},
	} {
		for _, method := range methods {
			s, err := passkeys.New(origin, failing{Store: store, method: method}, sessions)
			ok(t, err)
			if err := calls[call](s); err == nil || (method != "broken" && !errors.Is(err, errStore)) {
				t.Errorf("%s with %s failing = %v", call, method, err)
			}
			sessions.Succeeded(ctx, from)
		}
	}
}
