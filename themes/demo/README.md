# Demo theme

A minimal theme used by the block editor spike (ADR 0037) to prove that a theme can contribute
blocks to the editor without touching the editor package. Each block is one JSON Schema file in
`blocks/`: its props, its inspector form, its validation and its help all derive from that file.

Each file in `patterns/` is a pattern: a ready-made composition of blocks offered in the inserter's
Patterns tab. A pattern has a `name` (`namespace/slug`), a `title`, a `category` (the group it is
shown in), an optional `description` and its `content`, an array of blocks in the editor's document
format. Leave out block ids: inserting a pattern gives its blocks new ones. Patterns are checked when
they are registered, after the theme's blocks: an unknown block type, a block outside its parent, or
props and children the block's schema rejects stop the registration with the reason.
