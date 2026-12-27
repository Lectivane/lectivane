import { localize, tr } from './locale.js';
import { catalogueOnly, torrentTagField, mailSizeWarning, button, field, submit, select, esc, dataId, formatName, loginAccessLabel } from './ui.js';
import { senderLabel } from './smtp.js';
import { connectionGuide } from './guides.js';
import { completeLibraryURL } from './library-url.js';
import { canMailLink, addressFields, deliveryAddresses, destinationField } from './reader.js';

export function acceptsLibraryLogin(value) {
  try {
    const url=new URL(completeLibraryURL(value));
    return url.protocol==='https:' || url.protocol==='http:' &&
      (['localhost','[::1]'].includes(url.hostname) || url.hostname.startsWith('127.') && /^127\.\d+\.\d+\.\d+$/.test(url.hostname));
  } catch { return false; }
}

export function readerLogin({id,name,config}, canManageAccess=true, manager=null) {
  if (catalogueOnly(id)) return '';
  const service=esc(name);
  const login=id==='komga'?tr('adresse e-mail'):tr('identifiant');
  const invited=config.onlyImported!==false;
  const importHelp=manager===null
    ? tr('Pour choisir les lecteurs, enregistrez puis ouvrez Utilisateurs → Importer des utilisateurs.')
    : manager.mine
      ? tr('Vous gérez ce serveur. Après enregistrement, cliquez sur « Importer les lecteurs » sur sa fiche et cochez les comptes souhaités.')
      : tr('Seul le responsable de ce serveur ({nom}) peut consulter et importer ses lecteurs.').replace('{nom}',()=>manager.name);
  const already=tr('Seuls les lecteurs déjà liés à ce serveur peuvent entrer. Aucun e-mail d’invitation n’est envoyé.');
  const automatic=tr('Chaque compte valide obtient un profil lecteur à sa première connexion, sans import préalable.');
  return localize`<section class="readerLogin">
    <label class="check"><input type="checkbox" name="allowLogin" ${config.allowLogin?'checked':''}>
      Autoriser la connexion avec ${service}</label>
    <small data-login-off ${config.allowLogin?'hidden':''}>La synchronisation des livres fonctionne aussi sans cette option.</small>
    <div data-login-options data-server="${esc(config.url||'')}" ${config.allowLogin?'':'hidden'}>
      <small>${esc(tr('Les lecteurs utilisent leurs identifiants pour entrer dans Lectivane. Cocher cette case n’importe aucun compte.'))}</small>
      ${canManageAccess?localize`<fieldset>
        <legend>Qui peut se connecter ?</legend>
        <label class="loginChoice">
          <input type="radio" name="onlyImported" value="invited" ${invited?'checked':''}>
          <span><strong>${loginAccessLabel(true)}</strong><small>${already}</small></span>
        </label>
        <label class="loginChoice">
          <input type="radio" name="onlyImported" value="all" ${invited?'':'checked'}>
          <span><strong>${loginAccessLabel(false)}</strong><small>${automatic}</small></span>
        </label>
      </fieldset>`:`<div class="loginPolicy"><strong>${loginAccessLabel(invited)}</strong>
        <small>${invited?already:automatic} ${tr('Le propriétaire de Lectivane définit cette règle.')}</small></div>`}
      <div class="loginImport"><strong>${tr('Import facultatif des lecteurs')}</strong><small>${esc(importHelp)}</small></div>
      ${canManageAccess?localize`<details>
        <summary>Paramètres avancés</summary>
        ${field('loginURL',tr('Autre adresse de connexion'),'text',config.loginURL||'','maxlength="500" inputmode="url" autocomplete="off" spellcheck="false" placeholder="https://bibliotheque.exemple.fr" aria-describedby="loginURLHint"')}
        <small id="loginURLHint"><span data-login-optional>Laissez ce champ vide pour utiliser l’adresse du serveur.</span><span data-login-required hidden>Indiquez l’adresse HTTPS de ${service} pour la connexion des lecteurs.</span></small>
        <small>Le lecteur utilise son ${login} et son mot de passe ${service}. Pour un premier accès sans import ou en cas d’homonymie, il sélectionne son serveur dans « Choisir mon compte ».</small>
        ${id==='calibre'?localize('<small>Le thème Calibre-Web doit permettre de vérifier le profil.</small>'):''}
      </details>`:''}
    </div>
  </section>`;
}

