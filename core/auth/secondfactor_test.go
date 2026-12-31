package auth

import (
	"context"
	"errors"
	"net/netip"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/permission"
)

// right accepts the code "right" and nothing else, for the account "admin".
func right(code string) func(context.Context, string) (string, error) {
	return func(_ context.Context, userID string) (string, error) {
		if code != "right" || userID != "admin" {
			return "", ErrSecondFactor
		}
		return "authenticator", nil
	}
}

// challenge signs in with a token and returns the challenge it meets.
func (f *sessionFixture) challenge(t *testing.T, secret string) string {
	t.Helper()
	cookie, _, err := f.sessions.SignIn(t.Context(), secret, client)
	var challenged ChallengeError
	if !errors.As(err, &challenged) || cookie != "" || challenged.Challenge == "" || challenged.Error() == "" {
		t.Fatalf("SignIn() = %q, %v; want a challenge and no session", cookie, err)
	}
	return challenged.Challenge
}

func (f *sessionFixture) last() audit.Event { return f.rows.events[len(f.rows.events)-1] }

// F-USR-02, ADR 0096: who has to give a second factor, who may only add one, and who signs in as before.
func TestWhoIsAskedForASecondFactor(t *testing.T) {
	const opens, asked, due = "opens", "asked", "due"
	for name, tc := range map[string]struct {
		factors Factors
		offered bool
		want    string
	}{
		"nothing":                               {Factors{}, true, opens},
		"an app, whatever the role":             {Factors{TOTP: true}, true, asked},
		"an app on a server without its key":    {Factors{TOTP: true}, false, asked},
		"a passkey, not required":               {Factors{Passkey: true}, true, opens},
		"a passkey, required":                   {Factors{Passkey: true, Required: true}, true, asked},
		"required, none yet":                    {Factors{Required: true}, true, due},
		"required, where the server has none":   {Factors{Required: true}, false, opens},
		"required, an app, a server without it": {Factors{TOTP: true, Required: true}, false, asked},
	} {
		t.Run(name, func(t *testing.T) {
			f := newSessionFixture(t)
			if tc.offered {
				f.sessions.OfferSecondFactor()
			}
			f.rows.factors["admin"] = tc.factors
			secret := f.mustSecret(t)
			if tc.want == asked {
				f.challenge(t, secret)
				if len(f.rows.rows) != 0 {
					t.Fatal("a session was stored before the second factor")
				}
				return
			}
			_, session, err := f.sessions.SignIn(t.Context(), secret, client)
			if err != nil || session.SecondFactorDue != (tc.want == due) {
				t.Fatalf("SignIn() = due %v, %v; want %s", session.SecondFactorDue, err, tc.want)
			}
		})
	}
}

// ADR 0096: the challenge opens one session, which never outlives its token and says how it was proven.
func TestASecondFactorOpensTheSession(t *testing.T) {
	f := newSessionFixture(t)
	f.rows.factors["admin"] = Factors{TOTP: true}
	handle := f.challenge(t, f.mustSecret(t))
	cookie, session, err := f.sessions.CheckSecondFactor(t.Context(), handle, client, right("right"))
	if err != nil || cookie == "" || !session.TOTP || session.SecondFactorDue {
		t.Fatalf("CheckSecondFactor() = %q, %+v, %v", cookie, session, err)
	}
	if e := f.last(); e.Action != "session.signIn" || string(e.Detail) != `{"second_factor":"authenticator"}` || e.Actor.ID != "admin" {
		t.Fatalf("event = %+v", e)
	}
	if _, err := f.sessions.Resume(t.Context(), cookie, client); err != nil {
		t.Fatalf("Resume() = %v", err)
	}
	if _, _, err := f.sessions.CheckSecondFactor(t.Context(), handle, client, right("right")); !errors.Is(err, ErrSecondFactor) {
		t.Fatalf("the challenge a second time = %v", err)
	}
}

