# Core block schemas

The layout blocks every Rubrel site has (ADR 0037). One JSON Schema per block: the editor node,
the inspector form, API validation, Markdown rules and help all derive from these files. The Go
side embeds them from here; the admin imports them at build time.
