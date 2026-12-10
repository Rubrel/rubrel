# StatusBadge

Publishing status badge, built on the shadcn/ui `Badge` with a mandatory icon.

| Status | Background | Text |
| --- | --- | --- |
| Draft | `muted` | `muted-foreground`, dotted circle |
| In review | `ocre-soft` | `warning` |
| Scheduled | `bleu-prusse-soft` | `info`, with the date |
| Published | `vert-imprimerie-soft` | `success` |
| Archived | transparent, `border` border | `muted-foreground` |

- Radius `radius-xs`, height 24 px, text 12 px weight 500.
- The label is always present: color never conveys the information alone.
- Cinnabar is never used for a status.
