# 0026. Médias : imgproxy, tusd et Uppy

- Statut : Accepté
- Date : 2026-12-10
- Version visée : MVP
- Source : `docs/DECISIONS.md`, `Édition et rendu › Médias`

## Contexte

Les médias doivent être transformés à la volée et envoyés de façon reprenable, jusqu'à 2 Go (F-MED-01).

## Décision

imgproxy pour les transformations ; tusd + Uppy pour l'envoi reprenable.

## Conséquences

- imgproxy est un service séparé, servi par URLs signées par le CMS.
- Gestion des fichiers téléversés : zone sensible.
