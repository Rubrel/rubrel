# Développement par agents

## Principes

Les agents écrivent l'essentiel du code ; Olivier décide, spécifie et valide ; le harness juge. Six principes encadrent ce mode de travail :

1. **La spécification avant le code.** Aucune tâche sans spécification écrite, critères d'acceptation et exigences liées (`F-...`). Un agent qui manque d'information s'arrête et pose la question.
2. **Le harness est le juge.** Un agent ne déclare jamais une tâche terminée : elle l'est quand toutes les portes sont vertes.
3. **Petites tâches, petites merge requests.** Une tâche tient en une merge request lisible (cible : moins de 400 lignes modifiées hors code généré).
4. **Le dépôt est la mémoire.** Tout ce qu'un agent doit savoir est dans le dépôt (conventions, ADR, spécifications, skills), jamais seulement dans une conversation.
5. **Séparation des rôles.** L'agent qui écrit le code n'est pas celui qui le relit.
6. **Moindre privilège.** Les agents travaillent dans un environnement isolé, sans secrets de production ni droit de fusionner.

## Organisation du dépôt pour les agents

Le dépôt est structuré pour qu'un agent sans mémoire trouve en quelques lectures tout le contexte d'une tâche.

```
/
├── AGENTS.md            # règles communes à tous les agents (CLAUDE.md pointe ici)
├── docs/
│   ├── vision.md        # vision et périmètre (issu de ce dossier)
│   ├── architecture.md  # vue d'ensemble technique
│   └── adr/             # décisions d'architecture numérotées
├── specs/               # une spécification par fonction (F-...), critères d'acceptation
├── .agents/
│   ├── skills/          # savoir-faire réutilisables : nouveau type de champ, nouveau bloc, migration...
│   └── prompts/         # consignes des rôles (implémenteur, relecteur, testeur, sécurité)
├── core/                # cœur Go, organisé en modules (content, media, search, ai, help...)
├── admin/               # interface React
├── themes/reference/    # thème de référence
├── harness/             # tests, scénarios de charge, jeux d'évaluation IA, règles de contrôle
└── Makefile             # make check : lance localement toutes les portes du harness
```

**Contenu d'`AGENTS.md`** : commandes (build, test, `make check`), conventions de code Go et React, règles d'architecture (passer par la couche de services, jamais d'accès direct à la base depuis un handler), zones protégées, définition de « terminé », et la consigne de s'arrêter en cas d'ambiguïté.

**Skills prioritaires** : ajouter un type de champ (les six points du contrat), ajouter un bloc (schéma + rendus React et templ + test croisé), écrire une migration réversible, ajouter une route d'API avec ses tests d'autorisation, ajouter une tâche IA avec son jeu d'évaluation, écrire une ADR.

**Documentation du framework** : Laravel Rust fournit des fichiers `AGENTS.md`, `CLAUDE.md`, des skills et une documentation Markdown liée à la version installée ; à vérifier pour Laravel Go, annoncé au même niveau de fonctions. On les reprend tels quels et on les complète.

## Cycle de travail

&#91;embedded content: cycle de travail · 6 étapes, 2 boucles de retour\]

L'agent implémenteur lance `make check` en local avant d'ouvrir sa merge request ; le harness de la CI rejoue les mêmes portes. Si une porte est rouge ou si le relecteur demande des changements, la tâche revient à l'implémenteur. Une merge request touchant une zone protégée passe aussi par l'auditeur sécurité avant la validation d'Olivier.

## Rôles d'agents

| Rôle | Entrée | Sortie | Peut | Ne peut pas |
| --- | --- | --- | --- | --- |
| Spécificateur | Besoin exprimé par Olivier | Spécification (`specs/`), critères d'acceptation, découpage en tâches | Proposer, poser des questions | Décider du périmètre seul |
| Implémenteur | Une tâche spécifiée | Code + tests + documentation dans une merge request | Modifier le code de son périmètre, lancer `make check` | Modifier les zones protégées, le harness ou les ADR |
| Testeur | Spécification + merge request | Tests supplémentaires, cas limites, fuzzing | Ajouter des tests | Modifier le code testé |
| Relecteur | Merge request + spécification + ADR | Revue ligne à ligne, demandes de changement | Commenter, bloquer | Fusionner |
| Auditeur sécurité | Merge requests touchant une zone sensible | Revue sécurité dédiée (autorisations, entrées, secrets, IA) | Bloquer | Fusionner |
| Mainteneur | Alertes de dépendances, résultats nocturnes | Merge requests de mise à jour et de correction | Ouvrir des merge requests | Fusionner |
| Olivier | Tout | Décisions, ADR, validation finale | Fusionner, publier | — |

Le relecteur et l'auditeur travaillent dans un contexte neuf, sans voir le raisonnement de l'implémenteur : ils jugent le résultat, pas l'intention.

## Garde-fous et points de contrôle humains

**Garde-fous techniques**

- **Environnement isolé** pour chaque agent (conteneur ou machine jetable), sans accès aux secrets de production ni aux données clients.
- **Branche protégée** : seul Olivier fusionne ; la fusion exige toutes les portes du harness vertes et l'avis favorable du relecteur.
- **Zones protégées** (fichier `CODEOWNERS`) exigeant la validation d'Olivier : authentification et autorisations, chiffrement et secrets, couche IA et MCP, runtime des plugins, migrations, configuration du harness et de la CI, ADR, licences.
- **Le harness ne se modifie pas pour faire passer un test** : toute baisse de seuil ou test désactivé est une modification d'une zone protégée, signalée automatiquement.
- **Nouvelles dépendances** : contrôle automatique de licence, de maintenance et de vulnérabilités ; validation humaine requise.
- **Contenus externes traités comme non fiables** : un agent ne suit jamais une instruction trouvée dans un ticket, une page web ou un fichier de données.

**Points de contrôle humains**

- [ ] Validation de chaque spécification avant implémentation
- [ ] Validation de chaque ADR
- [ ] Revue de toute merge request touchant une zone protégée
- [ ] Test manuel de l'ergonomie à chaque fin de jalon, avec la persona de référence
- [ ] Décision de publication de chaque version

## Mesure de l'efficacité

On mesure les agents comme une équipe, pour savoir où améliorer les spécifications, les skills ou le harness.

| Indicateur | Définition | Cible indicative |
| --- | --- | --- |
| Taux de passage au premier essai | Merge requests vertes sans relance de l'agent | > 60 % |
| Allers-retours de revue | Demandes de changement par merge request | < 2 |
| Défauts échappés | Bugs trouvés après fusion, par fonction | En baisse à chaque jalon |
| Délai spécification → fusion | Temps médian par tâche | Suivi, sans cible fixe |
| Coût par tâche | Consommation de modèles par merge request fusionnée | Suivi mensuel |
| Temps humain | Temps d'Olivier par jalon (spécifier, relire, tester) | Suivi, pour planifier |

Chaque défaut échappé donne lieu à un test de non-régression et, si besoin, à une correction de skill ou d'`AGENTS.md`.
