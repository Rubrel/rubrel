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
0096 built the second step that every sign-in but a passkey goes through. This record decides passwords and
single sign-on (OpenID Connect), which organizations ask for so that an account is closed in one place.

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

### Single sign-on: who may use it

- **Off unless the operator names a provider**: `RUBREL_OIDC_ISSUER` and `RUBREL_OIDC_CLIENT_ID`, with
  `RUBREL_OIDC_CLIENT_SECRET` when the provider gives one. One provider. These are environment variables, unlike the
  switch of passwords, because whoever changes them decides who can enter as anyone: that is for the person who runs the
  server, and a mistake stops the start with its reason (ADR 0083).
- **An account is found by the issuer and the subject, never by the email.** Many providers let people choose an email,
  or give an old one to someone else. Each person links their account in their profile, with a fresh proof of identity;
  an administrator can remove the link.
- Someone whom no account is linked to is refused. With `RUBREL_OIDC_CREATE_ACCOUNTS=true` they get an account, if the
  provider gives a **verified email that no account has** and at least one role. An email that an account has is refused,
  with the way to link it.
- `RUBREL_OIDC_ROLES_CLAIM` and `RUBREL_OIDC_ROLES` (`value=role; value=role`) let the provider decide some roles. Those
  roles follow the claim at each sign-in, a missing claim meaning none (providers omit empty ones); other roles stay as
  given on the site. Agent roles are never given, and the last technical administrator keeps theirs.
- **The provider is one factor.** Its sign-in goes through `Sessions.admit` (ADR 0096), so an account with an
  authenticator app gives its code, and one whose role needs a second factor and has none adds it first. What the
  provider says of its own second factor (`amr`, `acr`) is not trusted, as each writes it differently.

### Single sign-on: the protocol

- Authorization code flow with PKCE (S256), a state, a nonce, and discovery. The signature, issuer, audience,
  authorized party, dates and nonce of the identity token are verified; `none` and symmetric algorithms are refused. The
  library is `github.com/coreos/go-oidc/v3` (Apache-2.0) with `golang.org/x/oauth2` (BSD-3-Clause) and
  `github.com/go-jose/go-jose/v4` (Apache-2.0): the ones Kubernetes and Dex use. Writing the checks of signed tokens by
  hand is how they go wrong.
- **An answer serves only the browser that asked.** The state goes through the provider; a second random value, the
  handle, stays in the tab, and the request is stored under the hash of both, for 10 minutes and one use. No cookie is
  added. The provider sends people back to `/admin/`, where the admin takes the code out of the address before anything
  else, then posts it.
- Every request to the provider goes through `core/outbound`, over https, without redirects. `RUBREL_OUTBOUND_NETWORKS`
  opens a provider on a private network. A provider that is down closes its own way in and nothing else: it is first
  asked when someone presses the button, and its description is kept for a day.
- **No access or refresh token is stored**, and `offline_access` is refused in the configuration.
- `max_age` asks for a sign-in of less than 10 minutes, and the time the provider gives (`auth_time`) is the one that
  sensitive actions count from (ADR 0052).

### Audit

`session.signIn` says `"method": "sso"`. `session.ssoRefused` has the reason. `accounts.ssoLink` and
`accounts.ssoCreate` keep the issuer and subject, and the roles given: after `accounts.ssoUnlink`, only the log says which
account of the provider it was. `roles.ssoAssign` is written when roles change. For passwords: `accounts.passwordsOn`, `accounts.passwordsOff`, `accounts.passwordSet`, `accounts.passwordReset`,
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
| The provider, or an administrator of it, is hostile or taken over | The second factor of Rubrel; no link by email, so it opens only linked accounts; no agent role | It signs in as any linked account without a second factor, and with a role mapping it gives those roles. Map administrators' roles only if the provider is as well kept as the server |
| An answer is stolen, replayed or slipped into someone else's browser (login CSRF) | State and handle, one use, 10 minutes, PKCE, nonce; a sign-in cannot serve as a link, nor for another account | |
| Someone creates an account at the provider with a colleague's email | Accounts are never found by email | |
| Another client's token is used here | Audience and authorized party | |
| Someone fills the table of requests by starting sign-ins | A row is small, forgotten after 10 minutes, and asks nothing of the provider. As for passkeys, starting is not limited: only answers are, 10 per 15 minutes per address | A flood is for the proxy to stop |
| Requests are sent inside the network through the provider's addresses | The guard of `core/outbound`; the issuer comes from the environment | |
| Text in the return address deceives (`error_description`) | It is not shown | |
| Someone at an open computer signs in again, the provider asking nothing | `max_age`, and `auth_time` counts | **A provider that ignores `max_age` and gives no `auth_time` counts as a proof made now** |
| A person leaves the organization | The provider refuses them at the next sign-in | A session already open lives up to 12 hours, and their passkeys and tokens stay: disable the account |

## Alternatives

- **An environment variable.** Out of reach of the people who decide, and not in the log.
- **bcrypt** cuts passwords at 72 bytes and is cheaper to attack on graphics cards. **scrypt** is sound, but Argon2id is
  what the specification asks for.
- **Asking Have I Been Pwned.** A better list, and a request to a third party each time someone chooses a password.
- **Locking the account until an administrator opens it.** Anyone who knows an email could lock it.
- **A strength meter.** A library of 400 kB or a false sense of measure. The help text suggests a few words together.
- **Always a second factor with a password.** Safest, and the choice per role allows it. Not imposed on roles that manage
  nothing: the site would turn away its occasional authors, or share accounts.

- **Linking by verified email.** Convenient, and the usual way accounts are taken over: "verified" is the provider's word.
- **SAML**, or several providers. Not asked for; providers of organizations speak OpenID Connect.
- **Trusting `amr` to skip the second factor.** Fewer codes for teams whose provider already asks for one. Left to the
  owner: it would be one more variable, naming the values to trust.
- **A callback route on the server.** The code would reach the access logs of proxies in the same way, and the route
  would need its own cookie to know the browser.

## Consequences

- `POST /api/v1/auth/methods` says `{"passkeys": ..., "passwords": ..., "sso": ...}` to anyone: a visitor learns whether the site
  has passwords and the name of its provider, not whether an account has one.
- `rubrel recover` also removes the password and the links to the provider.
- An account that has only single sign-on cannot confirm its identity again after 10 minutes: its owner signs in again,
  or adds a passkey. Such accounts are not counted among the administrators who can sign in when passwords are turned
  off, because a provider that stops would leave nobody.
- Changing the issuer keeps the old links, which open nothing; each person removes theirs and links again.
- Migrations 0030 (passwords) and 0031 (single sign-on) are reversible: `down` removes what they added and the sessions
  it opened.
- The French of the ways to sign in is a second chunk beside the one of ADR 0103, fetched at the same time: together they
  no longer fit its size budget, which stays.
- Erasing a person (ADR 0101) deletes their password and links, and puts the pseudonym in place of the subject in the
  log, for links removed earlier too. The issuer stays: it names the site's provider, not a person.
- Authentication and a migration are sensitive zones: human review required.
