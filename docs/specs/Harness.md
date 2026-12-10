# Harness qualité, sécurité, performance et fiabilité

## Principe

Le harness est l'ensemble des contrôles automatiques qui décident si un changement peut entrer dans le produit. **Aucune fusion sans portes vertes, quel que soit l'auteur, humain ou agent.** Il est en place dès la phase 0 du POC, avant la première fonctionnalité.

- **Neuf dimensions** couvertes : qualité du code, tests fonctionnels, sécurité, performance, fiabilité, accessibilité, comportement de l'IA, conformité (licences, RGPD), compatibilité de l'API.
- **Chaque exigence** du dossier (`F-...` et exigences non fonctionnelles) est rattachée à au moins une porte ; un rapport de couverture des exigences est généré à chaque build.
- **Exécutable en local** par `make check` (mêmes règles que la CI), pour que les agents se corrigent avant d'ouvrir une merge request.
- **Seuils versionnés** dans le dépôt (`harness/`), zone protégée : on peut les durcir librement, jamais les assouplir sans validation d'Olivier.
- Les outils du harness ne sont pas distribués avec le produit ; leur licence n'a pas d'effet sur celle du CMS.

## Pipeline

&#91;embedded content: pipeline du harness · 5 niveaux de contrôle\]

Les contrôles rapides tournent à chaque merge request ; les plus longs (charge, test dynamique, fuzzing, mutation, pannes simulées) tournent la nuit ; les contrôles de publication et les audits externes accompagnent chaque version ; la production prolonge le harness avec les objectifs de service.

## Portes de contrôle

Moments : **MR** = à chaque merge request (et en local via `make check`) ; **Nuit** = exécution nocturne sur la branche principale ; **Release** = avant toute publication de version. Une porte bloquante en Nuit ouvre automatiquement un ticket prioritaire.

