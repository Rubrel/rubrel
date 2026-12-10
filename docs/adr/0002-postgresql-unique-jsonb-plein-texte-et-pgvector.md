# 0002. PostgreSQL unique : JSONB, plein texte et pgvector

- Statut : Accepté
- Date : 2026-12-10
- Version visée : MVP
- Source : `docs/DECISIONS.md`, `Socle › Base de données`

## Contexte

Le modèle de contenu est malléable : ajouter un champ ne doit pas modifier la base. La recherche doit couvrir les mots-clés et le sens.

## Décision

PostgreSQL est la seule base : contenus en JSONB dans une table générique, plein texte natif, pgvector pour la recherche sémantique.

## Conséquences

- Pas de table par type de contenu ; champs « indexés » promus en colonnes générées.
- pgvector est disponible à la demande chez Clever Cloud (ticket au support).
- Les tests d'intégration utilisent PostgreSQL + pgvector (testcontainers-go).
