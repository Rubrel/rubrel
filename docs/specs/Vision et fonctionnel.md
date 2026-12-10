# CMS RuBee — dossier de projet

Dec 10, 2026 · @Olivier

## Synthèse

Le projet vise un CMS open source en Go (Laravel Go + PostgreSQL), conçu pour l'IA, aussi malléable que WordPress, sûr par conception et agréable à utiliser. Il est développé par Olivier sur son temps personnel et porté par RuBee. Le cœur sera sous licence MIT, avec des modules premium sous licence commerciale.

Le dossier compte quatre onglets :

| Onglet | Contenu | Pour qui |
| --- | --- | --- |
| Vision et fonctionnel | Positionnement, personas, périmètre par version, spécifications fonctionnelles, exigences non fonctionnelles, jalons, risques | Associés, partenaires, futurs clients pilotes |
| Technique | Architecture, stack, données, API, rendu, IA, extensions, sécurité, infrastructure, décisions d'architecture | Développeurs, agents |
| Développement par agents | Organisation du dépôt, cycle de travail, rôles d'agents, garde-fous, mesure | Olivier et les agents |
| Harness | Portes de contrôle automatiques : qualité, sécurité, performance, fiabilité, accessibilité, IA, conformité ; critères de mise en production | Tous |

La règle qui structure tout le projet : **un schéma unique, décrit en JSON Schema, d'où découlent l'admin, l'API, la validation, l'aide et les outils IA**. La règle qui structure le développement : **aucun code, humain ou agent, n'est fusionné sans que toutes les portes du harness soient vertes**.

Ce dossier s'appuie sur l'étude préalable du 10 décembre 2026 (choix des briques, comparaisons, sources).

## Vision et positionnement

**Vision : le CMS que l'on peut confier à la fois à un rédacteur, à un développeur et à un agent IA, sans compromis sur la sécurité.**

### Le problème

- **WordPress** reste la référence pour sa souplesse (types de contenus, taxonomies, extensions), mais sa surface d'attaque vient surtout des plugins tiers, son admin se surcharge et son modèle de données (métadonnées clé-valeur, HTML sérialisé) se prête mal à l'IA.
- **Les CMS headless** (Payload, Strapi, Sanity) sont modernes mais délèguent le site et l'ergonomie éditoriale au projet.
- **EmDash** (Cloudflare) vise la même cible avec des plugins isolés et un serveur MCP, mais en TypeScript/Astro, sans page builder visuel, et pensé d'abord pour l'écosystème Cloudflare.

### La proposition de valeur

| Pour | Le CMS apporte |
| --- | --- |
| Rédacteurs | Une admin épurée, un éditeur d'articles fluide, un page builder encadré par la charte, une aide contextuelle et un assistant IA |
| Développeurs et agences | Un modèle de contenu malléable, une API cohérente et auto-décrite, un déploiement en binaire unique |
| Agents IA | Un serveur MCP natif, un schéma lisible, des écritures validées et toujours en brouillon |
| Clients finaux | La sécurité (aucun code tiers non maîtrisé, code immuable en production), la performance, un hébergement européen possible |

### Différenciation

| Critère | WordPress | Statamic | EmDash | Notre CMS |
| --- | --- | --- | --- | --- |
| Langage | PHP | PHP (Laravel) | TypeScript | Go |
| Stockage | MySQL (clé-valeur) | Fichiers plats ou base | Base | PostgreSQL (JSONB + vecteurs) |
| Page builder | Gutenberg | Bard / sets | Non | Puck |
| Extensions | Plugins PHP sans isolation | Addons PHP | Plugins isolés | Modules Go + plugins WebAssembly isolés |
| IA native | Via plugins | Partielle | MCP natif | MCP + IA par tâches + médiathèque indexée |
| Aide contextuelle extensible | Onglets d'aide basiques | Non | Non | API d'aide surchargeable par site |
| Licence | GPL | Propriétaire (Pro) | MIT | MIT + modules premium |

### Modèle économique (RuBee)

- **Cœur gratuit et open source** (MIT) pour l'adoption.
- **Modules premium** sous licence commerciale : IA avancée, workflows de validation, multisite, connecteurs (CRM, DAM).
- **Services** : hébergement géré, support, migration depuis WordPress, formation, via des agences partenaires dont AmphiBee.
- **Plus tard** : une offre SaaS, avec la facturation déjà identifiée dans des kits Go existants.

