// The French of what AI may do on the site (ADR 0098, 0099), beside fr-admin.ts and under the same test, in a chunk
// of its own like signing-in-fr.ts.
export const ai: Record<string, string> = {
  "AI is off until you add a provider and agree to what may be sent to it. AI only ever suggests: a person approves each change, and nothing is published by itself.":
    "L’IA est désactivée tant que vous n’avez pas ajouté un fournisseur et accepté ce qui peut lui être envoyé. L’IA ne fait que suggérer : une personne approuve chaque modification, et rien n’est publié tout seul.",
  "No AI provider. This site sends nothing to any AI service.":
    "Aucun fournisseur d’IA. Ce site n’envoie rien à un service d’IA.",
  "API keys cannot be stored here: the server has no secret key (RUBREL_SECRET_KEY). The operator can still give one in the environment.":
    "Les clés d’API ne peuvent pas être enregistrées ici : le serveur n’a pas de clé secrète (RUBREL_SECRET_KEY). L’exploitant peut toujours en fournir une dans l’environnement.",
  "Add a provider": "Ajouter un fournisseur",
  Protocol: "Protocole",
  "OpenAI-compatible also covers Mistral and local servers such as Ollama or vLLM.":
    "« OpenAI-compatible » couvre aussi Mistral et les serveurs locaux comme Ollama ou vLLM.",
  "Changing the protocol or the address forgets the API key and the agreement. A server on your own network must first be allowed by the operator.":
    "Changer le protocole ou l’adresse efface la clé d’API et l’accord. Un serveur de votre propre réseau doit d’abord être autorisé par l’exploitant.",
  Model: "Modèle",
  "The model used unless a task names another. The connection test lists the names.":
    "Le modèle utilisé, sauf si une tâche en désigne un autre. Le test de connexion donne la liste des noms.",
  "Add provider": "Ajouter le fournisseur",
  "Save provider": "Enregistrer le fournisseur",
  On: "Activé",
  Off: "Désactivé",
  "API key": "Clé d’API",
  Stored: "Enregistrée",
  "Stored, ends in {hint}": "Enregistrée, se termine par {hint}",
  "Given by the operator": "Fournie par l’exploitant",
  "Set the key": "Définir la clé",
  "Set the key of {name}": "Définir la clé de {name}",
  "API key of {name}": "Clé d’API de {name}",
  "Stored encrypted, for this address only. It is never shown again.":
    "Enregistrée chiffrée, pour cette adresse seulement. Elle n’est plus jamais affichée.",
  "Save key": "Enregistrer la clé",
  "Remove the key": "Retirer la clé",
  "Remove the key of {name}": "Retirer la clé de {name}",
  "Remove the stored API key of {name}?": "Retirer la clé d’API enregistrée de {name} ?",
  Agreement: "Accord",
  "Not given: nothing is sent.": "Non donné : rien n’est envoyé.",
  "{classes}. Given by {who} on {when}.": "{classes}. Donné par {who} le {when}.",
  "a former account": "un ancien compte",
  "Agree and turn on": "Accepter et activer",
  "Review and agree": "Examiner et accepter",
  "Review and agree to what may be sent to {name}": "Examiner et accepter ce qui peut être envoyé à {name}",
  Change: "Modifier",
  "Change what may be sent to {name}": "Modifier ce qui peut être envoyé à {name}",
  "What may be sent to {name}": "Ce qui peut être envoyé à {name}",
  "When someone asks for a suggestion, the data it needs is sent to {address}. Choose what this site may send there:":
    "Quand quelqu’un demande une suggestion, les données nécessaires sont envoyées à {address}. Choisissez ce que ce site peut y envoyer :",
  "Accounts, e-mail addresses, tokens and the audit log are never sent. Your content may itself name people: make sure your contract with the provider allows it.":
    "Les comptes, les adresses e-mail, les jetons et le journal d’audit ne sont jamais envoyés. Vos contenus peuvent eux-mêmes nommer des personnes : assurez-vous que votre contrat avec le fournisseur le permet.",
  "Turn off": "Désactiver",
  "Turn off {name} and withdraw the agreement": "Désactiver {name} et retirer l’accord",
  "Text of entries": "Texte des entrées",
  "Files of the media library": "Fichiers de la médiathèque",
  "Test the connection": "Tester la connexion",
  "Test the connection to {name}": "Tester la connexion à {name}",
  "{name} answered. Models: {models}.": "{name} a répondu. Modèles : {models}.",
  "{name} answered, and lists no model.": "{name} a répondu, sans indiquer de modèle.",
  "Delete {name} and its API key? The record of the agreement is kept.":
    "Supprimer {name} et sa clé d’API ? La trace de l’accord est conservée.",
  "AI providers": "Fournisseurs d’IA",
};
