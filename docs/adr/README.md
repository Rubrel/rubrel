# Décisions d'architecture (ADR)

Format MADR court : contexte, décision, conséquences, statut. Une nouvelle décision prend le numéro libre suivant (`NNNN-titre.md`) et passe par la relecture d'Olivier (zone protégée).

La numérotation 0001 à 0017 reprend la table de `docs/specs/Technique.md` ; les décisions de `docs/DECISIONS.md` absentes de cette table sont numérotées à partir de 0018.

| N° | Décision | Statut |
| --- | --- | --- |
| 0001 | [Laravel Go comme socle applicatif](0001-laravel-go-comme-socle-applicatif.md) | Accepté |
| 0002 | [PostgreSQL unique : JSONB, plein texte et pgvector](0002-postgresql-unique-jsonb-plein-texte-et-pgvector.md) | Accepté |
| 0003 | [Schéma de contenu hybride, versionné en base et exportable en fichiers](0003-schema-de-contenu-hybride-versionne-en-base-et-exportable-en.md) | Accepté |
| 0004 | [JSON Schema comme source unique, validé par santhosh-tekuri/jsonschema](0004-json-schema-comme-source-unique-valide-par-santhosh-tekuri-j.md) | Accepté |
| 0005 | [Huma pour l'API publique, isolé derrière notre couche](0005-huma-pour-l-api-publique-isole-derriere-notre-couche.md) | Accepté |
| 0006 | [Plate pour les articles, Puck pour les pages](0006-plate-pour-les-articles-puck-pour-les-pages.md) | Accepté |
| 0007 | [React SSR comme moteur de référence, templ en second moteur](0007-react-ssr-comme-moteur-de-reference-templ-en-second-moteur.md) | Accepté |
| 0008 | [IA organisée par tâches et profils ; écritures IA en brouillon](0008-ia-organisee-par-taches-et-profils-ecritures-ia-en-brouillon.md) | Accepté |
| 0009 | [Extensions : modules Go puis plugins WebAssembly (wazero)](0009-extensions-modules-go-puis-plugins-webassembly-wazero.md) | Accepté |
| 0010 | [Licence MIT du cœur, dépendances compatibles uniquement](0010-licence-mit-du-coeur-dependances-compatibles-uniquement.md) | Accepté |
| 0011 | Grammaire de requête et format d'erreur de l'API | À rédiger (numéro réservé) |
| 0012 | Stratégie de cache et d'invalidation | À rédiger (numéro réservé) |
| 0013 | Modèle de permissions et de jetons | À rédiger (numéro réservé) |
| 0014 | [Registre unique des capacités](0014-registre-unique-des-capacites.md) | Accepté |
| 0015 | [Skills de site au format Agent Skills, stockés comme contenus versionnés](0015-skills-de-site-au-format-agent-skills-stockes-comme-contenus.md) | Accepté |
| 0016 | [Agents de site : rôle dédié, brouillon obligatoire, journal](0016-agents-de-site-role-dedie-brouillon-obligatoire-journal.md) | Accepté |
| 0017 | [Points d'extension typés : événements, filtres, intercepteurs et conteneur de services](0017-points-d-extension-types.md) | Proposé |
| 0018 | [Valkey pour le cache et les files](0018-valkey-pour-le-cache-et-les-files.md) | Accepté |
| 0019 | [Contrat des types de champs en six points](0019-contrat-des-types-de-champs-en-six-points.md) | Accepté |
| 0020 | [MCP : SDK Go officiel, spécification 2026-07-28](0020-mcp-sdk-go-officiel-specification-2026-07-28.md) | Accepté |
| 0021 | [AGENTS.md et skills pour les développeurs](0021-agents-md-et-skills-pour-les-developpeurs.md) | Accepté |
| 0022 | [Lecture par les agents : Markdown négocié, llms.txt, Content Signals, WebMCP](0022-lecture-par-les-agents-markdown-negocie-llms-txt-content-sig.md) | Accepté |
| 0023 | [Trafic des agents : Web Bot Auth et politique par agent](0023-trafic-des-agents-web-bot-auth-et-politique-par-agent.md) | Accepté |
| 0024 | [AI Act art. 50 : traçabilité de l'IA par contenu et par bloc](0024-ai-act-art-50-tracabilite-de-l-ia-par-contenu-et-par-bloc.md) | Accepté |
| 0025 | [Reportés après la v1.0 : agents multi-étapes, A2A, commerce par agents](0025-reportes-apres-la-v1-0-agents-multi-etapes-a2a-commerce-par.md) | Accepté |
| 0026 | [Médias : imgproxy, tusd et Uppy](0026-medias-imgproxy-tusd-et-uppy.md) | Accepté |
| 0027 | [Recherche : PostgreSQL et pgvector, Bleve ou Meilisearch CE](0027-recherche-postgresql-et-pgvector-bleve-ou-meilisearch-ce.md) | Accepté |
| 0028 | [Admin : React, Inertia, shadcn/ui, icônes Lucide](0028-admin-react-inertia-shadcn-ui-icones-lucide.md) | Accepté |
| 0029 | [Visites guidées : driver.js](0029-visites-guidees-driver-js.md) | Accepté |
| 0030 | [Charte Rubrel : papier et encre](0030-charte-rubrel-papier-et-encre.md) | Accepté |
| 0031 | [Options d'interface v1](0031-options-d-interface-v1.md) | Accepté |
| 0032 | [Logo Lettrine](0032-logo-lettrine.md) | Accepté, à redessiner (voir 0035) |
| 0033 | [Porteur du projet : RuBee](0033-porteur-du-projet-rubee.md) | Accepté |
| 0034 | [Nom du produit : Lettrine](0034-nom-du-produit-lettrine.md) | Remplacé par 0035 |
| 0035 | [Nom du produit : Rubrel](0035-nom-du-produit-rubrel.md) | Accepté |

## Correspondance avec `docs/DECISIONS.md`

Chaque ligne de `DECISIONS.md` est couverte par exactement un ADR.

| Ligne de DECISIONS.md | ADR |
| --- | --- |
| Socle › Langage et framework | [0001](0001-laravel-go-comme-socle-applicatif.md) |
| Socle › Base de données | [0002](0002-postgresql-unique-jsonb-plein-texte-et-pgvector.md) |
| Socle › Modèle de contenu | [0003](0003-schema-de-contenu-hybride-versionne-en-base-et-exportable-en.md) |
| API et IA › Validation | [0004](0004-json-schema-comme-source-unique-valide-par-santhosh-tekuri-j.md) |
| API et IA › API publique | [0005](0005-huma-pour-l-api-publique-isole-derriere-notre-couche.md) |
| Édition et rendu › Articles | [0006](0006-plate-pour-les-articles-puck-pour-les-pages.md) |
| Édition et rendu › Pages | [0006](0006-plate-pour-les-articles-puck-pour-les-pages.md) |
| Édition et rendu › Rendu du site | [0007](0007-react-ssr-comme-moteur-de-reference-templ-en-second-moteur.md) |
| API et IA › IA | [0008](0008-ia-organisee-par-taches-et-profils-ecritures-ia-en-brouillon.md) |
| Édition et rendu › Extensions | [0009](0009-extensions-modules-go-puis-plugins-webassembly-wazero.md) |
| Structure › Licence | [0010](0010-licence-mit-du-coeur-dependances-compatibles-uniquement.md) |
| Capacités, skills et agents › Registre des capacités | [0014](0014-registre-unique-des-capacites.md) |
| Capacités, skills et agents › Skills de site | [0015](0015-skills-de-site-au-format-agent-skills-stockes-comme-contenus.md) |
| Capacités, skills et agents › Agents de site | [0016](0016-agents-de-site-role-dedie-brouillon-obligatoire-journal.md) |
| Socle › Cache et files | [0018](0018-valkey-pour-le-cache-et-les-files.md) |
| Socle › Contrat des champs | [0019](0019-contrat-des-types-de-champs-en-six-points.md) |
| API et IA › MCP | [0020](0020-mcp-sdk-go-officiel-specification-2026-07-28.md) |
| Capacités, skills et agents › MCP | [0020](0020-mcp-sdk-go-officiel-specification-2026-07-28.md) |
| Capacités, skills et agents › Skills pour développeurs | [0021](0021-agents-md-et-skills-pour-les-developpeurs.md) |
| Capacités, skills et agents › Lecture par les agents | [0022](0022-lecture-par-les-agents-markdown-negocie-llms-txt-content-sig.md) |
| Capacités, skills et agents › Trafic des agents | [0023](0023-trafic-des-agents-web-bot-auth-et-politique-par-agent.md) |
| Capacités, skills et agents › AI Act art. 50 | [0024](0024-ai-act-art-50-tracabilite-de-l-ia-par-contenu-et-par-bloc.md) |
| Capacités, skills et agents › Plus tard | [0025](0025-reportes-apres-la-v1-0-agents-multi-etapes-a2a-commerce-par.md) |
| Édition et rendu › Médias | [0026](0026-medias-imgproxy-tusd-et-uppy.md) |
| Édition et rendu › Recherche | [0027](0027-recherche-postgresql-et-pgvector-bleve-ou-meilisearch-ce.md) |
| Interface d'administration › Socle | [0028](0028-admin-react-inertia-shadcn-ui-icones-lucide.md) |
| Interface d'administration › Visites guidées | [0029](0029-visites-guidees-driver-js.md) |
| Interface d'administration › Charte | [0030](0030-charte-rubrel-papier-et-encre.md) |
| Interface d'administration › Options v1 | [0031](0031-options-d-interface-v1.md) |
| Interface d'administration › Logo | [0032](0032-logo-lettrine.md) |
| Structure › Porteur | [0033](0033-porteur-du-projet-rubee.md) |
| Structure › Nom | [0035](0035-nom-du-produit-rubrel.md) (remplace [0034](0034-nom-du-produit-lettrine.md)) |
