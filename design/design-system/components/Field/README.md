# Field

Form field: shadcn/ui `Label` + `Input`, plus the hint and the error message, generated from the entry schema.

- Label in `label` above the field; "required" spelled out rather than an asterisk.
- Field: `card` background, `input` border (3.4:1), radius `radius-sm`, height `control-height`.
- Hint in `caption`, color `muted-foreground`, below the field; it comes from the field description in the schema.
- Error: `destructive` border, `bordeaux-soft` background, a message that says what to do. Validation while typing, never before the field is first left.
- Slugs, keys, and identifiers in IBM Plex Mono (`code`).
- A **?** button to the right of the label opens contextual help (see HelpHint).
