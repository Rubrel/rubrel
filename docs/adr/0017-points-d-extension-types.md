# 0017. Points d'extension typés : événements, filtres, intercepteurs et conteneur de services

- Statut : Proposé (relecture d'Olivier)
- Date : 2026-12-10
- Version visée : MVP (à valider par le POC)
- Source : `docs/specs/Technique.md`, `Extensions › Événements, filtres et surcharges`

## Contexte

Les modules (ADR 0009) doivent pouvoir réagir à ce qui se passe, modifier une valeur au passage, refuser une opération et remplacer un service entier. C'est ce que permettent les hooks de WordPress, mais par des noms en chaînes de caractères : aucun typage, des fautes de frappe silencieuses, un ordre qui dépend du chargement des fichiers.

Le cœur est lui-même écrit comme un ensemble de modules qui utilisent cette API (ADR 0009). Si elle est incomplète ou mal conçue, tout le reste en souffre, d'où cette décision avant le POC.

Ce que fournit Laravel Go v0.3.0 (ADR 0001), d'après la lecture de son code :

- **Événements typés** (`go.laravel.com/event`) :
  - le type Go de la valeur sert d'identité (`Listen[E]`) ;
  - par défaut, la livraison attend la validation de la transaction ;
  - `ListenAtDispatch` s'exécute dans la transaction, `ListenQueued` passe par la file d'attente, `ContinueOnError` laisse s'exécuter les écouteurs suivants.
- **Paquets** : `laravel.Package` et `Registrar` enregistrent les routes, migrations, écouteurs, tâches et commandes.
- **Services** : `Registrar.Services` et `ServicesOf[T]` donnent à un paquet sa propre valeur de services. Ce n'est pas un conteneur qui permettrait de remplacer l'implémentation d'une interface.
- **Rien d'équivalent** aux filtres ni aux intercepteurs.

## Décision

### Quatre mécanismes, une seule façon de les déclarer

| Mécanisme | Signature du gestionnaire | Peut bloquer | Implémentation |
| --- | --- | --- | --- |
| Événement | `func(ctx, E) error` | Non | Sur `go.laravel.com/event`, derrière notre interface |
| Filtre | `func(ctx, V, A) V` | Non | Code propre au CMS |
| Intercepteur | `func(ctx, Op, Next[Op]) error` | Oui | Code propre au CMS |
| Service | `app.Bind[T](constructeur)` | — | Registre propre au CMS, figé au démarrage |

**Déclaration.** Chaque point est une variable Go déclarée une fois par le cœur ou par un module. Elle porte un identifiant stable et une documentation :

```go
var Meta = filters.Declare[seo.MetaData, *entry.Entry]("seo.meta", "Métadonnées SEO d'un contenu avant rendu.")
var Publish = interceptors.Declare[entry.PublishOp]("entry.publish", "Publication d'un contenu.")
var Published = events.Declare[entry.Published]("entry.published", "Un contenu vient d'être publié.")
```

**Identifiants.**

- Le code Go ne référence que la variable (`filters.Add(seo.Meta, …)`). Il n'existe aucune recherche par nom.
- L'identifiant en chaîne ne sert qu'aux frontières : manifeste des plugins WebAssembly, catalogue, barre de profilage, journaux.
- Format : `domaine.nom` en camelCase (`entry.beforeSave`). Un doublon empêche le démarrage.
- Renommer ou supprimer un identifiant casse l'API d'extension et suit les règles de version.

### Événements : réagir à un fait accompli

- Livraison par défaut après la validation de la transaction, avec un contexte hors transaction.
- `.Queued()` passe par la file d'attente : reprises et échecs suivent les files de Laravel Go.
- **Erreurs** : l'erreur d'un écouteur ne fait jamais échouer l'opération, déjà validée. Elle est journalisée et les autres écouteurs s'exécutent quand même (`ContinueOnError`).
- **Contenu d'un événement en file** : il doit pouvoir être sérialisé. Il porte des identifiants et des valeurs, jamais de pointeur ni de connexion. Un test du catalogue le vérifie pour chaque événement déclaré.
- **Pas d'écouteur dans la transaction.** L'équivalent de `ListenAtDispatch` n'est pas offert aux modules : agir avant la validation est le rôle des intercepteurs.

### Filtres : modifier une valeur au passage

- **Typage** : un filtre reçoit la valeur, de type `V`, et un argument de contexte en lecture, de type `A`. Il renvoie une valeur du même type et ne peut pas changer ce type.
- **Erreurs** : un filtre ne renvoie pas d'erreur. Une panique est récupérée : la valeur d'avant ce filtre est conservée, la panique est journalisée et signalée dans la barre de profilage. En test et en mode débogage, elle fait échouer la requête pour être vue tout de suite.
- **Coût** : sans gestionnaire enregistré, appliquer un filtre doit coûter presque rien. Le POC le mesure par benchmark.

### Intercepteurs : envelopper une opération sensible

- **Chaîne** : chaque intercepteur appelle `next` ou renvoie une erreur. Une erreur `errs.Rejected` est présentée telle quelle à l'utilisateur, à l'API et aux agents.
- **Transaction** : les intercepteurs s'exécutent dans la transaction de l'opération (validation, sauvegarde, publication). Un refus annule tout. La partie « après » s'exécute avant la validation.
- **Effets de bord externes** (courriel, appel réseau) : ils n'ont pas leur place dans un intercepteur. Ils passent par un événement, livré après validation.
- **Droits** : les intercepteurs ne changent pas l'acteur. La couche de services vérifie les droits avant la chaîne et filtre la sortie après. Aucun mécanisme ne permet de les contourner.

### Ordre déterministe

- Priorité d'abord : un entier, le plus petit s'exécute en premier, valeur par défaut 10, comme dans WordPress.
- À priorité égale : l'ordre d'enregistrement des modules, puis l'ordre d'enregistrement dans le module. Les modules du cœur passent avant les modules tiers ; l'ordre des modules tiers est celui de la configuration de l'application.
- Pour les intercepteurs, le premier dans cet ordre est le plus extérieur.
- L'ordre de chargement des fichiers ou des paquets Go n'a jamais d'effet.

### Conteneur de services : remplacer une implémentation

- **Bindings** : `app.Bind[T](constructeur)` associe une interface (recherche, stockage, courriel…) à une implémentation. Le cœur fournit l'implémentation par défaut.
- **Remplacements** : un module peut la remplacer. Si deux modules remplacent le même service, le démarrage échoue, sauf si la configuration de l'application désigne le gagnant.
- **Résolution** : elle a lieu une fois au démarrage, sans réflexion ni injection automatique. Le registre est ensuite figé : aucun changement de binding en cours d'exécution.
- **Accès** : les services résolus sont accessibles par le contexte dans les gestionnaires, les tâches et les commandes. Hypothèse à valider au POC : les transmettre par le mécanisme de services de Laravel Go (`ServicesOf`), qui n'accepte qu'une valeur par type et par paquet.

### Modules

- **Interface** : un module implémente `cms.Module`, dont la méthode `Register(*cms.Registrar)` déclare ses points et ses gestionnaires.
- **Adaptateur** : `cms.Register(module)` l'adapte en `laravel.Package`. Routes, migrations et tâches passent ainsi par le `Registrar` de Laravel Go, mais seulement à travers notre API, conformément à l'ADR 0001.

### Capacités (ADR 0014)

Chaque capacité du registre reçoit automatiquement, sans code dédié :

- un point d'interception (`capability.Before` et `capability.After` sont ses deux moitiés) ;
- un événement `capability.executed`.

Étendre une capacité étend du même coup ce qu'en font l'API, le MCP, la palette ⌘K et les agents.

### Catalogue généré

- **Génération** : `go generate` lance un programme qui lie les modules du cœur, lit le registre des déclarations et écrit le catalogue. Le catalogue contient les identifiants, les types, la documentation, le module d'origine, la possibilité de bloquer ou non, et la mise en file.
- **Formats** : Markdown pour la documentation et la skill des agents, JSON pour la page « Points d'extension » de l'admin technique.
- **Contrôle** : la porte `generate-check` existante vérifie qu'il est à jour.

### Plugins WebAssembly (ADR 0009, après la v1.0)

- Un plugin n'accède qu'aux événements et aux filtres listés par identifiant dans son manifeste.
- Intercepteurs et conteneur de services sont réservés aux modules Go.
- **Types sérialisables** : un point ne peut être ouvert aux plugins que si ses types se sérialisent en JSON valide selon un JSON Schema (ADR 0004). La déclaration l'indique.

### Hors du champ de cette ADR

La surcharge des gabarits et du rendu des blocs par un thème enfant relève du rendu (ADR 0007).

## Options écartées

- **Hooks nommés par chaînes (modèle WordPress)** : ni typage ni vérification à la compilation, et les fautes de frappe passent en silence.
- **Conteneur à injection automatique par réflexion (dig, fx)** : magie difficile à suivre, erreurs découvertes au démarrage plutôt qu'à la compilation, et contraire à l'objectif de code lisible par les agents.
- **Événements seuls** : impossible de modifier une valeur ou de refuser une opération proprement.
- **Paquet `plugin` de Go** : non portable (pas de Windows), versions de compilation liées, aucune isolation. L'isolation passe par WebAssembly.

## Conséquences

- **Paquets** : le cœur gagne quatre petits paquets publics (`events`, `filters`, `interceptors`, `app`) et `cms.Module`. Leurs noms exacts sont confirmés au POC.
- **POC** : sur la publication d'un contenu, il démontre :
  - un événement en file d'attente ;
  - un filtre sur les métadonnées SEO ;
  - un intercepteur qui refuse une publication ;
  - le remplacement d'un service ;
  - la génération du catalogue ;
  - un benchmark de la chaîne de filtres.
- **Laravel Go** : sa dépendance reste derrière le paquet `events` et l'adaptateur de module. Un changement d'API en v0.x ne touche que ces deux endroits.
- **Tests** : chaque mécanisme fournit un double de test (les événements s'appuient sur `eventtest`). Les tests d'architecture vérifient que les modules du cœur n'importent que l'API publique.
- **Zone protégée** : toute nouvelle déclaration dans le cœur est relue comme un changement d'API publique.
