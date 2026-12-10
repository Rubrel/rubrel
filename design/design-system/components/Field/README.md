# Field

Champ de formulaire : `Label` + `Input` de shadcn/ui, plus l'indice et le message d'erreur, généré depuis le schéma du contenu.

- Libellé en `label` au-dessus du champ ; « obligatoire » écrit en toutes lettres plutôt qu'un astérisque.
- Champ : fond `card`, bordure `input` (3,4:1), rayon `radius-sm`, hauteur `control-height`.
- Indice en `caption` couleur `muted-foreground` sous le champ ; il vient de la description du champ dans le schéma.
- Erreur : bordure `destructive`, fond `bordeaux-soft`, message qui dit quoi faire. Validation pendant la saisie, jamais avant la première sortie du champ.
- Slugs, clés et identifiants en IBM Plex Mono (`code`).
- Un bouton **?** à droite du libellé ouvre l'aide contextuelle (voir HelpHint).
