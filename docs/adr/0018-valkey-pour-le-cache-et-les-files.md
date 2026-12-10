# 0018. Valkey pour le cache et les files

- Statut : Accepté
- Date : 2026-12-10
- Version visée : MVP
- Source : `docs/DECISIONS.md`, `Socle › Cache et files`

## Contexte

Il faut un cache pleine page, des verrous et des files d'attente. Redis a changé de licence.

## Décision

Valkey, compatible Redis, sous licence BSD.

## Conséquences

- Cache pleine page invalidé par étiquettes à la publication.
- Tests d'intégration avec Valkey (testcontainers-go).
