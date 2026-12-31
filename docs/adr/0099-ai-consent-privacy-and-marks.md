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

### Effects

- **AI only suggests.** A result is a row of `ai_suggestions` with the value it would replace, kept with who asked,
  the provider, the model and who decided. Approving it goes through the content or media service like the
  person's own edits, with that person's permissions. For an entry that is a new draft revision, never a
  publication; its author is `ai`, with the suggestion as its reference, and the audit line names the person. A
  file has no draft: its alternative text changes at once, as when the person types it.
- **Stale is decided on the value**, not on the revision. When the text the suggestion would replace is no longer
  the one it was made for, it is refused and dropped. An edit elsewhere in the entry does not lose it.
- **A person can only ask for what they may change**, about what they may read: hidden fields are not sent. Next
  to an entry with fields hidden from someone, that person sees only the suggestions they asked for.
- One suggestion waits per task and target: a newer one replaces it. Those that were not approved are deleted
  after 30 days; the approved ones stay, as the record of what AI wrote, until
  the entry or the file is deleted for good.
- **When a person is erased** (ADR 0101), a pseudonym takes their place in the approved suggestions and in those others
  asked for: what was approved is the text of the entry, which stays. What they asked for and nobody approved is
  deleted, and their requests under way are stopped.
- Asking, approving and rejecting are for signed-in people, not for API tokens or agents.

- **Tasks that rewrite an entry in place** (translation, proofreading) send its title, the texts of its documents
  and its search fields, numbered. Formatting, links and line breaks inside a text become numbered tags that
  stand for them: the model can move them and never sees an address. An answer that lost or made up a text or a
  tag is refused. The other text fields of the collection's model are not sent, as nothing tells a sentence from
  a code in them; nor are the fields all translations share. One request takes 24,000 bytes of texts at most.

- **Classification** chooses among the terms the site has, in the language of the entry, and adds them to those
  the entry holds. An answer with another term, or another name for one, is refused. A field for one term is left
  alone once it has one. A classification offers its first 100 terms, in its own order.

### Marks

- **Generation is told apart from routine help.** Proofreading, translation and classification are assistance;
  a text, summary or description written by a model is generated. Both are recorded, and only the second carries
  the public mark.
- **Marks are data of the entry**, in the core field `_ai`: what was written (a field such as `seo.description`,
  or a block), when, by which model, from which suggestion. So they are part of each revision, published with
  it, and restored with it. A write that does not mention the field keeps it.
- **A person removes a mark** when they rewrote the text. The software cannot tell a rewrite from a comma, so it
  asks. The history keeps the revision AI wrote.
- **Shown** in the admin with the asterism, and on public pages as `<meta name="ai-generated">` and as
  `digitalSourceType` in the JSON-LD. The Markdown of a page says it when the mark concerns text shown there. A
  site can turn this off, for example when a person reviews and takes responsibility for the text. The record
  stays, and the content API still gives `_ai` to who may read the entry.
- An alternative text belongs to a file, used by many pages: its mark is the approved suggestion, shown on the
  file's page in the admin, and is not in public pages.
- The attribute on the HTML of a block comes with the first task that writes blocks. None does yet.
- C2PA marks on images belong to lane R: this layer generates no image.

## Consequences

- An administrator does three things before the first suggestion: add a provider, set a key, agree.
- The record of consents keeps a user's identifier after the account is gone, like the audit log.
- This records what the site agreed to. It is not legal advice, and not a data processing agreement.
