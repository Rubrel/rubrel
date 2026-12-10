# 0013. Permission and token model

- Status: Proposed (Olivier's review)
- Date: 2026-12-10
- Target version: MVP (to be validated by the POC)
- Source: `docs/specs/Technical.md`, `Technical security` and `Data model`; roles in `docs/specs/Vision-and-functional.md`; ADR 0014 and ADR 0016

## Context

Permissions are set per collection, per field and per action (F-USR-01), for five default roles that can be modified:

- technical administrator;
- site administrator;
- managing editor;
- editor;
- AI agent.

Every entry point (admin, API, MCP, agents, WebMCP) goes through one service layer and one capability registry (ADR 0014). Agents act with a dedicated role and can never publish or delete (ADR 0016). The target is OWASP ASVS level 2, deny by default.

## Decision

### Permissions

- **Format.** A permission is `<resource>.<action>`, with an optional scope:
  - **resources:** `entries:<collection>`, `assets`, `terms:<taxonomy>`, `users`, `settings`, `schema`, `extensions`, `agents`;
  - **actions:** `read`, `create`, `update`, `publish`, `delete`, `manage`;
  - **scopes:** `own` (only entries the actor authored) or `all`.
- **Field rules.** They restrict, per role, which fields can be read and which can be written. A field without a rule follows its collection's permission. A field hidden from reading is removed from responses, filters, sort keys, search results, AI prompts and exports alike.
- **Capabilities.** Each capability (ADR 0014) declares the permission it needs. The service layer checks it before the handler runs. It also filters the output after the handler, so an interceptor or a filter (ADR 0017) cannot widen what is returned.
- **Deny by default.** No permission means no access. There is no wildcard that grants future collections automatically, except for the technical administrator role.
- **Roles.**
  - Roles are named sets of permissions plus field rules. The five default roles are seeded and can be edited.
  - A user has one or more roles on a site. Their effective permissions are the union of those roles.
  - No role can grant what its editor does not hold.
- **Evaluation.**
  - Permission sets are compiled once per role version and cached (ADR 0012, object layer).
  - A check costs a map lookup, never a query.
  - Changing a role bumps its version, which takes effect on the next request.

### Tokens

| Kind | For | Form | Lifetime |
| --- | --- | --- | --- |
| Session | Admin users | Secure, HttpOnly, SameSite=Lax cookie, server-side session in Valkey | Sliding, revocable; re-authentication before sensitive actions |
| Personal access token | API and MCP on behalf of a user | Opaque secret, scoped | Expiry required (max 1 year), revocable |
| Agent token | One site agent (ADR 0016) | Opaque secret bound to the agent's dedicated role | Expiry required, rotated automatically |
| Public read token | Headless front ends | Opaque secret limited to `read` on published content | Revocable |

- **Format.** A token is `rbl_<kind>_<random>`, where the random part is 32 bytes from `crypto/rand`, base32-encoded. The recognizable prefix lets gitleaks and GitHub secret scanning detect leaks. The token is shown once. Only its SHA-256 hash is stored, with a short display prefix.
- **Scope.** A token's scope is a subset of its owner's permissions, computed on every request rather than copied at creation. Removing a permission from a user therefore immediately removes it from all of their tokens.
- **Restrictions.** Tokens can be limited to specific collections, actions, IP ranges and an expiry. MCP and agent tokens can never hold `publish`, `delete`, `users`, `settings`, `schema` or `extensions`. The token service refuses these, whatever the owner holds.
- **Rate limits.** They apply per token and per IP (Technical.md). Failed authentications are counted per IP and per account, with progressive lockout.

### Audit

Every write, permission change, token creation, use of a token from a new IP, and refused access to a sensitive capability goes to the append-only `audit_log`, with:

- the actor (user, token or agent);
- the capability;
- the target;
- the request ID.

## Rejected options

- **Attribute-based policies in a policy language (OPA/Rego, Cedar):** powerful, but another language to audit and to make generated authorization tests cover. Role sets with field rules cover the specified needs. The evaluation code is kept behind an interface, so a policy engine can come later if needed.
- **JWT access tokens:** stateless, but hard to revoke immediately, and they invite storing permissions in the token. Opaque tokens checked against the database (cached) are simpler and revocable.
- **Copying permissions into tokens at creation:** tokens would outlive their owner's permission changes.

## Consequences

- **Authorization matrix.** The Harness.md gate generates tests for every route, MCP tool and capability × every default role × own/all scope. It checks permissions and field-level filtering in responses.
- **Sensitive zone.** Permissions and tokens are a sensitive zone (AGENTS.md): changes need human review, and coverage there must reach 90% (`harness/coverage.txt`).
- **Semgrep.** A rule for capabilities without a declared permission comes with the registry code. It completes the security gate added in the harness.
- **To validate in the POC:**
  - the cost of field-level filtering on list responses;
  - the token prefix once the domain and brand are confirmed (ADR 0035).
