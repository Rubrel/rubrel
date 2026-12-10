# 0005. Huma pour l'API publique, isolé derrière notre couche

- Statut : Accepté
- Date : 2026-12-10
- Version visée : MVP
- Source : `docs/DECISIONS.md`, `API et IA › API publique`

## Contexte

L'API publique doit être décrite en OpenAPI 3.1, à jour à chaque changement de schéma, et servir les fronts headless et les SDK générés.

## Décision

L'API publique est servie avec Huma (MIT), qui génère l'OpenAPI 3.1. REST et webhooks au MVP ; GraphQL plus tard.

## Conséquences

- Le client TypeScript est généré depuis l'OpenAPI, jamais écrit à la main.
- Porte oasdiff : aucune rupture dans `v1`.
- Huma passe par la couche de services, jamais par la base.
