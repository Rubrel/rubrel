# 0099. AI: consent, privacy and marks of what AI produced

- Status: Proposed
- Date: 2026-12-30
- Deciders: Olivier delegated the choices of lane O; they are proposed here for his review
- Target version: v1.0
- Refines: [0016](0016-site-agents-dedicated-role-mandatory-draft-log.md), [0024](0024-ai-act-art-50-ai-traceability-per-entry-and-block.md)
- Goes with: [0098](0098-ai-providers-keys-tasks-jobs-and-budgets.md)

## Context

F-IA-05 forbids sending data to a provider the administrator has not configured and accepted. F-IA-02 asks for a
diff to approve before any effect. ADR 0024 asks for traceability per entry and per block (AI Act, article 50).

## Decision

### Consent

- **Off by default, per site and per provider.** A new site has no provider. Adding one, with its key, sends
  nothing: the consent is a separate act, in which nothing is ticked in advance.
- **It names the data**: the text of entries, the files of the media library, or both. A call that carries a
  class the consent does not name is refused before it is sent. Accounts, e-mail addresses, tokens and the audit
  log belong to no class, and no code path can send them.
- **It names the destination.** It is given for the address on screen, and refused if that changed meanwhile.
  Moving the provider ends it.
- **It is recorded**: who, when, for which provider and address and which classes, in `ai_consents`. A record is
  ended and never deleted, and outlives the provider. Giving and revoking are audit lines too.
  When a person is erased, their pseudonym takes their place in the record (ADR 0101).
- **Revoking is immediate** and asks for no new proof of identity. The consent is read from the database before
  each request, never from a cache, so no request starts afterwards. One already under way cannot be called back
  from the provider; its result is discarded.
- **Even the connection test needs it.** The test only lists models, but it tells the provider the site exists.
- The screen says that content may itself name people, and that the contract with the provider must allow it: the
  product cannot know what an entry says.

### Effects (next pull requests of the lane)

- **AI only suggests.** A result is a suggestion with the value it would replace. A person who may make the change
  approves it; it then goes through the same service as their own edits, as a draft revision, never published
  by itself. A suggestion whose base changed is refused as stale.
- A person can only ask for what they may read: hidden fields are not sent.

### Marks (next pull requests of the lane)

- **Generation is told apart from routine help.** Proofreading, translation and classification are assistance;
  a text, summary or description written by a model is generated. Both are recorded, and only the second carries
  the public mark.
- **Per entry and per block**, stored with the revision, shown in the admin with the asterism and the `assist`
  colour, and exposed in the page's markup, its Markdown and its JSON-LD. A site can turn the public mark off,
  for example when a person reviews and takes responsibility for the text; the record stays.
- C2PA marks on images belong to lane R: this layer generates no image.

## Consequences

- An administrator does three things before the first suggestion: add a provider, set a key, agree.
- The record of consents keeps a user's identifier after the account is gone, like the audit log.
- This records what the site agreed to. It is not legal advice, and not a data processing agreement.
