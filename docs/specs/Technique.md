# Spécifications techniques

## Architecture d'ensemble

&#91;embedded content: architecture d'ensemble · 4 entrées, 1 couche de services, 6 modules, 4 services externes\]

Quatre points d'entrée, une seule couche de services : les droits, la validation et le journal d'audit s'appliquent de la même façon, que la demande vienne d'un rédacteur, d'un front ou d'un agent. Les modules du cœur utilisent la même API d'extension que les modules tiers.

## Principes de code

Ligne directrice : **du code dans l'esprit Laravel**. Il doit être fluide, se lire comme une phrase et dire ce qu'il fait. Un développeur qui découvre un fichier doit comprendre l'intention sans lire l'implémentation. Ces principes s'appliquent au cœur, aux modules, à l'admin et au code produit par les agents. Ils sont vérifiés en revue et, quand c'est mesurable, par le harness.

### Un code qui parle

- **API fluides et expressives** pour tout ce que les développeurs de modules et de thèmes manipulent : requêtes de contenu, déclaration du schéma, routes, tâches, hooks. Les méthodes s'enchaînent dans l'ordre où l'on pense, et l'appel final exécute.
- **Des noms qui disent l'intention** : `Published()`, `Latest()`, `ForLocale("fr")`, `Required()`, plutôt que des paramètres booléens ou des options anonymes. Un booléen en argument est un signal d'alerte : il cache souvent deux méthodes.
- **Convention plutôt que configuration** : des valeurs par défaut raisonnables, et une configuration uniquement pour s'en écarter. Un module minimal tient en quelques lignes.
- **Le cas courant en une ligne, le cas rare possible** : l'API simple d'abord ; l'accès bas niveau reste disponible, jamais imposé.

Exemple de la direction visée (à ajuster aux API réelles de Laravel Go) :

```go
// Déclarer une collection
schema.Collection("articles").
    Label("Articles").
    Fields(
        field.Text("title").Required().Localized(),
        field.RichText("body").Localized(),
        field.Relation("category").To("categories"),
    ).
    Help("articles.collection")

// Lire des contenus
articles, err := content.Query(ctx, "articles").
    Published().
    ForLocale("fr").
    Where("category.slug", "renovation").
    Latest().
    Paginate(20)
```

### Idiomatique en Go, sans magie

L'esprit Laravel ne doit pas faire perdre ce qui fait la force de Go :

- **Erreurs explicites** : pas de `panic` dans le code métier ; une chaîne fluide renvoie son erreur à l'appel final, jamais en cours de route.
- **`context.Context` en premier argument** de tout ce qui fait des entrées-sorties.
- **Pas d'état global caché** : pas de façades qui masquent des dépendances ; les services sont injectés et testables. Un raccourci global n'est accepté que s'il est fourni par Laravel Go lui-même et documenté.
- **Petites interfaces** définies là où elles sont utilisées, typage fort, génériques quand ils évitent une duplication réelle.
- **Pas de réflexion pour faire « joli »** : préférer la génération de code (depuis le schéma) à la magie à l'exécution.

### DRY

- **Une seule source pour chaque règle** : le JSON Schema pour les champs et la validation, les tokens pour la charte, les fichiers de traduction pour les textes. Admin, API, MCP, aide et tests en dérivent.
- **Générer plutôt que recopier** : client TypeScript, outils MCP, formulaires de l'admin, documentation OpenAPI et tests d'autorisation sont générés, jamais écrits deux fois à la main.
- **Règle de trois** : une logique répétée trois fois devient une fonction, un composant ou un helper partagé. Avant deux, ne pas abstraire par anticipation.
- **Composants partagés côté admin** : un écran se compose de composants existants (shadcn/ui, composants Rubrel) ; un besoin nouveau enrichit un composant plutôt que d'en dupliquer un.
- **Contrôlé par le harness** : détection de code dupliqué (`dupl` pour Go, `jscpd` pour le front) avec un seuil bloquant ; toute exception est justifiée dans la MR.

### Lisibilité

- Code, identifiants et commentaires techniques en anglais ; documentation utilisateur en français et en anglais.
- Fonctions courtes, un seul niveau d'abstraction par fonction, retour anticipé plutôt qu'imbrication.
- Un commentaire explique le pourquoi, jamais le quoi.
- `gofmt`, `golangci-lint` et Prettier sans exception ; le style ne se discute pas en revue.

