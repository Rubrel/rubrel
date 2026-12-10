# 0014. Registre unique des capacités

- Statut : Accepté
- Date : 2026-12-10
- Version visée : MVP
- Source : `docs/DECISIONS.md`, `Capacités, skills et agents › Registre des capacités`

## Contexte

Une même action peut être exposée par l'API, le MCP, la palette ⌘K, les agents et WebMCP. La déclarer à la main pour chaque surface multiplierait les écarts de droits et de validation.

## Décision

Toute action exposée est déclarée une fois dans un registre typé, sur le modèle de l'Abilities API de WordPress. Les outils MCP, la palette ⌘K, les agents et WebMCP en sont générés.

## Conséquences

- On ne déclare jamais un outil à la main pour une surface donnée.
- Chaque capacité émet ses événements et accepte ses intercepteurs.
- À détailler avant le POC (forme du registre, typage, génération).
