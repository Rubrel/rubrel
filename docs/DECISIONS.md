# Décisions prises (décembre 2026)

Chaque ligne deviendra un ADR dans le dépôt. Le détail et les sources sont dans l'étude préalable et le dossier de projet.

## Socle

| Sujet | Décision | Pourquoi |
| --- | --- | --- |
| Langage et framework | Go avec Laravel Go (bêta, annoncé le 2 décembre 2026) | Binaire unique, sûreté, plus pragmatique que la variante Rust ; à isoler derrière nos interfaces tant que c'est en bêta |
| Base de données | PostgreSQL : JSONB pour le contenu, pgvector pour la recherche sémantique | Modèle malléable sans table par type ; pgvector disponible à la demande chez Clever Cloud (ticket au support) |
| Cache et files | Valkey | Compatible Redis, licence BSD |
| Modèle de contenu | Schéma hybride : stocké en base, versionné, déclarable en Go, exportable en fichiers | Édition dans l'admin et suivi dans Git ; inspiration Statamic, sans fichiers plats |
| Contrat des champs | Un type de champ = 6 points (schéma, stockage, validation, rendu admin, rendu API, aide) | Cohérence de l'API des champs |

## API et IA

| Sujet | Décision |
| --- | --- |
| API publique | Huma (MIT, OpenAPI 3.1 généré) ; REST + webhooks au MVP, GraphQL plus tard |
| Validation | santhosh-tekuri/jsonschema |
| MCP | SDK MCP officiel pour Go ; lecture et brouillons au MVP |
| IA | Organisée par tâche (rédaction, traduction, vision, embeddings, classification, contrôle, aide) avec des profils de modèles ; passerelle multi-fournisseurs (Bifrost) ; écritures en brouillon uniquement |

## Capacités, skills et agents (veille de décembre 2026)

| Sujet | Décision | Version |
| --- | --- | --- |
| Registre des capacités | Toute action exposée (MCP, palette ⌘K, agents, WebMCP) est déclarée une fois dans un registre typé, sur le modèle de l'Abilities API de WordPress | MVP |
| MCP | Cibler la spécification 2026-07-28 (cœur sans état) ; MCP Apps pour valider les brouillons depuis Claude ou ChatGPT | MVP / v1.0 |
| Skills pour développeurs | `AGENTS.md` et skills (format Agent Skills) livrés avec les modèles de projet | MVP |
| Skills de site | Charte éditoriale, ton, SEO, procédures en SKILL.md, stockés comme contenus versionnés, appliqués par l'assistant et exposés en MCP | v1.0 |
| Agents de site | Rôle dédié + skills + capacités + budget + déclencheurs ; résultat toujours en brouillon ; journal des exécutions | v1.0 |
| Lecture par les agents | Markdown négocié (`Accept: text/markdown`), `llms.txt`, Content Signals ; WebMCP pour les formulaires des thèmes | MVP / v1.0 |
| Trafic des agents | Vérification Web Bot Auth, politique et statistiques par agent | v1.0 |
| AI Act art. 50 | Traçabilité de l'IA par contenu et par bloc, mention affichable, C2PA dans la médiathèque | v1.0 |
| Plus tard | Agents personnalisés multi-étapes, A2A, commerce par agents (UCP/ACP) via module | — |

## Édition et rendu

| Sujet | Décision |
| --- | --- |
| Articles | Plate : raccourcis Markdown à la saisie, Markdown collé converti en blocs, menu `/` pour les blocs spéciaux |
| Pages | Puck, avec édition du texte directement dans les blocs ; le bloc « Texte riche » embarque Plate ; l'inspecteur garde les réglages |
| Rendu du site | Les deux moteurs, au choix du thème : React SSR en référence, templ en second moteur, plus le mode headless |
| Médias | imgproxy (transformations), tusd + Uppy (envoi reprenable) |
| Recherche | Bleve ou Meilisearch CE pour le plein texte, pgvector pour le sens |
| Extensions | Modules Go compilés au MVP ; plugins WebAssembly isolés (wazero, manifeste de capacités) plus tard |

## Interface d'administration

| Sujet | Décision |
| --- | --- |
| Socle | React + Inertia + shadcn/ui (Radix, cmdk), icônes Lucide (trait 1,5) |
| Visites guidées | driver.js (MIT), pas Shepherd ni Intro.js (AGPL) |
| Charte | Rubrel : papier et encre, cinabre #B8361A, Bodoni Moda (éditorial), Schibsted Grotesk (interface et logo), IBM Plex Mono (données) |
| Options v1 | Thème sombre « Encre », bilingue FR/EN, densité réglable, personnalisation client limitée à `--primary` |
| Logo | Icône géométrique (L en réserve + bloc) et « lettrine » en Schibsted Grotesk 700 ; à redessiner pour le nom Rubrel |

## Structure

| Sujet | Décision |
| --- | --- |
| Porteur | RuBee ; développement sur le temps personnel d'Olivier, sans moyens d'AmphiBee |
| Licence | Cœur MIT ; modules premium sous licence commerciale RuBee ; marque au nom de RuBee ; CLA pour les contributions |
| Nom | Rubrel, qui remplace Lettrine le 2026-12-10 (vérification de marque à faire) |