## Stack et briques

| Couche | Choix | Licence | Rôle |
| --- | --- | --- | --- |
| Socle | Laravel Go (bêta) | À vérifier | Routage, auth, sessions, files d'attente, workflows durables, Inertia, Reverb |
| Langage | Go (version stable courante) | BSD | Binaire unique |
| Base de données | PostgreSQL + pgvector | PostgreSQL | Contenu en JSONB, plein texte, vecteurs |
| Cache et files | Valkey (compatible Redis) | BSD | Cache pleine page, verrous, files |
| API publique | Huma | MIT | REST, OpenAPI 3.1, validation |
| Validation | santhosh-tekuri/jsonschema | Apache-2.0 | Validation JSON Schema 2020-12 |
| MCP | SDK Go officiel MCP, spécification 2026-07-28 | Apache-2.0 / MIT | Serveur et client MCP |
| IA | Couche « tâches » maison ; Bifrost en option | Apache-2.0 | Multi-fournisseurs |
| Images | imgproxy (service séparé) | MIT | Redimensionnement, conversion, URLs signées |
| Envoi de fichiers | tusd + Uppy | MIT | Envoi reprenable vers S3 / Cellar |
| Plugins | wazero | Apache-2.0 | Exécution WebAssembly isolée (après la v1.0) |
| Admin | React, Inertia, shadcn/ui, Radix, cmdk, driver.js | MIT | Interface d'administration |
| Édition | Puck (pages), Plate (articles) | MIT | Éditeurs |
| Front | React SSR (référence), templ + templUI (second moteur) | MIT | Rendu des thèmes |
| Recherche gros sites | Meilisearch Community Edition (module) | MIT | Recherche hybride |

## Modèle de données

Le schéma de contenu est une donnée versionnée, pas une structure de tables : ajouter un champ ne modifie jamais la base. Les contenus vivent dans une table générique avec leurs champs en JSONB.

| Table | Contenu | Points clés |
| --- | --- | --- |
| `schema_definitions` | Collections, modèles, jeux de champs, classifications, globals, menus, médiathèques | Définition JSON, version, origine (admin ou module), verrou si déclarée par un module |
| `schema_revisions` | Historique du schéma | Diff, auteur, date ; permet l'annulation |
| `entries` | Tous les contenus | `collection`, `blueprint`, `slug`, `status`, `locale`, `author_id`, dates, `data` (JSONB), `search` (tsvector), `deleted_at` |
| `entry_revisions` | Révisions des contenus | Instantané `data`, auteur humain ou agent, motif |
| `entry_relations` | Références entre contenus, termes et médias | Source, champ, cible, ordre ; alimente les liens inverses |
| `terms` | Termes de classification | Arbre (parent, chemin), `data` JSONB |
| `assets` | Médias | Fichier, métadonnées techniques, `data` JSONB, empreinte perceptuelle, droits d'usage |
| `embeddings` | Vecteurs | Objet ciblé, modèle, dimension, vecteur `halfvec`, index HNSW |
| `users`, `roles`, `permissions` | Utilisateurs et droits | Passkeys, 2FA, droits par collection, champ et action |
| `api_tokens` | Jetons API et MCP | Portée, expiration, empreinte uniquement (jamais le jeton en clair) |
| `audit_log` | Journal d'audit | Acteur (humain, jeton, agent), action, cible, avant/après ; table en ajout seul |
| `ai_jobs` | Traitements IA | Tâche, profil, coût, statut, résultat proposé |
| `help_entries` | Aide contextuelle | Clé, rôle, langue, contenu, origine (module ou site) |
| `extensions` | Extensions installées | Manifeste, version, capacités acceptées |
| `agents` | Agents de site | Modèle d'origine, rôle, skills, capacités autorisées, profil de modèle, budget, déclencheurs |
| `agent_runs` | Exécutions des agents | Déclencheur, étapes, capacités appelées, coût, résultat proposé, statut ; table en ajout seul |

**Champs promus.** Un champ marqué « indexé » dans l'admin devient une colonne générée à partir du JSONB, avec un index B-tree, créée en tâche de fond (`CREATE INDEX CONCURRENTLY`). Un index GIN couvre les autres requêtes sur `data`.