// ADR 0096: a wrong code, an unknown or expired challenge and one tried too often are refused alike, and
// each leaves a line.
func TestSecondFactorRefusals(t *testing.T) {
	f := newSessionFixture(t)
	f.rows.factors["admin"] = Factors{TOTP: true}
	secret := f.mustSecret(t)
	refused := func(name, handle, code string) {
		t.Helper()
		f.rows.events = nil
		cookie, _, err := f.sessions.CheckSecondFactor(t.Context(), handle, client, right(code))
		if !errors.Is(err, ErrSecondFactor) || err.Error() != ErrSecondFactor.Error() || cookie != "" {
			t.Fatalf("%s = %q, %v", name, cookie, err)
		}
		if e := f.last(); e.Action != "session.secondFactorRefused" || e.Address != client {
			t.Fatalf("%s: event = %+v", name, e)
		}
	}
	refused("unknown", "nothing", "right")
	handle := f.challenge(t, secret)
	refused("wrong", handle, "wrong")
	f.clock = f.clock.Add(challengeLifetime)
	refused("expired", handle, "right")

	f.clock = f.clock.Add(codeWindow)
	handle = f.challenge(t, secret)
	f.rows.challenges[string(hash(handle))].attempts = ChallengeAttempts
	refused("tried too often", handle, "right")
}

// ADR 0096: an account takes few wrong codes, from however many addresses and challenges, and right ones
// do not count.
func TestCodesAreLimitedPerAccount(t *testing.T) {
	f := newSessionFixture(t)
	f.rows.factors["admin"] = Factors{TOTP: true}
	_, token := f.create(t, NewToken{Kind: Personal, ExpiresAt: now.Add(7 * codeDay)})
	secret := token.Reveal()
	from := netip.MustParseAddr("198.51.100.0")
	try := func(code string) error {
		from = from.Next()
		_, _, err := f.sessions.CheckSecondFactor(t.Context(), f.challenge(t, secret), from, right(code))
		return err
	}
	for range 2 * codeAttempts {
		if err := try("right"); err != nil {
			t.Fatalf("right code = %v", err)
		}
	}
	wrong := func(times int) {
		t.Helper()
		for range times {
			if err := try("wrong"); !errors.Is(err, ErrSecondFactor) {
				t.Fatalf("wrong code = %v", err)
			}
		}
	}
	shutOut := func(longest time.Duration) {
		t.Helper()
		var limited RateLimitError
		if err := try("right"); !errors.As(err, &limited) || limited.RetryAfter > longest || limited.RetryAfter <= longest/2 {
			t.Fatalf("a right code = %v, %v", err, limited.RetryAfter)
		}
	}
	for range codeDayAttempts/codeAttempts - 1 {
		wrong(codeAttempts)
		shutOut(codeWindow)
		f.clock = f.clock.Add(codeWindow)
	}
	wrong(codeAttempts)
	shutOut(codeDay)
	f.clock = f.clock.Add(codeDay)
	wrong(codeAttempts)
}

// ADR 0096: a session opened without the factor ends as soon as the account has one to give; one that has
// none to give goes on, only to add it.
func TestOlderSessionsMeetTheRequirement(t *testing.T) {
	f := newSessionFixture(t)
	f.sessions.OfferSecondFactor()
	cookie, _, _ := f.signIn(t, NewToken{Kind: Personal})
	f.rows.factors["admin"] = Factors{Required: true}
	if session, err := f.sessions.Resume(t.Context(), cookie, client); err != nil || !session.SecondFactorDue {
		t.Fatalf("once required = %+v, %v", session, err)
	}
	for _, factors := range []Factors{{TOTP: true}, {Passkey: true, Required: true}} {
		f.rows.factors["admin"] = factors
		if _, err := f.sessions.Resume(t.Context(), cookie, client); !errors.Is(err, ErrNoSession) {
			t.Fatalf("with %+v = %v, want no session", factors, err)
		}
	}
	// A passkey is both factors: its session is never asked for more.
	secret, session, err := f.sessions.OpenWithPasskey(t.Context(), "admin", "key", client)
	if err != nil || secret == "" || session.SecondFactorDue {
		t.Fatalf("OpenWithPasskey() = %+v, %v", session, err)
	}
}

