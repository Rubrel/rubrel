# 0031. Options d'interface v1

- Statut : Accepté
- Date : 2026-12-10
- Version visée : v1
- Source : `docs/DECISIONS.md`, `Interface d'administration › Options v1`

## Contexte

Les clients veulent un thème sombre, deux langues, une densité adaptée et un peu de marque blanche.

## Décision

Thème sombre « Encre », bilingue FR/EN, densité réglable, personnalisation client limitée à `--primary`.

## Conséquences

- `--primary` est refusée si son contraste est inférieur à 4,5:1.
