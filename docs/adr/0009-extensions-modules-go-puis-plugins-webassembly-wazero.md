# 0009. Extensions : modules Go puis plugins WebAssembly (wazero)

- Statut : Accepté
- Date : 2026-12-10
- Version visée : MVP / après v1.0
- Source : `docs/DECISIONS.md`, `Édition et rendu › Extensions`

## Contexte

Il faut étendre le CMS dès le MVP sans compromettre la sécurité, et accepter plus tard du code tiers isolé.

## Décision

Modules Go compilés au MVP ; plugins WebAssembly isolés (wazero, manifeste de capacités) plus tard.

## Conséquences

- Le cœur est lui-même écrit comme un ensemble de modules utilisant l'API publique d'extension.
- L'exécution WASM est une zone sensible.
- Licence d'Extism à vérifier si on l'envisage au-dessus de wazero.
