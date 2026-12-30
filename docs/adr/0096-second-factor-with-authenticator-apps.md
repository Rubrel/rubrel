# 0096. A second factor with authenticator apps, and who needs one

- Status: Proposed
- Date: 2026-12-30
- Deciders: Olivier, who delegated the choices of lane E (authentication) to the agent that wrote this ADR
- Target version: MVP
- Refines: [0046](0046-admin-sessions-and-admin-app.md), [0052](0052-accounts-audit-and-reauthentication.md)

## Context

F-USR-02 asks for sign-in "by passkey, password + 2FA, or SSO (OIDC)". The build signs in with passkeys and with
personal tokens (ADR 0046, 0052). A passkey is already two factors: a device one holds, and the finger, face or code
that unlocks it, and it cannot be phished. A token is one factor: whoever reads it enters. Passwords and OIDC, which
come next, are first factors of the same kind. They need one second step, designed once.

## Decision

### The model

- **Passkeys stay the primary sign-in** and never ask for a second factor.
- The second factor of every other sign-in is a code of an **authenticator app** (TOTP, RFC 6238: SHA-1, 6 digits,
  30 seconds, which is what every app reads), or a **recovery code** of ADR 0052 in its place.
- A right first factor no longer opens a session by itself. `POST /api/v1/session` answers `{"challenge": "..."}` and
  no cookie; `POST /api/v1/auth/second-factor` takes the challenge and a code and opens the session. A challenge is kept
  under the hash of a random handle, lasts 5 minutes, takes 5 codes and is used once. One function,
  `Sessions.admit` in `core/auth`, decides this, for passwords and OIDC too.
- API and MCP requests with a bearer token are not challenged: a program has no phone. A token's reach is limited by
  its scope, its networks and its expiry (ADR 0013).

### Who needs one

| The account has | Its role does not need one | Its role needs one |
| --- | --- | --- |
| nothing | signs in with the token | can only add a passkey or an app |
| a passkey | signs in with either | signs in with the passkey, or the token and a recovery code |
| an authenticator app | token, then a code | token, then a code |

- A role needs a second factor when it is unrestricted or holds `schema.manage`, `users.manage`, `settings.manage` or
  `privacy.manage` (ADR 0101). A choice per role, on the page of the role, overrides that rule either way
  (`roles.second_factor`, null by default). Changing it takes `settings.manage`, a fresh proof of identity, and holding everything the role holds, so that nobody
  lowers the protection of an account above their own. Agents never sign in and have no such choice.
- "Can only add one" is a list of routes that a session may call before that. Everything else is refused, routes
  written later included.
- The requirement is read with each request, not kept in the session: it applies at once when a role or a choice
  changes.
- It is **not applied where nobody could comply**: a server with neither `RUBREL_SECRET_KEY` (apps) nor
  `RUBREL_PASSKEY_ORIGIN` (passkeys) signs in as before, and says so in its log when it starts.

### Adding, replacing, losing an app

- Adding an app takes full access and a proof of identity under 10 minutes old, like a passkey. The server draws 160
  random bits and shows them once, as a QR code and as text. The app is in use only after it shows a right code, within
  15 minutes. The one in use before keeps working until then.
- The first factor of an account, passkey or app, comes with 10 recovery codes; adding an app ends the account's other
  sessions. For an account with an app, a recovery code works only as the second step. It no longer signs in on its own.
- The last factor of an account whose role needs one cannot be removed by its owner: replace it. Someone who may manage
  the account may remove the app of a person who lost it, which ends that person's sessions.
  `rubrel recover <email>` on the server removes every factor and session of a technical administrator.
- An account with an app confirms its identity before a sensitive action (ADR 0052) with a code or a passkey; its token
  no longer does.

### Codes

- A code is accepted for the current 30 seconds and one step either side. The step of an accepted code is recorded in
  the same statement that checks it is newer than the last one: a code works once, even sent twice at the same moment,
  and never after a later one.
- Wrong codes count against the address (10 per 15 minutes, as for sign-in) and against the account (5 per 15 minutes,
  30 per day), in the shared limiter of ADR 0083. With 3 valid codes in a million at any time, 30 tries a day succeed
  once in about thirty years of attack without a pause, by someone who already has the token. Only who gave the first
  factor reaches these counters, so nobody else can lock an account out.
- Every refusal of a second step reads the same: wrong code, used code, expired or unknown challenge.

