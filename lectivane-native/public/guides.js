import { localize, tr } from './locale.js';
import { esc, icon } from './ui.js';

// Only public documentation links are used here. No server address or key is sent to these sites.
const link = (url, label) =>
  `<a href="${esc(url)}" target="_blank" rel="noopener noreferrer">${esc(label)}${icon('ExternalLink', 13)}</a>`;

// The catalogue credentials are long-lived. User imports and incoming files
// have their own access requirements, independent of the sharing policy.
const folderReception=tr('Donnez à Lectivane accès en écriture à un dossier partagé de la bibliothèque et activez son analyse. Aucun droit administrateur requis.');
const opdsCredentials=tr('Dans Paramètres → OPDS, créez un accès depuis ce compte. Saisissez ici son identifiant et son mot de passe OPDS.');
const libraryAccounts={
  kavita:{
    name:'Kavita', docs:'https://wiki.kavitareader.com/guides/user-settings/3rdpartyclients/',
    summary:tr('Créez un lecteur « Lectivane » avec Login. Ajoutez Download pour partager les fichiers.'),
    catalogue:tr('Attribuez les bibliothèques voulues au lecteur. Connectez-vous avec ce compte puis ouvrez Paramètres → Clé d’authentification / OPDS → Ajouter.'),
    credentials:tr('Collez uniquement la clé d’authentification (Auth Key). Gardez le mot de passe et l’adresse OPDS privés.'),
    files:tr('Le droit Download autorise le téléchargement. Le rôle Admin est inutile pour le catalogue.'),
    receive:folderReception,
    directory:tr('Utilisez un compte administrateur Kavita. Les invitations en attente sont exclues.'),
  },
  komga:{
    name:'Komga', docs:'https://komga.org/docs/guides/user-accounts/',
    summary:tr('Créez un utilisateur « Lectivane » et accordez File Download pour partager les fichiers.'),
    catalogue:tr('Dans les comptes utilisateurs, limitez les bibliothèques partagées. Vérifiez aussi les restrictions d’âge et d’étiquettes.'),
    credentials:tr('Connectez-vous avec ce compte puis ouvrez Paramètres du compte → Clés API. Copiez la clé dès sa création.'),
    files:tr('Accordez File Download (FILE_DOWNLOAD) pour récupérer les fichiers complets. La lecture en ligne seule ne suffit pas.'),
    receive:folderReception,
    directory:tr('Utilisez l’adresse e-mail et le mot de passe d’un administrateur Komga.'),
  },
  grimmory:{
    name:'Grimmory', docs:'https://grimmory.org/docs/integration/opds/',
    summary:tr('Créez un utilisateur « Lectivane » avec accès OPDS. Utilisez ensuite ses identifiants OPDS dédiés.'),
    catalogue:tr('Activez OPDS sur le serveur. Dans Paramètres → Utilisateurs, accordez Access OPDS et sélectionnez les bibliothèques à partager.'),
    credentials:opdsCredentials,
    files:tr('Accordez Download Books au compte Grimmory. Son accès OPDS reprend les bibliothèques autorisées, y compris les BD et mangas que vous cochez.'),
    receive:tr('Pour l’envoi direct, utilisez un compte Web local avec Upload Books et accès à la destination. Si nécessaire, lancez ensuite l’analyse dans Grimmory.'),
    directory:tr('Utilisez un compte Web administrateur Grimmory. Les identifiants OPDS servent uniquement au catalogue.'),
  },
  bookorbit:{
    name:'BookOrbit', docs:'https://github.com/bookorbit/bookorbit-site/blob/main/src/content/docs/opds.md',
    summary:tr('Pour lire le catalogue, utilisez les identifiants OPDS créés dans BookOrbit. Le compte Web sert à importer les lecteurs et la clé API à envoyer des livres.'),
    catalogue:tr('Activez OPDS sur le serveur. Accordez opds_access à cet utilisateur et sélectionnez les bibliothèques à partager.'),
    credentials:opdsCredentials,
    files:tr('Accordez Download books sur les livres voulus. Vérifiez les restrictions du compte BookOrbit et testez un fichier via OPDS.'),
    receive:tr('Pour l’envoi direct, utilisez une clé bok_… autorisée à ajouter des livres dans les bibliothèques de destination.'),
    directory:tr('Utilisez un compte Web BookOrbit autorisé à gérer les utilisateurs. Les identifiants OPDS servent à consulter le catalogue.'),
  },
  calibre:{
    name:'Calibre-Web', docs:'https://github.com/janeczku/calibre-web/wiki/Configuration',
    summary:tr('Créez un compte local « Lectivane » avec accès aux ajouts récents et aux livres à partager.'),
    catalogue:tr('Dans Administration → Utilisateurs, rendez les ajouts récents visibles. Vérifiez les filtres de langues et d’étiquettes de ce compte.'),
    credentials:tr('Saisissez son identifiant et son mot de passe Calibre-Web. Lectivane consulte le catalogue OPDS à partir de l’adresse du serveur.'),
    files:tr('Accordez le droit de télécharger les livres. Les droits de modification et de suppression sont inutiles.'),
    receive:tr('Pour l’envoi direct, activez les envois dans Calibre-Web et accordez le droit d’ajouter des livres au compte d’import.'),
    directory:tr('Utilisez un compte administrateur Calibre-Web avec une connexion locale. La liste dépend de la version de Calibre-Web.'),
  },
  jellyfin:{
    name:'Jellyfin',docs:'https://jellyfin.org/docs/general/server/users/adding-managing-users/',
    summary:tr('Créez un utilisateur Jellyfin sans droits administrateur. Limitez son accès aux bibliothèques de type Livres.'),
    catalogue:tr('Seules les collections de livres autorisées sont proposées, y compris les BD et les livres audio.'),
    credentials:tr('Saisissez son identifiant et son mot de passe puis testez la connexion.'),
    files:tr('Autorisez le téléchargement dans Jellyfin pour partager les fichiers.'),
    receive:tr('Montez un dossier partagé et activez son analyse dans Jellyfin.'),
    directory:tr('Pour la liste des lecteurs, utilisez ponctuellement un compte administrateur Jellyfin.'),
  },
  calibreserver:{
    name:'Calibre',docs:'https://manual.calibre-ebook.com/fr/server.html',
    summary:tr('Dans Calibre, démarrez le serveur de contenu et indiquez son adresse. Lectivane trouve le catalogue OPDS automatiquement.'),
    catalogue:tr('Dans « Connecter / partager », choisissez « Démarrer le serveur de contenu ». Le port par défaut est 8080. Pour Calibre-Web, utilisez la tuile distincte.'),
    credentials:tr('Pour un accès protégé, utilisez un compte en lecture seule et une adresse HTTPS avec authentification Basic. Sinon, laissez les champs vides.'),
    files:tr('Seuls les fichiers proposés directement par le même serveur sont disponibles.'),
  },
  opds:{
    name:'OPDS',docs:'https://specs.opds.io/opds-1.2',
    summary:tr('Utilisez un flux d’acquisition OPDS 1.2 et un compte dédié à la lecture.'),
    catalogue:tr('Indiquez le lien des ajouts récents ou de tous les livres.'),
    credentials:tr('Pour un catalogue public, laissez les deux champs vides.'),
    files:tr('Seuls les fichiers proposés directement par le même serveur sont disponibles.'),
  },
  audiobookshelf:{
    name:'Audiobookshelf', docs:'https://audiobookshelf.org/docs/documentation/server-management/api-keys/',
    summary:tr('Créez un utilisateur « Lectivane » limité aux bibliothèques audio à partager.'),
    catalogue:tr('Dans Paramètres → Utilisateurs → Clés API, créez une clé associée à cet utilisateur. La clé reprend ses droits.'),
    credentials:tr('Collez la clé seule et testez la connexion. Les podcasts et les livres sans piste audio sont ignorés.'),
    files:tr('Activez le droit de téléchargement pour les livres en une piste. Les autres restent accessibles dans Audiobookshelf.'),
    directory:tr('Pour la liste des lecteurs, utilisez ponctuellement un compte administrateur Audiobookshelf.'),
    receive:tr('Montez le dossier partagé dans la bibliothèque audio.'),
  },
};