**Multilingue.** Une entrée par locale, reliées par un identifiant de groupe ; les champs partagés sont recopiés à l'enregistrement.

**Migrations de contenu.** Renommer ou changer le type d'un champ génère une migration de données explicite, testée à blanc avant exécution.

## API et intégrations

Toutes les interfaces (admin, API publique, MCP, import) passent par **la même couche de services**, qui applique droits, validation, hooks et journal d'audit. Aucune ne parle directement à la base.

- **API REST publique** sous `/api/v1`, décrite en OpenAPI 3.1 générée depuis le schéma à chaque changement, servie avec Huma.
- **Grammaire de requête unique** pour toutes les collections : `filter` (JSON : `eq`, `ne`, `in`, `contains`, `gt`, `lt`, `between`, `near`), `fields`, `sort`, `include` (profondeur de relations, maximum 3), `locale`, pagination par curseur.
- **Erreurs** au format Problem Details (RFC 9457), identiques partout.
- **Authentification** : session pour l'admin ; jetons à portée limitée pour l'API et le MCP ; limitation de débit par jeton et par IP.
- **Versionnement** : le préfixe `v1` ne casse jamais ; les ruptures passent par `v2` avec une période de recouvrement de six mois.
- **Webhooks** signés (HMAC) sur création, modification, publication, dépublication, suppression ; reprises automatiques avec délai croissant.
- **Serveur MCP** généré depuis le schéma (un outil par collection et par action), en transport HTTP, avec les droits du jeton ; les écritures créent des brouillons.
- **Client MCP** : l'assistant de l'admin peut appeler des serveurs MCP déclarés par l'administrateur technique.
- **SDK TypeScript** généré depuis l'OpenAPI pour les fronts headless.

## Rendu et thèmes

Le cœur expose une **interface de rendu** ; un thème choisit son moteur. Les contenus restent du JSON typé (arbre de blocs Plate, arbre Puck), jamais du HTML stocké.

| Moteur | Statut | Pour quoi | Coût |
| --- | --- | --- | --- |
| React SSR (Inertia) | Référence v1 | Thèmes riches ; mêmes composants que l'aperçu Puck | Runtime Node pour le rendu serveur |
| templ | Second moteur (v1.0) | Thèmes orientés performance, 100 % Go | Chaque bloc en double version |
| Headless | Dès le MVP | Fronts Next.js existants | Le front est à la charge du projet |

