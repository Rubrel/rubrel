# 0004. JSON Schema comme source unique, validé par santhosh-tekuri/jsonschema

- Statut : Accepté
- Date : 2026-12-10
- Version visée : MVP
- Source : `docs/DECISIONS.md`, `API et IA › Validation`

## Contexte

AGENTS.md pose la règle « un schéma unique » : l'admin, l'API, la validation, l'aide et les outils MCP dérivent du même modèle. Il faut une bibliothèque de validation conforme à JSON Schema 2020-12 et de licence compatible.

## Décision

Le modèle de contenu est décrit en JSON Schema ; la validation côté Go utilise santhosh-tekuri/jsonschema (Apache-2.0).

## Conséquences

- Aucune règle de validation n'est recopiée à la main dans une couche : elle est dérivée ou générée.
- La bibliothèque est isolée derrière une interface de validation.
