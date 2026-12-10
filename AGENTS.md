# AGENTS.md — Lettrine

Instructions pour tout agent de code (Claude Code, Codex, etc.) et tout humain qui contribue.
Lire ce fichier en entier avant la première modification.

## Le projet en une phrase

Un CMS en Go (Laravel Go, PostgreSQL JSONB + pgvector, Valkey) avec une admin React (Inertia + shadcn/ui),
un éditeur d'articles Plate, un constructeur de pages Puck, une API REST décrite en OpenAPI 3.1 (Huma)
et un serveur MCP natif. Licence du cœur : MIT.

## Deux règles qui priment sur tout

1. **Un schéma unique.** Le modèle de contenu est décrit en JSON Schema. L'admin, l'API, la validation,
   l'aide contextuelle et les outils MCP en dérivent. Ne jamais dupliquer une règle de validation ou
   une définition de champ à la main dans une couche : la faire dériver du schéma.
2. **Rien n'est fusionné sans harness vert.** Tests, lint, analyse de sécurité, licences, performance,
   accessibilité : toutes les portes doivent passer. Ne jamais désactiver, contourner ou affaiblir une
   porte pour faire passer un changement ; signaler le blocage à la place.

## Travailler

- Partir d'une spécification de `docs/specs/` et citer son identifiant (`F-CONT-03`, etc.) dans la MR
  et dans les tests qui la couvrent.
- Un changement = une MR petite, avec ses tests. Le test s'écrit avant ou avec le code, jamais après coup.
- Toute décision d'architecture nouvelle passe par un ADR (`docs/adr/NNNN-titre.md`) relu par Olivier.
- Isoler les briques tierces (Laravel Go, Huma, Plate, Puck, imgproxy…) derrière nos propres interfaces :
  Laravel Go est en bêta, ses API peuvent changer.
- Dépendances : uniquement des licences compatibles MIT (MIT, Apache-2.0, BSD, ISC, MPL-2.0, PostgreSQL).
  Aucune dépendance GPL/AGPL dans le produit distribué (exemple : driver.js oui, Shepherd non).

## Style de code : l'esprit Laravel, en Go idiomatique

Détail dans le dossier de projet, onglet Technique, section « Principes de code ».

- **Un code qui parle** : API fluides et expressives (`content.Query(ctx, "articles").Published().Latest().Paginate(20)`),
  noms qui disent l'intention, pas de booléen en argument quand deux méthodes seraient plus claires.
- **Convention plutôt que configuration** : bonnes valeurs par défaut ; le cas courant tient en une ligne.
- **Go idiomatique, sans magie** : erreurs explicites renvoyées à l'appel final d'une chaîne, `context.Context`
  en premier argument, pas d'état global caché ni de façades qui masquent les dépendances, génération de code
  plutôt que réflexion.
- **DRY** : une seule source par règle (schéma, tokens, traductions) ; générer plutôt que recopier ; règle de
  trois avant d'abstraire ; doublons détectés par `dupl` (Go) et `jscpd` (front), seuil bloquant en CI.
- Code et commentaires techniques en anglais ; un commentaire explique le pourquoi, pas le quoi.

## Zones sensibles : revue humaine obligatoire

Authentification et sessions, droits et rôles, migrations de données, exécution des extensions (WASM),
appels aux fournisseurs d'IA et envoi de données à l'extérieur, gestion des fichiers téléversés,
tout ce qui touche à la publication.

## IA dans le produit

- Toute action exposée (API, MCP, palette ⌘K, agents, WebMCP) passe par le **registre des capacités** :
  on déclare la capacité une fois, jamais un outil à la main pour une surface donnée.
- Les agents de site agissent avec les droits d'un rôle dédié et ne peuvent ni publier, ni supprimer,
  ni modifier les réglages ou les droits.
- Ce que produit l'IA (assistant ou agent) est tracé comme tel, par contenu et par bloc (AI Act).

- L'IA n'écrit jamais directement en publié : elle crée des brouillons ou des suggestions, avec diff.
- Aucune donnée n'est envoyée à un fournisseur d'IA non configuré et accepté par l'administrateur.
- Toute action d'IA est journalisée et décomptée du budget du site.

## Interface d'administration

- Source de vérité visuelle : `design/design-system/` (lire son `README.md`). Maquettes : `design/maquettes/`.
- **shadcn/ui d'abord** : utiliser un composant existant (shadcn, Radix, cmdk) avant d'en écrire un.
  Pas de nouvelle bibliothèque d'interface sans ADR.
- Couleurs, rayons, espacements : uniquement via les variables de `lettrine.css`, jamais de valeur en dur.
- Interdits de la charte : dégradés, effets de verre, néons, emoji, étincelles ✨ pour l'IA, violet,
  cartes à bordure gauche colorée. Un filet gauche coloré n'a jamais d'angle arrondi.
- L'IA se signale par l'astérisme ⁂ et la couleur `assist` (bleu de Prusse), jamais par une étincelle.
- Accessibilité RGAA 4 / WCAG 2.2 AA : vrais `<button>`, `<a>`, `<label>` ; contraste 4,5:1 minimum ;
  navigation complète au clavier.
- Textes d'interface en français (vouvoiement) et en anglais, via les fichiers de traduction : aucune
  chaîne en dur.

## Rédaction

- Messages de commit en français ou en anglais, cohérents dans un même dépôt.
- Messages de commit : impératif, une ligne de résumé, référence de la spec.
