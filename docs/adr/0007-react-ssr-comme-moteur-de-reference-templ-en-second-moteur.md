# 0007. React SSR comme moteur de référence, templ en second moteur

- Statut : Accepté
- Date : 2026-12-10
- Version visée : MVP / v1.0
- Source : `docs/DECISIONS.md`, `Édition et rendu › Rendu du site`

## Contexte

Les thèmes doivent pouvoir viser la richesse (mêmes composants que l'aperçu Puck) ou la performance pure Go ; certains projets ont déjà un front.

## Décision

Les deux moteurs, au choix du thème : React SSR en référence, templ en second moteur, plus le mode headless.

## Conséquences

- Le cœur expose une interface de rendu.
- Chaque bloc a un rendu par moteur, vérifié par des tests de rendu croisés (HTML normalisé identique).
- React SSR impose un runtime Node pour le rendu serveur.