// Keep an existing restriction even if a test cannot list that library.
export function libraryPicker(provider,current='',libraries) {
  const key=String(current??'');
  const label=tr('Bibliothèque à synchroniser');
  const rows=(libraries||[]).filter(l=>l.id!=null && l.name && String(l.id)!=='');
  const missing=key && !rows.some(l=>String(l.id)===key);
  const option=(value,text)=>`<option value="${esc(value)}"${key===value?' selected':''}>${esc(text)}</option>`;
  const choices=option('',tr('Toutes les bibliothèques accessibles'))+
    (missing?option(key,tr('Bibliothèque enregistrée')+' · '+key):'')+
    rows.map(l=>option(String(l.id),l.name)).join('');
  const hint=libraries===undefined?tr('Testez la connexion pour afficher les noms.'):
    missing?tr('Bibliothèque absente de la liste. Votre choix est conservé.'):tr('Aucune bibliothèque renvoyée. Vérifiez les droits du compte.');
  const manual=provider==='kavita' && libraries!==undefined && !rows.length;
  return `<div data-library-picker="${esc(provider)}">${manual?
    field('libraryId',tr('N° de bibliothèque (facultatif)'),'number',key,'min="1"'):
    `<label class="field">${label}<select name="libraryId">${choices}</select></label>`}
    ${rows.length && !missing?'':`<small>${hint}</small>`}</div>`;
}

export function refreshLibraryPicker(form,report) {
  const picker=form?.querySelector('[data-library-picker]');
  if (!picker) return;
  const provider=picker.dataset.libraryPicker;
  const rows=report && ((provider==='kavita'?report.shelves:report.libraries) || []);
  picker.outerHTML=libraryPicker(provider,form.elements.libraryId.value,rows);
}

export function updateReaderLogin(form) {
  const options=form?.querySelector('[data-login-options]');
  if (!options) return;
  const active=form.elements.allowLogin.checked;
  options.hidden=!active;
  form.querySelector('[data-login-off]').hidden=active;
  const input=form.elements.loginURL;
  if (!input) return;
  const server=form.elements.url?.value ?? options.dataset.server;
  const needsHTTPS=!!server.trim() && !acceptsLibraryLogin(server);
  input.disabled=!active;
  input.required=active && needsHTTPS;
  options.querySelector('[data-login-optional]').hidden=needsHTTPS;
  options.querySelector('[data-login-required]').hidden=!needsHTTPS;
  if(input.required && !input.value.trim()) input.closest('details').open=true;
}

const check = (key, label, yes) =>
  `<label class="check"><input type="checkbox" name="${key}" ${yes ? 'checked' : ''}> ${esc(label)}</label>`;
const secret = (key, label, stored, hint = '') =>
  field(
    key,
    label,
    'password',
    '',
    'autocomplete="new-password" placeholder="' + (stored ? tr('Vide pour conserver') : hint) + '"'
  );
const controls = () =>
  `<div id="testResult" role="status"></div><div class="actions">${button('testConnection', tr('Tester la connexion'), 'Radio')}${submit(tr('Enregistrer'), 'Check')}</div>`;
const torrentClients = { qbittorrent: 'qBittorrent', transmission: 'Transmission' };

export function torrentForm(c, incomingConfigured, alternative = {}) {
  const client = c.client || 'qbittorrent';
  const other = client === 'transmission' ? 'qbittorrent' : 'transmission';
  return localize`<form data-form="torrent">
    ${check('enabled', tr('Activer les téléchargements par torrent'), c.enabled)}
    ${select('client', tr('Client pour les nouveaux torrents'), torrentClients, client)}
    <small>Chaque client garde ses réglages. Les transferts en cours restent suivis dans leur client d’origine.</small>
    <div class="torrentFields" data-client-fields>${torrentFields(client, c, incomingConfigured)}</div>
    <template>${torrentFields(other, alternative, incomingConfigured)}</template>
    ${controls()}</form>`;
}

