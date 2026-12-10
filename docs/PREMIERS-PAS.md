# Premiers pas — du POC à l'alpha

Ordre conseillé. Chaque étape se termine par un critère vérifiable ; ne pas passer à la suivante sans lui.

## Semaine 0 — préparer

- [x] Créer le dépôt au nom de RuBee, licence MIT, `AGENTS.md` à la racine : [github.com/Rubrel/rubrel](https://github.com/Rubrel/rubrel), `main` protégée (PR et portes de la CI obligatoires).
- [ ] Exporter le dossier de projet et l'étude en Markdown dans `docs/specs/`.
- [ ] Convertir `docs/DECISIONS.md` en ADR numérotés dans `docs/adr/`.
- [ ] Vérifier marque, domaine, licences de Laravel Go et d'Extism.

## Étape 1 — harness avant le code

Critère : une MR vide passe toutes les portes, une MR qui casse un test est bloquée.

- [ ] CI : build Go, `go test`, `golangci-lint` (dont gocognit), `govulncheck`, `dupl`, contrôle des licences des dépendances, code généré à jour (`go generate` puis `git diff` vide).
- [ ] Front : build Vite, tests (Vitest), lint, `jscpd`, contrôle d'accessibilité (axe) sur les écrans.
- [ ] Gabarit de MR avec référence de spec obligatoire.

## Étape 2 — POC (valider les choix techniques)

Critère : on crée une collection depuis l'admin, on y saisit un article dans Plate, on le lit par l'API et par le MCP.

- [ ] Laravel Go + PostgreSQL : collections et entrées en JSONB, schéma JSON Schema versionné (F-CONT-01, F-CONT-09).
- [ ] Huma : lecture et écriture des entrées, OpenAPI généré.
- [ ] Admin React + Inertia avec `admin/theme/rubrel.css` : écrans « Liste de contenus » et « Éditeur d'article » d'après les maquettes.
- [ ] Plate : raccourcis Markdown et collage Markdown.
- [ ] Registre des capacités (ADR 0014) : les outils MCP et la palette ⌘K sont générés depuis le registre.
- [ ] MCP (spécification 2026-07-28) : lister et lire les entrées, créer un brouillon.
- [ ] Markdown négocié : une page publique répond en Markdown à `Accept: text/markdown`.
- [ ] Mesurer : temps de réponse API, taille du binaire, mémoire au repos (cibles dans le dossier, onglet Harness).

## Étape 3 — alpha (périmètre MVP)

Critère : le périmètre MVP du dossier est couvert et toutes les portes du harness sont vertes.

- [ ] Puck avec édition dans les blocs et blocs du thème.
- [ ] Médiathèque : envoi reprenable, point focal, recadrages.
- [ ] Rôles et droits, passkeys et 2FA, journal d'audit.
- [ ] Aide contextuelle (API d'aide et clés d'aide).
- [ ] Rendu React SSR et mode headless ; SEO de base.

## Écrans de référence

Ouvrir `design/maquettes/*.html` dans un navigateur (hors ligne, polices locales) ou les captures `*.png`.
La version cliquable et commentable est en ligne (lien dans le `README.md`).
