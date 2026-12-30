# 0104. View types from Go, no approval in an MCP App, WebMCP when it ships

- Status: Proposed
- Date: 2026-12-30
- Deciders: Olivier. Prepared by an agent under his delegation to decide in the interest of users, security, reliability
  and quality; the status stays Proposed until he accepts it
- Target version: v1.0
- Source: `docs/specs/Rendering.md` (section 4), `docs/specs/Technical.md` (WebMCP, capabilities), F-IA-02, F-IA-03;
  ADR 0013, 0014, 0020, 0022, 0038, 0045, 0095
- Migration: none

## Context

Three items were left in lot U: the types of the `View` for front ends in TypeScript, approving a draft from an MCP App,
and WebMCP tools declared by a theme.

## Decision

### 1. The types of the view are generated from Go

`tools/viewschema` reads the Go type `core/render.View` and its comments, and writes
`sdk/typescript/schema/view.schema.json`. `tools/tsclient -types` writes `sdk/typescript/src/view.ts` from it. Both run in
`make generate`, so `make generate-check` fails when they are behind.

- The theme kit of the admin uses this type instead of its own copy: the demo theme's components are type-checked against
  what Go sends.
- A test holds every view of the rendering corpus against the schema.
- A Go type the generator does not know stops it.
- The schema accepts unknown properties: a front end must not break when a later version adds one.
- **No route serves a view.** A headless front end reads the REST API, and builds a view itself if it wants the block
  components of a theme. Serving views is a separate decision.

### 2. No approval in an MCP App

MCP Apps are an extension of the protocol (`io.modelcontextprotocol/ui`, specification of 2026-01-26), and version 1.9.1
of the Go SDK lets a server declare an extension. An app could then show a draft. **It is not built, because its approve
button could not be trusted**:

- An app calls a tool through its host, which sends it to our server with the same connection and the same token as the
  calls of the model. The server cannot tell a person's click from a call of the model.
- A tool can be marked for apps only (`visibility: ["app"]`). The host enforces that, not the server: any client with
  the token can call the tool. The specification says that a host may ask for the user's consent, not that it must.
- So an approval tool would let a token publish. ADR 0013 refuses this to every token (`Permission.ForbiddenToTokens`), and
  a prompt injection in a draft would be enough to use it.

The rule stays: a token writes drafts, and a person publishes in the admin, with their session and its confirmation.

**For later, if wanted**: an app that only shows the changes of a draft, with a link that opens its review screen in the
admin (`ui/open-link`). It needs `resources/read`, which `core/mcpserver` refuses today, and gives no new right.

### 3. WebMCP waits for browsers

A theme's form can be declared to the browser as a tool, with attributes on the form. ADR 0022 plans it for v1.0.
On 2026-12-30:

- The specification is a draft of a W3C Community Group (29 December 2026), not on the standards track.
- Chrome has it in an origin trial, extended to version 162, where it plans to ship a revised API; the older form stays in
  trial until 166 (chromestatus.com, feature 5117755740913664). A trial needs a token for each site, which expires.
- Mozilla's position is positive, and Apple's is opposed.

Nothing is built: attributes of an API that is being revised would be written in every theme. When a browser ships it without a
trial:

- The search form comes first: it reads published content only, and works without scripts.
- A theme names a capability, and Go writes the attributes from the registry's title, description and schema, so that a
  theme cannot describe a tool as something else. Only capabilities open to the public can be named.
- A form that writes (contact, sign-up) is never submitted by the agent alone, and keeps the protections of the form.

## Rejected options

- **Writing the types by hand**, as before: the copy in the theme kit already lacked `styles`.
- **The schema generator of Huma**: it marks every list as nullable and closes objects to new properties, which is not what
  the view does.
- **A one-time code shown in the admin and typed in the app**: the person must open the admin anyway, where the
  button is.

## Consequences

- A change of the view changes the SDK in the same pull request.
- The build of the image copies `sdk/`, which the admin's types now read.
- **Owner decisions**: whether the read-only app is worth opening `resources/read`; publishing the npm package (ADR 0095).
