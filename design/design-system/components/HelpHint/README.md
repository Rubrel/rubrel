# HelpHint

Bouton **?** placé à droite d'un libellé, qui ouvre une bulle d'aide contextuelle (`Popover` de shadcn/ui) alimentée par l'API d'aide.

- Le contenu vient de l'entrée d'aide liée à la clé du champ (`field.seo.description`), fournie par un module et surchargeable par l'agence pour chaque site.
- La bulle commence par une petite lettrine (Bodoni Moda Bold, couleur `lettrine`) : c'est la signature de l'aide Lettrine.
- Exemple facultatif dans un encart `surface-100` ; pied de bulle avec la source de l'aide et un lien vers le panneau d'aide complet (`cinabre-strong`, souligné).
- Largeur 340 px, rayon `radius-md`, ombre `shadow-overlay`. S'ouvre au clic et au clavier (Entrée, Espace), se ferme par Échap.
- Pas d'infobulle au survol pour l'aide : un contenu qu'on doit lire reste ouvert jusqu'à ce qu'on le ferme.