## Rôles et personas

Cinq rôles par défaut, chacun avec une admin à sa mesure. Les rôles sont modifiables et les droits se règlent par collection, par champ et par action.

| Rôle | Qui | Ce qu'il fait | Ce qu'il ne voit pas |
| --- | --- | --- | --- |
| Administrateur technique | Développeur de l'agence | Crée collections, modèles et champs, installe des extensions, configure l'IA | — |
| Administrateur de site | Responsable communication client | Gère utilisateurs, réglages, menus, contenus globaux, profils IA autorisés | Schéma, extensions |
| Éditeur | Responsable éditorial | Relit, valide et publie tous les contenus, gère les classifications | Réglages techniques |
| Rédacteur | Contributeur régulier | Crée et modifie ses contenus, soumet à validation, utilise l'assistant IA | Contenus des autres (selon réglage), réglages |
| Agent IA | Assistant interne ou agent externe via MCP | Lit, propose des brouillons, classe des médias, dans la limite de son jeton | Publication directe, réglages, utilisateurs |

Persona de référence pour arbitrer l'ergonomie : **une rédactrice non technique qui publie deux articles par semaine** et doit y arriver sans formation, en s'appuyant uniquement sur l'aide contextuelle.

## Périmètre par version

Le MVP correspond à la bêta ouverte aux clients pilotes ; la v1.0 est la première version mise en production chez des clients. La colonne Version est modifiable directement.

| Domaine | Fonction | Version |
| --- | --- | --- |
| Contenu | Collections, modèles et jeux de champs éditables dans l'admin | MVP |
| Contenu | Classifications hiérarchiques et à plat | MVP |
| Contenu | Contenus globaux et menus | MVP |
| Contenu | Références, références polymorphes et liens inverses | MVP |
| Contenu | Export et import du schéma en fichiers pour Git | v1.0 |
| Édition | Éditeur d'articles (Plate) | MVP |
| Édition | Page builder (Puck) avec blocs verrouillés sur la charte | MVP |
| Édition | Révisions, brouillons, publication programmée | MVP |
| Édition | Aperçu en direct côte à côte | v1.0 |
| Édition | Workflows de validation multi-étapes (premium) | Plus tard |
| Médias | Médiathèque, envoi reprenable, point focal, recadrages | MVP |
| Médias | Analyse IA à l'import, recherche naturelle, détection de doublons | v1.0 |
| Médias | Droits d'usage avec alertes d'expiration | v1.0 |
| Recherche | Recherche globale ⌘K dans l'admin et recherche sur le site | MVP |
| Recherche | Contenus liés par similarité sémantique | v1.0 |
| IA | Serveur MCP (lecture, brouillons) | MVP |
| IA | Registre unique des capacités (MCP, palette ⌘K, agents, WebMCP) | MVP |
| IA | Conformité à la spécification MCP 2026-07-28 (cœur sans état) | MVP |
| IA | Skills pour développeurs livrés avec les modèles de projet (AGENTS.md, .agents/skills) | MVP |
| IA | Skills de site : charte éditoriale, ton de marque, SEO, procédures | v1.0 |
| IA | MCP Apps : relire et valider un brouillon depuis Claude ou ChatGPT | v1.0 |
| Agents | Agents de site à partir de modèles, déclenchés à la main, sur événement ou par calendrier | v1.0 |
| Agents | Agents personnalisés, enchaînements multi-étapes, agents fournis par les modules, exposition A2A | Plus tard |
| Front | Lecture par les agents : Markdown négocié (Accept: text/markdown), llms.txt, Content Signals | MVP |
| Front | Outils WebMCP déclarés par les thèmes (recherche, contact, inscription) | v1.0 |
| Sécurité | Vérification Web Bot Auth, politique et statistiques par agent | v1.0 |
| Conformité | Traçabilité de l'IA par contenu, mention AI Act, métadonnées C2PA dans la médiathèque | v1.0 |
| Commerce | Commerce par agents (UCP, ACP) via un module | Plus tard |
| IA | Assistant de rédaction, traduction, texte alternatif | v1.0 |
| IA | Profils de modèles par tâche, budgets | v1.0 |
| Aide | API d'aide contextuelle, indices et panneau d'aide | MVP |
| Aide | Visites guidées et assistant d'aide IA | v1.0 |
| Utilisateurs | Rôles, droits par collection et par champ, passkeys, 2FA | MVP |
| Multilingue | Champs localisables ou partagés, traduction assistée | v1.0 |
| Multisite | Plusieurs sites dans une instance (premium) | Plus tard |
| SEO | Métadonnées, sitemap, données structurées, llms.txt, redirections | MVP |
| Extensions | Modules Go compilés | MVP |
| Extensions | Plugins WebAssembly isolés et registre | Plus tard |
| Front | Rendu React SSR et mode headless | MVP |
| Front | Second moteur de rendu templ | v1.0 |
| Import | Import WordPress (articles, pages, médias, champs ACF, taxonomies) | v1.0 |
| API | REST + OpenAPI 3.1, webhooks | MVP |
| API | GraphQL | Plus tard |

