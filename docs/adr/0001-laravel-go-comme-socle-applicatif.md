# 0001. Laravel Go comme socle applicatif

- Statut : Accepté
- Date : 2026-12-10
- Version visée : MVP
- Source : `docs/DECISIONS.md`, `Socle › Langage et framework`

## Contexte

Lettrine doit être distribué comme un binaire unique, sûr et simple à héberger. L'étude préalable a comparé plusieurs socles, dont une variante Rust ; Laravel Go, annoncé le 2 décembre 2026, apporte en Go le routage, l'authentification, les sessions, les files d'attente, les workflows durables, Inertia et Reverb. Il est en bêta.

## Décision

Le cœur est écrit en Go, sur Laravel Go. Toute brique de Laravel Go est isolée derrière nos propres interfaces tant que le framework est en bêta.

## Conséquences

- Binaire unique, déploiement simple, typage fort.
- Les API de Laravel Go peuvent changer : aucune dépendance directe hors des adaptateurs.
- **Licence vérifiée le 2026-12-10 : MIT** (Laravel Holdings Inc.). Le framework est le module `go.laravel.com`, hébergé dans `github.com/laravel/go-framework` (v0.3.0 du 2026-12-08). `github.com/laravel/go` n'est que l'application de démarrage, MIT elle aussi. Ses 60 modules de dépendances, pilotes MySQL, PostgreSQL et SQLite compris, sont tous dans la liste blanche de l'ADR 0010 (go-licenses) : Apache-2.0, BSD-2/3-Clause, MIT et MPL-2.0 (`go-sql-driver/mysql`). govulncheck ne signale aucune vulnérabilité.
- Exige Go 1.27 ou plus ; versions 0.x : les ruptures d'API sont possibles à chaque version.
- Laravel Go n'est pas encore ajouté au dépôt (étape 2).