// ADR 0096: what closes between the two factors closes the sign-in.
func TestTheTokenIsCheckedAgainAfterTheSecondFactor(t *testing.T) {
	f := newSessionFixture(t)
	f.rows.factors["admin"] = Factors{TOTP: true}
	token, secret := f.create(t, NewToken{Kind: Personal})
	handle := f.challenge(t, secret.Reveal())
	if err := f.store.RevokeToken(t.Context(), token.ID, now, audit.Event{}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.sessions.CheckSecondFactor(t.Context(), handle, client, right("right")); !errors.Is(err, ErrSecondFactor) {
		t.Fatalf("with a revoked token = %v", err)
	}
	f.rows.challenges[string(hash("gone"))] = &storedChallenge{Challenge: Challenge{Hash: hash("gone"), UserID: "admin", TokenID: "gone", ExpiresAt: now.Add(time.Minute)}}
	if _, _, err := f.sessions.CheckSecondFactor(t.Context(), "gone", client, right("right")); !errors.Is(err, ErrSecondFactor) {
		t.Fatalf("with a deleted token = %v", err)
	}
}

// ADR 0052, ADR 0096: with an authenticator app a token no longer confirms an identity: a code does.
func TestReauthenticationWithACode(t *testing.T) {
	f := newSessionFixture(t)
	f.rows.factors["admin"] = Factors{TOTP: true}
	secret := f.mustSecret(t)
	_, session, err := f.sessions.CheckSecondFactor(t.Context(), f.challenge(t, secret), client, right("right"))
	if err != nil {
		t.Fatal(err)
	}
	f.clock = f.clock.Add(ReauthWindow)
	if err := f.sessions.Reauthenticate(t.Context(), session, secret, client); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("with the token = %v", err)
	}
	if err := f.sessions.ReauthenticateWith(t.Context(), session, client, right("wrong")); !errors.Is(err, ErrSecondFactor) || f.last().Action != "session.reauthRefused" {
		t.Fatalf("with a wrong code = %v, %+v", err, f.last())
	}
	if err := f.sessions.ReauthenticateWith(t.Context(), session, client, right("right")); err != nil || f.last().Action != "session.reauth" {
		t.Fatalf("with a code = %v, %+v", err, f.last())
	}
	broken := func(context.Context, string) (string, error) { return "", errStore }
	if err := f.sessions.ReauthenticateWith(t.Context(), session, client, broken); !errors.Is(err, errStore) {
		t.Fatalf("with a store down = %v", err)
	}
	for range signInAttempts {
		_ = f.sessions.Attempt(t.Context(), client)
	}
	var limited RateLimitError
	if err := f.sessions.ReauthenticateWith(t.Context(), session, client, right("right")); !errors.As(err, &limited) {
		t.Fatalf("past the limit = %v", err)
	}
	if _, _, err := f.sessions.CheckSecondFactor(t.Context(), "x", client, right("right")); !errors.As(err, &limited) {
		t.Fatalf("a challenge past the limit = %v", err)
	}
}