// Only the selected profile participates in FormData and validation. Moving the
// elements also preserves both unsaved drafts without copying password values.
export function changeTorrentClient(form) {
  const fields = form.querySelector('[data-client-fields]');
  const stored = form.querySelector('template').content;
  const previous = [...fields.childNodes];
  fields.replaceChildren(stored);
  stored.append(...previous);
  form.querySelector('#testResult').textContent = '';
}

function torrentFields(client, c, incomingConfigured) {
  const transmission = client === 'transmission';
  const auth = c.auth || (c.username ? 'password' : c.url ? 'none' : transmission ? 'password' : 'token');
  const methods = { password: tr('Identifiant et mot de passe'), none: tr('Accès sans authentification') };
  const shared = field('prefix', tr('Dossier des téléchargements terminés dans ') + torrentClients[client], 'text', c.prefix, 'placeholder="/downloads/complete"') +
    localize`<small>${incomingConfigured ? tr('Un dossier de réception est configuré. Testez la connexion pour vérifier son accès.') : tr('Définissez INCOMING_DIR sur le serveur Lectivane pour lui donner accès au dossier.')} Avec Docker, montez ce dossier en lecture seule dans /incoming via INCOMING_VOLUME.</small>`;
  const login = localize`<div data-auth="password" class="fieldGrid" ${auth === 'password' ? '' : 'hidden'}>
      ${field('username', tr('Identifiant'), 'text', c.username, 'autocomplete="off"')}
      ${secret('password', tr('Mot de passe'), c.password)}
    </div>
    <small data-auth="none" ${auth === 'none' ? '' : 'hidden'}>Utilisez ce mode uniquement si votre serveur autorise déjà cet accès sur un réseau de confiance.</small>`;
  if (transmission) return localize`
    ${connectionGuide('transmission')}
    ${field('url', tr('Adresse de Transmission'), 'url', c.url, 'placeholder="http://transmission:9091"')}
    ${select('auth', tr('Authentification'), methods, auth)}
    ${login}
    ${torrentTagField(c)}
    <div class="deliveryChoice"><strong>Import, mail et liseuse</strong>
      <small>Pour récupérer les fichiers, Lectivane doit pouvoir lire le dossier de Transmission. Le test propose le chemin à renseigner.</small>
      ${shared}
    </div>
    <small>Le test vérifie la connexion et l’accès au dossier de réception. Aucun torrent ne sera ajouté.</small>`;
  return localize`
    ${connectionGuide('torrent')}
    ${field('url', tr('Adresse de l’interface Web'), 'url', c.url, 'placeholder="http://qbittorrent:8080"')}
    ${select('auth', tr('Authentification'), { token: tr('Clé API (jeton)'), ...methods }, auth)}
    <div data-auth="token" ${auth === 'token' ? '' : 'hidden'}>
      ${secret('token', tr('Clé API qBittorrent'), c.token, 'qbt_…')}
      <p>Dans qBittorrent 5.2 ou ultérieur, copiez la clé complète depuis Options → IU Web → Clé API.</p>
    </div>
    ${login}
    ${field('category', tr('Catégorie (facultatif)'), 'text', c.category)}
    ${torrentTagField(c)}
    <div class="deliveryChoice"><strong>Import et envoi par mail</strong>
    ${select('retrieval', tr('Récupération du fichier terminé'), { auto: tr('Automatique'), api: tr('Directement par l’API'), folder: tr('Dossier partagé') }, c.retrieval || 'auto')}
    <small data-retrieval="api" ${c.retrieval === 'folder' ? 'hidden' : ''}>Avec qBittorrent 5.3 ou ultérieur, Lectivane peut lire le livre directement via l’API. Le fichier d’origine reste en partage.</small>
    <small data-retrieval="auto" ${c.retrieval && c.retrieval !== 'auto' ? 'hidden' : ''}>Le mode automatique conserve un dossier partagé déjà configuré et utilise l’API si le fichier n’y est pas accessible.</small>
    <details data-retrieval="folder" ${c.retrieval === 'api' ? 'hidden' : ''} ${c.retrieval === 'folder' ? 'open' : ''}><summary>Dossier partagé</summary>
    ${shared}</details></div>
    <small>Le test vérifie la connexion et, si possible, l’accès au dernier téléchargement de Lectivane. Aucun torrent ne sera ajouté.</small>`;
}
export function oidcForm(c) {
  const base = c.base || location.origin;
  return localize`<form data-form="oidc">
    ${check('enabled', tr('Activer OpenID Connect'), c.enabled)}
    ${field('label', tr('Texte du bouton de connexion'), 'text', c.label, 'maxlength="48"')}
    ${field('base', tr('Adresse publique de Lectivane'), 'url', base)}
    <div class="callback"><small>URL de redirection à enregistrer chez le fournisseur</small><code id="callbackUrl">${esc(base)}/api/oidc/callback</code></div>
    ${field('issuer', tr('Émetteur (issuer)'), 'url', c.issuer, 'placeholder="https://identite.exemple.fr/realms/lecteurs"')}
    <div class="fieldGrid">${field('clientId', tr('Identifiant du client'), 'text', c.clientId)}${select('method', tr('Authentification du client'), { basic: 'client_secret_basic', post: 'client_secret_post', none: tr('Client public (PKCE)') }, c.method)}</div>
    <div id="oidcSecret" ${c.method === 'none' ? 'hidden' : ''}>${secret('secret', tr('Secret du client'), c.secret)}</div>
    ${check('autoCreate', tr('Créer un compte à la première connexion'), c.autoCreate)}
    <details ${c.requiredGroup || c.adminGroup ? 'open' : ''}><summary>Groupes et portées</summary>
      ${field('scopes', tr('Portées demandées'), 'text', c.scopes)}
      <div class="fieldGrid">${field('requiredGroup', tr('Groupe requis (facultatif)'), 'text', c.requiredGroup)}${field('adminGroup', tr('Groupe administrateur (facultatif)'), 'text', c.adminGroup)}</div>
      <p>Le fournisseur doit inclure « groups » dans le jeton d’identité. Les comptes créés sont lecteurs par défaut. Les comptes associés manuellement gardent leurs droits locaux.</p>
    </details>
    <small>La connexion locale reste disponible. L’enregistrement ferme les sessions OIDC actives. Le test vérifie la découverte du fournisseur.</small>
    ${controls()}</form>`;
}
export function smtpForm(c) {
  return localize`<form data-form="smtp">
    ${check('enabled', tr('Autoriser l’envoi de livres par mail'), c.enabled)}
    <div class="fieldGrid">${field('host', tr('Serveur SMTP'), 'text', c.host, 'placeholder="smtp.exemple.fr" autocomplete="off" aria-describedby="smtpHint"')}${field('port', tr('Port'), 'number', c.port, 'min="1" max="65535"')}</div>
    <small id="smtpHint">Indiquez le nom d’hôte fourni par votre hébergeur, par exemple smtp.exemple.fr.</small>
    ${select('security', tr('Transport'), { starttls: tr('STARTTLS obligatoire (587)'), tls: tr('TLS dès la connexion (465)'), relay: tr('Relais privé sans TLS ni identifiants') }, c.security)}
    <div id="smtpLogin" ${c.security === 'relay' ? 'hidden' : ''}>
    <div class="fieldGrid">${field('username', tr('Identifiant'), 'text', c.username, 'autocomplete="off"')}${secret('password', tr('Mot de passe SMTP'), c.password)}</div>
    <details class="smtpOptions"><summary>Authentification avancée</summary>
    ${select('authMethod', tr('Méthode SMTP'), { auto: tr('Automatique'), PLAIN: 'PLAIN', LOGIN: 'LOGIN' }, c.authMethod || 'auto')}
    <small>Gardez le choix automatique, sauf si votre fournisseur recommande une méthode précise. Avec la double authentification, un mot de passe d’application peut être nécessaire.</small></details></div>
    <div class="senderBox"><div class="fieldGrid">
    ${field('fromName', tr('Nom de l’expéditeur (facultatif)'), 'text', c.fromName, 'placeholder="Exemple TEST" maxlength="80" autocomplete="off"')}
    ${field('from', tr('Adresse d’expédition'), 'email', c.from, 'placeholder="exemple@test.fr" maxlength="254" autocomplete="off"')}</div>
    <small>Expéditeur affiché <strong id="senderPreview">${esc(senderLabel(c.fromName,c.from))}</strong></small></div>
    <div class="actions">${Object.entries(formatName)
      .map(([k, label]) => check(k, label, c.formats.includes(k)))
      .join('')}</div>
    ${field('maxMB', tr('Taille maximale de la pièce jointe en Mio'), 'number', c.maxMB, 'min="1" max="100"')}
    <small>Prévoyez environ un tiers de marge pour l’encodage de la pièce jointe.</small>
    ${field('linkBase',tr('Adresse HTTPS de Lectivane pour les gros fichiers (facultatif)'),'url',c.linkBase||'','placeholder="https://lecture.exemple.fr" maxlength="500" aria-describedby="mailLinkHelp"')}
    <small id="mailLinkHelp">Au-delà de la limite, le lecteur reçoit un lien valable 48 h sur son adresse personnelle. Seul son compte peut l’ouvrir. Utilisez l’adresse accessible à vos lecteurs. Laissez vide pour désactiver les liens. Les liseuses reçoivent uniquement des pièces jointes.</small>
    <div class="sampleMail">
    ${button('sampleMail',tr('M’envoyer un mail de test'),'Mail','',c.address ? '' : 'disabled')}
    <small>${c.address ? localize`Un message sans pièce jointe sera envoyé à <strong>${esc(c.address)}</strong> avec les réglages ci-dessus, sans les enregistrer.` : tr('Ajoutez une adresse d’envoi dans votre profil pour recevoir le mail de test.')}</small></div>
    <div id="testResult" role="status"></div><div class="actions">${button('testConnection',tr('Tester sans envoyer'),'Radio')}${submit(tr('Enregistrer'),'Check')}</div></form>`;
}
export function recipientForm(u) {
  return localize`<form data-form="recipient" ${dataId(u.id)}>
    ${addressFields(u)}
    ${check('automatic', tr('Précocher l’envoi par mail pour chaque nouvelle demande'), u.automatic)}
    <small>Le lecteur pourra envoyer ses titres terminés à cette adresse. Pour retirer ce destinataire, videz le champ et enregistrez.</small>
    </form>`;
}
export function mailForm(r, state) {
  const recipient = state.user.admin ? state.users.find((u) => u.id === r.user_id) : state.mail;
  const link=r.filename && canMailLink(state.mail,recipient) && !!mailSizeWarning(r.bytes,state.mail.maxMB);
  const options=deliveryAddresses(link?{address:recipient.address}:recipient,r.format,r.filename?.match(/\.([a-z0-9]+)$/i)?.[1],r.bytes);
  const previous = r.imports.find((i) => i.target === 'email');
  const sent=['mailed','linked'].includes(previous?.status);
  return `<h3>${esc(r.book.title)}</h3><p>${esc(r.book.author)} · ${formatName[r.format]}</p>
    <form data-form="emailBook" ${dataId(r.id)}>
      ${destinationField(options,'address')}
      ${r.external && !r.filename && state.user.admin ? externalFileField(r, state) : ''}
      <small>${link?tr('Ce fichier dépasse la limite de ')+state.mail.maxMB+tr(' Mio. Le lien sera réservé au compte destinataire pendant 48 h.'):tr('Un seul fichier sera joint, dans la limite de ')+state.mail.maxMB+' Mio.'}</small>
      ${sent ? localize('<p>Vérifiez la boîte de réception avant un nouvel envoi pour éviter un doublon.</p>') : ''}
      ${sent ? '<input type="hidden" name="resend" value="yes">' : ''}
      ${Object.keys(options).length?submit(link?tr('Envoyer le lien'):sent ? tr('Renvoyer le livre') : tr('Envoyer le livre'), 'Mail'):localize('<small>Ce fichier ne peut pas être envoyé à votre liseuse. Ajoutez une adresse personnelle pour le recevoir par mail.</small>')}</form>`;
}
export function externalFileField(r, state) {
  const service = state.services.find((s) => s.id === 'torrent');
  const c = r.torrentClient && r.torrentClient !== (service?.config.client || 'qbittorrent') ? service?.alternative : service?.config;
  const manual = field('file', tr('Fichier relatif à /incoming (facultatif)'), 'text', '', 'placeholder="Auteur/Titre.epub"');
  if (r.source !== 'torrent' || r.torrentClient === 'transmission' || c?.retrieval === 'folder') return manual;
  return `<small>${c?.retrieval === 'api' ? tr('Lecture directe depuis qBittorrent.') : tr('Lectivane récupère automatiquement le livre terminé dans qBittorrent.')}</small>` +
    (state.incomingConfigured && c?.retrieval !== 'api' ? localize`<details><summary>Choisir un fichier du dossier partagé</summary>${manual}</details>` : '');
}
export function shelfFields(list=[],saved={}) {
  const rows=list.length?list:Object.entries(saved).map(([id,item])=>({id,...item}));
  if(!rows.length) return localize('<small>Affichez les bibliothèques pour préciser leur type si besoin.</small>');
  return rows.map(({id,name,hint})=>{
    const auto=hint==='manga'?'Automatique · Manga':hint==='bd'?'Automatique · BD':tr('Automatique');
    const choice=saved[id]?.name===name?saved[id].kind:'auto';
    return `<div data-shelf-id="${esc(id)}" data-shelf-name="${esc(name)}">${select('shelf-'+id,name,{auto,book:tr('Livre numérique'),manga:tr('Manga'),bd:tr('Bande dessinée'),none:tr('Métadonnées seules')},choice)}</div>`;
  }).join('');
}
export function shelfValues(form) {
  return Object.fromEntries([...form.querySelectorAll('[data-shelf-id]')].map(row=>
    [row.dataset.shelfId,{name:row.dataset.shelfName,kind:row.querySelector('select').value}]));
}
export function settingsPayload(form) {
  const data = Object.fromEntries(new FormData(form));
  data.enabled = !!data.enabled;
  if (form.dataset.id === 'hardcover') data.series = !!data.series;
  if (form.dataset.id === 'prowlarr') data.distantResults = !!data.distantResults;
  if (form.elements.shareFiles) data.shareFiles = form.elements.shareFiles.checked;
  if (form.elements.detectShelves) data.detectShelves = form.elements.detectShelves.checked;
  if(form.elements.detectShelves && form.querySelector('[data-shelf-id]')) data.shelfTypes=shelfValues(form);
  if (form.elements.allowLogin) {
    data.allowLogin = form.elements.allowLogin.checked;
    if(data.allowLogin && (form.elements.scope?form.elements.scope.value==='off':!data.enabled)) data.accountsOnly=true;
    if(form.elements.onlyImported) data.onlyImported = data.onlyImported==='invited';
    if(data.loginURL!==undefined) {
      data.loginURL=data.loginURL.trim();
      if(data.loginURL && !/^[a-z][a-z0-9+.-]*:\/\//i.test(data.loginURL)) data.loginURL='https://'+data.loginURL.replace(/^\/\//,'');
    }
  }
  if (form.dataset.form === 'smtp') {
    data.formats = Object.keys(formatName).filter((k) => data[k]);
    if (data.security === 'relay') data.username = data.password = '';
  }
  if (form.dataset.form === 'oidc') data.autoCreate = !!data.autoCreate;
  if (form.dataset.form === 'torrent') {
    if (data.auth !== 'password') data.username = data.password = '';
    if (data.auth !== 'token') data.token = '';
  }
  return data;
}
