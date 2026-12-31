// The French of the core's JSON Schemas, their titles and descriptions, by their English text
// (localizeSchema). Those of a theme, a module or the site's own model are theirs: shown as written.
export const schemas: Record<string, string> = {
  "schema:A full-width band of the page with its own background.":
    "Une bande de la page sur toute la largeur, avec son propre fond.",
  "schema:A link shown as a button. Its label is typed in the block.":
    "Un lien présenté comme un bouton. Son libellé se saisit dans le bloc.",
  "schema:A link to download a document or a video from the media library.":
    "Un lien pour télécharger un document ou une vidéo de la médiathèque.",
  "schema:A picture from the media library, served in the sizes each screen needs.":
    "Une image de la médiathèque, servie aux tailles dont chaque écran a besoin.",
  "schema:A step of the theme's spacing scale.": "Un cran de l’échelle d’espacement du thème.",
  "schema:A summary that readers open to show the content under it (accordion).":
    "Un résumé que les lecteurs ouvrent pour afficher le contenu dessous (accordéon).",
  "schema:Empty space between blocks, from the theme's spacing scale.":
    "Un espace vide entre les blocs, pris dans l’échelle d’espacement du thème.",
  "schema:Keeps blocks together, to move or style them as one.":
    "Garde des blocs ensemble, pour les déplacer ou les styler comme un seul.",
  "schema:One column of a columns block.": "Une colonne d’un bloc de colonnes.",
  "schema:One or more call-to-action links shown as buttons.":
    "Un ou plusieurs liens d’appel à l’action présentés comme des boutons.",
  "schema:Rows and columns of text, with an optional header row.":
    "Des lignes et des colonnes de texte, avec une ligne d’en-tête facultative.",
  "schema:Says what the table shows; read first by screen readers.":
    "Dit ce que montre le tableau ; lue en premier par les lecteurs d’écran.",
  "schema:Several pictures side by side.": "Plusieurs images côte à côte.",
  "schema:Share of the row. Auto columns split the remaining space equally.":
    "Part de la ligne. Les colonnes automatiques se partagent l’espace restant à parts égales.",
  "schema:The first row names the columns.": "La première ligne nomme les colonnes.",
  "schema:The line readers click to open the details.":
    "La ligne sur laquelle les lecteurs cliquent pour ouvrir les détails.",
  "schema:The picture adds nothing to the text: screen readers skip it.":
    "L’image n’ajoute rien au texte : les lecteurs d’écran la passent.",
  "schema:Two to four columns side by side, stacked on small screens.":
    "De deux à quatre colonnes côte à côte, empilées sur les petits écrans.",
  "schema:Web, mail or relative address. Other addresses are never published.":
    "Adresse web, de courriel ou relative. Les autres adresses ne sont jamais publiées.",
  "schema:What the picture shows, for readers who cannot see it. Needed unless it is decorative.":
    "Ce que montre l’image, pour les lecteurs qui ne la voient pas. Nécessaire sauf si elle est décorative.",
  "schema:Without one, the link shows the file name.": "Sans lui, le lien affiche le nom du fichier.",
  "schema:Button": "Bouton",
  "schema:Buttons": "Boutons",
  "schema:Caption": "Légende",
  "schema:Column": "Colonne",
  "schema:Columns": "Colonnes",
  "schema:Decorative": "Décorative",
  "schema:File": "Fichier",
  "schema:Gallery": "Galerie",
  "schema:Header row": "Ligne d’en-tête",
  "schema:Height": "Hauteur",
  "schema:Image": "Image",
  "schema:Justification": "Justification",
  "schema:Link text": "Texte du lien",
  "schema:Open by default": "Ouvert par défaut",
  "schema:Open in a new tab": "Ouvrir dans un nouvel onglet",
  "schema:Orientation": "Orientation",
  "schema:Section": "Section",
  "schema:Spacer": "Espacement",
  "schema:Stack on small screens": "Empiler sur les petits écrans",
  "schema:Table": "Tableau",
  "schema:Width": "Largeur",
  "schema:Search and sharing": "Recherche et partage",
  "schema:Title for search engines": "Titre pour les moteurs de recherche",
  "schema:Replaces the entry's title in the browser tab, search results and shared links.":
    "Remplace le titre de l’entrée dans l’onglet du navigateur, les résultats de recherche et les liens partagés.",
  "schema:Description": "Description",
  "schema:One or two sentences shown under the title in search results.":
    "Une ou deux phrases affichées sous le titre dans les résultats de recherche.",
  "schema:Canonical address": "Adresse canonique",
  "schema:Only when this content is first published somewhere else: a path such as /blog/post, or an https address.":
    "Seulement si ce contenu est d’abord publié ailleurs : un chemin comme /blog/article, ou une adresse https.",
  "schema:Hide from search engines": "Masquer aux moteurs de recherche",
  "schema:The page stays reachable; search engines, the sitemap and llms.txt leave it out.":
    "La page reste accessible ; les moteurs de recherche, le plan du site et llms.txt l’ignorent.",
  "schema:Site name": "Nom du site",
  "schema:Heads the home page and llms.txt.": "En tête de la page d’accueil et de llms.txt.",
  "schema:Site description": "Description du site",
  "schema:One sentence about the site, for search results and llms.txt.":
    "Une phrase sur le site, pour les résultats de recherche et llms.txt.",
  "schema:More for agents": "Informations pour les agents",
  "schema:Markdown added to llms.txt before the list of pages. Headings of level 1 and 2 are refused: they shape the file.":
    "Du Markdown ajouté à llms.txt avant la liste des pages. Les titres de niveau 1 et 2 sont refusés : ils structurent le fichier.",
  "schema:Publish llms.txt": "Publier llms.txt",
  "schema:A list of the site's pages for AI agents, at /llms.txt.":
    "Une liste des pages du site pour les agents d’IA, à l’adresse /llms.txt.",
  "schema:AI usage preferences": "Préférences d’usage par l’IA",
  "schema:Declared in robots.txt as Content Signals. They state a preference; they do not block anything.":
    "Déclarées dans robots.txt comme Content Signals. Elles expriment une préférence ; elles ne bloquent rien.",
  "schema:Building a search index and showing links and short excerpts.":
    "Construire un index de recherche et afficher des liens et de courts extraits.",
  "schema:AI answers": "Réponses de l’IA",
  "schema:Giving the content to an AI model to answer a question.":
    "Donner le contenu à un modèle d’IA pour répondre à une question.",
  "schema:AI training": "Entraînement de l’IA",
  "schema:Training or fine-tuning AI models.": "Entraîner ou affiner des modèles d’IA.",
  "schema:Square, 1:1": "Carré, 1:1",
  "schema:Wide, 16:9": "Large, 16:9",
  "schema:Portrait, 3:4": "Portrait, 3:4",
  "schema:Search": "Recherche",
  "schema:Callout": "Encadré",
  "schema:A note, a tip or a warning set apart from the text.":
    "Une note, un conseil ou un avertissement mis à part du texte.",
  "schema:Tone": "Ton",
  "schema:Say what it is, such as Warning: a color alone does not.":
    "Dites ce que c’est, par exemple Avertissement : une couleur seule ne le dit pas.",
  "schema:Audio": "Audio",
  "schema:A sound recording from the media library. It never plays by itself.":
    "Un enregistrement sonore de la médiathèque. Il ne démarre jamais seul.",
  "schema:Name of the player": "Nom du lecteur",
  "schema:Read by screen readers. Without one, the caption or the file name.":
    "Lu par les lecteurs d’écran. À défaut, la légende ou le nom du fichier.",
  "schema:Video": "Vidéo",
  "schema:A video from the media library. It never plays by itself.":
    "Une vidéo de la médiathèque. Elle ne démarre jamais seule.",
  "schema:Poster image": "Image d’attente",
  "schema:Portrait, 9:16": "Portrait, 9:16",
  "schema:Captions": "Sous-titres",
  "schema:A WebVTT file (.vtt) with what is said and heard.":
    "Un fichier WebVTT (.vtt) avec ce qui est dit et entendu.",
  "schema:Embed": "Vidéo intégrée",
  "schema:A video from another site. Nothing is loaded from it before a visitor asks for the video.":
    "Une vidéo d’un autre site. Rien n’en est chargé avant qu’un visiteur ne demande la vidéo.",
  "schema:The page of the video, on YouTube or Vimeo. Any other address is shown as a link.":
    "La page de la vidéo, sur YouTube ou Vimeo. Toute autre adresse est affichée comme un lien.",
  "schema:Names the video on the page and for screen readers.":
    "Nomme la vidéo sur la page et pour les lecteurs d’écran.",
  "schema:Still image": "Image fixe",
  "schema:Shown before the video, from the media library.":
    "Affichée avant la vidéo, prise dans la médiathèque.",
};