// ADR 0052: one's own credentials change with full access and a fresh proof of identity; a refusal is recorded.
func TestSensitiveChangesOfOnesOwn(t *testing.T) {
	f := newSessionFixture(t)
	_, open, _ := f.signIn(t, NewToken{Kind: Personal})
	_, narrow, _ := f.signIn(t, NewToken{Kind: Personal, Restrictions: Restrictions{Collections: []string{"articles"}}})
	if err := f.sessions.Sensitive(t.Context(), open, "x"); err != nil {
		t.Fatalf("Sensitive() = %v", err)
	}
	if err := f.sessions.Sensitive(t.Context(), narrow, "x"); !errors.Is(err, permission.ErrForbidden) || string(f.last().Detail) != `{"outcome":"refused","reason":"permission"}` {
		t.Fatalf("restricted = %v, %s", err, f.last().Detail)
	}
	f.clock = f.clock.Add(ReauthWindow)
	f.rows.fail = "append"
	if err := f.sessions.Sensitive(t.Context(), open, "x"); !errors.Is(err, ErrReauth) || !errors.Is(err, errStore) {
		t.Fatalf("stale, unrecorded = %v", err)
	}
}

// A failing store is reported, never taken for a refusal or a success.
func TestSecondFactorStoreFailures(t *testing.T) {
	for _, method := range []string{"factors", "challenge"} {
		f := newSessionFixture(t)
		f.rows.factors["admin"] = Factors{TOTP: true}
		secret := f.mustSecret(t)
		f.rows.fail = method
		if _, _, err := f.sessions.SignIn(t.Context(), secret, client); !errors.Is(err, errStore) {
			t.Errorf("SignIn() with %s failing = %v", method, err)
		}
	}
	for _, method := range []string{"try", "close", "create", "check"} {
		f := newSessionFixture(t)
		f.rows.factors["admin"] = Factors{TOTP: true}
		handle := f.challenge(t, f.mustSecret(t))
		f.rows.fail = method
		check := right("right")
		if method == "check" {
			check = func(context.Context, string) (string, error) { return "", errStore }
		}
		if _, _, err := f.sessions.CheckSecondFactor(t.Context(), handle, client, check); !errors.Is(err, errStore) || errors.Is(err, ErrSecondFactor) {
			t.Errorf("CheckSecondFactor() with %s failing = %v", method, err)
		}
	}
	f := newSessionFixture(t)
	f.rows.fail = "factors"
	if _, err := f.sessions.RequiresSecondFactor(t.Context(), "admin"); !errors.Is(err, errStore) {
		t.Errorf("RequiresSecondFactor() = %v", err)
	}
}

// ADR 0097: a password is one factor too. An account that needs a second one and has none enters with a
// password only when a code came with it, and then only to add a factor.
func TestAPasswordAndTheSecondFactor(t *testing.T) {
	f := newSessionFixture(t)
	f.sessions.OfferSecondFactor()
	ctx := t.Context()
	open := func(factors Factors, withCode bool) (Session, error) {
		f.rows.factors["admin"] = factors
		_, session, err := f.sessions.OpenWithPassword(ctx, "admin", "p1", client, withCode)
		return session, err
	}
	if s, err := open(Factors{}, false); err != nil || s.SecondFactorDue || !s.Principal.FullAccess() {
		t.Fatalf("without a second factor = %+v, %v", s, err)
	}
	if string(f.last().Detail) != `{"method":"password"}` {
		t.Errorf("event = %+v", f.last())
	}
	if _, err := open(Factors{Required: true}, false); !errors.Is(err, ErrFactorFirst) {
		t.Fatalf("required, none yet = %v", err)
	}
	if s, err := open(Factors{Required: true}, true); err != nil || !s.SecondFactorDue {
		t.Fatalf("with a code = %+v, %v", s, err)
	}
	var challenged ChallengeError
	if _, err := open(Factors{TOTP: true}, true); !errors.As(err, &challenged) {
		t.Fatalf("with an app = %v", err)
	}
	if _, s, err := f.sessions.CheckSecondFactor(ctx, challenged.Challenge, client, right("right")); err != nil || !s.Principal.FullAccess() {
		t.Fatalf("CheckSecondFactor() = %+v, %v", s, err)
	}
	if string(f.last().Detail) != `{"method":"password","second_factor":"authenticator"}` || f.last().Target != "p1" {
		t.Errorf("event = %+v", f.last())
	}
}

