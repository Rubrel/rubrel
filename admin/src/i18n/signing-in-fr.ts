// The French of the ways to sign in (ADR 0096, 0097), beside fr-admin.ts and under the same test. It is a chunk of
// its own, fetched at the same time, so that neither grows without end.
export const signingIn: Record<string, string> = {
  "Your account asks for a second step: the code your authenticator app shows, or a recovery code.":
    "Votre compte demande une seconde étape : le code affiché par votre application d’authentification, ou un code de secours.",
  "Authenticator or recovery code": "Code d’authentification ou de secours",
  "Use a passkey instead": "Utiliser plutôt une clé d’accès",
  "Start again": "Recommencer",
  "Protect your account": "Protégez votre compte",
  "Your role needs a second factor: something besides your token. Add one to carry on. A passkey is the safest: it cannot be phished, and signs you in on its own.":
    "Votre rôle exige un second facteur : autre chose que votre jeton. Ajoutez-en un pour continuer. Une clé d’accès est le choix le plus sûr : elle résiste à l’hameçonnage et suffit à vous connecter.",
  "Authenticator app": "Application d’authentification",
  "Added {date}. It is asked for each time you sign in without a passkey.":
    "Ajoutée le {date}. Son code est demandé chaque fois que vous vous connectez sans clé d’accès.",
  "Added {date}.": "Ajoutée le {date}.",
  "No authenticator app.": "Aucune application d’authentification.",
  "Your role needs a second factor.": "Votre rôle exige un second facteur.",
  "Add an authenticator app": "Ajouter une application d’authentification",
  "Replace the app": "Remplacer l’application",
  "Remove the app": "Retirer l’application",
  "Remove the authenticator app? A token alone will sign you in again.":
    "Retirer l’application d’authentification ? Un jeton suffira de nouveau à vous connecter.",
  "Remove the authenticator app of this account? Their sessions end.":
    "Retirer l’application d’authentification de ce compte ? Ses sessions prennent fin.",
  "Scan this code with your authenticator app, then type the six digits it shows.":
    "Scannez ce code avec votre application d’authentification, puis saisissez les six chiffres qu’elle affiche.",
  "QR code for your authenticator app. The key below does the same.":
    "Code QR pour votre application d’authentification. La clé ci-dessous a le même effet.",
  "Or type this key in the app": "Ou saisissez cette clé dans l’application",
  "Six-digit code": "Code à six chiffres",
  "Turn on": "Activer",
  "Recovery codes left: {count}": "Codes de secours restants : {count}",
  "Keep them somewhere safe: each stands in once for your passkey or authenticator app. They are not shown again.":
    "Gardez-les en lieu sûr : chacun remplace une fois votre clé d’accès ou votre application d’authentification. Ils ne seront plus affichés.",
  "Second factor": "Second facteur",
  "Asked for when someone with this role signs in without a passkey.":
    "Demandé quand une personne ayant ce rôle se connecte sans clé d’accès.",
  "Follow the default: required": "Suivre la règle par défaut : obligatoire",
  "Follow the default: optional": "Suivre la règle par défaut : facultatif",
  "Follow the default": "Suivre la règle par défaut",
  Optional: "Facultatif",
  "Save the requirement": "Enregistrer l’exigence",
  "Sign in with a password": "Se connecter avec un mot de passe",
  "Enter one of your tokens without restrictions, the code your authenticator app shows if you have one, or your password if this site uses them.":
    "Saisissez l’un de vos jetons sans restriction, le code affiché par votre application d’authentification si vous en avez une, ou votre mot de passe si ce site les utilise.",
  "API token, code or password": "Jeton d’API, code ou mot de passe",
  Password: "Mot de passe",
  "Sign in with the password": "Se connecter avec le mot de passe",
  "Choose a password with a code": "Choisir un mot de passe avec un code",
  "An administrator gives you a sign-in code. A recovery code works too.":
    "Un administrateur vous donne un code de connexion. Un code de secours convient aussi.",
  "I know my password": "Je connais mon mot de passe",
  "New password": "Nouveau mot de passe",
  "12 characters or more. A few words together are easy to remember and hard to guess.":
    "12 caractères ou plus. Quelques mots à la suite sont faciles à retenir et difficiles à deviner.",
  "Set {date}.": "Défini le {date}.",
  "No password.": "Aucun mot de passe.",
  "This site does not use passwords.": "Ce site n’utilise pas de mots de passe.",
  "Set the password": "Définir le mot de passe",
  "Your other sessions end.": "Vos autres sessions prennent fin.",
  "Password set.": "Mot de passe défini.",
  "Remove the password": "Retirer le mot de passe",
  "Remove the password? The sessions it opened end.":
    "Retirer le mot de passe ? Les sessions qu’il a ouvertes prennent fin.",
  "Signing in": "Connexion",
  "Let people sign in with a password": "Permettre la connexion par mot de passe",
  "Off by default. Passkeys are safer: a password can be guessed, reused or typed on a false site. People choose theirs in their profile. Turning this off ends the sessions passwords opened.":
    "Désactivé par défaut. Les clés d’accès sont plus sûres : un mot de passe peut être deviné, réutilisé ou saisi sur un faux site. Chacun choisit le sien dans son profil. Désactiver ce réglage met fin aux sessions ouvertes par mot de passe.",
  "Sign in with {name}": "Se connecter avec {name}",
  "Signing in with {name}": "Connexion avec {name}",
  "The sign-in service did not let you in, or you cancelled.":
    "Le service de connexion ne vous a pas laissé entrer, ou vous avez annulé.",
  "This answer of the sign-in service is not for this tab, or it was used already. Start again.":
    "Cette réponse du service de connexion n’est pas pour cet onglet, ou elle a déjà servi. Recommencez.",
  "Single sign-on": "Authentification unique",
  "Your account here is linked to the one you sign in with at your organization. If Rubrel asks you to confirm your identity and you have no passkey, sign out and in again.":
    "Votre compte ici est lié à celui avec lequel vous vous connectez dans votre organisation. Si Rubrel vous demande de confirmer votre identité et que vous n’avez pas de clé d’accès, déconnectez-vous puis reconnectez-vous.",
  "Not linked. Link your account to sign in with {name}.":
    "Non lié. Liez votre compte pour vous connecter avec {name}.",
  "Link with {name}": "Lier avec {name}",
  "Account without an email": "Compte sans adresse e-mail",
  "{host}, last used {date}": "{host}, dernière utilisation le {date}",
  "{host}, never used": "{host}, jamais utilisé",
  Unlink: "Dissocier",
  "Unlink {name}": "Dissocier {name}",
  "Unlink {name}? It no longer signs in here, and the sessions it opened end. If you signed in with it, you are signed out.":
    "Dissocier {name} ? Ce compte ne permet plus de se connecter ici, et les sessions qu’il a ouvertes prennent fin. Si vous vous êtes connecté avec lui, vous êtes déconnecté.",
};
