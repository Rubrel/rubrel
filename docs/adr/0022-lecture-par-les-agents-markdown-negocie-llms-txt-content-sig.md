# 0022. Lecture par les agents : Markdown négocié, llms.txt, Content Signals, WebMCP

- Statut : Accepté
- Date : 2026-12-10
- Version visée : MVP / v1.0
- Source : `docs/DECISIONS.md`, `Capacités, skills et agents › Lecture par les agents`

## Contexte

Les agents d'IA lisent de plus en plus les sites publics ; leur servir du HTML est coûteux et imprécis.

## Décision

Markdown négocié (`Accept: text/markdown`), `llms.txt` et Content Signals au MVP ; WebMCP pour les formulaires des thèmes en v1.0.

## Conséquences

- Le Markdown est rendu depuis l'arbre de blocs, pas converti depuis le HTML ; en-tête `Vary: Accept`.
- Chaque outil WebMCP correspond à une capacité publique du registre.
