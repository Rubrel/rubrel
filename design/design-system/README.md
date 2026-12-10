# Rubrel

**Un CMS composé avec soin.** Rubrel est un CMS open source en Go, pensé pour l'IA, porté par RuBee. Son identité vient de l'imprimerie et de l'édition : du papier, de l'encre, une seule couleur — le cinabre des rubricateurs, qui peignaient autrefois les lettrines en rouge — et une typographie qui fait la hiérarchie.

Ce design system couvre la marque et l'interface d'administration. L'admin est construite sur **shadcn/ui** (React, Radix) : les tokens portent directement les noms des variables shadcn, si bien que `tokens.css` remplace le thème par défaut sans adaptation.

## Principes

1. **Papier et encre.** Fond chaud `surface-100`, texte `ink`, surfaces posées en `surface-0`, zones en retrait en `surface-200`. Pas de blanc pur ni de noir pur.
2. **Une seule couleur.** `cinabre` signe la marque, les lettrines et l'action principale. Elle occupe moins de 10 % d'un écran. Les couleurs de statut restent petites et toujours accompagnées d'une icône et d'un libellé.
3. **La typographie fait la hiérarchie.** Bodoni Moda pour les titres et les lettrines, Schibsted Grotesk pour tout le reste, IBM Plex Mono pour les données. On hiérarchise par la taille et la graisse avant la couleur.
4. **Filets plutôt qu'ombres.** Les surfaces se séparent par des filets `rule` de 1 px. Seules les surfaces flottantes (menus, palette ⌘K, dialogues) portent `shadow-overlay`.
5. **Calme par défaut, dense sur demande.** Densité confortable par défaut, compacte au choix de chaque utilisateur. Les réglages avancés sont repliés.

## Ce que Rubrel s'interdit

Pour rester reconnaissable et éviter le déjà-vu des produits IA :

- aucun dégradé, aucun effet de verre ni de flou, aucun néon ;
- aucune étincelle ✨ ni baguette magique pour signaler l'IA (voir « L'IA dans l'interface ») ;
- aucun emoji dans l'interface, aucune illustration 3D, aucun personnage ;
- aucune carte à bordure gauche colorée, aucun violet ;
- un filet gauche coloré (élément de navigation actif, citation, ligne marquée) n'a **jamais d'angle arrondi** : filet et arrondi ne se combinent pas ;
- pas de vocabulaire « magique » : on dit ce que fait l'outil (« Proposer un texte alternatif »), pas « Laissez l'IA faire la magie ».

## Logo

> **À redessiner.** Le produit s'appelle désormais Rubrel (ADR 0035). Le logo ci-dessous est celui de l'ancien nom : le mot « lettrine » est vectorisé dans les SVG et l'icône repose sur un L. Il reste en place jusqu'à la nouvelle version, qui suivra les mêmes règles (Schibsted Grotesk 700, icône géométrique en réserve dans le carré cinabre).

Le logo associe une **icône** et le mot **« lettrine »**.

- **Icône** : un carré cinabre aux angles `radius-md`, dans lequel un **L** géométrique est réservé en papier, accompagné d'un **bloc** carré. Le L, c'est la lettrine et le texte ; le bloc, c'est le page builder. Elle fonctionne seule de 16 px à l'icône d'application.
- **Mot** : « lettrine » en minuscules, Schibsted Grotesk 700, approche −0,03 em. La graisse reprend l'épaisseur des traits de l'icône ; la ligne de base s'aligne sur le pied du L. Le texte est vectorisé : rien à recomposer.
- **Répartition des rôles typographiques** : le logo est du côté de l'interface (Schibsted) ; Bodoni Moda reste la voix éditoriale (titres, signature lettrine dans les contenus).

| Fichier | Usage |
| --- | --- |
| `assets/Logos/lettrine-wordmark.svg` | Logotype sur fond clair (cinabre + encre) |
| `assets/Logos/lettrine-wordmark-sombre.svg` | Logotype sur fond sombre (cinabre du thème Encre + papier) |
| `assets/Logos/lettrine-wordmark-encre.svg` | Logotype une couleur, encre `#1A1714`, pour l'impression et les documents |
| `assets/Logos/lettrine-monogramme.svg` | Favicon, icône d'application, avatar |
| `assets/Logos/lettrine-monogramme-encre.svg` | Icône une couleur |

- **Zone de protection** : la moitié de la largeur de l'icône tout autour du logotype.
- **Taille minimale** : 120 px de large pour le logotype, 16 px pour l'icône seule.
- **Interdits** : changer les couleurs, déformer, ajouter un effet, recomposer le mot dans une autre police, mettre le logo sur une photo chargée.
- Le mot est vectorisé depuis Schibsted Grotesk (licence OFL) ; l'icône est purement géométrique.

## Couleurs

Deux thèmes : **Papier** (clair, par défaut) et **Encre** (sombre). Chaque couleur porte une note d'usage dans `tokens.json`.

