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
- Licences vérifiées le 2026-12-10 : wazero Apache-2.0 ; Extism (cœur et SDK Go `github.com/extism/go-sdk`) BSD-3-Clause. Le SDK Go v1.7.1 est écrit en Go pur au-dessus de wazero (v1.9.0) ; toutes ses dépendances sont dans la liste blanche de l'ADR 0010. Choisir ou non Extism au-dessus de wazero reste à décider par une ADR (après la v1.0). Point d'attention : la dernière version publiée du SDK date de mars 2025.
