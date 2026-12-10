# 0001. Laravel Go comme socle applicatif

- Statut : Accepté
- Date : 2026-12-10
- Version visée : MVP
- Source : `docs/DECISIONS.md`, `Socle › Langage et framework`

## Contexte

Lettrine doit être distribué comme un binaire unique, sûr et simple à héberger. L'étude préalable a comparé plusieurs socles, dont une variante Rust ; Laravel Go, annoncé le 2 décembre 2026, apporte en Go le routage, l'authentification, les sessions, les files d'attente, les workflows durables, Inertia et Reverb. Il est en bêta.

## Décision

Le cœur est écrit en Go, sur Laravel Go. Toute brique de Laravel Go est isolée derrière nos propres interfaces tant que le framework est en bêta.

## Conséquences

- Binaire unique, déploiement simple, typage fort.
- Les API de Laravel Go peuvent changer : aucune dépendance directe hors des adaptateurs.
- **Licence de Laravel Go non vérifiée** (« À vérifier » dans Technique.md). Si elle n'est pas compatible avec l'ADR 0010, cette décision doit être revue avant le POC.
- Laravel Go n'est pas encore ajouté au dépôt (étape 2).