// ADR 0097: passwords are counted per email, however it is written, and right ones are not.
func TestPasswordsAreLimitedPerEmail(t *testing.T) {
	f := newSessionFixture(t)
	from := netip.MustParseAddr("198.51.100.0")
	try := func(email string) error {
		from = from.Next()
		return f.sessions.AttemptPassword(t.Context(), email, from)
	}
	for range passwordAttempts + 1 {
		if err := try("ada@example.test"); err != nil {
			t.Fatal(err)
		}
		f.sessions.PasswordAccepted(t.Context(), "ada@example.test", from)
	}
	for range passwordAttempts {
		if err := try(" Ada@example.test"); err != nil {
			t.Fatal(err)
		}
	}
	var limited RateLimitError
	if err := try("ada@example.test"); !errors.As(err, &limited) {
		t.Fatalf("one too many = %v", err)
	}
	if err := try("grace@example.test"); err != nil {
		t.Fatalf("another email = %v", err)
	}
	for range signInAttempts {
		_ = f.sessions.AttemptPassword(t.Context(), "grace@example.test", client)
	}
	if err := f.sessions.AttemptPassword(t.Context(), "linus@example.test", client); !errors.As(err, &limited) {
		t.Fatalf("a client with no attempt left = %v", err)
	}
}

// answer gives the right code to a challenge, which opens a session.
func (f *sessionFixture) answer(t *testing.T, challenge string) {
	t.Helper()
	if _, s, err := f.sessions.CheckSecondFactor(t.Context(), challenge, client, right("right")); err != nil || !s.Principal.FullAccess() {
		t.Fatalf("CheckSecondFactor() = %+v, %v", s, err)
	}
}

// ADR 0097: what the provider says is one factor, whatever the account has, before the second and after. A
// challenge that names no first factor opens nothing.
func TestSingleSignOnAndTheSecondFactor(t *testing.T) {
	f := newSessionFixture(t)
	f.sessions.OfferSecondFactor()
	ctx := t.Context()
	open := func(factors Factors) (string, Session, error) {
		f.rows.factors["admin"] = factors
		return f.sessions.OpenWithIdentity(ctx, "admin", "i1", client, time.Time{})
	}
	cookie, s, err := open(Factors{})
	if err != nil || s.SecondFactorDue || string(f.last().Detail) != `{"method":"sso"}` {
		t.Fatalf("without a second factor = %+v, %v, %s", s, err, f.last().Detail)
	}
	for name, factors := range map[string]Factors{"an app": {TOTP: true}, "a passkey, required": {Passkey: true, Required: true}} {
		f.rows.factors["admin"] = factors
		if _, err := f.sessions.Resume(ctx, cookie, client); !errors.Is(err, ErrNoSession) {
			t.Errorf("%s: the open session goes on: %v", name, err)
		}
		var challenged ChallengeError
		if _, _, err := open(factors); !errors.As(err, &challenged) {
			t.Fatalf("%s = %v", name, err)
		}
		f.answer(t, challenged.Challenge)
		if string(f.last().Detail) != `{"method":"sso","second_factor":"authenticator"}` || f.last().Target != "i1" {
			t.Errorf("%s: event = %+v", name, f.last())
		}
	}
	if _, s, err := open(Factors{Required: true}); err != nil || !s.SecondFactorDue {
		t.Fatalf("required, none yet = %+v, %v", s, err)
	}
	f.rows.factors["admin"] = Factors{TOTP: true}
	ok := f.rows.SaveChallenge(ctx, Challenge{Hash: hash("bare"), UserID: "admin", ExpiresAt: f.clock.Add(time.Minute)}, f.clock)
	if cookie, _, err := f.sessions.CheckSecondFactor(ctx, "bare", client, right("right")); ok != nil || !errors.Is(err, ErrSecondFactor) || cookie != "" {
		t.Fatalf("a challenge with no first factor = %q, %v", cookie, err)
	}
}
