# 0008. IA organisée par tâches et profils ; écritures IA en brouillon

- Statut : Accepté
- Date : 2026-12-10
- Version visée : MVP
- Source : `docs/DECISIONS.md`, `API et IA › IA`

## Contexte

Les besoins d'IA sont variés (rédaction, traduction, vision, embeddings, classification, contrôle, aide) et les fournisseurs changent vite. L'IA ne doit jamais publier.

## Décision

L'IA est organisée par tâche, avec des profils de modèles configurables, derrière une passerelle multi-fournisseurs (Bifrost). Les écritures de l'IA se font uniquement en brouillon.

## Conséquences

- Interface `TaskRunner` ; coût, durée et résultat journalisés ; budget par site.
- Sorties validées contre un JSON Schema.
- Zone sensible : revue humaine obligatoire.
