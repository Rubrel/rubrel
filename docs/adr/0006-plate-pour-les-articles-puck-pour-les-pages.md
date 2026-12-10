# 0006. Plate pour les articles, Puck pour les pages

- Statut : Accepté
- Date : 2026-12-10
- Version visée : MVP
- Source : `docs/DECISIONS.md`, `Édition et rendu › Articles` ; `Édition et rendu › Pages`

## Contexte

Deux usages d'édition distincts : la rédaction fluide d'articles et la composition visuelle de pages à partir des blocs du thème.

## Décision

**Articles** : Plate, avec raccourcis Markdown à la saisie, Markdown collé converti en blocs et menu `/` pour les blocs spéciaux.

**Pages** : Puck, avec édition du texte directement dans les blocs ; le bloc « Texte riche » embarque Plate ; l'inspecteur garde les réglages.

## Conséquences

- Les contenus restent du JSON typé (arbre Plate, arbre Puck), jamais du HTML stocké.
- Deux bibliothèques MIT à isoler derrière nos composants.
