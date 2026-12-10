# Rubrel — kit de démarrage v1

CMS open source en Go (Laravel Go + PostgreSQL), pensé pour l'IA, porté par RuBee.
Ce kit rassemble tout ce qui est décidé à ce jour pour démarrer le dépôt de la première version.

## Contenu

| Dossier | Ce qu'il contient | Usage |
| --- | --- | --- |
| `AGENTS.md` | Règles de travail pour les agents de code (et les humains) | À la racine du futur dépôt, tel quel |
| `docs/DECISIONS.md` | Les décisions prises, avec leur raison | Point de départ des ADR du dépôt |
| `docs/PREMIERS-PAS.md` | Ordre de démarrage conseillé, du POC à l'alpha | Feuille de route des premières semaines |
| `docs/specs/` | Emplacement des spécifications (dossier de projet à exporter ici) | Voir « Documents de référence » |
| `design/design-system/` | Charte Rubrel : brand book (`README.md`), `tokens.json`, polices, logos, composants de référence | Source de vérité visuelle |
| `design/maquettes/` | 6 écrans (dont Agents) de l'admin en HTML autonome + captures PNG | Référence d'intégration |
| `tools/gen_theme.py` | Générateur du thème CSS depuis les tokens | Après toute modification de `tokens.json` |
| `admin/theme/` | `rubrel.css` (Tailwind 4 + variables shadcn/ui, thèmes clair/sombre, densité), polices, `components.json` | Importé tel quel par `admin/src/app.css` (jamais copié : une seule source) |

## Démarrer l'admin avec le thème

`admin/src/app.css` importe Tailwind puis `admin/theme/rubrel.css` directement : le thème n'est jamais copié,
il est régénéré depuis les tokens (`make generate`), et la porte `generate-check` refuse toute modification à la main.

```css
@import "tailwindcss";
@import "../theme/rubrel.css";
```

shadcn/ui n'est pas encore initialisé (étape 2) : `npx shadcn@latest init`, puis remplacer `admin/components.json` par
`admin/theme/components.json` et ajouter les composants (`button input select dialog command sheet tabs table badge tooltip`).

- Thème sombre « Encre » : `class="dark"` (ou `data-theme="dark"`) sur `<html>`.
- Densité compacte : `data-density="compact"` ; utiliser `h-(--control-h)` et `h-(--row-h)` pour les contrôles et les lignes.
- Marque blanche : seule `--primary` est surchargeable par client, refusée si le contraste est inférieur à 4,5:1.
- Classes utiles : `font-display`, `text-title-1`, `bg-assist-soft`, `text-assist`, `shadow-overlay`, `rounded-sm`.

`rubrel.css` est généré depuis `design/design-system/tokens.json` (régénérer avec `python3 tools/gen_theme.py`) : modifier les tokens, pas le CSS.

## Documents de référence (en ligne)

- Dossier de projet (vision et fonctionnel, technique, développement par agents, harness) : https://claude.ai/artifact/QcpZGKGXC8QcDVaJDr2rY6
- Étude préalable (choix des briques, comparaisons, sources) : https://claude.ai/artifact/SrCDWcktp6ZqsvKJ1noWsf
- Design system (version vivante, encore titrée « Lettrine ») : https://claude.ai/artifact/5BkfnNaQruHy2FNg2TsiaD
- Maquettes de l'admin (version vivante, prototype cliquable) : https://claude.ai/artifact/TGo6UGbyjFdByCYQDBXRFv

Pour que les agents y aient accès hors ligne, exporter les deux documents en Markdown (menu ⋯ › Exporter, tous les onglets) dans `docs/specs/`.

## À faire avant d'ouvrir le dépôt

- Redessiner le logo pour le nom Rubrel (`design/design-system/assets/Logos/`, ADR 0032 et 0035).
- Vérifier la disponibilité de la marque « Rubrel » (INPI, EUIPO) et du nom de domaine, puis déposer au nom de RuBee.
- ~~Vérifier la licence de Laravel Go et celle d'Extism~~ : fait le 2026-12-10 (MIT ; BSD-3-Clause), voir ADR 0001 et 0009.
- Formaliser par écrit : cession des droits d'Olivier à RuBee, accord avec les associés d'AmphiBee, absence de moyens AmphiBee (avocat et expert-comptable).

## Développer

Prérequis : Go (version de `go.mod`, téléchargée automatiquement par la chaîne d'outils), Node (version de `.nvmrc`), Python 3, GNU Make.

```bash
make check        # toutes les portes du harness, exactement comme la CI
make go-check     # Go : build, test -race, golangci-lint (gocognit, dupl, gosec…), govulncheck, licences
make front-check  # admin : build Vite, Vitest, ESLint, jscpd, licences npm, axe via Playwright
make generate     # régénère le code généré (go generate, thème CSS) ; generate-check vérifie qu'il est à jour
```

| Emplacement | Rôle |
| --- | --- |
| `harness/` | Seuils et listes blanches du harness (zone protégée : durcir oui, assouplir jamais sans Olivier) |
| `docs/adr/` | Décisions d'architecture, index dans `docs/adr/README.md` |
| `core/` | Cœur Go |
| `.github/` | CI (n'appelle que des cibles du `Makefile`) et gabarit de PR avec référence de spec obligatoire |
