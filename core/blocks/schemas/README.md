# Core block schemas

The layout blocks every Rubrel site has (ADR 0037). One JSON Schema per block: the editor node,
the inspector form, API validation, Markdown rules and help all derive from these files. The Go
side embeds them from here; the admin imports them at build time.

A container may list ready-made arrangements of its children in `x-rubrel.layouts`: each layout
gives the props of every child (`columns` offers 50 / 50, 33 / 67, 25 / 50 / 25…). The editor shows
them in the inspector next to a control for the number of children, bounded by
`x-rubrel.content.min` and `max`. Removing children never drops their content: it moves into the
last remaining child.