## Spécifications fonctionnelles

Chaque exigence porte un identifiant (`F-DOMAINE-NN`). Les spécifications détaillées remises aux agents (dossier `specs/` du dépôt) et les tests du harness y font référence, ce qui assure la traçabilité du besoin jusqu'au test.

### Modèle de contenu

- **F-CONT-01** L'administrateur technique crée une collection (nom, slug, URL, icône, tri par date, manuel ou en arbre) sans écrire de code.
- **F-CONT-02** Une collection peut avoir plusieurs modèles ; le rédacteur choisit le modèle à la création d'un contenu.
- **F-CONT-03** Les jeux de champs sont réutilisables entre modèles ; modifier un jeu met à jour tous les modèles qui l'utilisent.
- **F-CONT-04** Types de champs du cœur : texte, texte long, texte riche, nombre, booléen, date et heure, liste de choix, référence, média, lien, couleur, géolocalisation, groupe, répéteur, blocs, JSON.
- **F-CONT-05** Chaque champ règle : obligatoire, valeur par défaut, validation, aide, affichage conditionnel, visibilité par rôle, localisable ou partagé, indexé pour le tri et le filtre.
- **F-CONT-06** Classifications hiérarchiques ou à plat, rattachées à une ou plusieurs collections ; chaque terme a son modèle et sa page publique optionnelle.
- **F-CONT-07** Contenus globaux (formulaires uniques) et menus (arbres de liens internes ou externes).
- **F-CONT-08** Références simples, multiples et polymorphes ; la fiche d'un contenu affiche où il est utilisé ; la suppression d'un contenu référencé demande confirmation.
- **F-CONT-09** Toute modification du schéma est versionnée, annulable, et refuse les changements qui perdraient des données sans migration explicite.

### Édition et publication

