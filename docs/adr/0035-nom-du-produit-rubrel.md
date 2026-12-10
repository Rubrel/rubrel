# 0035. Nom du produit : Rubrel

- Statut : Accepté
- Date : 2026-12-10
- Version visée : —
- Remplace : [0034](0034-nom-du-produit-lettrine.md)
- Source : `docs/DECISIONS.md`, `Structure › Nom`

## Contexte

Le nom provisoire « Lettrine » (ADR 0034) n'est pas conservé. Le nom de la marque, du dépôt et du module Go doit être fixé avant de publier le code.

## Décision

Le produit s'appelle Rubrel. L'organisation GitHub est `github.com/Rubrel` et le module Go `github.com/rubrel/rubrel`.

## Conséquences

- Le nom est remplacé dans la documentation, le code, le thème de l'admin (`admin/theme/rubrel.css`) et les maquettes.
- Le mot « lettrine » reste employé au sens typographique (initiale ornée) : jeton de couleur `lettrine`, variables CSS `--lettrine` et `--text-lettrine`, signature de l'interface. Ce n'est pas le nom du produit.
- Le logo de l'ADR 0032 doit être redessiné : le mot « lettrine » est vectorisé dans les SVG et l'icône repose sur un L. Les fichiers actuels restent en place jusque-là.
- Vérification de marque (INPI, EUIPO) et du nom de domaine à faire, puis dépôt au nom de RuBee.
- Le design system vivant publié hors du dépôt porte encore l'ancien titre.