- **Un bloc** = un schéma (champs, validation) + un rendu par moteur + un composant d'édition. La version templ des blocs du cœur est générée par agents puis vérifiée par des tests de rendu croisés (même HTML normalisé attendu).
- **Un thème** = blocs, gabarits par collection, styles Tailwind, aide contextuelle propre ; empaqueté comme un module.
- **Cache pleine page** dans Valkey, invalidé par étiquettes à la publication (contenu, termes, menus et globals concernés).
- **Sortie lisible par les IA** générée par le cœur : `llms.txt`, version Markdown de chaque page, données structurées.
- **Négociation de contenu** : une requête `Accept: text/markdown` reçoit la version Markdown de la page (rendue depuis l'arbre de blocs, pas convertie depuis le HTML), avec l'en-tête `Vary: Accept`. `llms.txt` et les Content Signals de `robots.txt` sont générés depuis les réglages.
- **WebMCP** : un thème peut déclarer ses formulaires (recherche, contact, inscription) comme outils WebMCP, par l'API déclarative, en amélioration progressive ; chaque outil correspond à une capacité publique du registre.

## IA, médias et recherche

**Couche IA par tâches.** Le code métier appelle une interface `TaskRunner` avec une tâche (`write`, `translate`, `vision`, `embed`, `classify`, `review`, `help`). Le profil configuré décide du fournisseur et du modèle. Chaque appel enregistre coût, durée et résultat dans `ai_jobs`, et s'arrête si le budget du site est atteint. Les sorties sont validées contre un schéma JSON avant toute utilisation.

**Traitements asynchrones.** Tout ce qui est lent passe par les files d'attente de Laravel Go, avec reprises :

1. Envoi de média terminé → extraction des métadonnées et de l'empreinte → analyse vision → vectorisation → suggestions en attente de validation.
2. Publication d'un contenu → mise à jour du plein texte et des embeddings → recalcul des contenus liés → invalidation du cache → webhooks.
3. Changement de modèle d'embeddings → réindexation progressive, l'ancien index restant actif jusqu'à la fin.

**Images.** Les fichiers vont directement dans le stockage objet via tusd. imgproxy les sert redimensionnés à partir d'URLs signées par le CMS, derrière le CDN.

**Recherche.** Interface `SearchIndex` avec PostgreSQL (plein texte + pgvector, fusion des classements) comme implémentation par défaut ; Meilisearch en module pour les gros sites.

## Extensions

Une seule API d'extension, deux modes d'exécution :

- **Modules Go** (MVP) : paquets Go importés à la compilation, enregistrés au démarrage via `cms.Register(module)`. Ils peuvent livrer des composants React pour les emplacements d'admin.
- **Plugins WebAssembly** (après la v1.0) : exécutés par wazero, sans accès direct au système, à la base ni au réseau. Chaque capacité acceptée devient une fonction hôte ; tout le reste est refusé. Limites de mémoire et de temps d'exécution par appel. Interface d'admin uniquement déclarative (formulaires générés depuis des champs).

**Manifeste** (`extension.json`) : identifiant, version, compatibilité avec le cœur, signature, contributions, capacités demandées, migrations.

**Points d'extension** : collections et schéma, types de champs, blocs, hooks synchrones (`entry.validate`, `entry.beforeSave`), événements asynchrones (`entry.published`, `asset.uploaded`), tâches planifiées, routes d'API, emplacements d'admin, entrées d'aide, tâches IA, outils MCP, commandes de la palette ⌘K.

**Règle de conception** : le cœur lui-même est écrit comme un ensemble de modules utilisant cette API publique. Si une fonction du cœur a besoin d'un accès privé, l'API d'extension est incomplète.

### Événements, filtres et surcharges

L'équivalent des hooks WordPress (actions et filtres), en typé. Quatre mécanismes, du plus léger au plus profond :

| Mécanisme | Équivalent | Usage | Peut bloquer |
| --- | --- | --- | --- |
| Événements | `do_action` | Réagir à un fait accompli (publication, import de média) ; synchrone ou en file d'attente | Non |
| Filtres | `apply_filters` | Modifier une valeur au passage (métadonnées SEO, HTML d'un bloc, champs d'un formulaire d'admin, requête) | Non |
| Intercepteurs | Middleware Laravel | Envelopper une opération sensible (validation, sauvegarde, publication) : la refuser avec une erreur explicite ou agir avant et après | Oui |
| Conteneur de services | Conteneur Laravel | Remplacer une implémentation entière (recherche, stockage, courriel) | — |

```go
// Événement : réagir à une publication, en file d'attente
events.On(entry.Published{}, func(ctx context.Context, e entry.Published) error {
    return newsletter.Notify(ctx, e.Entry)
}).Queued()

// Filtre : typé, ordonné par priorité, ne change jamais le type de la valeur
filters.Add(seo.Meta, func(ctx context.Context, m seo.MetaData, e *entry.Entry) seo.MetaData {
    m.Title += " | Atelier Nord"
    return m
}).Priority(20)

// Intercepteur : refuser une publication
interceptors.Around(entry.Publish, func(ctx context.Context, op entry.PublishOp, next entry.PublishFunc) error {
    if op.Entry.MissingAltText() {
        return errs.Rejected("images sans texte alternatif")
    }
    return next(ctx, op)
})

// Conteneur : remplacer un service
app.Bind[search.Index](meilisearch.New)
```

- **Déclarés par le cœur** : chaque événement, filtre et intercepteur est un type Go déclaré une fois, avec sa documentation ; aucun nom en chaîne de caractères. Les modules déclarent les leurs de la même façon.
- **Ordre déterministe** : priorité, puis ordre d'enregistrement des modules ; aucun effet de l'ordre de chargement des fichiers.
- **Catalogue généré** depuis le code : documentation, skill pour les agents et page « Points d'extension » dans l'admin technique.
- **Traçabilité** : en mode débogage, la barre de profilage liste pour chaque requête les filtres et intercepteurs appliqués, leur module d'origine et leur durée.
- **Sécurité** : aucun filtre ni intercepteur ne contourne les droits, appliqués avant et après eux par la couche de services. Les plugins WebAssembly n'accèdent qu'aux événements et filtres déclarés dans leur manifeste.
- **Capacités** : chaque capacité du registre émet ses événements et accepte ses intercepteurs (`capability.Before`, `capability.After`) ; étendre une capacité étend aussi ce qu'en font le MCP et les agents.
- **Thèmes** : un thème enfant peut remplacer le rendu d'un bloc ou un gabarit de collection, sur le modèle de la hiérarchie de gabarits de WordPress.

## Capacités, skills et agents

### Registre des capacités

Toute action exposée hors du code (admin, API, MCP, palette ⌘K, agents, WebMCP) est d'abord une **capacité** déclarée dans un registre unique, sur le modèle de l'Abilities API de WordPress 6.9 :

```go
capability.Register("entries.create-draft").
    Label("Créer un brouillon").
    Input(schema.Ref("entry-draft")).
    Output(schema.Ref("entry")).
    Permission("entries.write").
    Expose(capability.MCP, capability.Palette, capability.Agents).
    Handle(drafts.Create)
```

- Entrées et sorties décrites en JSON Schema, droits vérifiés par la couche de services, journal d'audit automatique.
- Le serveur MCP, la palette ⌘K et les agents lisent le registre : aucun outil n'est écrit à la main pour une surface donnée.
- Les modules déclarent leurs capacités par la même API ; les plugins WebAssembly, plus tard, aussi.

### Skills

- **Format** : Agent Skills (dossier avec `SKILL.md` : nom, description, instructions, références), standard désormais porté par l'Agentic AI Foundation.
- **Skills de site** : stockés dans une collection système versionnée, éditables dans l'admin, fournis aussi par les modules ou les thèmes. Seuls le nom et la description sont chargés au départ ; le corps est lu quand la tâche le demande (divulgation progressive).
- **Exposition** : l'assistant interne et les agents de site les appliquent ; le serveur MCP les publie comme ressources et prompts pour les agents externes.
- **Sécurité** : un skill de site ne contient pas de script exécutable ; il ne peut référencer que des capacités du registre, avec les droits de l'appelant.

### Agents de site

Un agent = un rôle dédié + des skills + une liste de capacités autorisées + un profil de modèle + un budget + des déclencheurs.

- **Exécution** : workflows durables de Laravel Go (reprise après panne, délai, plafond d'étapes et de coût par exécution).
- **Boucle** : l'agent appelle les capacités du registre via la couche `TaskRunner` ; il ne peut ni publier, ni supprimer, ni modifier les réglages ou les droits.
- **Entrées non fiables** : contenus, médias et pages lus par l'agent sont balisés comme données ; aucune instruction trouvée dedans n'élargit ses droits.
- **Traçabilité** : table `agent_runs` (agent, déclencheur, étapes, capacités appelées, coût, résultat, auteur de la configuration) ; chaque brouillon produit est marqué « généré par IA » (AI Act).
- **Plus tard** : agents personnalisés multi-étapes, agents fournis par les modules, carte d'agent A2A pour les exposer.

### Trafic des agents sur le site public

Vérification des signatures Web Bot Auth (HTTP Message Signatures, RFC 9421) au niveau du middleware ; politique par opérateur d'agent (autoriser, limiter, bloquer) et statistiques dans l'admin. Le paiement par requête (HTTP 402) reste hors périmètre.

## Sécurité technique

Référentiel visé : **OWASP ASVS niveau 2**. Les mesures ci-dessous sont des exigences, chacune couverte par un test ou un contrôle du harness.

- **Authentification** : passkeys (WebAuthn), mot de passe haché en Argon2id + 2FA TOTP, SSO OIDC ; verrouillage progressif après échecs ; sessions révoquables ; ré-authentification avant les actions sensibles.
- **Autorisations** : refus par défaut ; chaque service vérifie le droit pour la collection, le champ et l'action ; tests d'autorisation générés pour chaque route et chaque outil MCP.
- **Entrées** : toute donnée validée contre le JSON Schema ; requêtes SQL paramétrées uniquement ; texte riche stocké en JSON et rendu par liste blanche de balises.
- **Sorties** : échappement contextuel par défaut ; en-têtes de sécurité stricts (CSP avec nonces, HSTS, `X-Content-Type-Options`, `Referrer-Policy`, `Permissions-Policy`).
- **Fichiers** : type vérifié par contenu, jamais servi depuis l'application ; SVG nettoyés ; aucun fichier envoyé ne peut être exécuté.
- **Production immuable** : binaire en lecture seule, aucune modification de code ou de thème depuis l'admin.
- **Secrets** : variables d'environnement uniquement ; jetons API stockés en empreinte ; clés des fournisseurs IA chiffrées en base.
- **IA** : contenus et médias traités comme des données non fiables dans les prompts ; l'IA n'agit qu'avec les droits de l'utilisateur ou du jeton ; aucune action destructive possible via MCP.
- **Requêtes sortantes** (webhooks, import, MCP client) : protection contre la falsification de requêtes côté serveur (SSRF), liste d'hôtes autorisés, blocage des adresses internes.
- **Chaîne d'approvisionnement** : dépendances verrouillées, analysées à chaque build ; releases signées avec provenance ; SBOM publié à chaque version.

## Infrastructure, déploiement et exploitation

**Hébergement de référence : Clever Cloud.** L'application tourne en binaire (ou image Docker), PostgreSQL géré avec pgvector activé sur demande au support, Valkey pour le cache et les files, Cellar (S3) pour les médias, imgproxy en application séparée derrière le CDN. Le binaire reste portable vers tout hébergeur (Infomaniak, AWS, serveur dédié).

**Environnements** : local (Docker Compose), intégration (chaque merge request), recette, production.

**Dépôt et CI** : dépôt RuBee, distinct de l'infrastructure AmphiBee. La CI exécute le harness complet (onglet Harness) ; déploiement automatique en intégration, manuel et versionné en production.

**Déploiement** : sans interruption (nouvelle instance, contrôle de santé, bascule) ; migrations compatibles avec l'ancienne et la nouvelle version (ajout d'abord, suppression à la version suivante) ; retour arrière en une commande.

**Observabilité** : OpenTelemetry pour traces, métriques et journaux structurés ; points `/health` et `/ready` ; tableaux de bord des cibles de performance ; alertes sur taux d'erreur, latence p95, file d'attente, budget IA.

**Sauvegardes** : sauvegarde quotidienne de la base et versionnement du stockage objet ; restauration testée automatiquement chaque mois dans un environnement jetable.

## Décisions d'architecture (ADR)

Chaque décision structurante est consignée dans `docs/adr/` (contexte, options, décision, conséquences). Les agents les lisent avant toute tâche et ne peuvent pas les contredire sans une nouvelle ADR validée par Olivier.

| N° | Décision | Statut |
| --- | --- | --- |
| 0001 | Laravel Go comme socle applicatif | Acceptée |
| 0002 | PostgreSQL unique (JSONB, plein texte, pgvector) | Acceptée |
| 0003 | Schéma hybride versionné en base, export fichiers | Acceptée |
| 0004 | JSON Schema comme source unique (validation, admin, API, MCP) | Acceptée |
| 0005 | Huma pour l'API publique, isolé derrière notre couche | Acceptée |
| 0006 | Puck pour les pages, Plate pour les articles | Acceptée |
| 0007 | React SSR comme moteur de référence, templ en second moteur | Acceptée |
| 0008 | IA par tâches et profils ; écritures IA en brouillon | Acceptée |
| 0009 | Extensions : modules Go puis plugins WebAssembly (wazero) | Acceptée |
| 0010 | Licence MIT du cœur, dépendances compatibles uniquement | Acceptée |
| 0011 | Grammaire de requête et format d'erreur de l'API | À rédiger |
| 0012 | Stratégie de cache et d'invalidation | À rédiger |
| 0013 | Modèle de permissions et de jetons | À rédiger |
| 0014 | Registre unique des capacités, source des outils MCP, de la palette ⌘K, des agents et de WebMCP | À rédiger (avant le POC) |
| 0015 | Skills au format Agent Skills, stockés comme contenus versionnés | À rédiger |
| 0016 | Agents de site : droits d'un rôle, brouillon obligatoire, workflows durables | À rédiger |
| 0017 | Points d'extension typés : événements, filtres, intercepteurs et conteneur de services | Proposée (`docs/adr/0017-points-d-extension-types.md`) |
