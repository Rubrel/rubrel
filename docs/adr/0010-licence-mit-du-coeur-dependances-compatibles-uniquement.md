# 0010. Licence MIT du cœur, dépendances compatibles uniquement

- Statut : Accepté
- Date : 2026-12-10
- Version visée : MVP
- Source : `docs/DECISIONS.md`, `Structure › Licence`

## Contexte

RuBee publie le cœur en open source et vend des modules premium. Une dépendance GPL ou AGPL contaminerait le produit distribué.

## Décision

Cœur sous licence MIT ; modules premium sous licence commerciale RuBee ; marque au nom de RuBee ; CLA pour les contributions. Dépendances limitées à : MIT, Apache-2.0, BSD, ISC, MPL-2.0, PostgreSQL.

## Conséquences

- Porte « licences des dépendances » bloquante en CI (`harness/licenses-allowlist.txt`).
- Exemple : driver.js oui, Shepherd et Intro.js non (ADR 0029).
- Le CLA reste à rédiger.
