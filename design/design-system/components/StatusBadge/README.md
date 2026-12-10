# StatusBadge

Badge de statut de publication, construit sur le `Badge` de shadcn/ui avec une icône obligatoire.

| Statut | Fond | Texte |
| --- | --- | --- |
| Brouillon | `muted` | `muted-foreground`, cercle pointillé |
| En relecture | `ocre-soft` | `warning` |
| Planifié | `bleu-prusse-soft` | `info`, avec la date |
| Publié | `vert-imprimerie-soft` | `success` |
| Archivé | transparent, bordure `border` | `muted-foreground` |

- Rayon `radius-xs`, hauteur 24 px, texte 12 px graisse 500.
- Le libellé est toujours présent : la couleur ne porte jamais seule l'information.
- Le cinabre n'est jamais utilisé pour un statut.