### Secrets at rest

- The secret of an app is sealed with AES-256-GCM under a key derived from `RUBREL_SECRET_KEY` with HKDF-SHA-256 and a
  label of its own, with a random nonce per record and the account's identifier as associated data: a secret copied to
  another account's row does not open. It is never returned after the screen that adds it, and never logged. Recovery
  codes and challenges are stored as SHA-256 of random values of 160 bits or more.
- Without the key no app can be added. If the key is lost or changed after some were, their codes are refused (the log
  says why) and recovery codes still work: the account does not fall back to one factor.

### Libraries

- TOTP is thirty lines over the standard library (`crypto/hmac`, `crypto/hkdf`), tested against the RFC's vectors. No Go
  dependency is added.
- The QR code is drawn in the browser by [`uqr`](https://github.com/unjs/uqr) 0.1.3 (MIT, no dependency, 3.6 kB
  compressed, fetched when an app is added): the secret reaches no other service. It is an inline SVG, so the admin's
  content security policy does not change.

### Audit

`session.signIn` names the second factor that was used. `session.secondFactorRefused`, `session.reauthRefused`,
`accounts.secondFactorAdd`, `accounts.secondFactorRefused` (a wrong first code), `accounts.secondFactorRemove`,
`accounts.recoveryCodes`, `roles.secondFactor` and `accounts.recoverOnServer` are written with their change, or with
their refusal. They hold no code and no secret.

## Threat model

| Threat | Answer | What is left |
| --- | --- | --- |
| A token leaks (a file, a log, a shell history) | It does not open the admin of an account with an app, or of one that needs a second factor and has a passkey | It still works on the API, within its scope and until it is revoked |
| A token leaks before its owner added a factor | Adding one is logged, and ends the other sessions, so the owner notices | The thief can add their own: the first to come wins. An administrator removes it; `rubrel recover` does for the last one. **Add a factor right after the first sign-in** |
| Codes are guessed | The limits above, per account and per address, shared between instances | About 1 chance in 11,000 per day of attack for who has the token; every try is logged |
| A code is read over the shoulder or replayed | One use, 90 seconds at most | |
| A person is led to a false site (phishing) | Passkeys are bound to the origin | A code typed on a false site can be relayed at once: TOTP does not stop it, which is why passkeys come first |
| The database is copied | App secrets are sealed; codes, tokens and handles are hashes | With the database **and** `RUBREL_SECRET_KEY`, secrets open: keep the key out of the backups of the database |
| Someone writes to the database | A sealed secret is bound to its account | Such a person can remove a factor or change a role anyway |
| A session cookie is stolen | Adding, removing and renewing ask for a fresh proof, which the token of an account with an app no longer gives | The session is usable until it ends, as in ADR 0046 |
| An account is locked out on purpose | The counter per account is reached only after the first factor | Whoever has the token can use it up; the passkey and the person's open sessions still work |
| Accounts are enumerated | A challenge exists only after a right first factor; refusals read the same | |
| An administrator lowers the requirement | `settings.manage`, a fresh proof, a role they hold in full, and a line in the log | |

## Alternatives

- **A second factor for everyone.** Safest, and it turns away occasional authors for little gain. The choice per role
  allows it.
- **SHA-256 or 8 digits.** Several common apps ignore the parameters and show codes that never match.
- **Codes by mail or SMS.** No mail is sent yet, and SMS is the weakest of the three.
- **`pquerna/otp`** (Apache-2.0) would bring a barcode library with it for thirty lines of code.
- **A site-wide switch.** It says less than a choice per role, and hides who is exempt.

## Consequences

- **After the upgrade, administrators are asked for a second factor** at their next request, on a server that offers
  one: their open sessions can only add it. Set `RUBREL_SECRET_KEY` first to let them use an app. Work in progress in an
  open editor is not saved until the factor is added in another tab.
- `RUBREL_SECRET_KEY` now protects webhook secrets and authenticator apps. Its loss costs both; it is not rotated yet.
- Clocks matter: a server more than a minute off refuses right codes.
- The authorization matrix is unchanged: the account routes are neither capabilities nor in the OpenAPI document. Their
  refusals are tested in `core/auth/accountshttp`, `core/auth/totp` and `core/server`.
- Migration 0024 is reversible: `down` removes the apps, and codes are no longer asked for.
- Authentication, permissions and a migration are sensitive zones: human review required.