| Rôle | Token | Papier | Encre |
| --- | --- | --- | --- |
| Fond de page | `surface-100` | `#F7F3EC` | `#15130F` |
| Cartes, champs | `surface-0` | `#FFFDF9` | `#1D1A16` |
| Zones en retrait | `surface-200` | `#EFE9DE` | `#0F0D0B` |
| Texte | `ink` | `#1A1714` | `#EFE8DC` |
| Texte secondaire | `ink-muted` | `#5E574E` | `#A89F92` |
| Filet | `rule` | `#DDD4C6` | `#36312A` |
| Bordure de contrôle | `rule-strong` | `#8C8274` | `#7A7166` |
| Marque | `cinabre` | `#B8361A` | `#F0643F` |
| Succès / Publié | `vert-imprimerie` | `#2D6A4C` | `#6CC096` |
| Avertissement / En relecture | `ocre` | `#8A5A00` | `#E2B254` |
| Erreur / Destruction | `bordeaux` | `#8C1D45` | `#F08AAE` |
| Information / IA / Planifié | `bleu-prusse` | `#1F4E79` | `#86B6E6` |

**Règles**

- Tout texte atteint au moins 4,5:1 sur son fond, dans les deux thèmes ; les bordures de contrôle et l'anneau de focus au moins 3:1.
- `bordeaux` (erreur) se distingue de `cinabre` (marque) par sa luminosité et sa teinte : une erreur ne ressemble jamais à un bouton principal.
- Un statut n'est jamais porté par la couleur seule : icône + libellé, toujours.
- `lettrine` reste cinabre en toutes circonstances ; seul `primary` suit la personnalisation client.

## Typographie

| Famille | Rôle | Fichiers |
| --- | --- | --- |
| **Bodoni Moda** (OFL) | Titres, lettrines, logo. Jamais sous 24 px, jamais pour un contrôle. | `fonts/BodoniModa-*.woff2` |
| **Schibsted Grotesk** (OFL) | Toute l'interface : texte, libellés, boutons, tableaux. Dessinée pour un groupe de presse. | `fonts/SchibstedGrotesk-*.woff2` |
| **IBM Plex Mono** (OFL) | Slugs, identifiants, raccourcis clavier, nombres en colonne. | `fonts/IBMPlexMono-*.woff2` |

- Texte d'interface par défaut : `body` (14/20). Texte long : `body-lg` (16/24) limité à `reading-max` (720 px).
- Nombres dans les tableaux : chiffres à chasse fixe (`font-variant-numeric: tabular-nums`) ou `data`.
- Capitales réservées à `overline`, toujours espacées de 0,08 em.
- Les polices sont auto-hébergées (sous-ensemble latin, accents français compris) : aucun appel à un service tiers.

## La lettrine, signature de l'interface

Une grande initiale `lettrine` (Bodoni Moda Bold 96 px, couleur `lettrine`) ouvre les moments calmes de l'interface, **une seule par écran** :