- **F-EDIT-01** Mode « Article » : éditeur par blocs fluide (menu `/`, glisser-déposer, blocs riches : encart, citation, média, appel à l'action, intégration).
- **F-EDIT-02** Mode « Page » : page builder visuel n'utilisant que les blocs définis par le thème ; modèles de pages verrouillables par section.
- **F-EDIT-03** Statuts : brouillon, en relecture, planifié, publié, archivé ; publication et dépublication programmées.
- **F-EDIT-04** Sauvegarde automatique, révisions comparées côte à côte, restauration en un clic.
- **F-EDIT-05** Verrouillage doux : un avertissement si une autre personne modifie le même contenu.
- **F-EDIT-06** Aperçu fidèle au rendu du thème, sur trois tailles d'écran.

### Médiathèque

- **F-MED-01** Envoi par glisser-déposer, reprenable, jusqu'à 2 Go par fichier (réglable).
- **F-MED-02** Plusieurs médiathèques par site, chacune avec son modèle de métadonnées.
- **F-MED-03** Point focal, recadrages par format, conversion WebP/AVIF à la volée.
- **F-MED-04** Analyse IA à l'import : description, texte alternatif, mots-clés, termes suggérés ; toujours proposés, jamais imposés.
- **F-MED-05** Recherche en langage naturel, filtres, collections intelligentes (recherches enregistrées), détection de doublons.
- **F-MED-06** Droits d'usage : crédit, licence, date d'expiration avec alerte, utilisation listée.

### Recherche et contenus liés

- **F-RECH-01** Palette ⌘K : recherche et actions dans toute l'admin, selon les droits.
- **F-RECH-02** Recherche publique hybride (mots-clés et sens), tolérante aux fautes, à facettes.
- **F-RECH-03** Contenus liés activables par collection : liens manuels prioritaires, puis classifications partagées, puis similarité ; épinglage et exclusion par le rédacteur.

### IA

- **F-IA-01** Profils de modèles configurables par tâche (rédaction, traduction, vision, embeddings, classification, contrôle qualité, aide).
- **F-IA-02** Toute écriture de l'IA crée un brouillon ou une suggestion, avec diff à valider.
- **F-IA-03** Serveur MCP exposant contenus, schéma, médias et classifications avec les droits du jeton.
- **F-IA-04** Journal des actions IA, budget mensuel par site, marquage des contenus générés ou modifiés par l'IA.
- **F-IA-05** Aucun envoi de données à un fournisseur non configuré et accepté par l'administrateur.
- **F-IA-06** Un registre unique des capacités : chaque action du cœur ou d'un module (créer un brouillon, traduire, classer un média…) est déclarée une fois, typée par JSON Schema, avec ses droits. Elle est exposée automatiquement au serveur MCP, à la palette ⌘K, aux agents et, si le thème le permet, en WebMCP.
- **F-IA-07** Skills de site au format Agent Skills (SKILL.md) : charte éditoriale, ton de marque, checklist SEO, procédure de relecture. Stockés comme des contenus versionnés, éditables dans l'admin, fournis aussi par les modules ; appliqués par l'assistant interne et exposés aux agents externes via MCP.
- **F-IA-08** Les modèles de projet livrent un `AGENTS.md` et des skills pour développeurs (créer un module, un bloc, un thème, migrer depuis WordPress).
- **F-IA-09** Transparence (AI Act, article 50) : la part générée ou modifiée par l'IA est tracée par contenu et par bloc ; le thème peut afficher une mention ; les images générées portent une marque lisible par machine (C2PA). L'assistance éditoriale courante (correction, traduction) est distinguée de la génération.

### Agents de site

- **F-AGENT-01** L'administrateur crée un agent à partir d'un modèle : rôle, skills, capacités autorisées, profil de modèle, budget mensuel.
- **F-AGENT-02** Un agent agit avec les droits d'un rôle dédié, jamais plus ; il n'accède qu'aux collections et capacités accordées.
- **F-AGENT-03** Déclencheurs : à la main (confier un contenu à l'agent comme à un collègue), sur événement (passage en relecture, import d'un média), par calendrier.
- **F-AGENT-04** Tout résultat est un brouillon ou une suggestion qui arrive dans la file « À reprendre » ; aucune publication sans validation humaine.
- **F-AGENT-05** Chaque exécution est journalisée (entrées, étapes, coût, résultat) et attribuée à l'agent et à la personne qui l'a configuré ; elle peut être rejouée ou annulée.
- **F-AGENT-06** Modèles fournis en v1.0 : relecteur (orthographe, ton, SEO, accessibilité), traducteur, documentaliste médias (texte alternatif, classement, crédits), veilleur du site (liens cassés, contenus obsolètes), maillage (contenus liés).

### Aide contextuelle

- **F-AIDE-01** Chaque écran, collection, champ et action a une clé d'aide ; quatre niveaux : indice, bulle, panneau, visite guidée.
- **F-AIDE-02** Les modules déclarent leur aide ; l'administrateur de site peut la surcharger ou l'enrichir.
- **F-AIDE-03** L'assistant d'aide répond à partir de l'aide et du schéma réel du site, en citant l'entrée utilisée.

### Utilisateurs et sécurité fonctionnelle

- **F-USR-01** Rôles personnalisables, droits par collection, par champ et par action.
- **F-USR-02** Connexion par passkey, mot de passe + 2FA, ou SSO (OIDC) ; ré-authentification avant les actions sensibles.
- **F-USR-03** Journal d'audit consultable : connexions, publications, changements de schéma, actions IA.

### Multilingue et SEO

- **F-I18N-01** Locales par site ; champs localisables ou partagés ; traduction assistée par l'IA en brouillon.
- **F-SEO-01** Titre et description par contenu, URL canonique, sitemap, robots, données structurées, `llms.txt`, version Markdown des pages, gestion des redirections.
- **F-SEO-02** Lecture par les agents : chaque page est servie en Markdown quand la requête le demande (`Accept: text/markdown`) ; `llms.txt` et préférences d'usage par l'IA (Content Signals dans `robots.txt`) réglables dans l'admin.
- **F-SEO-03** Les agents identifiés par Web Bot Auth sont reconnus ; l'administrateur règle une politique par agent (autoriser, limiter, bloquer) et consulte le trafic des agents.

### Extensions

- **F-EXT-01** Les extensions apportent collections, champs, blocs, hooks, tâches planifiées, routes, emplacements d'admin, aide, tâches IA et outils MCP.
- **F-EXT-02** L'administrateur voit et accepte les capacités demandées par une extension avant activation.
- **F-EXT-03** Le développeur surcharge les comportements sans toucher au cœur, par quatre mécanismes typés : événements (réagir), filtres (modifier une valeur), intercepteurs (refuser ou envelopper une opération sensible), remplacement de services. Un catalogue de tous les points d'extension est généré et consultable dans l'admin technique.

### Import WordPress

- **F-IMP-01** Import depuis l'API REST ou un export WXR : articles, pages, types personnalisés, taxonomies, médias, auteurs, champs ACF, redirections des anciennes URLs.
- **F-IMP-02** Rapport d'import : éléments importés, ignorés et à reprendre à la main (shortcodes, blocs inconnus).

## Exigences non fonctionnelles

Ces seuils sont des cibles de départ, à confirmer pendant le POC ; chacun est vérifié automatiquement par une porte du harness.

| Exigence | Cible | Mesurée par |
| --- | --- | --- |
| Temps de réponse page publique en cache | p95 < 50 ms côté serveur | Test de charge, métriques de production |
| Temps de réponse page publique sans cache | p95 < 200 ms | Test de charge |
| API de contenu (lecture) | p95 < 100 ms pour 50 entrées | Test de charge |
| Front public | Core Web Vitals « bons » : LCP < 2,5 s, INP < 200 ms, CLS < 0,1 | Lighthouse CI |
| Admin | Chaque action affiche un retour en moins de 100 ms ; écran d'édition chargé en moins de 1,5 s | Tests de bout en bout chronométrés |
| Capacité | 100 000 entrées et 50 000 médias par site sans dégradation au-delà des cibles | Jeu de données de charge |
| Empreinte | Binaire < 100 Mo ; mémoire au repos < 150 Mo | Contrôle de build |
| Sécurité | Zéro vulnérabilité critique ou haute connue à la publication ; OWASP ASVS niveau 2 visé | Scans du harness, audit externe avant v1.0 |
| Accessibilité | Admin et thème de référence conformes RGAA 4 / WCAG 2.2 AA | Tests automatiques + audit manuel |
| RGPD | Données hébergeables en Europe ; aucune donnée envoyée à un fournisseur IA sans configuration explicite ; export et suppression des données personnelles | Revue de conformité |
| Disponibilité | 99,9 % mensuel pour les sites hébergés par RuBee ; déploiements sans interruption | Supervision |
| Données | Sauvegarde quotidienne, perte maximale 24 h (15 min avec archivage continu), restauration testée chaque mois | Exercice de restauration automatisé |
| Compatibilité | Montée de version mineure sans intervention ; migrations réversibles | Tests de migration |
| Navigateurs de l'admin | Deux dernières versions de Chrome, Firefox, Safari, Edge | Tests de bout en bout |

## Jalons vers la production

Le calendrier dépend du temps personnel disponible ; les durées sont des estimations à recaler après le POC.

&#91;embedded content: jalons vers la production · 4 étapes, 4 critères de passage\]

Le POC valide les choix techniques ; l'alpha livre le périmètre MVP avec le harness complet ; la bêta confronte le produit à trois vrais sites ; la v1.0 n'est publiée qu'une fois tous les critères de mise en production cochés (onglet Harness).

## Veille et prospective

Veille de décembre 2026 sur l'évolution des CMS face aux agents. Les points retenus sont intégrés au périmètre ci-dessus ; la veille est à refaire à chaque jalon.

| Tendance | Ce que font les autres | Réponse du CMS | Version |
| --- | --- | --- | --- |
| Agent Skills devient un standard neutre (AAIF, Linux Foundation) | Contentful, DatoCMS, Contentstack et EmDash publient des skills pour développeurs | Skills pour développeurs, puis skills de site pour les rédacteurs (différenciant) | MVP / v1.0 |
| Registre de capacités exposé aux agents | WordPress 6.9 : Abilities API + adaptateur MCP | Registre unique des capacités (ADR 0014) | MVP |
| MCP 2026-07-28 : cœur sans état, MCP Apps, tâches | Adopté par les principaux clients d'IA | Cibler cette version ; MCP Apps pour valider les brouillons | MVP / v1.0 |
| Agents dans le CMS | Sanity (Content Agent), Storyblok Agents, Cosmic | Agents de site encadrés : rôle, budget, brouillon obligatoire | v1.0 |
| Sites lisibles et actionnables par les agents | Cloudflare (Markdown pour agents), WebMCP dans Chrome, NLWeb | Markdown négocié, llms.txt, outils WebMCP des thèmes | MVP / v1.0 |
| Identification des agents | Web Bot Auth (IETF) vérifié par Cloudflare, AWS, Akamai, Google | Politique et statistiques par agent | v1.0 |
| Transparence de l'IA | AI Act art. 50 en vigueur depuis le 2 août 2026 ; C2PA adopté par Adobe, Google, OpenAI | Traçabilité IA par contenu, mention, C2PA | v1.0 |
| Commerce par agents | UCP (Google, Shopify), ACP (OpenAI, Stripe) | Module dédié si la demande existe | Plus tard |
| Coopération entre agents | A2A v1.0, rejoint l'AAIF | Carte d'agent pour les agents du site | Plus tard |

## Risques, gouvernance et structure

### Risques principaux

| Risque | Probabilité | Impact | Parade |
| --- | --- | --- | --- |
| Laravel Go en bêta : API qui changent avant la 1.0 | Élevée | Moyen | Isoler le framework derrière nos interfaces ; suivre les versions ; harness de non-régression |
| Temps disponible limité (projet personnel) | Élevée | Élevé | Périmètre MVP strict, développement par agents, jalons courts avec critères de passage |
| Code produit par agents de qualité inégale | Moyenne | Élevé | Harness bloquant, revue humaine des zones sensibles, spécifications précises |
| Faille de sécurité à la sortie | Moyenne | Très élevé | Portes sécurité du harness, audit externe avant v1.0, programme de signalement de vulnérabilités |
| Adoption faible face à WordPress et EmDash | Moyenne | Élevé | Import WordPress soigné, clients pilotes, licence MIT, communauté Laravel |
| Dépendance à une brique tierce abandonnée (Huma, Puck, Plate) | Faible | Moyen | Briques isolées derrière nos interfaces ; licences permettant un fork |
| Litige de propriété avec AmphiBee | Faible | Élevé | Séparation stricte des moyens, accord écrit avec les associés, cession à RuBee |
| Coûts IA non maîtrisés chez les clients | Moyenne | Moyen | Budgets par site, modèles économiques par tâche, cache |

### Gouvernance

- **Porteur et décideur** : Olivier, pour RuBee.
- **Décisions d'architecture** consignées en ADR dans le dépôt (onglet Technique).
- **Versions** : versionnement sémantique ; une version mineure par mois après la v1.0 ; correctifs de sécurité sous 72 h pour les failles critiques.
- **Communauté** : contributions externes sous accord de contribution (CLA), code de conduite, politique de sécurité publiée (`SECURITY.md`).

### Licence et structure

- **Licence** : cœur sous MIT ; modules premium sous licence commerciale RuBee ; marque déposée au nom de RuBee.
- **Briques** : uniquement des licences compatibles MIT dans le produit distribué (MIT, Apache-2.0, BSD, MPL-2.0, PostgreSQL), contrôlé automatiquement par le harness.
- **Structure** : RuBee, développement sur le temps personnel d'Olivier, sans moyens d'AmphiBee ; cession écrite des droits d'Olivier à RuBee ; accord écrit avec les associés d'AmphiBee. À valider avec l'avocat et l'expert-comptable.
