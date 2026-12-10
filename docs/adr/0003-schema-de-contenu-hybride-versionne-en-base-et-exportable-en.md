# 0003. Schéma de contenu hybride, versionné en base et exportable en fichiers

- Statut : Accepté
- Date : 2026-12-10
- Version visée : MVP
- Source : `docs/DECISIONS.md`, `Socle › Modèle de contenu`

## Contexte

Le schéma doit être modifiable depuis l'admin et suivi dans Git par les développeurs. Statamic inspire l'approche, mais sans fichiers plats.

## Décision

Le schéma est stocké en base, versionné, déclarable en Go par les modules et exportable en fichiers.

## Conséquences

- Tables `schema_definitions` et `schema_revisions` ; chaque modification est annulable (F-CONT-09).
- Un schéma déclaré par un module est verrouillé dans l'admin.