- les états vides (« **A**ucun article pour l'instant… ») ;
- l'écran de connexion et l'accueil d'un nouveau site ;
- le premier paragraphe des articles du panneau d'aide.

Jamais dans un tableau, un formulaire dense ou une notification.

## Mise en page de l'admin

- **Structure** : barre latérale `sidebar-width` (248 px, repliable en icônes), barre supérieure `topbar-height` (56 px) avec fil d'Ariane, recherche ⌘K, aide et compte ; contenu limité à `content-max` (1 200 px) sur les listes et réglages.
- **Écran d'édition** : éditeur au centre (texte limité à `reading-max`), inspecteur à droite `inspector-width` (320 px) pour statut, publication, classifications, SEO ; barre d'actions collante en haut (Enregistrer le brouillon, Aperçu, Publier).
- **Grille** : multiples de 4 px (`space-1` à `space-9`), marges de page `space-7` (32 px).
- **Densité** : Confortable (`control-height` 36 px, `row-height` 48 px) ou Compacte (30 px / 36 px), réglée par utilisateur ; seules les hauteurs et rembourrages changent, jamais la taille du texte.
- **Écrans** : admin complète dès 1 024 px ; en dessous, lecture, relecture et publication rapide.

## Composants : shadcn/ui d'abord

Règle : **on prend le composant shadcn/ui, on le thème avec les tokens, on ne le redessine pas.** On ne crée un composant que s'il n'existe nulle part dans les bibliothèques déjà retenues.

| Besoin de l'admin | Composant retenu | Déjà dans le projet |
| --- | --- | --- |
| Boutons, champs, sélecteurs, cases, onglets, dialogues, menus, infobulles | shadcn/ui (Radix) | Oui (base de l'admin) |
| Palette ⌘K | shadcn `Command` (cmdk) | Oui |
| Éditeur d'articles | Plate (Plate UI suit le modèle shadcn) | Oui |
| Page builder | Puck, thémé par les variables CSS | Oui |
| Tableaux de contenus | shadcn `Data Table` (TanStack Table) | Inclus avec shadcn |
| Formulaires générés depuis le schéma | shadcn `Form` (react-hook-form) | Inclus avec shadcn |
| Dates et calendrier | shadcn `Calendar` (react-day-picker) | Inclus avec shadcn |
| Notifications | shadcn `Sonner` | Inclus avec shadcn |
| Graphiques du tableau de bord | shadcn `Chart` (Recharts) | Inclus avec shadcn |
| Visites guidées | driver.js, thémé par les tokens | Oui |
| Envoi de fichiers | Zone de dépôt shadcn + client tus | tusd côté serveur ; on renonce au tableau de bord Uppy pour ne pas ajouter un second style |
| Icônes | Lucide (licence ISC), icônes par défaut de shadcn | Inclus avec shadcn |

**Composants propres à Rubrel** (absents des bibliothèques) : `HelpHint` et le panneau d'aide contextuelle, `StatusBadge`, `AiSuggestion` (annotations de l'IA), l'état vide à lettrine, l'inspecteur de l'éditeur. Ils sont construits avec les primitives shadcn (Popover, Badge, Sheet).

## L'IA dans l'interface

L'IA ne scintille pas : elle **annote, comme un correcteur sur une épreuve**.

- **Marque** : l'astérisme **⁂** (signe typographique de note), en `assist`, devant chaque action ou suggestion de l'IA. Jamais d'étincelle ni de robot.
- **Suggestions** : présentées comme des corrections d'épreuve — texte proposé souligné en `assist`, texte retiré barré, note en marge sur fond `assist-soft`, avec **Accepter** / **Refuser**. Rien n'est appliqué sans validation.
- **Libellés** : verbes concrets (« Proposer un texte alternatif », « Traduire en anglais »), et mention du modèle utilisé dans le détail de la suggestion.

## Aide contextuelle

Chaque champ, écran et action peut porter une aide, en quatre niveaux : indice (`caption`, `ink-muted`) sous le champ ; bouton **?** ouvrant une bulle (`popover`, `shadow-overlay`) ; panneau d'aide latéral ; visite guidée (driver.js aux couleurs du système). Les modules fournissent leur aide ; l'agence peut la surcharger par site. La bulle cite sa source (« Aide du module SEO »).

## Iconographie

Lucide, trait de 1,5 px (au lieu de 2 par défaut, plus proche de la finesse du Bodoni), tailles 16 et 20 px, couleur du texte voisin. Une icône seule a toujours un libellé accessible. Pas d'icônes pleines, sauf les pastilles de statut.

## Voix et ton

- **Français et anglais dès la v1**, l'anglais étant une traduction, pas une adaptation libre.
- **Vouvoiement**, phrases courtes, verbes d'action sur les boutons (« Publier », « Enregistrer le brouillon »), jamais « OK ».
- **Messages d'erreur** : ce qui s'est passé, puis quoi faire (« Le titre est obligatoire. Ajoutez-en un pour enregistrer. »). Pas de point d'exclamation.
- **Traduction** : prévoir 30 % de longueur en plus, aucun texte dans les images, pluriels gérés par l'outil de traduction, dates et nombres au format de la langue (« 12 décembre 2026 », « 1 240 »).

## Personnalisation client

Une marque blanche légère, sans abîmer l'identité :

- logo du client en tête de la barre latérale ;
- `primary` et `primary-foreground` remplaçables par la couleur du client, **refusés si le contraste tombe sous 4,5:1** (l'admin propose alors une variante plus sombre) ;
- jamais modifiables : `surface-*`, `ink*`, couleurs de statut, `lettrine`, typographies ;
- mention « Propulsé par Rubrel » et monogramme en pied de barre latérale.

## Mode sombre

Le thème **Encre** n'inverse pas simplement les couleurs : le papier devient une encre chaude (`#15130F`), le cinabre s'éclaircit (`#F0643F`) pour garder son contraste, et les couleurs de statut passent en tons clairs. Choix par utilisateur : Papier, Encre ou Système.

## Accessibilité

Cible RGAA 4 / WCAG 2.2 AA : contrastes ci-dessus, focus visible (`ring`, 2 px, décalé de 2 px), navigation complète au clavier (héritée de Radix), cibles d'au moins 24 px, mouvements réduits respectés, aucune information portée par la couleur seule.

## Implémentation

- `tokens.css` (généré depuis `tokens.json`) définit les variables CSS ; les noms shadcn (`background`, `primary`, `ring`, `sidebar`…) y sont déjà. Le thème Encre s'active par `data-theme="dark"` sur `<html>` ; pour shadcn, appliquer aussi la classe `.dark`.
- Tailwind 4 : exposer les variables dans `@theme inline` (`--color-primary: var(--primary)`, etc.).
- `--radius` de shadcn = `radius-sm` (4 px) : les composants restent nets, presque à angle vif.
- Densité : attribut `data-density="compact"` sur `<html>` qui remplace `--control-height` et `--row-height` par leurs valeurs compactes.
- Toutes les bibliothèques citées sont sous licence MIT, ISC ou OFL (polices), compatibles avec la licence MIT de Rubrel.
