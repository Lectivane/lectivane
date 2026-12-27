import { localize, tr, uiLocale } from './locale.js';
export const $ = (s) => document.querySelector(s);
export const esc = (s) =>
  String(s ?? '').replace(
    /[&<>"']/g,
    (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c]
  );
export const icon = (name, size = 20) =>
  name
    ? `<svg class="icon" width="${size}" height="${size}" aria-hidden="true"><use href="/assets/icons.svg#${name}"/></svg>`
    : '';
export const button = (action, label, glyph = '', extra = '', data = '') =>
  `<button type="button" class="btn ${extra}" data-action="${action}" ${data}>${icon(glyph, 18)}${esc(label)}</button>`;
export const ib = (action, label, glyph, extra = '', data = '') =>
  `<button type="button" title="${esc(label)}" aria-label="${esc(label)}" class="iconBtn ${extra}" data-action="${action}" ${data}>${icon(glyph)}</button>`;
export const dataId = (id) => `data-id="${esc(id)}"`;
export const loginAccessLabel = invited => invited ? tr('Lecteurs déjà ajoutés uniquement') : tr('Tous les comptes du serveur');
// Each block follows its 3×3 sheet, left to right. Profiles store stable keys.
export const portraits = {
  alice:'Alice', rabbit:tr('Le Lapin blanc'), monte:'Edmond Dantès',
  nemo:tr('Capitaine Nemo'), elizabeth:'Elizabeth Bennet', holmes:'Sherlock Holmes',
  ahab:tr('Capitaine Achab'), esmeralda:'Esmeralda', dracula:'Dracula',
};
const portraitKeys=Object.keys(portraits);
export const hasPhoto = key => /^photo-[a-f0-9]{64}$/.test(key);
export function avatar(u) {
  if (hasPhoto(u.avatar)) return `<span class="avatar avatarImage" aria-hidden="true"><img src="/api/avatars/${u.avatar}" alt="" loading="lazy"></span>`;
  const index=portraitKeys.indexOf(u.avatar);
  if (index>=0) {
    const sheet=Math.floor(index/9)+1, tile=index%9;
    return `<span class="avatar avatarPortrait" data-sheet="${sheet}" aria-hidden="true" style="background-position:${tile%3*50}% ${Math.floor(tile/3)*50}%"></span>`;
  }
  return `<span class="avatar tone-${esc(u.color || 'sunset')}">${esc(
    (u.displayName || u.name)
      .split(/[\s._-]/)
      .filter(Boolean)
      .map((s) => [...s][0])
      .slice(0, 2)
      .join('')
      .toUpperCase()
  )}</span>`;
}
export const field = (k, label, type = 'text', value = '', extra = '') =>
  `<label class="field">${esc(label)}<input name="${k}" type="${type}" value="${esc(value)}" ${extra}></label>`;
export function torrentTagField(c) {
  return field('tag', tr('Étiquette'), 'text', c.tag || 'lectivane', 'maxlength="64" pattern="[^,]+" required') +
    '<small>'+esc(tr('Tous les nouveaux torrents portent cette seule étiquette. La catégorie reste indépendante.'))+'</small>';
}
export function libraryField(k, label, value) {
  const example = k === 'public' ? 'https://livres.exemple.fr' : 'http://192.168.1.2:6060';
  return localize`<div class="addressField">${field(
    k,
    label,
    'text',
    value,
    `inputmode="url" autocomplete="off" spellcheck="false" autocapitalize="off" data-library-address maxlength="500" placeholder="${example}" aria-describedby="hint-${k}"`
  )}
    <small id="hint-${k}">${k === 'public' ? tr('Racine de l’interface Web pour ouvrir directement les fiches. Gardez le sous-dossier éventuel et retirez le chemin OPDS. ') : ''}Sans préfixe, Lectivane ajoute https:// pour un domaine public et http:// pour le réseau local.</small></div>`;
}
export const select = (k, label, options, selected, required = false) =>
  `<label class="field">${esc(label)}<select name="${k}"${required ? ' required' : ''}>${Object.entries(options)
    .map(([v, n]) => `<option value="${esc(v)}" ${selected === v ? 'selected' : ''}>${esc(n)}</option>`)
    .join('')}</select></label>`;
export const submit = (label, glyph = '') =>
  `<button class="btn primary" type="submit">${icon(glyph, 18)}${esc(label)}</button>`;
export const formatName = { book: tr('Livre'), audio: tr('Livre audio') };
export const printNames = {book:tr('Livre numérique'),manga:tr('Manga'),bd:tr('Bande dessinée')};
export const categoryName = {...printNames,...formatName,review:tr('À classer')};
export function detailHeading(format, edition, classification, kind=bookKind(format,edition,classification)) {
  return ({ audio:tr('Fiche du livre audio'), manga:tr('Fiche du manga'), bd:tr('Fiche de la bande dessinée') })[kind] || tr('Fiche du livre');
}
export const permission = (rules,k) => rules?.[k] || (['bd','manga'].includes(k) && rules?.book) || 'request';
// Match identifiedTitle on the server. A shared record's print ISBN is
// not the identifier of its audio edition.
export function formatEdition(book,format) {
  const specific=book[format+'Edition'];
  const isbn=specific?.isbn || (format==='book' || book.formats?.length===1 ? book.isbn : '');
  return {...book,...specific,isbn,title:specific?.title||book.title,author:specific?.author||book.author};
}
export function bookKind(f,b={},classification={}) {
  if(f==='audio') return f;
  if(['manga','bd'].includes(b.copyCategory)) return b.copyCategory;
  for(const field of [b.genre,b.title || b.name]) {
    const text=norm(field);
    const manga=/\b(mangas?|manhwas?|manhuas?|shonen|shounen|shojo|shoujo|seinen|josei)\b/.test(text);
    const bd=/\b(bds?|bandes? dessinees?|comics?|romans? graphiques?|graphic novels?)\b/.test(text);
    if(manga!==bd) return manga?'manga':'bd';
  }
  return classification.enabled && ['cbz','cbr'].includes(b.archiveFormat) ? classification[b.archiveFormat] || 'review' : 'book';
}
export function categoryField(state,b={},file={}) {
  const kind=file.category || bookKind('book',b,state.classification);
  if(state.classification?.enabled || kind==='review') {
    const label=kind==='review'?tr('Classement à vérifier par un administrateur'):tr('Classement automatique · ')+printNames[kind];
    return `<small class="autoCategory">${icon('Folder',16)} ${esc(label)}</small>`;
  }
  const choices=Object.fromEntries(Object.entries(printNames).filter(([k])=>permission(state.policy?.rules,k)!=='deny'));
  return select('category',tr('Type de livre'),choices,kind);
}
const approvals = {
  request: tr('Approbation manuelle'),
  auto: tr('Approbation automatique'),
  deny: tr('Demandes bloquées'),
};
export const modeSummary = (rules) =>
  Object.entries({...formatName,manga:tr('Manga'),bd:tr('BD')})
    .map(([k, v]) => v + ' · ' + approvals[permission(rules,k)].toLowerCase())
    .join(' / ');
export const formatIcon = { book: 'BookOpen', audio: 'Headphones', manga:'BookCopy', bd:'LayoutGrid',review:'Folder' };
export const statusLabel = {
  pending: tr('À valider'),
  waiting: tr('Source à choisir'),
  queued: tr('En file'),
  running: tr('En cours'),
  failed: tr('Échec'),
  done: tr('Terminé'),
  cancelled: tr('Annulée'),
  rejected: tr('Refusée'),
};
export const sourceLabel = {
  web: 'Web',
  irc: 'IRC / XDCC',
  torrent: tr('Torrent'),
  usenet: 'Usenet',
  webshare: 'Webshare.cz',
  soulseek: 'Soulseek',
};
export const norm = (s) =>
  String(s ?? '')
    .toLowerCase()
    .normalize('NFD')
    .replace(/\p{M}/gu, '')
    .replaceAll('œ', 'oe')
    .replace(/[^\p{L}\d]+/gu, ' ')
    .trim();
export const key = (b) => norm(b.title) + '|' + norm(b.author).split(' ').sort().join(' ');
// Keep the full edition for display. Only remove an explicit volume suffix
// when the metadata confirms the same number. Never drop years or subtitles.
export function holdingKey(b) {
  const suffix = /[\s,.:–—-]+\(?(?:tome|vol(?:ume)?|t)\.?\s*(\d+(?:[.,]\d+)?)\)?$/i;
  const title = String(b.title || '').trim(), match = title.match(suffix);
  if (!match || !b.seriesNumber || Number(match[1].replace(',','.')) !== Number(b.seriesNumber)) return key(b);
  return key({title: title.slice(0,match.index), author:b.author});
}
const knownShelf=s=>['book','manga','bd'].includes(s);
export const shelfConflict=(a,b)=>a.archiveShelf!==b.archiveShelf && knownShelf(a.archiveShelf) && knownShelf(b.archiveShelf);
export function sameWork(a,b) {
  if (a.id && a.id === b.id) return true;
  if (shelfConflict(a,b)) return false;
  if (a.seriesNumber && b.seriesNumber && Number(a.seriesNumber) !== Number(b.seriesNumber)) return false;
  const [title,writer] = holdingKey(a).split('|'), [other,by] = holdingKey(b).split('|');
  if (!title || title !== other) return false;
  const exact = !!a.isbn && a.isbn === b.isbn;
  if (!writer || !by || writer === 'auteur inconnu' || by === 'auteur inconnu') return exact;
  if (writer !== by) return false;
  if (!exact && key(a) !== key(b) && (!a.seriesNumber || !b.seriesNumber)) return false;
  return true;
}
export const date = (t) => new Date(t).toLocaleString(uiLocale, { dateStyle: 'medium', timeStyle: 'short' });
export function mailSizeWarning(size,maxMB) {
  const max=Number(maxMB);
  if (!(max>0 && Number(size)>max*1048576)) return '';
  const mb=(Math.ceil(Number(size)/1048576*10)/10).toLocaleString(uiLocale);
  return localize`Fichier trop volumineux pour l’envoi par mail (${mb} Mio, limite de ${max} Mio).`;
}
export function bytes(n) {
  if (!n) return '';
  const i = Math.min(3, Math.max(0, Math.floor(Math.log(n) / Math.log(1024))));
  return (
    (n / 1024 ** i).toLocaleString(uiLocale, { maximumFractionDigits: 1 }) + ' ' + ['o', tr('Kio'), tr('Mio'), tr('Gio')][i]
  );
}
export function empty(glyph, title, info, action = '') {
  return `<div class="empty"><span>${icon(glyph, 28)}</span><h2>${esc(title)}</h2><p>${esc(info)}</p>${action}</div>`;
}
export function cover(b, format = b.preferred) {
  const audio = format === 'audio';
  const edition=audio ? b.audioEdition : b.bookEdition;
  const isbn=edition?.isbn || (!audio || b.formats?.length===1 ? b.isbn : '');
  const fallback=/^97[89]\d{10}$/.test(isbn) && b.id?.includes(':') ?
    '/api/books/jacket?'+new URLSearchParams({id:b.id,format:audio?'audio':'book',isbn}) : '';
  const original = edition?.cover || b.cover;
  const shared = /^https:\/\//.test(original) && /^(apple|bnf|gb|hc|hce|hcs|ol|lv|pg|mangadex|anilist|jikan|cv):/.test(b.id);
  const picture = shared ? '/api/books/cover?'+new URLSearchParams({id:b.id,format:audio?'audio':'book'}) :
    original || (!Number.isInteger(b.art) && fallback);
  const color = [...b.title].reduce((n, c) => n + c.charCodeAt(0), 0) % 6;
  const art = Number.isInteger(b.art) && !picture;
  const sleeve = art
    ? `<span class="cover art art${b.art}"></span>`
    : `<span aria-hidden="true" class="cover generated c${color}"><small>${esc(b.author)}</small><b>${esc(b.title)}</b>${icon(audio ? 'Headphones' : 'BookOpen', 26)}${picture ? `<img loading="lazy" src="${esc(picture)}" ${fallback && fallback!==picture?'data-jacket="'+esc(fallback)+'"':''} alt="">` : ''}</span>`;
  if (!audio) return sleeve;
  return `<span class="album" aria-hidden="true"><span class="sleeve">${art ? `<span class="art backdrop art${b.art}"></span>` : ''}${sleeve}</span></span>`;
}
export function audioLength(raw) {
  const text = String(raw ?? '').trim();
  const clock = /^(\d{1,3}):([0-5]\d):[0-5]\d$/.exec(text);
  if (!clock) return text;
  const hours = Number(clock[1]), minutes = Number(clock[2]);
  return [hours && hours + ' h', minutes && minutes + ' min'].filter(Boolean).join(' ');
}
export const titleLine = (name, right = '') => `<div class="sectionHead"><h2>${esc(name)}</h2>${right}</div>`;
export const pageTitle = (name, right = '') => `<div class="pageHead"><h1>${esc(name)}</h1>${right}</div>`;
export function segments(action, options, selected, icons = {}, counts = {}) {
  return `<div class="segments">${Object.entries(options)
    .map(
      ([k, label]) =>
        `<button type="button" aria-pressed="${k === selected}" data-action="${action}" ${dataId(k)}>${icon(icons[k], 16)}${esc(label)}${counts[k] > 0 ? `<span class="tabCount">${esc(counts[k])}</span>` : ''}</button>`
    )
    .join('')}</div>`;
}

const permissionModes = {
  request: [tr('À valider'), 'Clock'],
  auto: [tr('Automatique'), 'CheckCheck'],
  deny: [tr('Bloqué'), 'Lock'],
};
const permissionFormats = { book: tr('Livres numériques'), audio: tr('Livres audio'), manga:tr('Mangas'), bd:tr('Bandes dessinées') };
export function requestOnly(u,community) {
  return !!community?.owner && u.id!==community.owner && !community.resources?.some(r=>r.id===u.id && r.delegated);
}
const effectiveMode=(rules,f,manual)=>manual && permission(rules,f)!=='deny'?'request':permission(rules,f);
export function approvalFields(rules = {}, creating = false, manual=false) {
  return localize`<div class="approvalFields">
    ${Object.entries(permissionFormats).map(([f, label]) => `<fieldset>
      <legend>${icon(formatIcon[f], 17)} ${label}</legend>
      <div>${Object.entries(permissionModes).filter(([mode])=>!manual || mode!=='auto').map(([mode,[name,glyph]]) => `<label class="mode-${mode}">
        <input type="radio" name="${creating ? f+'Rule' : f}" value="${mode}" ${effectiveMode(rules,f,manual) === mode ? 'checked' : ''}>
        <span>${icon(glyph,16)}${name}</span></label>`).join('')}</div>
    </fieldset>`).join('')}
    <small>${manual ? tr('Ce compte peut demander les formats autorisés. Seul le responsable choisit le fichier et lance le téléchargement.') : tr('Chaque type a sa propre autorisation. En mode automatique, seuls les fichiers fiables sont téléchargés. Un type bloqué reste visible dans le catalogue.')}</small>
  </div>`;
}
export function resetByMailForm(u, mail) {
  if (u.libraryProvider || u.oidcManaged) return '';
  const reason = !u.enabled ? tr('Réactivez le compte avant de lui envoyer un mot de passe.')
    : !u.address ? tr('Ajoutez une adresse d’envoi au profil pour utiliser cette option.')
    : !mail?.enabled ? tr('Activez l’envoi par mail dans Connexions pour utiliser cette option.') : '';
  const title = tr('Mot de passe provisoire par mail');
  return reason ? `<section class="resetHelp"><b>${icon('Mail', 17)} ${title}</b><small>${reason}</small></section>`
    : localize`<details class="resetHelp"><summary>${title}</summary>
       <form data-form="resetByMail" ${dataId(u.id)}>
         <input type="hidden" name="mailAddress" value="${esc(u.address)}">
         <small>Valable 20 minutes et utilisable une seule fois. Le mot de passe actuel et les sessions restent valides jusqu’au changement par le lecteur.</small>
         <label class="check"><input type="checkbox" required><span>Je confirme que <strong>${esc(u.address)}</strong> est la boîte personnelle de ${esc(u.name)}.</span></label>
         ${submit(tr('Générer et envoyer par mail'),'Mail')}
       </form></details>`;
}
function accountOrigin(u) {
  return u.libraryProvider || (u.oidcManaged === 1 ? 'oidc' : 'local');
}
function accountName(id) {
  if(id.startsWith('plex-'))return 'Plex';
  return id === 'local' ? 'Lectivane' : id === 'oidc' ? 'OpenID Connect' : targets[id] || id;
}
function originTag(id) {
  const src = serviceLogoPath(id.split('-')[0]);
  return `<span class="accountOrigin"><img src="${esc(src)}" width="16" height="16" alt="">${esc(accountName(id))}</span>`;
}
// Library and managed OIDC accounts keep their external identity. A linked
// local account (oidcManaged === 0) is still eligible for delegation.
export function roleChange(s, u) {
  if (s.user.role !== 'owner' || s.user.id !== s.community?.owner || !u ||
      u.id === s.user.id || u.admin || u.libraryProvider || u.oidcManaged) return '';
  if (s.community.admins.some(a => a.id === u.id)) return 'demote';
  return u.enabled ? 'promote' : '';
}
export function accountRole(s,u) {
  return u.id === s.community?.owner ? tr('Propriétaire')
    : u.admin || s.community?.admins?.some(a => a.id === u.id) ? tr('Administrateur') : tr('Lecteur');
}

export function manageButton(u,section='home') {
  return button('manage-account',tr('Gérer'),'Settings2','',
    dataId(u.id)+' data-section="'+section+'" aria-haspopup="dialog" aria-label="'+esc(tr('Gérer')+' · '+(u.libraryLogin||u.name))+'"');
}
export function usersView(s) {
  const origins = new Set(s.users.flatMap(u=>u.oidcManaged===0?['local','oidc']:[accountOrigin(u)]));
  const filters = [...origins].map(id=>`<option value="${esc(id)}">${esc(accountName(id))}</option>`).join('');
  return pageTitle(tr('Utilisateurs'), `<div class="actions">
    ${button('importReaders', tr('Importer des utilisateurs'), 'ArrowDownToLine')}
    ${button('newUser', tr('Ajouter un compte'), 'UserRoundPlus', 'primary')}</div>`) +
    localize`<div class="directoryTools">
      <input id="directorySearch" type="search" class="directorySearch" aria-label="Rechercher un utilisateur" placeholder="Nom, identifiant ou adresse e-mail…" autocomplete="off">
      <select id="directorySource" aria-label="Filtrer par origine"><option value="all">Toutes les origines</option>${filters}</select>
      <small id="directoryCount" role="status"></small>
    </div><div class="rows readerList">${s.users.map(u => localize`<div class="row" data-user-source="${esc(accountOrigin(u))}${u.oidcManaged===0?' oidc':''}" data-search="${esc([u.name,u.address,u.libraryLogin,accountName(accountOrigin(u))].join(' '))}">${avatar(u)}<div class="grow">
      <h3 class="userHeading">${esc(u.libraryLogin || u.name)}${u.id === s.user.id ? tr(' (vous)') : ''}${originTag(accountOrigin(u))}${u.oidcManaged===0?originTag('oidc'):''}</h3>
      ${u.libraryProvider?`<small class="userHost">${u.libraryLogin && u.libraryLogin!==u.name ? tr('Profil Lectivane · ')+esc(u.name)+' · ' : ''}${esc(u.libraryServer)}</small>`:''}
      <p class="userRole">${accountRole(s,u)} · ${u.enabled?tr("Actif"):tr("Désactivé")}${u.daily?" · "+u.daily+tr(" demandes par jour"):""}</p>
      <div class="readerModes">${Object.entries({...formatName,manga:tr('Manga'),bd:tr('BD')}).map(([f,label]) => {
        const mode = effectiveMode(u.rules,f,requestOnly(u,s.community));
        return `<span class="mode-${esc(mode)}">${icon(formatIcon[f],15)} ${esc(label)} · ${permissionModes[mode][0]}</span>`;
      }).join('')}</div>
      ${u.address ? `<p>${esc(u.address)}${u.automatic ? tr(' · Envoi automatique') : ''}</p>` : ''}
      ${s.deposits?.grants?.[u.id]?.length?`<small class="grantSummary">${tr('Dépôt de livres')} · ${esc(s.deposits.grants[u.id].join(', ').toUpperCase())}</small>`:''}</div>
      <div class="actions">${manageButton(u)}</div></div>`).join('')}</div>
      <p class="notice" id="emptyDirectory" hidden>Aucun utilisateur ne correspond à ces filtres.</p>`;
}
const connectorIcons = {
  "bookorbit": "Library",
  "calibre": "Library",
  "calibreserver": "Library",
  "grimmory": "Library",
  "kavita": "Library",
  "komga": "Library",
  "opds": "Library",
  "audiobookshelf": "Headphones",
  "librivox": "Headphones",
  "oidc": "KeyRound",
  "plex": "KeyRound",
  "anilist": "Search",
  "applebooks": "Search",
  "bnf": "Search",
  "gutenberg": "Search",
  "hardcover": "Search",
  "jikan": "Search",
  "mangadex": "Search",
  "openlibrary": "Search",
  "jackett": "Server",
  "newznab": "Server",
  "prowlarr": "Server",
  "soulseek": "CloudDownload",
  "torrent": "CloudDownload",
  "transmission": "CloudDownload",
  "usenet": "CloudDownload",
  "webshare": "CloudDownload",
  "jellyfin": "jellyfin"
};
export const torrentLogoId = client => client === 'transmission' ? 'transmission' : 'torrent';
export function serviceLogoPath(id) {
  if (id === 'local') return '/assets/mark.svg';
  const glyph = Object.hasOwn(connectorIcons,id) ? connectorIcons[id] : 'Server';
  return '/assets/logos/'+glyph+'.svg';
}
export function serviceLogo(id) {
  id=id.replace(/-[a-f0-9]{12}$/,'');
  const glyph = { comicvine:'LayoutGrid', google:'BookOpen', smtp:'Mail', irc:'Radio', webhook:'Bell' }[id];
  return glyph
    ? `<span class="serviceLogo protocol">${icon(glyph, 23)}</span>`
    : `<span class="serviceLogo"><img src="${esc(serviceLogoPath(id))}" alt="" width="32" height="32"></span>`;
}

export const catalogueOnly = id => ['opds','calibreserver'].includes(id.split('-')[0]);
export const targets = {
  jellyfin:'Jellyfin', opds:'OPDS', calibreserver:'Calibre',
  audiobookshelf:'Audiobookshelf',
  calibre: 'Calibre-Web',
  grimmory: 'Grimmory',
  bookorbit: 'BookOrbit',
  kavita: 'Kavita',
  komga: 'Komga',
  email: 'Mail',
};
export const importInfo = {
  jellyfin:tr('Copier les livres dans un dossier surveillé par Jellyfin.'),
  audiobookshelf:tr('Copier les livres audio dans un dossier surveillé par Audiobookshelf.'),
  calibre: tr('Ajouter les livres dans Calibre-Web ou dans le dossier de Calibre-Web Automated.'),
  grimmory: tr('Envoyer les fichiers à une bibliothèque Grimmory ou dans Bookdrop.'),
  bookorbit: tr('Envoyer des livres avec une clé API BookOrbit ou les déposer dans Library Dock.'),
  kavita: tr('Déposer vos EPUB, PDF et BD dans un sous-dossier de la bibliothèque Kavita.'),
  komga: tr('Déposer vos EPUB, PDF et BD dans un sous-dossier de la bibliothèque Komga.'),
};
export const modes = (id) =>
  ['komga', 'kavita','jellyfin','audiobookshelf'].includes(id)
    ? { folder: tr('Dossier surveillé par ') + targets[id] }
    : id === 'bookorbit'
      ? { upload: tr('API de BookOrbit'), folder: tr('Dossier Library Dock') }
      : id === 'calibre'
        ? { upload: tr('Envoi direct à Calibre-Web'), folder: tr('Dossier de Calibre-Web Automated') }
        : {
            upload: tr('API de la bibliothèque Grimmory'),
            folder: tr('Dossier Bookdrop (validation dans Grimmory)'),
          };
export function deliveryState(item) {
  const name = targets[item.target] || tr('la bibliothèque');
  const mail = item.target === 'email';
  const status = item.status;
  const labels = {
    offered:tr('En attente d’accord · ')+name, declined:tr('Import non retenu · ')+name,
    mailed: tr('Mail envoyé'),
    linked: tr('Lien envoyé par mail'),
    oversize: tr('Pièce jointe trop grande · Mail non envoyé'),
    accepted: tr('Envoyé à ') + name,
    delivered: tr('Déposé pour ') + name,
    present: tr('Déjà présent dans ') + name,
    confirmed: tr('Importé dans ') + name,
    running: mail ? tr('Envoi du mail en cours') : tr('Import en cours · ') + name,
    deferred: tr('Import après synchronisation · ') + name,
    queued: mail ? tr('Mail en attente') : tr('Import en attente · ') + name,
    failed: mail ? tr('Échec de l’envoi du mail') : tr('Échec de l’import · ') + name,
  };
  const hints = {
    mailed: tr('Le serveur de messagerie a accepté le mail et sa pièce jointe.'),
    linked: tr('Le lien est réservé au compte destinataire pendant 48 h.'),
    accepted: name + tr(' a accepté le fichier. La présence au catalogue reste à confirmer.'),
    delivered: tr('Le fichier est dans le dossier surveillé par ') + name + '.',
    confirmed: tr('La synchronisation a confirmé la présence du livre dans le catalogue.'),
  };
  const success = ['mailed', 'linked', 'present', 'confirmed'].includes(status);
  if(['accepted','delivered','deferred'].includes(status))return {label:labels[status], hint:hints[status],tone:'waiting'};
  return { label: labels[status] || name, hint: hints[status], tone: success ? 'done' : status };
}
export const canSend = (c, r) =>
  c.enabled &&
  c.formats.includes(r.category || r.format) &&
  !r.imports.some((i) => i.target === c.id && i.status !== 'failed');
const checkbox = (name, text, checked) =>
  `<label class="check"><input type="checkbox" name="${name}" ${checked ? 'checked' : ''}> ${esc(text)}</label>`;
const directLibraries = (c) => c.mode==='upload' && ['grimmory','bookorbit'].includes(c.id);
const routesFor = (id) => id==='audiobookshelf'?['audio']: ['kavita','komga'].includes(id) ? ['book','manga','bd'] : ['book','manga','bd','audio'];

function routePicker(c, paths, kind) {
  const book=kind==='book', api=directLibraries(c);
  const rule=book?c:c.routes?.[kind]||{};
  const saved=rule.libraryId ? rule.libraryId+'-'+(rule.pathId||'') : '';
  const label=permissionFormats[kind];
  const name=book?'pickPath':kind+'Path';
  if(book && !api) return `<small>${esc(c.mode==='folder' ? c.folder||tr('Volume à configurer') : tr('Bibliothèque de Calibre-Web'))}</small>`;
  const options={};
  if(api) {
    options['']=paths?tr('Choisir une bibliothèque…'):tr('Liste à charger…');
    if(paths) {
      for(const path of paths) options[path.libraryId+'-'+path.pathId]=path.label;
    } else if(saved) options[saved]=rule.pathLabel || tr('Dossier enregistré');
  }
  if(!book) {
    options.same=tr('Même destination que les livres');
    options.folder=tr('Sous-dossier du volume partagé');
  }
  const fallback=kind==='audio'?'same':api?'':'folder';
  const chosen=book||rule.mode==='library' ? saved : rule.mode||fallback;
  const value=Object.hasOwn(options,chosen)?chosen:fallback;
  const missing=api&&paths&&saved&&chosen===saved&&!Object.hasOwn(options,saved);
  return `<div class="routePicker">${select(name,tr('Destination')+' · '+label,options,value)}
    ${missing?localize('<small class="danger">Dossier enregistré introuvable. Choisissez une destination.</small>'):''}
    ${!book?`<div data-subfolder ${value==='folder'?'':'hidden'}>
      ${field(kind+'Folder','Sous-dossier','text',rule.folder||({manga:tr('Manga'),bd:tr('BD'),audio:tr('Audio')})[kind],'maxlength="80"')}
      <small>${esc(c.folder?tr('Dans ')+c.folder:tr('Volume à monter sur le serveur'))}${tr('. Associez ce dossier à la bibliothèque dans ')}${esc(targets[c.id])}.</small>
    </div>`:''}</div>`;
}

export function routeFields(c, paths) {
  const usesDefault=Object.entries(c.routes||{}).some(([k,r])=>c.formats.includes(k)&&r.mode==='same');
  return routesFor(c.id).map(kind=>{
    const checked=c.formats.includes(kind);
    const reference=kind==='book'&&usesDefault;
    return localize`<div class="importRoute" data-kind="${kind}">
      ${checkbox(kind,permissionFormats[kind],checked)}
      <div data-place ${checked||reference?'':'hidden'}>
        ${routePicker(c,paths,kind)}
        ${kind==='book'?localize`<small data-reference ${checked||!reference?'hidden':''}>Dossier de référence pour les autres types. Les livres numériques ne seront pas importés.</small>`:''}
      </div>
      <small data-off ${checked||reference?'hidden':''}>Aucun import</small>
    </div>`;
  }).join('');
}

export function classificationFields(c={}) {
  const fallback={review:tr('Faire vérifier'),manga:tr('Manga'),bd:tr('Bande dessinée'),book:tr('Livre numérique')};
  return localize`<section class="autoRules">
    ${checkbox('autoClassify',tr('Classer automatiquement les nouvelles demandes'),c.enabled)}
    <small>Pour tous les serveurs. Lectivane utilise le genre, le titre et le nom du fichier. En cas de contradiction, un administrateur vérifie le type.</small>
    <details data-fallback ${c.enabled?'':'hidden'}><summary>CBZ et CBR sans genre identifiable</summary>
      <small>Ces formats peuvent contenir une BD ou un manga. « Faire vérifier » met la demande en attente.</small>
      <div class="fieldGrid">${select('cbz',tr('Fichier CBZ'),fallback,c.cbz || 'review')}${select('cbr',tr('Fichier CBR'),fallback,c.cbr || 'review')}</div>
    </details>
  </section>`;
}

export function destinationForm(c, url, rules, inventory='', simulation='') {
  const grim = c.id === 'grimmory';
  const orbit = c.id === 'bookorbit',
    folderOnly = ['kavita', 'komga','jellyfin','audiobookshelf'].includes(c.id);
  return localize`<form data-form="destination" class="routingEditor" ${dataId(c.id)}>
    ${classificationFields(rules)}
    <section class="importChoices">
      ${checkbox('enabled', tr('Importer les téléchargements dans ')+targets[c.id], c.enabled)}
      <details class="importSettings" ${!folderOnly && c.mode==='upload' && !c.password ? 'open':''}>
        <summary>Connexion et mode d’import</summary>
        ${select('mode', tr('Mode d’import'), modes(c.id), c.mode)}
    <div id="folderSettings" ${c.mode === 'folder' ? '' : 'hidden'}><p>${folderOnly ? tr('Partagez ce dossier avec la bibliothèque ') + targets[c.id] + tr(' et activez son analyse périodique. Chaque EPUB, PDF, CBZ ou CBR aura son propre sous-dossier.') : orbit ? tr('Partagez ce dossier avec Library Dock. Activez le classement automatique dans BookOrbit si souhaité.') : grim ? tr('Les fichiers attendront votre validation dans Bookdrop.') : tr('Montez le même dossier dans /cwa-book-ingest sur Calibre-Web Automated.')}</p>
    <strong>${esc(c.folder || tr('Volume à configurer sur le serveur'))}</strong></div>
    ${
      folderOnly
        ? ''
        : `<div id="uploadSettings" class="stack" ${c.mode === 'upload' ? '' : 'hidden'}>
      <small>${orbit ? tr('Créez une clé API BookOrbit avec le droit d’ajout dans la bibliothèque choisie.') : grim ? tr('Utilisez un compte local Grimmory autorisé à ajouter des fichiers. Les identifiants OPDS sont distincts.') : tr('Activez les envois dans Calibre-Web et utilisez un compte local avec le droit d’ajouter des livres.')}</small>
      ${libraryField('url', grim ? tr('Adresse de Grimmory pour les imports') : tr('Adresse du serveur'), c.url || url)}
      ${grim?localize('<small>Pour les gros PDF et BD, indiquez ici l’adresse directe de Grimmory sur votre réseau de confiance, avec son port. Préférez HTTPS. Cette adresse sert aux envois et à leur actualisation. L’adresse des lecteurs et celle de synchronisation restent inchangées.</small><small>Si vous changez d’adresse, saisissez à nouveau le mot de passe puis cliquez sur « Charger les bibliothèques » pour vérifier les destinations.</small>'):''}
      <div class="fieldGrid">${orbit ? '' : field('username', tr('Identifiant'), 'text', c.username, 'autocomplete="off"')}${field('password', orbit ? tr('Clé API BookOrbit') : tr('Mot de passe'), 'password', '', 'autocomplete="new-password" placeholder="' + (c.password ? tr('Vide pour conserver') : orbit ? 'bok_…' : '') + '"')}</div>
    </div>`
    }
        <div data-test-storage ${directLibraries(c)?'hidden':''}>${button('testDestination',tr('Tester la connexion'),'Radio','',dataId(c.id))}</div>
        ${field('template',tr('Modèle de nom du fichier'),'text',c.template,'maxlength="120"')}
        <small>{titre}, {auteur}, {annee}, {format}, {lecteur}. Le numéro de demande et l’extension sont ajoutés automatiquement.</small>
      </details>
      <div class="routeHeading">
        <h3>Destinations par type</h3>
        <div data-load-paths ${directLibraries(c)?'':'hidden'}>${button('testDestination',tr('Charger les bibliothèques'),'RefreshCw','',dataId(c.id))}</div>
      </div>
      <div id="testResult" role="status"></div>
      <div id="importRoutes">${routeFields(c)}</div>
      <small data-inactive ${c.enabled?'hidden':''}>Import désactivé pour ${esc(targets[c.id])}. Vous pouvez préparer les destinations à l’avance.</small>
    </section>
    ${simulation}${inventory}
    ${submit(tr('Enregistrer les réglages'),'Check')}
  </form>`;
}
const sourceHints = {
  web: tr('Liens de téléchargement direct'),
  torrent: tr('Via qBittorrent ou Transmission'),
  usenet: tr('Fichiers NZB via SABnzbd'),
  irc: tr('Fichiers envoyés par un robot IRC'),
  webshare: tr('Fichiers hébergés sur Webshare.cz'),
  soulseek: tr('Partage entre utilisateurs'),
};

function sourceSummary(allowed) {
  const count = Object.keys(sourceLabel).length;
  if (!allowed.length) return tr('Aucune source autorisée');
  const label = allowed.length === count ? tr('Toutes autorisées') : allowed.map(k => sourceLabel[k]).join(', ');
  return allowed.length + '/' + count + ' · ' + label;
}

function uncertainFiles(u) {
  const hidden = u.rules.torrent==='deny' && u.rules.usenet==='deny';
  return `<div class="sourceReview" ${hidden?'hidden':''}>${u.admin
    ? localize('<small>Les administrateurs peuvent examiner les résultats écartés de Prowlarr.</small>')
    : select('distantResults', tr('Si un fichier trouvé par Prowlarr semble différent du livre demandé'), {
      inherit: tr('Règle commune de Lectivane'),
      allow: tr('Validation par un administrateur'),
      confirm: tr('Validation par le lecteur'),
      deny: tr('Masquer ce fichier'),
    }, u.rules.distantResults || 'inherit') +
      localize('<small>Un titre, un auteur ou un tome différent peut signaler une autre édition. La confirmation du lecteur suffit uniquement pour un format en mode automatique.</small>')}
  </div>`;
}

function sourceChoices(u,manual) {
  const allowed = Object.keys(sourceLabel).filter(k => u.rules[k] !== 'deny');
  return `<details class="fileSources" ${!allowed.length || u.rules.distantResults==='confirm' || u.rules.torrent==='deny' ? 'open' : ''}>
    <summary><span><strong>${tr('Sources de téléchargement')}</strong>
      <small data-allowed-sources aria-live="polite">${esc(sourceSummary(allowed))}</small></span>${icon('ChevronDown',17)}</summary>
    <p>${manual ? tr('Ces sources limitent le choix du responsable pour les demandes de ce compte.') : tr('Cochez les sources où ce compte peut chercher et télécharger des fichiers. Les règles par format restent en vigueur.')}</p>
    <div class="sourceTools">${button('source-check',tr('Tout cocher'),'','link','data-check="all"')}
      ${button('source-check',tr('Tout décocher'),'','link','data-check="none"')}</div>
    <div class="sourceChoices">${Object.entries(sourceLabel).map(([k,label]) =>
      `<label><input type="checkbox" name="${k}" value="${u.rules[k]==='direct'?'direct':'request'}" ${allowed.includes(k)?'checked':''}>
        <span>${esc(label)}<small>${esc(sourceHints[k])}</small></span></label>`).join('')}</div>
    <small data-source-effect role="status">${esc(sourceEffect(allowed.length,manual))}</small>
    ${manual?'':uncertainFiles(u)}
  </details>`;
}

function sourceEffect(count,manual) {
  if(manual && count) return tr('Le lecteur ne voit ni les résultats de recherche de fichiers ni les identifiants des services.');
  return count ? tr('Ce compte utilise les services de téléchargement communs à Lectivane. Seules les sources configurées sont disponibles.')
    : tr('Ce compte peut consulter le catalogue. La recherche de fichiers et les téléchargements depuis ces sources sont bloqués.');
}

// Unchecked boxes are absent from FormData. Both endpoints retain omitted rules,
// so send a denial explicitly and preserve legacy permissions on checked sources.
export function policyPayload(data) {
  const policy = {...data, shelf:!!data.shelf};
  for (const k of Object.keys(sourceLabel)) policy[k] = data[k] || 'deny';
  return policy;
}

function deliveryChoices(community, destinations) {
  const primary = ['calibre','grimmory','bookorbit','kavita','komga','jellyfin','audiobookshelf'].map(id => ({
    id, label:targets[id], inactive:destinations && !destinations.find(d => d.id===id)?.enabled,
  }));
  const shared = (community?.servers || []).filter(s => s.approved && s.receive).map(s => {
    const manager = community.admins?.find(m => m.id===s.manager)?.name;
    return {id:s.id, label:[s.label,manager].filter(Boolean).join(' · '), inactive:!s.destination?.enabled};
  });
  return {primary,shared};
}

function deliveryEffect(mode) {
  switch (mode) {
    case 'none': return tr('Aucune copie ne sera proposée ni envoyée automatiquement aux bibliothèques. Le téléchargement et le mail restent indépendants.');
    case 'missing': return tr('Cette bibliothèque est indisponible. Gardez ce choix ou sélectionnez une autre destination.');
    case 'inactive': return tr('Les imports sont désactivés pour cette bibliothèque. Son responsable peut les activer.');
    case 'all': return tr('Chaque bibliothèque qui accepte ce format peut recevoir le livre automatiquement ou demander une validation.');
    default: return tr('Seule cette bibliothèque pourra recevoir le livre, selon les formats et le mode d’import choisis par son responsable.');
  }
}

function deliveryLabel(selected, {primary,shared}) {
  if (selected==='all') return tr('Toutes les bibliothèques actives');
  if (selected==='none') return tr('Aucune bibliothèque');
  return [...primary,...shared].find(d => d.id===selected)?.label || tr('Destination précédente indisponible');
}

function deliveryField(selected, choices) {
  const {primary,shared} = choices;
  const found = [...primary,...shared].find(d => d.id===selected);
  const mode = ['all','none'].includes(selected) ? selected : !found ? 'missing' : found.inactive ? 'inactive' : 'single';
  function option(id,label,state) {
    return `<option value="${esc(id)}" data-mode="${state}" ${selected===id?'selected':''}>${esc(label)}</option>`;
  }
  const group = (title,rows) => rows.length ? `<optgroup label="${esc(title)}">${rows.map(row =>
    option(row.id,row.label,row.inactive?'inactive':'single')).join('')}</optgroup>` : '';
  return `<section class="copyPolicy">
    <label class="field">${tr('Après le téléchargement, qui peut recevoir une copie ?')}
      <select name="delivery" aria-describedby="deliveryEffect">
        ${option('all',deliveryLabel('all',choices),'all')}
        ${option('none',deliveryLabel('none',choices),'none')}
        ${group(tr('Bibliothèques principales'),primary)}
        ${group(tr('Bibliothèques de la communauté'),shared)}
        ${mode==='missing' ? option(selected,deliveryLabel(selected,choices),'missing') : ''}
      </select>
    </label>
    <small id="deliveryEffect" role="status">${esc(deliveryEffect(mode))}</small>
  </section>`;
}

export function updatePolicy(form, check) {
  const allowed = Object.keys(sourceLabel).filter(k => {
    const input = form.elements[k];
    if (check) input.checked = check === 'all';
    return input.checked;
  });
  form.querySelector('[data-allowed-sources]').textContent = sourceSummary(allowed);
  const review=form.querySelector('.sourceReview');
  form.querySelector('[data-source-effect]').textContent = sourceEffect(allowed.length,!review);
  if(review) review.hidden = !allowed.includes('torrent') && !allowed.includes('usenet');
  form.querySelector('#deliveryEffect').textContent = deliveryEffect(form.elements.delivery.selectedOptions[0].dataset.mode);
}

export function policyForm(u,community,destinations,embedded=false) {
  const manual=requestOnly(u,community);
  return localize`<form data-form="policy" ${dataId(u.id)}>
    ${approvalFields(u.rules,false,manual)}
    <label class="check"><input type="checkbox" name="shelf" ${u.rules.shelf!==false?'checked':''}> Autoriser l’étagère personnelle</label>
    <small>Le lecteur retrouve ses favoris et peut marquer ses livres « À lire » ou « Lus ». Lui seul voit ces listes. La désactivation conserve ses choix.</small>
    <div class="fieldGrid">${select('language', tr('Langue à privilégier'), { fr: tr('Français'), en: tr('Anglais'), de: tr('Allemand'), es: tr('Espagnol'), it: tr('Italien'), pt: tr('Portugais'), nl: tr('Néerlandais'), any: tr('Sans préférence') }, u.rules.language || 'fr')}
    ${field('daily', tr('Demandes sur 24 h, 0 pour illimité'), 'number', u.daily, 'min="0" max="500"')}</div>
    ${sourceChoices(u,manual)}
    ${deliveryField(u.rules.delivery || 'all',deliveryChoices(community,destinations))}
    ${embedded?'':submit(tr('Enregistrer'), 'Check')}</form>`;
}
export function classificationForm(c={}) {
  return `<form data-form="classification">${classificationFields(c)}${submit(tr('Enregistrer le classement'),'Check')}</form>`;
}
export function webhookForm(c) {
  const events = {
    pending: tr('Demande reçue'),
    rejected: tr('Refus'),
    waiting: tr('Approbation'),
    queued: tr('Mise en file'),
    cancelled: tr('Annulation'),
    done: tr('Téléchargement terminé'),
    failed: tr('Échec du transfert'),
    imported: tr('Import traité'),
    import_failed: tr('Échec de l’import'),
    mailed: tr('Mail envoyé'),
    mail_failed: tr('Échec du mail'),
  };
  return localize`<p>Le webhook reçoit un message JSON avec le titre, l’auteur, le nom du lecteur et le statut choisi.</p>
    ${c.problem ? `<p class="danger">${esc(c.problem)}</p>` : c.synced ? localize`<p>Dernier envoi le ${date(c.synced)}</p>` : ''}
    <form data-form="webhook">${checkbox('enabled', tr('Activer les notifications'), c.enabled)}
    ${field('url', tr('URL du webhook'), 'url', '', 'placeholder="' + (c.configured ? tr('Vide pour conserver') : 'https://…') + '"')}
    ${field('token', tr('Jeton Bearer (facultatif)'), 'password', '', 'autocomplete="new-password" placeholder="' + (c.token ? tr('Vide pour conserver') : '') + '"')}
    ${c.token ? checkbox('clearToken', tr('Retirer le jeton'), false) : ''}
    <div class="fieldGrid">${Object.entries(events)
      .map(([k, v]) => checkbox(k, v, c.events.includes(k)))
      .join('')}</div>
    ${submit(tr('Enregistrer'), 'Check')}</form>`;
}
