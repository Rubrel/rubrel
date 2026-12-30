# 0097. Passwords and single sign-on, off by default

- Status: Proposed
- Date: 2026-12-30
- Deciders: Olivier, who delegated the choices of lane E (authentication) to the agent that wrote this ADR
- Target version: MVP
- Refines: [0052](0052-accounts-audit-and-reauthentication.md),
  [0096](0096-second-factor-with-authenticator-apps.md)

## Context

F-USR-02 asks for "password + 2FA" beside passkeys and SSO. Some teams cannot use passkeys: shared or old computers,
browsers without them, habits. A password is the weakest way in: it is reused, guessed and typed on false sites. ADR
0096 built the second step that every sign-in but a passkey goes through. This record decides passwords; single sign-on
(OIDC) is added to it with its code.

## Decision

### Who has them

- **A site has no passwords until someone turns them on**, in the admin under the roles ("Signing in"). It takes
  `settings.manage` and a fresh proof of identity. There is no environment variable: the choice is logged, and applies to
  every instance at once.
- Turned off, passwords open nothing and the sessions they opened end; the check is in the statement that reads a
  session. The hashes stay, for a site that turns them on again. It is refused (409) when no technical administrator
  could sign in afterwards.
- Each person chooses their own, in their profile. Nobody chooses or sees someone else's: an administrator can remove
  it, or give a sign-in code.

### Signing in

- `POST /api/v1/auth/password` takes an email and a password. It opens a session, or answers with the challenge of ADR
  0096. An account whose role needs a second factor and that has none is refused, with the reason: whoever guessed the
  password would add a factor of their own. That person signs in with a token or a code to add one.
- **A refusal reads the same** for an unknown email, an account without a password, a disabled one and a wrong
  password. An email with no password is checked against a decoy hash, so that it also takes the same time.
- Wrong passwords count against the address (10 per 15 minutes, as for tokens) and against the email, known or not (10
  per 15 minutes, 100 per day), in the shared limiter of ADR 0083. A right one gives its attempt back. This is what
  "progressive lockout" means here: a pause that ends by itself, not an account to unlock.
- A password also confirms identity before a sensitive action, for an account without an authenticator app.

### Choosing and resetting

- **12 characters or more**, not among the 1,250 most used ones of that length (from the list of the UK National Cyber
  Security Centre, embedded: nothing is sent anywhere). No kind of character is required and nothing expires, as NIST SP
  800-63B advises. At most 1,024 bytes. Accents typed on another system are the same password (Unicode NFC).
- There is no "forgot my password" mail, since Rubrel sends none. A **sign-in code** given by an administrator, or a
  recovery code, chooses a new password (`POST /api/v1/auth/password/reset`). It is the code of ADR 0052, used once. With
  an authenticator app, its code is still asked for. A password that is refused does not use the code up.
- Choosing a password ends the other sessions of the account. A new password is a new row, and sessions and challenges
  refer to the row that opened them: the database ends them with it.

### The hash

- **Argon2id, 32 MiB, 2 passes, 1 thread**, a salt of 16 random bytes and a key of 32, written in the usual
  `$argon2id$v=19$m=32768,t=2,p=1$...` form. It takes about 46 ms on an Apple M5 Pro, and an estimated 80 ms on a small
  server. That is above the OWASP minimum (19 MiB, 2 passes).
- Two hashes at a time per instance, so 64 MiB at most: the container of the demonstration has 128 MiB for Go. Others
  wait, and leave the queue when their client does.
- A hash made with other parameters is checked with its own, then made again at the next sign-in. Parameters read from
  the database are bounded before they are used.
- `golang.org/x/crypto` (BSD-3-Clause), until now an indirect dependency, becomes a direct one. The comparison is
  constant-time.

### Audit

`accounts.passwordsOn`, `accounts.passwordsOff`, `accounts.passwordSet`, `accounts.passwordReset`,
`accounts.passwordRemove`, `session.passwordRefused` and `session.redeemRefused`; `session.signIn` says
`"method": "password"`. A refused sign-in names the account when there is one: the log is for administrators. The email
that was typed is not kept, because people type passwords in the wrong field.

## Threat model

| Threat | Answer | What is left |
| --- | --- | --- |
| A password is guessed online | Limits per email and per address, the list of common ones, 12 characters | 100 tries a day on an account; each is logged |
| Passwords leaked elsewhere are tried | The same limits; the second factor for whoever has one or needs one | **An editor who reuses a leaked password and has no second factor.** Require one for the role (ADR 0096) before turning passwords on |
| The database is copied | Argon2id, a salt each | Weak passwords fall in time: end them by choosing new ones |
| Accounts are enumerated | One answer, one duration, limits on unknown emails too. A test compares the durations | The duration of a database read (under a millisecond) differs |
| Someone blocks a colleague on purpose by failing with their email | The pause lasts 15 minutes, and passkeys, tokens and open sessions are not concerned | A determined person can keep password sign-in blocked for one email. It is the price of limiting guesses from many addresses |
| The server is kept busy hashing | The limits come before the hash; two at a time | Many addresses can slow password sign-in down, not the site |
| Phishing | A passkey resists it | A password and a code can be relayed at once: passkeys stay the primary sign-in |
| A stolen session chooses a password | A fresh proof of identity | |
| A sign-in code is intercepted | 160 random bits, one use, its expiry, and the authenticator app when there is one | As in ADR 0052: whoever holds the code of an account without an app enters |

## Alternatives

- **An environment variable.** Out of reach of the people who decide, and not in the log.
- **bcrypt** cuts passwords at 72 bytes and is cheaper to attack on graphics cards. **scrypt** is sound, but Argon2id is
  what the specification asks for.
- **Asking Have I Been Pwned.** A better list, and a request to a third party each time someone chooses a password.
- **Locking the account until an administrator opens it.** Anyone who knows an email could lock it.
- **A strength meter.** A library of 400 kB or a false sense of measure. The help text suggests a few words together.
- **Always a second factor with a password.** Safest, and the choice per role allows it. Not imposed on roles that manage
  nothing: the site would turn away its occasional authors, or share accounts.

## Consequences

- `POST /api/v1/auth/methods` says `{"passkeys": ..., "passwords": ...}` to anyone: a visitor learns whether the site has
  passwords, not whether an account has one.
- `rubrel recover` also removes the password.
- Migration 0030 is reversible: `down` removes the passwords and the sessions they opened.
- OIDC, the other half of F-USR-02 that remains, goes through the same `Sessions.admit`.
- The French of the ways to sign in is a second chunk beside the one of ADR 0103, fetched at the same time: together they
  no longer fit its size budget, which stays.
- Authentication and a migration are sensitive zones: human review required.