export function directoryAdvice(provider) {
  return Object.hasOwn(libraryAccounts,provider) ? libraryAccounts[provider].directory : undefined;
}

export function libraryAccountGuide(provider,{community=false,open=false}={}) {
  if(!Object.hasOwn(libraryAccounts,provider))return '';
  const a=libraryAccounts[provider];
  const row=(title,body)=>`<div><dt>${esc(title)}</dt><dd>${esc(body)}</dd></div>`;
  const sharing=community
    ?tr('Pour partager avec tous les lecteurs autorisés, choisissez « Télécharger directement ». Avec « Télécharger sur demande », chaque accès doit être approuvé.')
    :tr('Pour partager avec tous les lecteurs autorisés, cochez « Autoriser les lecteurs à récupérer les fichiers ».');
  return `<details class="connectionGuide libraryAccountGuide" data-library-guide="${esc(provider)}" ${open?'open':''}>
    <summary>${icon('ShieldCheck',18)}<span>${tr('Compte dédié conseillé')} · ${esc(a.name)}<small>${esc(a.summary)}</small></span></summary>
    <dl>
      ${row(tr('Catalogue'),a.catalogue)}
      ${row(tr('Accès à saisir'),a.credentials)}
      ${row(tr('Téléchargement'),a.files)}
      ${a.directory?row(tr('Dans Lectivane'),sharing):''}
      ${a.receive?row(tr('Recevoir des livres'),a.receive):''}
      ${a.directory?row(tr('Importer les lecteurs'),a.directory+' '+tr('Cochez uniquement les personnes à ajouter. Un compte réservé à la synchronisation des livres n’a pas besoin de profil lecteur.')):
        row(tr('Limites'),tr('Ce connecteur ne propose ni copie vers le serveur, ni import de lecteurs.'))}
    </dl>
    ${link(a.docs,tr('Documentation')+' · '+a.name)}
  </details>`;
}
const guides = {
  comicvine: [
    tr('Obtenir une clé Comic Vine'),
    localize`Créez un compte ou connectez-vous sur ${link('https://comicvine.gamespot.com/api/', tr('la page de l’API Comic Vine'))}. Copiez votre clé personnelle dans le champ ci-dessous.`,
    tr('Testez la clé, cochez « Activer cette connexion » et enregistrez. Pour le catalogue, choisissez « BD » et « Toutes les langues ». Vous pouvez aussi choisir Comic Vine dans « Rechercher la fiche » sur un tome.'),
    tr('La langue des albums n’est pas garantie. Vérifiez la couverture et le numéro avant de rattacher une édition.'),
    tr('Usage non commercial uniquement. Limite de 200 requêtes par ressource et par heure. Les résultats sont conservés en mémoire pendant 30 minutes.'),
  ],
  mangadex: [
    tr('Rechercher des mangas sans clé API'),
    localize`La ${link('https://api.mangadex.org/docs/', tr('recherche publique MangaDex'))} ne demande ni clé ni compte. Activez cette connexion et enregistrez.`,
    tr('Le filtre Français conserve les séries pour lesquelles MangaDex signale une traduction française. Certains chapitres peuvent manquer.'),
    tr('La recherche porte sur les séries. Aucun chapitre n’est téléchargé depuis MangaDex.'),
  ],
  jikan: [
    tr('Utiliser Jikan sans clé API'),
    localize`${link('https://jikan.moe/', 'Jikan')} donne accès aux données publiques de MyAnimeList. Activez la connexion et enregistrez. Aucun compte n’est nécessaire.`,
    tr('Choisissez Mangas et Toutes les langues. La langue des éditions ne figure pas dans ces notices de séries.'),
    localize`La ${link('https://docs.api.jikan.moe/', tr('documentation de Jikan'))} décrit les limites de requêtes. En cas de saturation, réessayez plus tard.`,
  ],
  anilist: [
    tr('Utiliser AniList sans clé API'),
    localize`La ${link('https://docs.anilist.co/guide/auth/', tr('consultation du catalogue public'))} fonctionne sans compte ni jeton. Activez cette connexion et enregistrez.`,
    tr('Choisissez Mangas et Toutes les langues. Une fiche de série ne confirme pas la disponibilité d’une édition française.'),
    localize`Lectivane interroge AniList à la recherche. Consultez les ${link('https://docs.anilist.co/guide/terms-of-use', tr('conditions d’utilisation'))} avant tout usage commercial.`,
  ],
  google: [
    tr('Obtenir une clé Google Books'),
    localize`Ouvrez ${link('https://console.cloud.google.com/apis/library/books.googleapis.com?hl=fr', tr('Books API dans Google Cloud'))}, choisissez ou créez un projet et cliquez sur <b>Activer</b>.`,
    localize`Dans ${link('https://console.cloud.google.com/apis/credentials?hl=fr', tr('Identifiants'))} du même projet, choisissez <b>Créer des identifiants → Clé API</b>.`,
    localize`Dans les ${link('https://docs.cloud.google.com/docs/authentication/api-keys?hl=fr', tr('restrictions de la clé'))}, limitez les API autorisées à <b>Books API</b>. Les requêtes partent du serveur Lectivane.`,
    tr('Copiez la clé ici, activez la connexion et enregistrez.'),
  ],
  hardcover: [
    tr('Obtenir une clé Hardcover'),
    localize`Connectez-vous à Hardcover et ouvrez ${link('https://hardcover.app/account/api', tr('les paramètres API du compte'))}.`,
    localize('Créez un jeton personnel pour Lectivane avec le droit de lecture du catalogue <code>read:catalog</code>.'),
    localize`Collez le jeton ici, avec ou sans le préfixe <code>Bearer</code>. Activez la connexion et enregistrez. ${link('https://api.hardcover.app/', tr('Aide de l’API Hardcover'))}`,
  ],
  openlibrary: [
    tr('Utiliser le catalogue public'),
    localize`La ${link('https://openlibrary.org/dev/docs/api/search', tr('recherche Open Library'))} fonctionne sans clé ni inscription.`,
    tr('Activez la connexion puis enregistrez pour inclure ces résultats dans les recherches et les rubriques de découverte.'),
  ],
  applebooks: [
    tr('Activer la recherche et les classements'),
    localize`Aucun compte Apple ni clé API ne sont nécessaires pour interroger ${link('https://www.apple.com/fr/apple-books/', 'Apple Books France')}. Le filtre de langue tient compte de la langue de chaque édition disponible.`,
    tr('Activez la connexion, puis choisissez vos rubriques dans Paramètres → Découverte et langue.'),
  ],
  bnf: [
    tr('Rechercher dans le Catalogue général'),
    localize`Ce ${link('https://api.bnf.fr/fr/api-sru-catalogue-general', tr('service de la BnF'))} est public et ne nécessite aucune clé. Recherchez un titre, un auteur ou un ISBN.`,
    tr('Ces notices concernent des livres imprimés. La présence d’une édition au catalogue ne garantit pas la disponibilité du fichier numérique.'),
  ],
  gutenberg: [
    tr('Activer les livres numériques'),
    localize`La recherche utilise le catalogue public ${link('https://gutendex.com/', 'Gutendex')} sans clé API.`,
    tr('Activez la source et enregistrez. Les EPUB disponibles apparaîtront dans les résultats.'),
  ],
  librivox: [
    tr('Activer les livres audio'),
    localize`Le ${link('https://librivox.org/api/info/', tr('catalogue LibriVox'))} ne nécessite aucune clé API.`,
    tr('Activez la source puis enregistrez. Choisissez le format Livre audio sur les fiches.'),
  ],
  prowlarr: [
    tr('Trouver la clé Prowlarr'),
    localize`Ouvrez ${link('https://wiki.servarr.com/prowlarr/settings', 'Settings → General')} dans Prowlarr, section Security. Copiez le champ API Key.`,
    tr('Renseignez l’adresse de Prowlarr accessible depuis Lectivane et collez sa clé. Configurez les indexeurs dans Prowlarr.'),
    tr('Dans Connexions → Téléchargement, configurez qBittorrent ou Transmission pour les torrents et SABnzbd pour les NZB.'),
  ],
  jackett: [
    tr('Trouver la clé Jackett ou Torznab'),
    localize`Dans le tableau de bord ${link('https://github.com/Jackett/Jackett#readme', 'Jackett')}, copiez API Key en haut de page.`,
    tr('Saisissez la racine de Jackett ou copiez le lien Torznab de l’indexeur sans les paramètres après le point d’interrogation. Collez la clé dans son champ dédié.'),
    tr('Dans Connexions → Téléchargement, configurez qBittorrent ou Transmission pour les transferts.'),
  ],
  newznab: [
    tr('Relier un indexeur Newznab'),
    localize`Sur votre indexeur, ouvrez le profil ou les paramètres du compte et copiez sa ${link('https://newznab.readthedocs.io/en/latest/misc/api.html', tr('clé API Newznab'))}.`,
    tr('Indiquez l’adresse qui se termine par /api, sans clé dans l’URL. Activez SABnzbd pour les transferts.'),
  ],
  transmission: [
    tr('Connecter Transmission'),
    localize`Activez l’accès à distance dans ${link('https://github.com/transmission/transmission/blob/main/docs/rpc-spec.md', 'Transmission')}. Autorisez uniquement les machines de confiance, dont le serveur Lectivane.`,
    localize('Saisissez l’adresse du serveur, par exemple <code>http://transmission:9091</code>, ou l’adresse complète se terminant par <code>/rpc</code>. Utilisez les identifiants de l’interface Web.'),
    tr('Testez la connexion. Le dossier indiqué doit correspondre à celui que Lectivane voit dans /incoming. Transmission conserve son dossier de téléchargement habituel.'),
  ],
  torrent: [
    tr('Obtenir une clé qBittorrent'),
    localize`Dans ${link('https://github.com/qbittorrent/qBittorrent/wiki/API-Key-Authentication-%28%E2%89%A5v5.2.0%29', 'qBittorrent 5.2 ou ultérieur')}, activez l’interface Web et créez une clé dans Options → IU Web → Clé API.`,
    localize('Copiez la clé complète commençant par <code>qbt_</code> et sélectionnez Clé API. Avec une version précédente, choisissez Identifiant et mot de passe.'),
    tr('Indiquez l’adresse de l’interface Web et testez la connexion. Dès qBittorrent 5.3, la lecture directe permet les imports et les envois par mail sans partage réseau.'),
  ],
  usenet: [
    tr('Trouver la clé SABnzbd'),
    localize`Ouvrez ${link('https://sabnzbd.org/wiki/advanced/api', 'SABnzbd')} puis Configuration → Général et copiez <b>API Key</b>.`,
    tr('La clé NZB seule ne permet pas de suivre les transferts. Indiquez l’adresse du serveur et la clé complète.'),
  ],
  soulseek: [
    tr('Configurer la clé de slskd'),
    localize`Dans la ${link('https://github.com/slskd/slskd/blob/master/docs/config.md', tr('configuration de slskd'))}, créez une entrée dans <code>web.authentication.api_keys</code> avec une clé dédiée et le rôle <code>readwrite</code>.`,
    tr('Appliquez la configuration puis indiquez l’adresse de slskd et la clé. Le compte Soulseek se configure dans slskd.'),
  ],
  irc: [
    tr('Configurer le serveur IRC'),
    localize`Demandez à l’administrateur du réseau l’hôte ${link('https://modern.ircdocs.horse/', tr('IRC avec TLS'))}, le port, le canal et le nom du robot XDCC. Aucune clé API n’est requise.`,
    'Indiquez le canal avec son signe # et le nom exact du robot. Les numéros de packs se saisissent à la demande.',
  ],
  webshare: [
    tr('Obtenir un jeton Webshare'),
    localize`Utilisez un client de confiance compatible avec ${link('https://webshare.cz/apidoc/', tr('l’API Webshare'))}. Son opération de connexion renvoie un jeton de session WST.`,
    tr('Renseignez uniquement ce jeton dans Lectivane. Si la session expire, générez un nouveau jeton avec le même compte.'),
  ],
  smtp: [
    tr('Configurer le compte d’envoi'),
    localize`Consultez les réglages SMTP de votre fournisseur de messagerie. Si nécessaire, créez un mot de passe d’application dédié, par exemple ${link('https://support.google.com/mail/answer/185833?hl=fr', tr('chez Google'))}.`,
    'Saisissez un nom et une adresse ou collez « Exemple TEST &lt;exemple@test.fr&gt; » dans Adresse d’expédition. Le mail de test utilise l’adresse d’envoi de votre profil. Le modèle destiné aux lecteurs se règle dans Connexions → Accès et envoi → Modèle du mail.',
  ],
  oidc: [
    tr('Déclarer Lectivane chez votre fournisseur'),
    localize`Créez une application Web ${link('https://openid.net/developers/how-connect-works/', 'OpenID Connect')} avec le flux code d’autorisation et PKCE S256.`,
    tr('Enregistrez l’URL de redirection affichée par Lectivane. Recopiez l’émetteur, l’identifiant du client et le secret correspondant au mode choisi.'),
  ],
  webhook: [
    tr('Préparer un webhook'),
    tr('Dans votre service de notifications, créez une URL qui accepte les requêtes POST au format JSON.'),
    tr('Indiquez cette adresse et, si nécessaire, le jeton fourni par le destinataire. Cochez les événements à transmettre.'),
  ],
};
const folderGuide = (name, url, volume) => [
  tr('Configurer le dossier partagé'),
  localize`Dans Docker Compose, faites pointer <code>${volume}</code> vers un dossier de la bibliothèque ${link(url, name)}. Recréez le conteneur après modification du volume.`,
  tr('Activez l’analyse périodique dans la bibliothèque et testez le dossier ici. Aucun compte d’administration n’est nécessaire pour le dépôt.'),
];
const imports = {
  jellyfin:folderGuide('Jellyfin','https://jellyfin.org/docs/general/server/media/books/','JELLYFIN_VOLUME'),
  audiobookshelf:folderGuide('Audiobookshelf','https://www.audiobookshelf.org/','AUDIOBOOKSHELF_VOLUME'),
  komga: folderGuide('Komga', 'https://komga.org/docs/guides/scan-analysis-refresh/', 'KOMGA_VOLUME'),
  kavita: folderGuide('Kavita', 'https://wiki.kavitareader.com/', 'KAVITA_VOLUME'),
  grimmory: [
    tr('Choisir la bibliothèque et son dossier'),
    localize`Pour ${link('https://grimmory.org/api/operations/uploadfile/', tr('l’envoi direct'))}, utilisez un compte Web local ayant le droit d’ajouter des fichiers. Les identifiants OPDS servent uniquement au catalogue.`,
    tr('Cliquez sur « Charger les bibliothèques ». Cochez les types à importer et choisissez leur bibliothèque. Testez vos règles avec « Simuler avant d’enregistrer ».'),
    localize`Après l’envoi, Lectivane demande une ${link('https://grimmory.org/api/operations/rescanlibrary/', tr('analyse de la bibliothèque'))}. Si le compte d’import n’a pas les droits de gestion, lancez cette analyse dans Grimmory puis synchronisez le catalogue dans Lectivane.`,
    localize`Avec ${link('https://grimmory.org/docs/bookdrop/', 'Bookdrop')}, partagez le dossier via <code>GRIMMORY_VOLUME</code> et validez les fichiers dans Grimmory.`,
  ],
  bookorbit: [
    tr('Créer une clé d’import BookOrbit'),
    localize`Dans Settings → You → ${link('https://github.com/bookorbit/bookorbit/blob/main/docs/API_KEYS.md', 'API keys')}, créez une clé autorisée à ajouter des fichiers dans les bibliothèques voulues.`,
    localize('Collez la clé complète <code>bok_…</code>. Cliquez sur « Charger les bibliothèques » pour choisir les destinations. Pour Library Dock, partagez le dossier avec <code>BOOKORBIT_VOLUME</code>.'),
  ],
  calibre: [
    tr('Autoriser l’ajout de livres'),
    localize`Activez les envois dans ${link('https://github.com/janeczku/calibre-web/wiki', 'Calibre-Web')} et accordez ce droit au compte local utilisé pour l’import.`,
    localize`Avec ${link('https://github.com/crocodilestick/Calibre-Web-Automated', 'Calibre-Web Automated')}, partagez le dossier d’ingestion via <code>CALIBRE_VOLUME</code>.`,
  ],
};
export function connectionGuide(id, importing = false) {
  if (!importing && Object.hasOwn(libraryAccounts,id)) return libraryAccountGuide(id);
  const entries = importing ? imports : guides;
  const guide = Object.hasOwn(entries,id) && entries[id];
  if (!guide) return '';
  const [title, ...steps] = guide;
  return `<details class="connectionGuide" ${['comicvine','google', 'hardcover','jikan','mangadex','anilist'].includes(id) ? 'open' : ''}>
    <summary>${icon('CircleHelp', 17)}${esc(title)}</summary>
    <ol>${steps.map((step) => `<li>${step}</li>`).join('')}</ol>
  </details>`;
}
