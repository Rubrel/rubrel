# 0027. Recherche : PostgreSQL et pgvector, Bleve ou Meilisearch CE

- Statut : Accepté
- Date : 2026-12-10
- Version visée : MVP
- Source : `docs/DECISIONS.md`, `Édition et rendu › Recherche`

## Contexte

La recherche doit être hybride (mots-clés et sens) et tenir sur les gros sites.

## Décision

Bleve ou Meilisearch CE pour le plein texte, pgvector pour le sens.

## Conséquences

- Interface `SearchIndex` ; PostgreSQL par défaut, Meilisearch en module.
- Le choix entre Bleve et Meilisearch reste ouvert.