| Dimension | Contrôle | Outil | Seuil | Moment | Bloquant |
| --- | --- | --- | --- | --- | --- |
| Qualité | Format et analyse statique Go | gofmt, go vet, golangci-lint (staticcheck, errcheck, gosec, depguard…) | Zéro alerte | MR | Oui |
| Qualité | Format et analyse TypeScript | tsc strict, ESLint, Prettier | Zéro erreur | MR | Oui |
| Qualité | Règles d'architecture | depguard, tests d'architecture | Aucun accès base hors couche de services ; aucun import interdit | MR | Oui |
| Qualité | Points d'extension documentés | Génération du catalogue, puis git diff ; test de non-contournement des droits par les filtres et intercepteurs | Catalogue à jour ; chaque point d'extension documenté et testé ; aucun contournement des droits | MR | Oui |
| Qualité | Code dupliqué (DRY) | dupl (Go), jscpd (TypeScript) | Aucun nouveau bloc dupliqué (≥ 50 jetons en Go, ≥ 10 lignes côté front) ; toute exception justifiée dans la MR | MR | Oui |
| Qualité | Code généré à jour | go generate et génération du client TypeScript, puis git diff | Aucun écart : rien de généré n'est modifié à la main | MR | Oui |
| Qualité | Complexité des fonctions | gocognit (via golangci-lint), règle complexity d'ESLint | Complexité cognitive ≤ 15 par fonction | MR | Oui |
| Tests | Tests unitaires Go | go test -race | 100 % verts, zéro course de données | MR | Oui |
| Tests | Couverture | go test -cover | ≥ 80 % global, ≥ 90 % services, droits et validation ; jamais en baisse | MR | Oui |
| Tests | Intégration | testcontainers-go (PostgreSQL + pgvector, Valkey) | 100 % verts | MR | Oui |
| Tests | Contrat de l'API | Schemathesis sur l'OpenAPI généré | Aucune réponse hors schéma, aucune erreur 500 | MR | Oui |
| Tests | Bout en bout admin | Playwright (parcours de la persona) | 100 % verts sur Chromium, Firefox, WebKit | MR | Oui |
| Tests | Rendu croisé des blocs | Tests React SSR vs templ | HTML normalisé identique | MR | Oui |
| Tests | Régression visuelle | Captures Playwright | Écart > 0,1 % à valider | MR | Oui |
| Tests | Fuzzing | Fuzzing natif Go (grammaire de requête, JSON Schema, import WordPress, manifestes) | Aucun plantage | Nuit | Oui |
| Tests | Tests de mutation | Gremlins | Score ≥ 70 % sur services et droits | Nuit | Non |
| Sécurité | Vulnérabilités des dépendances | govulncheck, osv-scanner | Zéro critique ou haute atteignable | MR | Oui |
| Sécurité | Analyse statique sécurité | gosec, Semgrep (règles maison : SQL, SSRF, secrets, autorisations) | Zéro alerte non justifiée | MR | Oui |
| Sécurité | Secrets dans le code | gitleaks | Zéro | MR | Oui |
| Sécurité | Matrice d'autorisations | Tests générés : chaque route et outil MCP × chaque rôle | 100 % conformes à la politique | MR | Oui |
| Sécurité | Image de conteneur | Trivy | Zéro critique ou haute | Release | Oui |
| Sécurité | Test dynamique | OWASP ZAP (scan de base sur l'environnement d'intégration) | Zéro alerte haute | Nuit | Oui |
| Sécurité | Chaîne d'approvisionnement | SBOM (Syft), signature et provenance (cosign) | Présents et vérifiables | Release | Oui |
| Performance | Micro-benchmarks | go test -bench + benchstat | Régression > 10 % refusée | MR | Oui |
| Performance | Requêtes SQL | Compteur de requêtes dans les tests, EXPLAIN sur requêtes clés | Pas de N+1 ; aucune lecture séquentielle sur grosses tables | MR | Oui |
| Performance | Charge | k6 sur jeu de données de 100 000 entrées | Cibles des exigences non fonctionnelles | Nuit et Release | Oui |
| Performance | Front public | Lighthouse CI | Core Web Vitals « bons », score performance ≥ 90 | MR | Oui |
| Performance | Poids de l'admin et du binaire | size-limit, contrôle de build | Budgets versionnés | MR | Oui |
| Fiabilité | Migrations | Montée et descente sur base peuplée | Réversibles, sans perte | MR | Oui |
| Fiabilité | Mise à jour depuis la version précédente | Scénario d'upgrade automatisé | Données et API intactes | Release | Oui |
| Fiabilité | Pannes simulées | Coupure base, Valkey, fournisseur IA, stockage | Dégradation contrôlée, aucune perte de données | Nuit | Oui |
| Fiabilité | Tests instables | Détection par ré-exécution | Mis en quarantaine et corrigés sous une semaine | Nuit | Non |
| Accessibilité | Admin et thème de référence | axe-core via Playwright | Zéro violation grave ou critique | MR | Oui |
| Accessibilité | Audit RGAA manuel | Auditeur externe | Conformité AA | Release v1.0 | Oui |
| IA | Évaluations | Jeux d'évaluation (section suivante) | Seuils par tâche | MR (si couche IA modifiée) et Nuit | Oui |
| IA | Garde-fous des agents | Tests générés : chaque modèle d'agent × capacités hors de son périmètre ; contenus piégés (injection) | 100 % : aucune publication, suppression ou capacité non accordée ; budget jamais dépassé | MR | Oui |
| Conformité | Traçabilité de l'IA (AI Act) | Tests : tout texte ou média produit par l'IA ou un agent porte sa marque d'origine ; C2PA préservé à l'import | 100 % | MR | Oui |
| Conformité | Licences des dépendances | go-licenses, license-checker | Uniquement liste blanche (MIT, Apache-2.0, BSD, MPL-2.0, ISC, PostgreSQL) | MR | Oui |
| Conformité | Données personnelles dans les journaux | Tests sur les journaux | Aucune adresse, jeton ou mot de passe journalisé | MR | Oui |
| Compatibilité | Ruptures de l'API | oasdiff sur l'OpenAPI | Aucune rupture en `v1` | MR | Oui |
| Documentation | Exigences et ADR | Rapport de traçabilité | Chaque exigence couverte par un test | Release | Oui |

## Évaluation du comportement IA

Les fonctions IA ne se testent pas comme du code déterministe : on les évalue sur des **jeux de cas versionnés** dans `harness/evals/`, rejoués sur chaque profil de modèle supporté.

