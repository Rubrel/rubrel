# Connecting an MCP client

Rubrel serves the Model Context Protocol (F-IA-03, [ADR 0045](adr/0045-mcp-server-surface.md)) at `/mcp`: an AI
client reads entries and writes drafts, with the permissions of an API token. It can neither publish nor
delete.

## 1. Turn it on

The server is off by default. It needs API tokens, so it cannot run with `RUBREL_API_UNAUTHENTICATED=allow`.

```sh
export RUBREL_DATABASE_URL=postgres://…
RUBREL_MCP=on rubrel serve
```

| Variable | Meaning |
| --- | --- |
| `RUBREL_MCP` | `on` serves `/mcp`. Empty (default) serves nothing there. |
| `RUBREL_MCP_ALLOWED_ORIGINS` | Comma-separated web origins allowed to call it, such as `https://app.example`. Empty (default): a request carrying an `Origin` header is refused. Desktop and command-line clients send none. |

Turning it on lets the AI provider behind each client receive the content its token can read.

## 2. Get a token

`rubrel admin <email>` prints the first administrator's personal token, once (valid 90 days). Keep it in a
secret store or an environment variable, never in a file of your repository.

```sh
export RUBREL_TOKEN="$(rubrel admin you@example.com)"
```

The client may do what the token permits, within these rules:

- publish, delete, settings, users, schema, extensions and custom styles are never available;
- a role's hidden fields are neither returned nor described, and its read-only fields are not written;
- a permission with the `own` scope reaches the entries the token's user authored;
- public read tokens are refused.

## 3. Configure the client

The transport is Streamable HTTP, with the token in the `Authorization` header.

Claude Code, in the `.mcp.json` of a project (the variable is expanded when the file is read):

```json
{
  "mcpServers": {
    "rubrel": {
      "type": "http",
      "url": "http://127.0.0.1:8080/mcp",
      "headers": { "Authorization": "Bearer ${RUBREL_TOKEN}" }
    }
  }
}
```

Any other client that speaks Streamable HTTP and sends a header works the same way. Clients that only offer
OAuth sign-in cannot connect yet.

## Tools

Collections give the tools: each one, as its handle in camelCase (`blog-posts` gives `blogPosts`), has its own.

| Tool | Does |
| --- | --- |
| `site.listCollections` | The collections you have a permission on, with the JSON Schema of their entries. |
| `<collection>.list` | Entries without their fields, 20 a page (50 at most), with their parent in a tree. |
| `<collection>.get` | One entry: its fields and the Markdown of its text. |
| `<collection>.createDraft` | A new draft. |
| `<collection>.updateDraft` | Changes top-level fields of a draft. It needs the `updatedAt` read before; `null` removes a field. |
| `<collection>.submit` | Sends a draft to review, for someone who may publish it. |
| `<collection>.listRevisions`, `<collection>.compareRevisions` | The revisions of an entry and what differs between them. |
| `<classification>.listUsages` | The entries that point to a term. |
| `site.listMedia`, `site.getMedia` | The files of the media library, and one file with its metadata. |
| `site.listMediaUsages` | The entries that use a file. |
| `site.listMediaLibraries` | The media libraries, with the JSON Schema of their metadata. |

Global content and menus (F-CONT-07) are collections too: `site.listCollections` marks them with `kind`
and each holds one entry per locale. Agents read them by default and do not write them.

A classification (F-CONT-06) is a collection whose entries are terms: `site.listCollections` marks it, its terms
are drafted like any entry, and a term is attached by writing its ID in the reference field of a draft.

The media library is read-only ([ADR 0074](adr/0074-media-and-classifications-for-mcp-and-agents.md)): a file has
no draft, so describing one would change published pages. Write the ID of a file in a media field, and the
alternative text on the image, in the draft.

MCP writes drafts only, whatever the token may do elsewhere: an entry in review, scheduled, published or
archived is not changed, and returning it to draft or unarchiving it is done by a person, in the admin or
through the REST API.

A tool your token may not use is not listed. Errors are the Problem Details of the API
([ADR 0011](adr/0011-api-query-grammar-and-error-format.md)).

## Limits

| Limit | Value |
| --- | --- |
| Request body | 1 MiB |
| Requests per address | 300 a minute, bursts of 60 |
| Tool calls per token | 120 a minute, bursts of 30 |
| Refused tokens from one address | 10 in 15 minutes lock it out for 1 minute, doubling up to 1 hour (not applied to loopback) |

Every tool call is written to the audit log with the token, the tool, the entry and the names of the fields
written, never their values.

## Behind a proxy

- Serve it over HTTPS: the token travels with every request.
- A server listening on a loopback address only accepts a loopback `Host` header (protection against DNS
  rebinding). A proxy on the same host must send `Host: 127.0.0.1:8080`, not the public name, **for `/mcp` only**: pages and
  preview links need the public one.
- Every client then shares the proxy's address: the request limit is shared, and a token restricted to
  networks sees the proxy's.
