# 0016. Agents de site : rôle dédié, brouillon obligatoire, journal

- Statut : Accepté
- Date : 2026-12-10
- Version visée : v1.0
- Source : `docs/DECISIONS.md`, `Capacités, skills et agents › Agents de site`

## Contexte

Des agents doivent pouvoir travailler sur le site sans risque de publication ou de suppression non voulue.

## Décision

Un agent = rôle dédié + skills + capacités + budget + déclencheurs. Son résultat est toujours un brouillon ; chaque exécution est journalisée.

## Conséquences

- Un agent ne peut ni publier, ni supprimer, ni modifier les réglages ou les droits.
- Table `agent_runs` en ajout seul ; porte « garde-fous des agents » dans le harness.