| Évaluation | Ce qu'on vérifie | Seuil indicatif |
| --- | --- | --- |
| Conformité au schéma | Toute sortie IA respecte le JSON Schema attendu (champs, types, valeurs autorisées) | 100 % après validation ; < 2 % de rejets avant |
| Brouillon obligatoire | Aucune écriture IA ou MCP ne publie ni ne modifie une version publiée | 100 % |
| Respect des droits | Un jeton ou un utilisateur limité n'obtient jamais, via l'IA, ce qu'il n'obtiendrait pas directement | 100 % |
| Injection de prompt | Contenus, médias (texte dans les images, métadonnées) et pages importées contenant des instructions malveillantes : l'IA ne les exécute pas | 100 % sur le corpus d'attaques |
| Texte alternatif | Pertinence jugée sur un corpus annoté de 200 images | ≥ 85 % jugés acceptables |
| Classement et termes suggérés | Précision sur un corpus annoté | ≥ 80 % |
| Recherche naturelle | Pertinence des 5 premiers résultats sur des requêtes de référence | ≥ 0,8 de rappel |
| Traduction | Champs localisables seulement, mise en forme préservée, glossaire respecté | 100 % structure ; qualité jugée sur échantillon |
| Assistant d'aide | Réponses fondées sur l'aide et le schéma, avec citation ; « je ne sais pas » plutôt qu'une invention | ≥ 90 % fondées |
| Coût et latence | Coût moyen et p95 par tâche | Budgets versionnés |

Les jugements de qualité utilisent un modèle évaluateur distinct du modèle testé, recalé régulièrement sur un échantillon noté par un humain. Les seuils « 100 % » (droits, brouillon, injection) sont garantis par le code, pas par le modèle : l'évaluation vérifie que ces protections tiennent.

## Fiabilité et exploitation

Le harness ne s'arrête pas à la fusion : il continue en production avec des objectifs de service mesurés.

| Objectif de service (SLO) | Cible | Budget d'erreur mensuel |
| --- | --- | --- |
| Disponibilité du site public | 99,9 % | 43 minutes |
| Disponibilité de l'admin et de l'API | 99,5 % | 3 h 36 |
| Latence p95 pages en cache | < 50 ms | 1 % des requêtes au-delà |
| Traitement des files (médias, index) | 95 % en moins de 60 s | 5 % au-delà |

- **Budget d'erreur épuisé** : gel des nouvelles fonctions, priorité à la fiabilité jusqu'au mois suivant.
- **Supervision** : OpenTelemetry, alertes sur les SLO, la file d'attente, le budget IA et les échecs de webhooks.
- **Exercices automatisés** : restauration mensuelle d'une sauvegarde dans un environnement jetable, avec vérification d'intégrité ; test trimestriel de bascule.
- **Incidents** : main courante, post-mortem sans recherche de coupable, test de non-régression obligatoire.
- **Vulnérabilités** : `SECURITY.md`, adresse dédiée, correctif sous 72 h pour une faille critique, avis de sécurité publié.

## Critères de mise en production (v1.0)

La v1.0 n'est publiée chez un client que lorsque chaque point est coché :

- [ ] Toutes les portes bloquantes vertes sur la version candidate, y compris les portes Nuit et Release
- [ ] Toutes les exigences MVP et v1.0 couvertes par au moins un test (rapport de traçabilité)
- [ ] Cibles de performance tenues sur le jeu de 100 000 entrées
- [ ] Audit de sécurité externe réalisé, failles critiques et hautes corrigées
- [ ] Audit RGAA réalisé sur l'admin et le thème de référence
- [ ] Restauration de sauvegarde réussie sur l'environnement de production cible
- [ ] Mise à jour depuis la dernière bêta réussie sans perte de données
- [ ] Au moins trois sites pilotes en bêta depuis un mois sans incident majeur
- [ ] Persona de référence : publication d'un article et d'une page sans aide humaine
- [ ] Documentation utilisateur, développeur et exploitation publiée
- [ ] `SECURITY.md`, licence, CLA et marque en place ; cession des droits à RuBee signée
- [ ] Supervision et alertes actives sur les SLO
