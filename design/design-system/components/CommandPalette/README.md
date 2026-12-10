# CommandPalette

Palette de commandes globale ⌘K, basée sur le `Command` de shadcn/ui (cmdk) : chercher un contenu, aller à un écran, lancer une action ou interroger l'assistant.

- Groupes dans cet ordre : Contenus, Médias, Actions, Réglages, Assistant ; titres en `overline`.
- Élément actif en `accent` (cinabre-soft) ; correspondances surlignées en `cinabre-soft`.
- Métadonnées et raccourcis à droite en `data` (IBM Plex Mono).
- Le groupe Assistant est marqué de l'astérisme ⁂ en `assist` ; la requête est envoyée telle quelle à l'IA, qui répond par des résultats, jamais par une action directe.
- Fond `popover`, rayon `radius-lg`, ombre `shadow-overlay`, largeur 560 px.
- Les modules ajoutent leurs commandes par l'API d'extension, jamais en modifiant la palette.
