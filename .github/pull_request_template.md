## Référence de spec (obligatoire)

<!-- Identifiant de l'exigence (F-CONT-01…) ou de l'ADR (ADR-0014) que couvre cette PR, sur la ligne « Spec : ».
     Plusieurs références séparées par des virgules. La CI refuse la PR si cette ligne est vide. -->
Spec :

## Ce que change cette PR

<!-- Une PR = un changement petit, avec ses tests (moins de 400 lignes hors code généré). -->

## Vérifications

- [ ] `make check` passe en local
- [ ] Les tests citent la référence de spec
- [ ] Aucune porte du harness désactivée ni assouplie
- [ ] Zone sensible touchée (auth, droits, migrations, WASM, IA, fichiers, publication) : revue humaine demandée
