# 0020. MCP : SDK Go officiel, spécification 2026-07-28

- Statut : Accepté
- Date : 2026-12-10
- Version visée : MVP / v1.0
- Source : `docs/DECISIONS.md`, `API et IA › MCP` ; `Capacités, skills et agents › MCP`

## Contexte

Lettrine expose un serveur MCP natif et l'assistant de l'admin peut appeler des serveurs MCP.

## Décision

SDK MCP officiel pour Go. Cible : spécification 2026-07-28 (cœur sans état). Au MVP : lecture et brouillons. En v1.0 : MCP Apps pour valider les brouillons depuis Claude ou ChatGPT.

## Conséquences

- Les outils MCP sont générés depuis le registre des capacités (ADR 0014), avec les droits du jeton.
- Les écritures créent des brouillons (ADR 0008).
