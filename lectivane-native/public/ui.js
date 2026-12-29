import { localize, tr, uiLocale } from './locale.js';
export const $ = (s) => document.querySelector(s);
export const esc = (s) =>
  String(s ?? '').replace(
    /[&<>"']/g,
    (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c]
  );
export const icon = (name, size = 20) =>
  name
    ? `<svg class="icon" width="${size}" height="${size}" aria-hidden="true"><use href="/assets/icons.svg${name==='Passkey'?'?v=2':''}#${name}"/></svg>`
    : '';
export const button = (action, label, glyph = '', extra = '', data = '') =>
  `<button type="button" class="btn ${extra}" data-action="${action}" ${data}>${icon(glyph, 18)}${esc(label)}</button>`;
export const ib = (action, label, glyph, extra = '', data = '') =>
  `<button type="button" title="${esc(label)}" aria-label="${esc(label)}" class="iconBtn ${extra}" data-action="${action}" ${data}>${icon(glyph)}</button>`;
export const dataId = (id) => `data-id="${esc(id)}"`;
export const loginAccessLabel = invited => invited ? tr('Lecteurs déjà ajoutés uniquement') : tr('Tous les comptes du serveur');
// Each block follows its 3×3 sheet, left to right. Profiles store stable keys.
const portraitKeys=["alice","rabbit","monte","nemo","elizabeth","holmes","ahab","esmeralda","dracula"];
export const hasPhoto = key => /^photo-[a-f0-9]{64}$/.test(key);
export function avatar(u) {
  if (hasPhoto(u.avatar)) return `<span class="avatar avatarImage" aria-hidden="true"><img src="/api/avatars/${u.avatar}" alt="" loading="lazy"></span>`;
  const index=portraitKeys.indexOf(u.avatar);
  if (index>=0) {
    const sheet=Math.floor(index/9)+1, tile=index%9;
    return `<span class="avatar avatarPortrait" data-sheet="${sheet}" aria-hidden="true" style="background-position:${tile%3*50}% ${Math.floor(tile/3)*50}%"></span>`;
  }
  return `<span class="avatar tone-${esc(u.color || 'sunset')}">${esc(
    (u.displayName || u.libraryLogin || u.name)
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
const effectiveMode=(rules,f,manual)=>manual && permission(rules,f)!=='deny'?'request':permission(rules,f);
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
function directoryBadge(source) {
  if (!source) return '';
  const logo = source.logo ? serviceLogo(source.logo) : icon('Users');
  return `<span class="accountSource">${logo}<span><strong>${esc(source.name)}</strong><small>${esc(source.detail)}</small></span></span>`;
}
export function accountRole(u) {
  return u.directoryRole==='owner' ? tr('Propriétaire')
    : u.directoryRole==='manager' ? tr('Administrateur') : tr('Lecteur');
}

export function manageButton(u,section='home') {
  return button('manage-account',tr('Gérer'),'Settings2','',
    dataId(u.id)+' data-section="'+section+'" aria-haspopup="dialog" aria-label="'+esc(tr('Gérer')+' · '+(u.libraryLogin||u.name))+'"');
}
export function usersView(s) {
  const sources = new Map((s.directoryOrigins || []).map(source=>[source.key,source]));
  const filters = [...sources.values()].map(({key,name,count})=>
    `<option value="${esc(key)}">${esc(name)} · ${esc(count)}</option>`).join('');
  return pageTitle(tr('Utilisateurs'), `<div class="actions directoryActions">
    ${button('importReaders', tr('Importer des utilisateurs'), 'ArrowDownToLine')}
    ${button('newUser', tr('Ajouter un compte'), 'UserRoundPlus', 'primary')}</div>`) +
    localize`<div class="directoryTools">
      <label class="directoryQuery">${icon('Search',18)}
        <input id="directorySearch" type="search" class="directorySearch" aria-label="Rechercher un utilisateur" placeholder="Nom, e-mail ou bibliothèque…" autocomplete="off">
      </label>
      <label class="directoryFilter"><span aria-hidden="true">${icon('Library',18)}</span>
        <select id="directorySource" aria-label="Filtrer par origine"><option value="all">Toutes les origines</option>${filters}</select>
      </label>
      <small id="directoryCount" role="status"></small>
    </div><div class="rows readerList">${s.users.map(u => {
      const key=accountOrigin(u);
      const origins=u.oidcManaged===0 ? [key,'oidc'] : [key];
      const badges=origins.map(id=>directoryBadge(sources.get(id))).join('');
      const search=[u.name,u.address,u.libraryLogin,...origins.flatMap(id=>[sources.get(id)?.name,sources.get(id)?.detail])];
      return `<article class="row cmEntry cmReader" data-user-source="${esc(origins.join(' '))}" data-search="${esc(search.join(' '))}">
        ${avatar(u)}
        <div class="userIdentity">
          <div class="cmReaderName">
            <h3 class="userHeading">${esc(u.libraryLogin || u.name)}${u.id === s.user.id ? tr(' (vous)') : ''}</h3>
            <span class="cmTag${u.enabled?' ok':''}">${u.enabled?tr('Actif'):tr('Désactivé')}</span>
          </div>
          <small>${accountRole(u)}${u.daily?' · '+esc(u.daily)+tr(' demandes par jour'):''}</small>
          ${u.libraryLogin && u.libraryLogin!==u.name ? '<small>'+tr('Profil Lectivane · ')+esc(u.name)+'</small>' : ''}
          ${u.address ? `<small>${esc(u.address)}${u.automatic ? tr(' · Envoi automatique') : ''}</small>` : ''}
        </div>
        <div class="userOrigins">${badges}</div>
        <div class="cmActions">${manageButton(u)}</div>
        <div class="readerModes">${Object.entries({...formatName,manga:tr('Manga'),bd:tr('BD')}).map(([f,label]) => {
          const mode = effectiveMode(u.rules,f,u.requestOnly);
          return `<span class="mode-${esc(mode)}">${icon(formatIcon[f],15)} ${esc(label)} · ${permissionModes[mode][0]}</span>`;
        }).join('')}
        ${s.deposits?.grants?.[u.id]?.length?`<small class="grantSummary">${tr('Dépôt de livres')} · ${esc(s.deposits.grants[u.id].join(', ').toUpperCase())}</small>`:''}</div>
      </article>`;
    }).join('')}</div>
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
  "comicvine": "LayoutGrid",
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
  if (id === 'local' || id === 'lectivane') return '/assets/mark.svg';
  const glyph = Object.hasOwn(connectorIcons,id) ? connectorIcons[id] : 'Server';
  return '/assets/logos/'+glyph+'.svg';
}
export function serviceLogo(id) {
  id=id.replace(/-[a-f0-9]{12}$/,'');
  const glyph = { google:'BookOpen', smtp:'Mail', irc:'Radio', webhook:'Bell' }[id];
  return glyph
    ? `<span class="serviceLogo protocol">${icon(glyph, 23)}</span>`
    : `<span class="serviceLogo"><img src="${esc(serviceLogoPath(id))}" alt="" width="32" height="32"></span>`;
}

export const catalogueOnly = id => ['opds','calibreserver','lectivane'].includes(id.split('-')[0]);
export const targets = {
  lectivane: 'Lectivane',
  jellyfin:'Jellyfin', opds:'OPDS', calibreserver:'Calibre',
  audiobookshelf:'Audiobookshelf',
  calibre: 'Calibre-Web',
  grimmory: 'Grimmory',
  bookorbit: 'BookOrbit',
  kavita: 'Kavita',
  komga: 'Komga',
  email: 'Mail',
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

function sourceSummary(allowed) {
  const count = Object.keys(sourceLabel).length;
  if (!allowed.length) return tr('Aucune source autorisée');
  const label = allowed.length === count ? tr('Toutes autorisées') : allowed.map(k => sourceLabel[k]).join(', ');
  return allowed.length + '/' + count + ' · ' + label;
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

function deliveryEffect(mode) {
  switch (mode) {
    case 'none': return tr('Aucune copie ne sera proposée ni envoyée automatiquement aux bibliothèques. Le téléchargement et le mail restent indépendants.');
    case 'missing': return tr('Cette bibliothèque est indisponible. Gardez ce choix ou sélectionnez une autre destination.');
    case 'inactive': return tr('Les imports sont désactivés pour cette bibliothèque. Son responsable peut les activer.');
    case 'all': return tr('Chaque bibliothèque qui accepte ce format peut recevoir le livre automatiquement ou demander une validation.');
    default: return tr('Seule cette bibliothèque pourra recevoir le livre, selon les formats et le mode d’import choisis par son responsable.');
  }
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
