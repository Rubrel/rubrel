# Demo theme

A minimal theme used by the block editor spike (ADR 0037) to prove that a theme can contribute
blocks to the editor without touching the editor package. Each block is one JSON Schema file in
`blocks/`: its props, its inspector form, its validation and its help all derive from that file.
