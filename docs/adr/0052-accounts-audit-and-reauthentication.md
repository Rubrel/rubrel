# 0052. Administration of accounts, re-authentication and the audit log viewer

- Status: Proposed
- Date: 2026-12-14
- Deciders: Olivier
- Target version: MVP
- Refines: [0013](0013-permission-and-token-model.md), [0046](0046-admin-sessions-and-admin-app.md)

## Context

The services of ADR 0013 (roles, tokens, audit log) exist, but nothing exposes them: an account is made
with `rubrel admin`, and nobody can invite a colleague, edit a role, revoke a token or read the log
(F-USR-01, F-USR-03). F-USR-02 also asks for re-authentication before sensitive actions and for
passkeys.

## Decision

### The admin's own routes, for signed-in people only

- Account administration is served under `/api/v1/admin/`. It answers a **session** only: a request
  with a bearer token is refused, so no API, MCP or agent token manages accounts, whatever its owner
  holds. The routes are not capabilities (ADR 0014), are not in the public OpenAPI document, and may
  change, like `/api/v1/session`.
- Each route names the permission it needs, always with the `all` scope. Reading accounts and roles
  needs `users.read`, changing them `users.manage`, agent tokens `agents.manage`, and reading the log
  `audit.read`. A person's own profile, tokens and sessions need no permission.
- `audit` is a new resource of the ADR 0013 grammar, with the `read` action. Migration 0009 grants it to
  the site administrator. MCP and agent tokens can never hold it.

### What a session may change

- A change to accounts, roles or credentials needs a session with **full access**: opened with a
  passkey, or with a personal token that has no collection, action or network restriction. Such a
  session acts as its user, including the technical administrator's unrestricted role. A session opened
  with a restricted token stays narrowed, and can only read, sign out and revoke its own credentials.
- This relaxes ADR 0046, where no token session could create a token. So that a leaked token cannot
  outlive itself, **a token created from a token session never expires later than that token**.

### No privilege escalation

- Nobody gives a role, edits a role, or acts on an account (invite, sign-in code, disable, enable,
  revoke its tokens or sessions) unless they hold everything that role or account holds, field rules
  included.
- The unrestricted and agent flags of a role never change. An unrestricted role cannot be edited, and
  none can be created. A default role, or a role still assigned, cannot be deleted.
- **The last technical administrator cannot be removed.** Disabling an account or changing its roles
  is refused when it would leave no enabled account holding an unrestricted role among those that ever
  signed up (had a personal token or a passkey), or among those able to sign in today (a personal token
  neither revoked nor expired, or a passkey). The store checks it inside the transaction, after locking
  the unrestricted role, so that two administrators cannot remove each other at once. Revoking a token
  is not refused, since it may have leaked: `rubrel recover` gives access back.
- Nobody disables their own account or changes their own roles.
- An account is a person or an agent, set when it is created. An agent account holds agent roles only
  and never signs in (ADR 0016); a person never holds an agent role.

### Re-authentication

- A sensitive action (every change above, and creating a token) needs a proof of identity no older than
  10 minutes: signing in counts, and it is renewed with a full-access personal token of the same user
  (`POST /api/v1/admin/reauth`) or with a passkey (`POST /api/v1/admin/reauth/passkey`). A stolen session cookie therefore changes nothing by
  itself. Failures share the sign-in rate limit.
- A refusal for lack of re-authentication is a 403 carrying `Rubrel-Reauthenticate: required`.
- Revoking one's own token or session does not ask for it: it only takes access away.

### Invitations and recovery

- There is no outgoing mail yet. Inviting a person returns a **sign-in code** (`rbi_…`, 32 random
  bytes), shown once to the administrator, who passes it on. It works once, for 72 hours, and only its
  SHA-256 is stored. A new code replaces the previous one.
- The code is redeemed on the sign-in screen (`POST /api/v1/auth/invitation`) for a personal token of
  90 days, shown once. The same code gives access back to someone who lost theirs.

### Sessions

- Each session gets a public identifier, its method, address and browser name, so that a person can
  see their sessions and end any of them. Disabling an account ends its sessions.

### Audit

- Every change is written with its line in the same transaction.
- A token that calls the account routes is refused, and that too is recorded.
- A refused change or read is recorded under the action's name, with `outcome: refused` and the reason.
  Anonymous requests leave no line.
- The viewer filters by actor, action, target, period, category (sign-ins, publishing, accounts, AI)
  and refusals, newest first, by pages of 50.

### Passkeys

- WebAuthn goes through `github.com/go-webauthn/webauthn` (BSD-3-Clause), in `core/auth/passkeys`.
- They are **off unless `RUBREL_PASSKEY_ORIGIN` is set** to the origin people use, such as
  `https://cms.example.org`, or `http://localhost:8080` in development. The relying party is its host.
  Nothing is derived from a request's headers. Changing the host makes existing passkeys unusable.
- A passkey is added from a session with full access and a proof of identity under 10 minutes old.
  Discoverable credentials and user verification are required; no attestation is asked for.
- A challenge is stored under the hash of a random handle, answers one purpose (adding, signing in,
  confirming), is used once and expires after 5 minutes. An authenticator whose counter goes backwards
  is refused.
- Signing in with a passkey opens a session without a token: full access, 12 hours at most. It counts
  against the sign-in rate limit until it succeeds.
- A person sees and removes their passkeys; whoever may manage the account may remove them too.
  Removing one ends the sessions it opened. The last way in of the last technical administrator stays.

### Recovery

- The first passkey of an account comes with 10 **recovery codes**, shown once; they can be renewed.
  Only their SHA-256 is stored. Each works once, on the same field as a sign-in code, for a personal
  token of 90 days, and leaves an `accounts.recover` line. Removing the last passkey removes them.

## Consequences

- Whoever holds `users.manage` and everything an account holds can issue it a sign-in code, use it and
  act as that person. It gives them no permission they lacked, but the log would name the person. The
  code's creation is logged under the administrator, and its use with its address; the person's profile
  shows a pending code.
- No role receives permissions on a collection when it is created, although migration 0002 says so:
  until that is done, only the technical administrator can grant them.
- A person whose token expires and who has no passkey needs a new code from an administrator, or
  `rubrel recover <email>` on the server (technical administrators only).
- The invitation code is not matched by the gitleaks rule of `harness/gitleaks.toml`, which is a
  protected file: adding `rbi_` to it is left to the owner.
- Collection and schema changes are not yet written to the log by the content service, so the viewer
  cannot show them (F-USR-03). It is left to the content modelling work.
- Agent tokens are not rotated automatically yet (ADR 0013).
- A recovery code is as strong as the account: it must be kept like a password.
- Accounts, permissions, sessions and a migration are sensitive zones: human review required.
