import { cachePanel, cachePreview, cacheResult } from './cover-cache.js';
import {openAccountCenter} from './account-center.js';
import { localeNames, localizeServices, interfaceLanguage, localize, tr, uiLocale } from './locale.js';
import { referenceForm, referenceResults, editableCopies, editionActions, editionEditor, editionConfirm } from './collections.js';
import {
  $,
  esc,
  icon,
  button,
  ib,
  dataId,
  avatar,
  field,
  libraryField,
  select,
  submit,
  formatName,
  printNames, permission, bookKind, formatEdition, detailHeading, resetByMailForm, classificationForm, categoryField,
  modeSummary,
  formatIcon,
  statusLabel,
  sourceLabel,
  norm,
  sameWork,
  date,
  empty,
  cover,
  audioLength,
  titleLine,
  pageTitle,
  segments,
  approvalFields,
  serviceLogo,
  serviceLogoPath,
  torrentLogoId,
  targets,
  canSend,
  destinationForm,
  updatePolicy,
  webhookForm,
} from './ui.js';
import { seriesForm, seriesResults, seriesView, seriesRequestForm, checkVolumes, batchInfo, mergeSeriesForm, previewMerge } from './collections.js';
import { requestCounts, requestsView, canKeepTorrentFile, torrentChoiceForm, filterTorrentChoices } from './requests.js';
import { issueLink, issueOptions, reportForm, issuesView, threadForm, threadHistory, threadCommands, issueArchiveForm } from './issues.js';
import { connectionGuide } from './guides.js';
import { connectionsView } from './connections.js';
import { displayRecord, collections, collectionSelect, showMCP, reviewAction } from './mcp.js';
import { showConnector } from './mcp-setup.js';
import { spacePreview, spaceTotal, removeCopies } from './storage.js';
import {catalogueRank,localSearch,catalogueSelection,searchResults} from './catalogue-search.js';
import {openRequestSearch,editionSummary} from './request-search.js';
import {pageLink,readPage} from './navigation.js';
import {overview,simulationForm,simulationExample,previewResult,draftSimulation} from './admin.js';
import {classificationData,destinationData,initializeRouting,inventoryOptions,invalidateSimulation,redrawRoutes,routingPayload,simulationData,updateRouting} from './routing.js';
import { syncFields, changeSyncInterval } from './sync.js';
import { mailEditor, previewEditor } from './mail-editor.js';
import { showSuggestions } from './suggestions.js';
import { highlights, slideBackground, framing, artworkForm, previewArtwork, updateArtwork, artworkPayload, slideIndicators, highlightHelp, renderSelection, chartFields, highlightPreferences, searchArtwork, selectArtwork, stepArtwork, clearArtwork } from './highlights.js';
import { buildHoldings, availabilityBadge, libraryOrigins, libraryLogo, originLabel } from './holdings.js';
import { closeReading, renderReadings } from './reading.js';
import { koboClick, renderKobo } from './kobo.js';
import { readerActions, shelfBooks, shelfFilters } from './shelf.js';
import { userDirectory, importSources, credentialsForm, selectionForm, bindSelection } from './account-import.js';
import { importInbox } from './imports.js';
import {showDeposits} from './deposits.js';
import { updateServicesForm } from './spaces.js';
import { communityView, followingView, communityClick, communitySubmit, changeServerProvider, accountRoleFields, accountPayload, directoryServer, roleName, setServerLabels } from './community.js';
import { detailByline, localSummary, showSummary } from './summary.js';
import { displayKind, transportFormat, matchesFormat, archiveForm, applyArchiveLabels, archiveEvidence } from './media.js';
import { followChanges } from './live.js';
import { libraryActions, mailPreference } from './book-delivery.js';
import { sourceLayout, reviewFile, distantCheck } from './selection.js';
import {fileScopes, initialScope, searchTabs, prepareOffers, offersHTML, offersList, filesPage} from './file-search.js';
import { languageCode, languageNames, inLanguage } from './languages.js';
import { completeLibraryURL } from './library-url.js';
import {
  discoveryView,
  discoveryForm,
  guestLanguage,
  localPreferences,
  moveRow,
  formPreferences,
  sourceStatus,
  languageSelect,
  languageHelp,
} from './discovery.js';
import { torrentForm, changeTorrentClient, mailForm, oidcForm, smtpForm, settingsPayload, externalFileField, readerLogin, updateReaderLogin, libraryPicker, refreshLibraryPicker, shelfFields, shelfValues } from './settings.js';
import { smtpHostError, updateSender } from './smtp.js';
import { profileHead, personalForm, preview, preparePhoto, profilePayload, unread, lastUpdate, activityView, accountRemoval, removalForm } from './personal.js';

const modal = $('#modal'),
  box = $('#content'),
  searchInput = $('#searchbar input');
let state = {},
  books = new Map(),
  route = 'home',
  genre = '',
  query = '',
  format = 'all',
  tab = 'all',
  slide = -1,
  sorting = 'default',
  available = false;
let searchId = 0,
  activeSearch,
  remote = [],
  loading = false,
  problems = [],
  updates,
  toastTimer,
  afterLogin,
  dialogVersion = 0,
  latestRefresh,
  refreshNo = 0;
let limit = 48;
let copies=buildHoldings([]);
let fileView;
const expanded = new Set();
let recentLimit=24;
let discoveryTimer;
const readingLanguage = () => state.discovery?.language || 'any';
const languageLabel = (lang) => languageNames[languageCode(lang)] || lang;
let slides = [], slideSignature = '';
let shelfTab='favorites';
const hasShelf=()=>state.shelfEnabled || state.kobo?.linked;
const shelfAccessible=tab=>tab==='kobo' ? state.kobo?.linked : state.shelfEnabled || ['favorites','alerts'].includes(tab);
let virtualCollection='';
// Shuffle once per page load. Refreshes from the queue must leave the current book in place.
const nav = {
  home: [tr('Découvrir'), 'Compass'],
  library: [tr('Bibliothèque'), 'LibraryBig'],
  series: [tr('Séries'), 'BookCopy'],
  favorites: [tr('Mes favoris'), 'Bookmark'],
  requests: [tr('Demandes'), 'ClipboardList'],
  queue: [tr('Téléchargements'), 'Download'],
  issues: [tr('Signalements'), 'CircleAlert'],
};
const inbox=importInbox();
const communityPage=id=>id==='imports'||id==='community';
const manage = { admin: [tr('Vue d’ensemble'), 'LayoutGrid'], community: [tr('Communauté'), 'Users'], imports: [tr('À importer'), 'Inbox'], services: [tr('Connexions'), 'Link2'], users: [tr('Utilisateurs'), 'Users'] };
const colors = {
  'Science-fiction': '#8080cf',
  Roman: '#e7925f',
  Thriller: '#438c91',
  Fantastique: '#d07792',
  Aventure: '#66a27b',
  Jeunesse: '#e7b045',
  Romance: '#cb7278',
};
const theme = () => document.documentElement.dataset.theme;
document.documentElement.dataset.theme = localStorage.getItem('theme') || 'light';

async function api(url, data, signal, keepalive = false) {
  const res = await fetch(
    '/api/' + url,
    data === undefined
      ? { signal }
      : {
          method: 'POST',
          signal,
          keepalive,
          headers: { 'Content-Type': 'application/json', 'X-Lectivane': '1' },
          body: JSON.stringify(data),
        }
  );
  const result = await res.json();
  if (!res.ok) {
    if (res.status === 401 && /^(state|search)(\?|$)/.test(url)) {
      document.body.hidden = true;
      location.replace('/connexion');
    } else if (res.status === 401 && state.user && url !== 'login') await refresh();
    const error=new Error(tr(result.error) || tr('Connexion impossible.'));
    error.status=res.status;
    throw error;
  }
  return result;
}
function toast(message) {
  $('#toast').textContent = message;
  $('#toast').classList.add('visible');
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => $('#toast').classList.remove('visible'), 3500);
}
function report(e) {
  const msg = e.message === 'Failed to fetch' ? tr('Serveur inaccessible. Vérifiez votre connexion.') : e.message;
  if (modal.open) {
    $('#formError').textContent = msg;
    $('#formError').scrollIntoView({ block: 'nearest' });
  } else toast(msg);
}
function live(ok) {
  document.body.classList.toggle('offline', !ok);
  if ($('#serverText')) $('#serverText').textContent = ok ? tr('Serveur en ligne') : tr('Reconnexion…');
}
function connect() {
  updates?.close();
  updates = null;
  if (!state.user) return;
  updates = followChanges(new EventSource('/api/events'), {
    online: live, refresh, report,
    sync: () => communityPage(route) || (route === 'services' || route === 'admin') && state.user?.admin,
    fullActivity: () => communityPage(route) || (route === 'requests' && state.following?.length) || state.community?.reception?.length,
    activity: () => api('activity'),
    onActivity({requests}) {
      state.requests = requests;
      for (const [section, count] of Object.entries(requestCounts(requests))) {
        const badge = $(`#side .navItem[data-id="${section}"] .count`);
        if (badge) badge.textContent = count || '';
      }
      updateActivity();
      if (route === 'queue' || route === 'requests') render();
    },
  });
}
function refresh() {
  latestRefresh = refreshState(++refreshNo);
  return latestRefresh;
}
async function refreshState(no) {
  const previous = state.libraryVersion;
  const data = await api(
    'state?lang=' + guestLanguage() + (previous ? '&libraryVersion=' + encodeURIComponent(previous) : '') +
      (state.volumeVersion ? '&volumeVersion='+encodeURIComponent(state.volumeVersion) : '')
  );
  // A live update can supersede the reload after a save. Its caller still
  // needs to wait for the newest state before reopening a settings form.
  if (no !== refreshNo) return latestRefresh;
  if ((data.profile?.interfaceLanguage || data.defaultInterfaceLanguage || 'fr') !== interfaceLanguage && !modal.open) {
    location.reload();
    return;
  }
  localizeServices(data.services);
  updates?.invalidate();
  const changed = state.user?.id !== data.user?.id;
  if (changed) closeReading();
  const permissionsChanged = JSON.stringify(state.policy?.rules) !== JSON.stringify(data.policy?.rules) || state.user?.admin !== data.user?.admin;
  if (changed) {
    seriesList = [];
    seriesOptions = seriesDefaults();
  }
  seriesLoad++;
  const reuseLibrary = !changed && !!previous && data.libraryVersion === previous && !data.library;
  if (reuseLibrary) data.library = state.library;
  const reuseVolumes=reuseLibrary && data.volumeVersion===state.volumeVersion && !data.libraryVolumes;
  if (reuseVolumes) data.libraryVolumes=state.libraryVolumes;
  const languageChanged = state.discovery && readingLanguage() !== data.discovery?.language;
  if (changed || languageChanged || permissionsChanged) stopFileSearch();
  if (!reuseVolumes || languageChanged) seriesList=[];
  if (changed || languageChanged) expanded.clear();
  if (changed && state.user) {
    modal.close();
    route = 'home';
    genre = '';
    query = '';
    searchInput.value = '';
    remote = [];
    activeSearch?.abort();
    searchId++;
    books.clear();
  }
  if (changed || data.profile?.format !== state.profile?.format) format = data.profile?.format || 'all';
  state = { requests: [], issues: [], pending: [], favorites: [], library: [], links: [], ...data };
  modal.account?.checkAccess(state);
  if (state.requestOnly && fileView) stopFileSearch();
  setServerLabels(state.serverLabels);
  if(changed || !state.community)inbox.reset();
  if(communityPage(route)&&!state.community)route='home';
  if (changed || !shelfAccessible(shelfTab)) shelfTab='favorites';
  if (state.user && modal.open) updateThread().catch(report);
  if (state.profile) {
    const preferred = state.profile.theme;
    document.documentElement.dataset.theme =
      preferred === 'device'
        ? matchMedia('(prefers-color-scheme: dark)').matches
          ? 'dark'
          : 'light'
        : preferred;
  } else if (changed) document.documentElement.dataset.theme = localStorage.getItem('theme') || 'light';
  updateActivity();
  clearTimeout(discoveryTimer);
  if (state.discovery) {
    discoveryTimer = setTimeout(
      () => refresh().catch(report),
      state.user ? 3600000 : state.discovery.loading ? 5000 : 900000
    );
  }
  if ($('#feedStatus') && state.discovery) $('#feedStatus').innerHTML = sourceStatus(state);
  applyArchiveLabels(state);
  if (!reuseVolumes) copies=buildHoldings(state.library,state.libraryVolumes,state.seriesLinks);
  for (const b of [
    ...(state.highlights?.items || []),
    ...(state.highlights?.ranked || []),
    ...(state.discovery?.books || []),
    ...state.catalogue,
    ...state.favorites,
    ...[...(state.following||[]),...(state.shelf||[]),...(state.watches||[])].map(item=>item.book),
    ...(reuseLibrary ? [] : state.library.map((x) => x.book)),
    ...state.requests.map((x) => x.book),
  ])
    books.set(b.id, b);
  if (changed) connect();
  if ((changed || languageChanged) && route === 'browse' && query) return runSearch();
  shell();
  render();
}
const unique = (list,rank) => catalogueSelection(list,state.classification,rank);
const favorite = (b) => state.favorites.some((f) => f.id === b.id);
const related = sameWork;
const owned = (b, f) => copies(b, f)[0];
const originName = id => originLabel(id,state.serverManagers);
function originLink(b, f, origin) {
  const link = state.links.find((l) => l.id === origin);
  const logo = libraryLogo(origin);
  if (!link) return `<span class="readerOrigin">${logo}${esc(originName(origin))}${origin==='local'?tr(' · copie locale'):''}</span>`;
  const matches = copies(b, f).filter((c) => c.origin === origin);
  const exact =
    matches.find((c) => c.book.id === b.id) ||
    matches.find((c) => b.isbn && c.book.isbn === b.isbn) ||
    matches[0];
  const path = exact?.readerPath;
  const href = path ? link.url.replace(/\/+$/, '') + '/' + path : link.url;
  const text = path ? tr('Ouvrir dans ') + originName(origin) : tr('Accueil ') + originName(origin);
  return `<a class="openLibrary" href="${esc(href)}" target="_blank" rel="noopener noreferrer">${logo}${esc(text)} ${icon('ExternalLink', 14)}</a>`;
}
function presence(b, chosen, detail=false) {
  const formats = format === 'all' && !detail ? b.formats : [chosen];
  const entries = formats.map(f=>[f,copies(b,f),printNames[displayKind(b,f,state.classification)] || formatName[f]]);
  return availabilityBadge(entries,state.localCopies,!entries.some(([,rows])=>rows.length) && pending(b,chosen),state.serverManagers);
}
const ownCopy = (b, f) =>
  copies(b, f).find(
    (c) => c.origin === 'personal:' + state.user?.id || (state.user?.admin && c.origin === 'local' && !state.localCopies?.[f+':'+c.book.id])
  );
const pending = (b, f) =>
  state.pending.find((r) => r.format === f && sameWork(b,r));
const fmt = (b) =>
  format !== 'all' && b.formats.includes(transportFormat(format))
    ? transportFormat(format)
    : owned(b, b.preferred)
      ? b.preferred
      : b.formats.find((f) => owned(b, f)) || b.preferred;
const favButton = (b, classes = '') =>
  ib(
    'favorite',
    favorite(b) ? tr('Retirer des favoris') : tr('Ajouter aux favoris'),
    'Bookmark',
    classes + (favorite(b) ? ' saved' : ''),
    dataId(b.id)
  );
const unclassified = () => format==='review' || (route==='library' && state.library.some(({book})=>
  book.archiveGroup && displayKind(book,'book',state.classification)==='review'));
const formatSwitch = () => segments('format', { all: tr('Tous'), book: tr('Livres'), audio: tr('Livres audio'),
  manga:tr('Mangas'), bd:tr('BD'), ...(unclassified()?{review:tr('À classer')}:{}) }, format, formatIcon);
function shell() {
  const user = state.user;
  $('#vineCredit').hidden = !state.providers?.includes('comicvine') && ![...books.keys()].some(id=>String(id).startsWith('cv:'));
  document.body.classList.toggle('adminView', !!manage[route] && (!!user?.admin || !!state.community));
  const counts = requestCounts(state.requests);
  if (state.community) counts.imports=state.community.deliveries.filter(x=>x.status==='offered').length;
  if (state.community) counts.community=[...state.community.servers,...(state.community.identities||[])].filter(x=>!x.approved && user.role==='owner').length+(state.community.plexRequests?.length||0)+(state.community.reviews?.length||0)+(state.community.fileReviews?.filter(x=>x.state==='pending').length||0);
  if(user && !user.admin) counts.requests+=counts.queue;
  counts.issues = state.issues.filter(i => i.status !== 'resolved').length;
  const item = ([k, [name, glyph]]) =>
    `<button data-action="nav" data-id="${k}" class="navItem ${k === route ? 'active' : ''}">${icon(glyph, 21)}${esc(name)}${Object.hasOwn(counts, k) ? `<span class="count">${counts[k] || ''}</span>` : ''}</button>`;
  // Opening the live stream can refresh the sidebar while a reader is tabbing to the source offer.
  const restoreSourceFocus = document.activeElement?.matches('#side .sourceLink');
  $('#side').innerHTML =
    localize`<div class="brandRow"><button class="brand" data-action="nav" data-id="home"><img src="/assets/mark.svg" alt="">Lectivane</button>${ib('menu', tr('Fermer le menu'), 'X', 'hideWide')}</div>
    <div class="sideScroll">
      <nav>${Object.entries(nav).filter(([id]) => (id!=='queue'||user?.admin) && (!['issues', 'series'].includes(id) || user)).map(pair=>item(pair[0]==='favorites' && hasShelf() ? ['favorites',[tr('Mon étagère'),'Bookmark']] : pair[0]==='requests' && !user?.admin?['requests',[tr('Mes demandes'),'ClipboardList']]:pair)).join('')}</nav>
      ${(user?.admin || state.community) ? localize`<div class="genres admin"><h3>Administration</h3>${Object.entries(manage).filter(([k])=>communityPage(k)?!!state.community:!!user?.admin).map(item).join('')}</div>` : ''}
      <div class="genres genreShortcuts"><h3>Genres</h3>${Object.entries(colors)
        .slice(0, 5)
        .map(
          ([g, c]) =>
            `<button class="navItem ${genre === g ? 'chosen' : ''}" data-action="genre" ${dataId(g)}><i style="background:${c}"></i>${esc(tr(g))}</button>`
        )
        .join('')}
        <button class="navItem more" data-action="genres">${icon('LayoutGrid',18)}<span>${genre?esc(tr(genre)):tr('Tous les genres')}</span> ${icon('ChevronRight', 16)}</button>
      </div>
    </div>
    <div class="sideFoot">
      ${button('settings', tr('Paramètres'), 'Settings', 'navItem')}
      <div class="live">
        <i></i><span id="serverText">${document.body.classList.contains('offline') ? tr('Reconnexion…') : tr('Serveur en ligne')}</span>
        ${state.version ? localize`<small class="appVersion" title="Version de Lectivane">v${esc(state.version)}</small>` : ''}
      </div>
      <a class="sourceLink" href="/licence?lang=${interfaceLanguage}" target="_blank" rel="noopener noreferrer">${esc(tr('Licence et code source'))} ${icon('ExternalLink', 13)}</a>
    </div>`;
  if (restoreSourceFocus) $('#side .sourceLink').focus({preventScroll:true});
  $('#account').innerHTML =
    `${ib('theme', theme() === 'dark' ? tr('Mode clair') : tr('Mode sombre'), theme() === 'dark' ? 'Sun' : 'Moon', 'theme')}
    ${user ? ib('notifications', tr('Activité récente'), 'Bell', 'bell' + (unread(state) ? ' dot' : '')) : ''}
    <span class="separator"></span>${
      user
        ? localize`<button class="profile" data-action="profile" aria-label="Mon profil">${avatar({ ...user, ...state.profile })}<span>${esc(state.profile?.displayName || user.name)}<small>${roleName(user)}</small></span>${icon('ChevronDown', 16)}</button>`
        : localize`<a class="btn login" href="/connexion">${icon('UserRound', 18)} Se connecter</a>`
    }`;
  $('#filters').classList.toggle(
    'applied',
    readingLanguage() !== 'any' || (!fileView && (!!genre || sorting !== 'default' || available || format !== 'all'))
  );
}
function card(b, chosen = fmt(b), meta = '') {
  const kind=displayKind(b,chosen,state.classification);
  const view=displayRecord(b);
  const medium=kind==='review'?tr('À classer'):formatName[kind]||printNames[kind];
  const badge = presence(b, chosen);
  const audio = chosen === 'audio';
  const duration = audio && audioLength(b.audioEdition?.duration || b.duration);
  const audioInfo = duration
    ? `<span>${esc(duration)}</span>`
    : '<span aria-hidden="true" class="soundWave"><i></i><i></i><i></i><i></i><i></i><i></i><i></i></span>';
  return `<article class="card${badge ? ' marked' : ''}${audio ? ' audioCard' : ''}">
    <button class="cardFace" data-action="detail" ${dataId(b.id)} data-format="${chosen}" title="${esc(view.title)} · ${medium}">
      <span class="jacket">${cover(view, chosen)}<span class="medium" role="img" aria-label="${esc(duration ? tr('Livre audio · ') + duration : medium)}">${icon(formatIcon[kind], 16)}${audio ? audioInfo : ''}</span>
      ${badge}</span>
      <strong>${esc(view.title)}</strong><small>${esc(view.author)}</small>${meta}
    </button>${favButton(b, 'saveCard')}
  </article>`;
}
const grid = (list) => `<div class="grid">${list.map((b) => card(b)).join('')}</div>`;
function hero() {
  const { slides: current, fallback } = highlights(state, books, readingLanguage(), format);
  const artwork = new Map(current.map(b=>[b.id,b]));
  const signature = JSON.stringify([state.highlights?.source,state.highlights?.provider, ...artwork.keys()]);
  if (signature !== slideSignature) {
    slideSignature = signature;
    slides = current.map(b=>b.id);
    slide = 0;
  }
  const visible = slides.map((_,i)=>i);
  if (!visible.length) return '';
  if (!visible.includes(slide)) slide=0;
  const b = artwork.get(slides[slide]);
  const title=b.caption?.title||b.title, description=b.caption?.description||b.description;
  const background = slideBackground(b);
  const at = visible.indexOf(slide);
  return localize`<section class="hero${title.length > 12 ? ' longTitle' : ''}" data-art="${background?'custom':esc(b.illustration)}" aria-label="À la une" aria-roledescription="carrousel">
    ${background ? `<img class="heroBackground" style="${framing(b)}" alt="" src="${background}" fetchpriority="high">` : ''}
    ${presence(b, fmt(b))}
    <div class="heroText" aria-live="polite">
      <div class="overline">${icon('Sparkles', 17)} À la une${fallback && state.user?.admin ? tr(' · Sélection Lectivane') : ''}</div>
      <h1><button data-action="detail" ${dataId(b.id)}>${esc(title)}</button></h1>
      <div class="byline">${[b.caption?.author||b.author,b.year,b.genre].filter(Boolean).map(t=>`<span>${esc(t)}</span>`).join(' <i></i> ')}</div>
      ${description?`<p>${esc(description)}</p>`:''}
      <div class="line">${button('detail', tr('Voir la fiche'), 'BookOpen', 'heroCta', dataId(b.id))}${favButton(b, 'heroSave')}</div>
    </div>
    ${
      visible.length > 1
        ? `${slideIndicators(slides,artwork,at)}
    <div class="slideBtns">${ib('slide', tr('Précédent'), 'ChevronLeft', '', dataId(visible[(at + visible.length - 1) % visible.length]))}${ib('slide', tr('Suivant'), 'ChevronRight', '', dataId(visible[(at + 1) % visible.length]))}</div>`
        : ''
    }
  </section>`;
}
function filter(list) {
  const search = localSearch(query), fromProvider=new Set(remote);
  return list.filter(
    (b) =>
      (!genre || (b.annotation?.genre || b.genre) === genre) &&
      matchesFormat(b,format,state.classification) &&
      (!available || b.formats.some((f) => (format === 'all' || transportFormat(format) === f) && owned(b, f))) &&
      (!query || fromProvider.has(b) || search(b) || (b.annotation && search(displayRecord(b))))
  );
}
// Append large searches in batches without requesting the providers again.
// The button remains available to keyboard users and older browsers.
let searchObserver;
function continueSearch(list) {
  const more=box.querySelector('.loadMore');
  if (!more || !window.IntersectionObserver) return;
  const observer=new IntersectionObserver(entries=>{
    if (!more.isConnected || observer!==searchObserver || !entries.some(e=>e.isIntersecting)) return;
    observer.disconnect();
    const chunk=list.slice(limit,limit+48);
    more.previousElementSibling.insertAdjacentHTML('beforeend',chunk.map(b=>card(b)).join(''));
    limit+=chunk.length;
    rememberPage();
    if (limit>=list.length) more.remove();
    else observer.observe(more);
  },{rootMargin:'480px'});
  searchObserver=observer;
  observer.observe(more);
}

function renderCollection() {
  const library = route === 'library',
    fav = route === 'favorites';
  const groups=library?collections(state):[];
  if(!groups.includes(virtualCollection)) virtualCollection='';
  const base = library
    ? state.library.filter(({book})=>!virtualCollection || book.annotation?.collection===virtualCollection).map((r) => ({ ...r.book, formats: [r.format], preferred: r.format }))
    : fav
      ? shelfBooks(state, shelfTab)
      : [
          ...state.catalogue,
          ...remote,
          ...(state.discovery?.books || []),
          ...state.library.map((r) => r.book),
        ];
  const matches = filter(base)
    .map((b) => (library || fav ? b : inLanguage(b, readingLanguage())))
    .filter((b) => matchesFormat(b,format,state.classification));
  const list = !library && !fav && query
    ? searchResults(matches,query,state.classification)
    : fav ? matches : unique(matches);
  if ((library || fav) && query && sorting==='default') {
    const scores=new Map(list.map(b=>[b,catalogueRank(b,query)]));
    list.sort((a,b)=>scores.get(a)-scores.get(b));
  }
  if (sorting === 'title') list.sort((a, b) => a.title.localeCompare(b.title, 'fr'));
  if (sorting === 'recent') list.sort((a, b) => (Number(b.year) || 0) - (Number(a.year) || 0));
  const canFindFiles = !state.requestOnly && !library && !fav && !available && state.user && [...query].length >= 2 && Object.keys(fileScopes(state.policy?.rules)).length > 0;
  const title = library
    ? tr('Bibliothèque')
    : fav
      ? hasShelf() ? tr('Mon étagère') : tr('Mes favoris')
      : query ? tr('Résultats de recherche') : genre || tr('Tous les livres');
  box.innerHTML = (
    pageTitle(
      title,
      library && (state.user?.admin || Object.keys(state.deposits?.rights||{}).length) ? `<div class="actions libraryTools">
        ${Object.keys(state.deposits?.rights||{}).length ? button('deposits',tr('Importer dans Lectivane'),'BookPlus','primary'):''}
        ${state.user?.admin?`
        ${state.mcp?button('mcp',tr('Vérification du catalogue')+(state.mcp.pending?' · '+state.mcp.pending:''),'ListChecks'):''}
        ${state.library.some(({book})=>book.archiveGroup) ? button('archiveLabels',tr('Classer les archives'),'Folder') : ''}
        ${state.canSetInterfaceDefault && Object.keys(state.localCopies||{}).length ? button('storage',tr('Faire de la place'),'HardDrive') : ''}
        ${button('connectLibrary',tr('Connecter une bibliothèque'),'Link2',state.deposits?'':'primary')}`:''}</div>` : ''
    ) +
    (fav ? shelfFilters(state, shelfTab) : canFindFiles ? searchTabs() : '') +
    collectionSelect(groups,virtualCollection) +
    (library && state.links.length
      ? `<div class="actions libraryLinks">${state.links.map((l) => `<a class="btn" target="_blank" rel="noopener noreferrer" href="${esc(l.url)}">${serviceLogo(l.id)}${esc(originName(l.id))}${icon('ExternalLink', 15)}</a>`).join('')}</div>`
      : '') +
    `<div class="sectionHead"><span class="muted">${list.length} ${list.length === 1 ? tr('titre') : tr('titres')}${query ? tr(' pour « ') + esc(query) + ' »' : ''}</span>${formatSwitch()}</div>
    ${library?localize`<div id="coverWarning" hidden><div class="notice" role="status">Certaines jaquettes sont indisponibles. Les livres restent référencés. Réessayez dans 30 secondes. ${button('retryCovers',tr('Recharger les jaquettes'),'RefreshCw','link')}</div></div>`:''}
    ${format==='review'?localize`<p class="notice">Les formats CBZ et CBR servent aux mangas comme aux BD. Le titre et le genre de ces fiches ne permettent pas de les distinguer. ${state.user?.admin?tr('Utilisez « Classer les archives » pour choisir la catégorie par série.'):tr('Un administrateur peut préciser la catégorie par série.')}</p>`:''}
    ${!library && !fav && readingLanguage() !== 'any' ? button('filters', languageNames[readingLanguage()] + tr(' uniquement'), 'Languages', 'link searchLang') : ''}
    ${loading ? localize`<div class="loading">${icon('LoaderCircle', 17)} Recherche dans les catalogues…</div>` : ''}
    ${query && format==='manga' && readingLanguage()!=='any' && state.providers?.some(p=>['anilist','jikan'].includes(p))?localize('<p class="notice">Jikan et AniList ne précisent pas la langue des éditions. Pour consulter leurs séries, choisissez « Toutes les langues » dans les filtres.</p>'):''}
    ${query && format==='bd' && readingLanguage()!=='any' && state.providers?.includes('comicvine')?localize('<p class="notice">Comic Vine ne précise pas la langue des albums. Choisissez « Toutes les langues » pour inclure ces résultats.</p>'):''}
    ${problems.length ? localize`<p class="notice">Sources indisponibles · ${esc(problems.join(', '))}</p>` : ''}
    ${
      list.length
        ? grid(list.slice(0, limit)) +
          (list.length > limit ? button('more', tr('Afficher la suite'), 'ChevronDown', 'loadMore') : '')
        : loading
          ? ''
          : empty(
              library ? 'LibraryBig' : fav ? 'Bookmark' : 'SearchX',
              library ? tr('Aucun titre dans cette sélection') : fav ? ({favorites:tr('Aucun favori ici'),alerts:tr('Aucune alerte dans cette sélection'),want:tr('Aucun livre à lire ici'),read:tr('Aucun livre lu ici')})[shelfTab] : tr('Aucun titre trouvé'),
              library
                ? tr('Les titres synchronisés et les téléchargements terminés apparaissent ici.')
                : fav
                  ? shelfTab==='favorites'?tr('Utilisez le marque-page sur une fiche pour retrouver le titre ici.'):shelfTab==='alerts'?tr('Sur la fiche d’un livre indisponible, choisissez « Me prévenir ».'):tr('Choisissez « À lire » ou « Lu » sur une fiche pour retrouver le livre ici.')
                  : canFindFiles ? tr('Vous pouvez aussi rechercher ce titre dans les fichiers des sources connectées.') : tr('Essayez un autre mot-clé.'),
              canFindFiles ? button('searchTab',tr('Chercher parmi les fichiers'),'Download','',dataId('files'))
                : button('nav', tr('Découvrir'), 'Compass', '', dataId('home'))
            )
    }`
  );
  if (!library && !fav && query && list.length>limit) continueSearch(list);
}
let navigationReady=false;
function rememberPage() {
  if(!navigationReady || fileView || document.body.hidden)return;
  const hash=pageLink({route,format,tab,shelfTab,seriesOptions,genre,sorting,available});
  const saved={user:state.user?.id,route,query:route==='browse'?query:'',search:route==='series'?seriesOptions.search:'',limit,
    seriesLimit:seriesOptions.limit,id:route==='series'?seriesOptions.id:''};
  const old=history.state;
  if(location.hash===hash && old && old.query===saved.query && old.search===saved.search && old.limit===limit && old.seriesLimit===saved.seriesLimit && old.user===saved.user)return;
  const push=old && old.user===saved.user && (old.route!==route || old.id!==saved.id || ['services','imports'].includes(route) && hash!==location.hash);
  history[push?'pushState':'replaceState'](saved,'',hash);
}
function restorePage() {
  if(!navigationReady)return;
  if(location.hash.startsWith('#retrait=')) {
    const key=mailLinkKey();
    if(key) {
      modal.close();
      rememberPage();
      showMailLink(key).catch(report);
      return;
    }
  }
  const page=readPage(location.hash,state.user,Object.keys(colors));
  if(!page){navigate('home');return}
  const saved=history.state?.user===state.user?.id && history.state?.route===page.route?history.state:{};
  stopFileSearch();
  clearTimeout(debounce);
  searchId++;
  activeSearch?.abort();
  modal.close();
  document.body.classList.remove('menuOpen');
  if(page.route!==route)inbox.reset();
  ({route,format,genre,available,sorting,shelfTab,tab}=page);
  if(!shelfAccessible(shelfTab))shelfTab='favorites';
  seriesOptions={...seriesDefaults(),...page.series,search:saved.search||'',limit:saved.seriesLimit||36};
  limit=saved.limit||48;
  query=route==='browse'?saved.query||'':'';
  searchInput.value=query;
  remote=[];problems=[];loading=false;
  if(query){runSearch(true).catch(report);return}
  shell();
  render();
}
window.addEventListener('popstate',restorePage);
function render() {
  searchObserver?.disconnect();
  searchObserver=undefined;
  rememberPage();
  document.title = `${nav[route]?.[0] || manage[route]?.[0] || tr('Catalogue')} · Lectivane`;
  if (route === 'favorites' && hasShelf()) document.title = tr('Mon étagère · Lectivane');
  if (route==='favorites' && shelfTab==='reading' && state.shelfEnabled) {
    box.innerHTML=pageTitle(tr('Mon étagère'))+shelfFilters(state,shelfTab)+'<section class="readingShelf" aria-live="polite"></section>';
    renderReadings(box.querySelector('.readingShelf'),{api,getState:()=>state,report}).catch(report);
    return;
  }
  if (route==='favorites' && shelfTab==='kobo' && state.kobo?.linked) {
    box.innerHTML=pageTitle(tr('Mon étagère'))+shelfFilters(state,shelfTab)+'<section class="koboShelf"></section>';
    renderKobo(box.querySelector('.koboShelf'),{api,books,device:state.kobo,owner:state.canSetInterfaceDefault}).catch(report);
    return;
  }
  if (route === 'browse' && fileView) {
    document.title = tr('Fichiers à télécharger · Lectivane');
    box.innerHTML = filesPage(fileView, fileScopes(state.policy?.rules), state.user.admin, readingLanguage());
    return;
  }
  if (route === 'home') {
    box.innerHTML =
      hero() +
      (state.discovery
        ? discoveryView(state, format, formatSwitch(), card, expanded, recentLimit)
        : titleLine(tr('Sélection Lectivane'), formatSwitch()) + grid(state.catalogue));
  } else if (['library', 'favorites', 'browse'].includes(route)) renderCollection();
  else if (['requests', 'queue'].includes(route)) renderRequests();
  else if (route === 'issues') box.innerHTML = issuesView(state, tab);
  else if (route === 'series') loadSeries().catch(report);
  else if (route === 'admin') box.innerHTML=overview(state);
  else if (route === 'imports') inbox.render(box,state,tab);
  else if (route === 'community') box.innerHTML=communityView(state,tab);
  else if (route === 'users') userDirectory(box,state);
  else if (route === 'services') connectionsView(box, state, tab);
}
const seriesDefaults = () => ({ id: '', search: '', filter:'all', f:'all', onlyMissing:false, limit:36 });
let seriesList = [], seriesOptions = seriesDefaults(), seriesLoad = 0;
const seriesById = id => seriesList.find(s => s.id === id) || seriesList.find(s=>s.aliases?.some(a=>a.id===id));
let seriesRead;
async function ensureSeries(){
  if (!state.user || seriesList.length) return;
  const generation=seriesLoad;
  if (!seriesRead || seriesRead.generation!==generation) seriesRead={generation,promise:api('series')};
  try {
    const data=await seriesRead.promise;
    if(generation===seriesLoad) seriesList=data.series;
  } finally { if(seriesRead?.generation===generation) seriesRead=null; }
}
const linkFor = id => state.seriesLinks?.find(v => v.bookId === id);
const seriesUpdates = new Map();
const seriesKey = s => [state.user?.id, s.id, s.language, s.reference].join('|');
let seriesBatchTimer;
async function updateSeries(s, force = false) {
  const key = seriesKey(s);
  if (seriesUpdates.get(key)?.busy) return;
  seriesUpdates.set(key,{busy:true});
  drawSeries();
  try {
    const updated = await api('series/enrich',{id:s.id,force});
    const current = seriesById(s.id);
    if (current && seriesKey(current) === key)
      seriesList = seriesList.map(v => v.id === s.id ? updated : v);
    seriesUpdates.delete(key);
    if (route==='series' && seriesOptions.id===s.id) {await loadSeries();return;}
  } catch (e) {
    seriesUpdates.set(key,{error:e.message, retry:Date.now()+60000});
  }
  if (route === 'series' && state.user && seriesOptions.id === s.id) drawSeries();
}
async function watchSeriesBatch(job) {
  clearTimeout(seriesBatchTimer);
  if (route !== 'series' || !state.user?.admin || !state.seriesProvider) return;
  const options = seriesOptions;
  try {
    job ||= await api('series/batch');
    if (options !== seriesOptions || route !== 'series' || job.total == null) return;
    options.job = job;
    const el = $('#seriesBatch');
    if (el) el.innerHTML = batchInfo(job);
    if (job.active) seriesBatchTimer = setTimeout(() => watchSeriesBatch(),4000);
  } catch (e) { toast(e.message); }
}
function drawSeries() {
  rememberPage();
  const active = document.activeElement?.id === 'seriesSearch' && document.activeElement;
  const s = state.seriesProvider && seriesById(seriesOptions.id);
  const pending = s && seriesUpdates.get(seriesKey(s));
  if (s && !pending?.busy && !(pending?.retry > Date.now()) && !(s.metadata?.retry > Date.now())) {
    void updateSeries(s);
    return;
  }
  box.innerHTML = seriesView(seriesList,{...seriesOptions,...pending},state,books);
  const search = $('#seriesSearch');
  if (active && search) {
    search.focus({preventScroll:true});
    search.setSelectionRange(active.selectionStart,active.selectionEnd);
  }
}
async function loadSeries() {
  const n = ++seriesLoad;
  if (!box.querySelector('.seriesView')) box.innerHTML = pageTitle(tr('Séries'))+localize('<p class="muted" role="status">Lecture des séries…</p>');
  try {
    const data = await api('series');
    if (n !== seriesLoad || route !== 'series') return;
    seriesList = data.series;
    if (seriesOptions.id && seriesById(seriesOptions.id)) seriesOptions.id=seriesById(seriesOptions.id).id;
    if (seriesOptions.id && !seriesById(seriesOptions.id)) {
      seriesOptions.id = '';
      toast(tr('Série absente du catalogue. Ajoutez le titre à vos favoris pour la suivre.'));
    }
    drawSeries();
    void watchSeriesBatch();
  } catch (e) {
    if (n === seriesLoad && route === 'series')
      box.innerHTML = empty('CircleAlert',tr('Séries indisponibles'),e.message,button('nav',tr('Réessayer'),'RefreshCw','',dataId('series')));
  }
}
function bookSeries(b, f) {
  if (!state.user) return '';
  const series=seriesList.find(s=>s.volumes.some(v=>v.copies?.[f]?.id===b.id));
  const link = linkFor(b.id) || (series && {id:series.id,name:series.name,number:series.volumes.find(v=>v.copies?.[f]?.id===b.id).number});
  const name = link?.name || b.seriesName;
  const number = link?.number ?? b.seriesNumber;
  return `<div class="bookSeries">
    ${name ? button('seriesOpen',name+(number ? ' · Tome '+String(number).replace('.', ',') : ''),'BookCopy','link',
      dataId(link?.id || b.seriesId)+` data-format="${f}"`) : ''}
    </div>`;
}
box.addEventListener('input',e => {
  if(e.target.id !== 'seriesSearch') return;
  seriesOptions.search = e.target.value;
  seriesOptions.limit = 36;
  rememberPage();
  $('#seriesResults').innerHTML = seriesResults(seriesList,seriesOptions);
});
function renderRequests() {
  // Live progress updates can replace every card while a reader is choosing an action.
  const open = box.querySelector('.taskMore[open]');
  const taskId = open?.closest('[data-task]').dataset.task;
  const focused = open?.contains(document.activeElement);
  const current = focused && document.activeElement.dataset.action;
  const candidates=state.requests.filter(r=>r.book.seriesId && ['waiting','pending','failed'].includes(r.status));
  if (candidates.length && !seriesList.length && !state.checkedSeries) {
    const currentState=state;
    state.checkedSeries=true;
    void ensureSeries().then(()=>{
      if(state===currentState && ['queue','requests'].includes(route) && seriesList.length) renderRequests();
    }).catch(report);
  }
  for (const r of candidates) {
    const series=seriesById(r.book.seriesId);
    const alias=series?.aliases?.find(a=>a.id===r.book.seriesId);
    const pos=Number(r.book.seriesNumber)+(alias?.shift||0);
    r.existingCopy=(r.book.seriesNumber && !alias?.partial && series?.volumes.find(v=>Number(v.number)===pos)?.copies?.[r.format])||null;
  }
  box.innerHTML = requestsView(state, route === 'queue', tab) + (route==='requests'&&tab==='all'?followingView(state):'');
  if (!taskId) return;
  const menu = box.querySelector(`[data-task="${taskId}"] .taskMore`);
  if (!menu) return;
  menu.open = true;
  if (focused) {
    const option = current && menu.querySelector(`[data-action="${current}"]`);
    (option || menu.querySelector('summary')).focus({ preventScroll: true });
  }
}
function navigate(id, initialTab = 'all') {
  if(id==='queue'&&!state.user?.admin) id='requests';
  stopFileSearch();
  limit = 48;
  document.body.classList.remove('menuOpen');
  if (!['home', 'browse'].includes(id) && !state.user) return login(() => navigate(id));
  if (communityPage(id) ? !state.community : manage[id] && !state.user.admin) return;
  modal.close();
  if(route!==id) inbox.reset();
  route = id;
  genre = '';
  query = '';
  remote = [];
  searchInput.value = '';
  tab = initialTab;
  format = ['home', 'browse'].includes(id) ? state.profile?.format || 'all' : 'all';
  sorting = 'default';
  available = false;
  loading = false;
  problems = [];
  clearTimeout(debounce);
  activeSearch?.abort();
  searchId++;
  shell();
  render();
  window.scrollTo(0, 0);
}
let debounce;
function stopFileSearch() {
  fileView?.controller?.abort();
  fileView = null;
}
// Catalogue requests can finish in the background. Keep their results for
// the return trip, without replacing the file list or interrupting a review.
async function findFiles(scope) {
  if (!state.user || state.requestOnly || route !== 'browse' || available) return;
  clearTimeout(debounce);
  const scopes = fileScopes(state.policy?.rules);
  if (!scope) scope = initialScope(scopes, format);
  if (!Object.hasOwn(scopes, scope)) return blocked();
  stopFileSearch();
  const q = searchInput.value.trim();
  const view = fileView = {q, scope, pending:[...q].length >= 2, controller:new AbortController()};
  shell();
  render();
  if (!view.pending) return;
  const params = scope === 'audio' ? {format:'audio'} : {format:'book',scope};
  try {
    const data = await api('offers', {q, ...params}, view.controller.signal);
    if (fileView !== view) return;
    view.result = prepareOffers({...data, q, format:params.format});
  } catch (e) {
    if (fileView !== view) return;
    view.error = e.message === 'Failed to fetch' ? tr('Connexion au serveur interrompue.') : e.message;
  }
  view.pending = false;
  render();
}
async function runSearch(restore=false) {
  stopFileSearch();
  if(restore!==true)limit = 48;
  clearTimeout(debounce);
  const no = ++searchId;
  activeSearch?.abort();
  query = searchInput.value.trim();
  remote = [];
  problems = [];
  loading = false;
  if (!query && !genre && !available && sorting === 'default') route = 'home';
  else route = 'browse';
  loading = query.length >= 2;
  shell();
  render();
  if(restore!==true)window.scrollTo(0, 0);
  if (!loading) return;
  const { signal } = (activeSearch = new AbortController());
  const providers = (state.providers || []).filter(
    (p) => !((transportFormat(format) === 'book' && p === 'librivox') || (format === 'audio' && ['gutenberg', 'bnf'].includes(p)) ||
      (p==='comicvine' && (!['all','bd'].includes(format) || readingLanguage()!=='any')) ||
      (['mangadex','anilist','jikan'].includes(p) && (!['all','manga'].includes(format)|| p!=='mangadex' && readingLanguage()!=='any')))
  );
  const results = new Map();
  await Promise.all(
    providers.map(async (provider) => {
      try {
        const result = await api(
          'search?' + new URLSearchParams({ q: query, format:transportFormat(format), category:format, provider, lang: readingLanguage() }),
          undefined, signal
        );
        if (no !== searchId) return;
        results.set(provider, result.books);
        remote = providers.flatMap((p) => results.get(p) || []);
        problems.push(...result.errors);
        for (const b of result.books) books.set(b.id, b);
        if (!fileView) render();
      } catch (e) {
        if (no === searchId) report(e);
      }
    })
  );
  if (no === searchId) {
    loading = false;
    if (!fileView) render();
  }
}
let cancelSuggestions, cancelSummary;
function stopSuggestions() {
  cancelSummary?.();
  cancelSummary = null;
  cancelSuggestions?.();
  cancelSuggestions = null;
}
modal.addEventListener('close', () => {
  if (!modal.open && modal.querySelector('.accountSelection, [data-form="previewReaders"], [data-mcp-key], [data-kobo-key]')) modal.replaceChildren();
  if (!modal.open) {
    stopSuggestions();
    if (modal.account) { modal.account.dispose(); modal.replaceChildren(); }
  }
});
function openDialog(title, html, wide = false, service = '', importing = false) {
  modal.account?.dispose();
  stopSuggestions();
  previousResult = null;
  dialogVersion++;
  modal.className = wide ? 'wide' : '';
  // The torrent form switches its own guide along with the active profile.
  const guide = service && !['torrent','transmission'].includes(service) ? connectionGuide(service, importing) : '';
  modal.innerHTML = `<div class="modalHead">${service ? serviceLogo(service) : ''}<h2 id="modalHeading">${esc(title)}</h2>${ib('close', tr('Fermer'), 'X')}</div>${guide}${html}<p class="danger" id="formError" role="alert"></p>`;
  updateReaderLogin(modal.querySelector('.readerLogin')?.closest('form'));
  modal.showModal();
  modal.scrollTop = 0;
  modal.querySelector('[autofocus]')?.focus();
}
const passwordField = (k = 'password', name = tr('Mot de passe'), current = false) =>
  field(
    k,
    name,
    'password',
    '',
    `minlength="10" maxlength="256" autocomplete="${current ? 'current-password' : 'new-password'}" placeholder="10 caractères minimum" required`
  );
const username = () =>
  field(
    'name',
    tr('Identifiant'),
    'text',
    '',
    'autocomplete="username" minlength="2" maxlength="50" required autofocus'
  );
const noteField =
  localize('<label class="field">Note pour l’administrateur (facultatif)<textarea name="note" rows="2" maxlength="500" placeholder="Langue, édition ou narration souhaitée…"></textarea></label>');
import {securityPanel} from './security.js';
const passwordResets = new WeakMap();
function login(next) {
  afterLogin = next;
  openDialog(
    state.setup ? tr('Bienvenue sur Lectivane') : tr('Se connecter'),
    `<p>${state.setup ? tr('Créez le premier compte administrateur pour ouvrir votre bibliothèque.') : tr('Accédez à vos favoris, vos demandes et vos téléchargements.')}</p>
    <form data-form="${state.setup ? 'setup' : 'login'}">
    ${state.setup ? username()+passwordField() : field('name',tr('Identifiant ou e-mail'),'text','','autocomplete="username" maxlength="254" required')+field('password',tr('Mot de passe'),'password','','autocomplete="current-password" maxlength="256" required')}
    ${state.setup && state.tokenRequired ? field('token', tr('Code d’installation'), 'password', '', 'required') : ''}
    ${submit(state.setup ? tr('Créer le compte administrateur') : tr('Se connecter'), 'LogIn')}
    ${!state.setup?`<a href="/connexion?forgot=1">${tr('Mot de passe oublié ?')}</a>`:''}
    ${!state.setup && state.loginProviders?.length ? localize`<details class="loginChoice"><summary>Choisir mon compte</summary>
      <small>Première connexion avec une bibliothèque ou identifiant partagé entre plusieurs comptes ? Choisissez votre application.</small>
      ${select('loginProvider',tr('Compte à utiliser'),{auto:tr('Détection automatique'),'':'Lectivane',...Object.fromEntries(state.loginProviders.map(p=>[p.id,p.name]))},'auto')}</details>` : ''}
    ${!state.setup && state.plex?.length?'<a class="button" href="/connexion">'+tr('Se connecter avec Plex')+'</a>':''}
    ${!state.setup && state.oidc?.enabled ? button('singleSignOn', state.oidc.label, 'ShieldCheck') : ''}</form>`
  );
}
const ruleFor = (f,b) => {
  const rules=state.policy?.rules;
  if(!b && f==='book' && Object.keys(printNames).some(k=>permission(rules,k)!=='deny') && permission(rules,'book')==='deny') return 'request';
  return permission(rules,bookKind(f,b,state.classification));
};
const allowedFormats = () =>
  Object.fromEntries(Object.entries(formatName).filter(([f]) => ruleFor(f) !== 'deny'));
const blocked = () =>
  openDialog(
    tr('Demandes bloquées'),
    localize('<p>Votre compte peut consulter le catalogue. Les demandes de ce type sont désactivées.</p>')
  );
function details(b, f) {
  if (['home', 'browse'].includes(route)) b = inLanguage(b, readingLanguage()) || b;
  f ||= fmt(b);
  if (!b.formats.includes(f)) f = b.preferred;
  const actual=state.library.find(c=>c.format===f && c.book.id===b.id && (c.book.annotation || c.book.editionRevision || c.book.archiveGroup || c.book.copyCategory));
  if(actual) b=actual.book;
  const record = b;
  const summary = record.annotation?.description ? {description:record.annotation.description,source:"Lectivane · MCP"} : localSummary(record, copies(record, f));
  const enriched = remote.find((candidate) => candidate.formats.includes(f) && related(b, candidate));
  if (enriched && !b.editionRevision)
    b = {
      ...enriched,
      ...Object.fromEntries(Object.entries(b).filter(([, v]) => v !== undefined && v !== '')),
    };
  const have = owned(b, f),
    requested = pending(b, f);
  const differentEdition = have && b.isbn && have.book.isbn && !copies(b,f).some(c=>c.book.isbn===b.isbn);
  const mode=ruleFor(f,b);
  const transfer = state.requests?.find(r=>r.book.id===b.id && r.format===f && r.status==='done' && r.external && !r.filename);
  const recover = !have && transfer && mode!=='deny' && canKeepTorrentFile(state,transfer);
  const pack = !have && state.requests?.find(r=>r.book.id===b.id && r.format===f && r.status==='waiting' && r.packReview);
  const suggest = state.user && state.prowlarr && !b.provisional && !recover && !have && !requested && mode !== 'deny';
  const ownMark = ownCopy(b, f);
  const d = dataId(b.id) + ` data-format="${f}"`;
  const edition = { ...b, ...(f === 'audio' ? b.audioEdition : b.bookEdition) };
  const medium = k => displayKind(k===f?{...b,...edition}:b,k,state.classification);
  const corrections=editionActions(state,copies(b,f),originName);
  const otherActions = ownMark || state.user?.admin || !have || corrections;
  const links=libraryOrigins(copies(b,f),state.localCopies).map(o=>originLink(b,f,o));
  const formats=b.formats.length>1 ? `<div class="sectionHead detailFormats">
    <div class="segments">${b.formats.map(k=>`<button data-action="detail" ${dataId(b.id)} data-format="${k}" aria-pressed="${k===f}">${icon(formatIcon[medium(k)],16)}${printNames[medium(k)] || formatName[k]}${k!==f && owned(b,k)?icon('CircleCheck',15):''}</button>`).join('')}</div>
    </div>` : '';
  const summarySection=summary || (state.user && !b.provisional && !b.editionSource && record.id?.includes(':')) ? localize('<section class="bookSummary" aria-label="Résumé du livre" aria-live="polite"></section>') : '';
  const view=displayRecord(b);
  const meta = [
    [tr('Parution'), view.year],
    [tr('Collection Lectivane'),view.collection],
    [tr('Édition corrigée'), b.editionRevision && (b.editionSource || tr('Année vérifiée'))],
    [tr('Genre'), view.genre],
    [tr('Classement'), f==='book' && archiveEvidence(have?.book||b)],
    [tr('Langue'), languageLabel(b.annotation?.language || edition.language)],
    [tr('Éditeur'), b.annotation?.publisher || edition.publisher],
    [tr('Traduction'), edition.translator || b.translator],
    ['ISBN', f === 'book' && view.isbn],
    [tr('Pages'), f === 'book' && (b.annotation?.pages || edition.pages)],
    [tr('Tomes'), b.mangaSeries && b.seriesTotal],
    [tr('Durée'), f === 'audio' && audioLength(edition.duration)],
    [tr('Narration'), f === 'audio' && edition.narrator],
    [tr('Note'), b.rating && b.rating + '/5'],
  ];
  openDialog(
    detailHeading(f, edition, state.classification, medium(f)),
    `<div class="bookInfo"><div class="detailCover">${cover(view, f)}${presence(b, f, true)}</div><div>${detailByline(b,have)}<h2>${esc(view.title)}</h2><p>${esc(view.author)}</p>
    ${button('author', tr('Autres titres de l’auteur'), 'Search', 'link', dataId(b.id))}
    <dl>${meta
      .filter((x) => x[1])
      .map(([k, v]) => `<div><dt>${k}</dt><dd>${esc(v)}</dd></div>`)
      .join('')}</dl></div></div>
    ${have ? `<div class="readerAccess">
      ${formats}
      ${!sameWork(b,have.book) ? localize`<small>Ce tome est disponible sous le titre « ${esc(have.book.title)} ».</small>` : ''}
      ${differentEdition ? localize`<small>Autre édition en bibliothèque · ISBN ${esc(have.book.isbn)}</small>` : ''}
      ${state.user && mode!=='deny' ? '<div class="copyActions"></div>' : ''}
      ${links.length ? `<div class="readerLinks">${links.join('')}</div>`:''}
      ${[...new Set(copies(b,f).map(c=>c.origin))].map(id=>{
        const sync=state.inventories?.[id];
        if(!sync)return '';
        const last=sync.last?tr('Inventaire du ')+date(sync.last):tr('Premier inventaire en attente');
        const stale=sync.failed||sync.syncOffline||sync.nextSync&&sync.nextSync<=Date.now();
        return `<small class="inventoryNote ${stale?'danger':''}">${esc(originName(id))} · ${esc(last)}${sync.failed?tr(' · Échec de la dernière synchronisation'):sync.syncing?tr(' · Mise à jour en cours'):stale?tr(' · À actualiser'):''}</small>`;
      }).join('')}
    </div>` : ''}
    ${!have && (transfer || pack) ? `<section class="packNote">
      <strong>${pack?tr('Tome repéré dans une intégrale'):tr('Transfert terminé · Copie en bibliothèque à vérifier')}</strong>
      <small>${pack?tr('Plusieurs éditions sont possibles. Un administrateur doit confirmer le fichier.'):tr('Aucun fichier disponible ici pour le moment. ')+(transfer.imports.some(i=>i.status==='failed')?tr('Une livraison a échoué. '):'')+(recover?tr('Récupérez le fichier depuis qBittorrent sans relancer le torrent.'):tr('Un administrateur peut vérifier le transfert.'))}</small>
      ${recover || pack && canKeepTorrentFile(state,pack) ? button('pickTorrent',tr('Choisir le fichier du tome'),'Download','primary',dataId((pack||transfer).id)):''}
    </section>`:''}
    ${bookSeries(b,f)}
    ${b.provisional && b.seriesId && b.seriesNumber ? localize`<div class="packNote"><strong>Fiche provisoire · Tome ${esc(b.seriesNumber)}</strong>
      <small>La série indique un numéro sans titre confirmé. Cherchez une édition dans les catalogues activés.</small>
      ${button('findVolume',tr('Rechercher la fiche'),'Search','',dataId(b.seriesId)+` data-number="${esc(b.seriesNumber)}" data-format="${f}"`)}</div>`:''}
    ${readerActions(state, b, f, have)}
    ${b.mangaSeries ? localize('<small>Fiche de série · Les métadonnées concernent l’ensemble de la série. Vérifiez le tome choisi avant de le demander.</small>') : ''}
    ${summarySection}
    ${have?'':formats}
    ${!have && !requested && mode!=='deny' && state.acquisitionReady===false ? `<small role="status">${tr('Vous pouvez déposer une demande. Elle attendra qu’un responsable active le téléchargement.')}</small>` : ''}
    ${readingLanguage() !== 'any' && !have ? localize`<small class="languageHint">${icon('Languages', 15)} Fichiers et demandes en ${languageNames[readingLanguage()].toLowerCase()} uniquement</small>` : ''}
    ${suggest ? localize('<section class="bookMatches" aria-label="Fichiers sur Prowlarr"></section>') : ''}
    <div class="actions bookActions">
    ${
      have || recover || pack
        ? ''
        : requested
          ? localize('<span class="status pending">Demande en cours</span>') +
            (state.user?.role && mode!=='deny' && requested.request && !state.requests.some(r=>r.id===requested.request)
              ? button('cm-follow',state.following?.some(r=>r.id===requested.request)?tr('Ne plus suivre'):tr('Suivre cette demande'),'Bookmark','',dataId(requested.request)) : '')
          : mode === 'deny'
            ? localize('<span class="status rejected">Demandes bloquées pour ce format</span>')
            : suggest
              ? button('files', tr('Toutes les sources'), 'Search', '', d) +
                button(
                  'request',
                  mode === 'auto' ? tr('Laisser Lectivane choisir') : tr('Demander sans choisir'),
                  'Plus',
                  'primary',
                  d
                )
              : button(
                  'request',
                  mode === 'auto' ? tr('Demander et télécharger') : tr('Demander'),
                  'Plus',
                  'primary',
                  d
                )
    }
    </div>
    <div class="detailFooter">${issueLink(state,b,f,copies(b,f))}
      ${otherActions ? localize`<details class="detailTools"><summary>Autres actions ${icon('ChevronDown',15)}</summary>
       <div>${!have && !requested && !suggest && !state.requestOnly && mode!=='deny' ? button('files',tr('Rechercher dans les sources'),'Search','link',d):''}
       ${!have ? button('mark', tr('Déjà dans ma bibliothèque'), 'BookMarked', 'link', d) : ''}
       ${corrections}
       ${state.user?.admin ? button('seriesAttach',linkFor(b.id)||b.seriesName?tr('Modifier le rattachement'):tr('Rattacher à une série'),'Link2','link',dataId(b.id))+
        (state.highlights?.source==='local'?'':button('editArt',tr('Fond à la une'),'Sparkles','link',dataId(b.id))) : ''}
       ${ownMark ? localize`<small>${ownMark.origin==='local'?tr('Ce titre a été marqué comme disponible pour tous les lecteurs de Lectivane.'):tr('Vous avez marqué ce titre comme disponible dans votre bibliothèque personnelle.')} Retirer cette indication ne supprime aucun fichier.</small>
        ${button('unmark',ownMark.origin==='local'?tr('Retirer la mention partagée'):tr('Retirer ma mention personnelle'),'X','link',d)}`:''}</div>
      </details>`:''}</div>`,
    true
  );
  modal.querySelector('[data-action="close"]').insertAdjacentHTML('beforebegin',favButton(b,'detailFavorite'));
  const summaryBox = modal.querySelector('.bookSummary');
  if (summaryBox) cancelSummary = showSummary(summaryBox, summary, record, api, state.summaryLanguage, !!state.user && !b.editionSource && !record.annotation?.description);
  const delivery = modal.querySelector('.copyActions');
  const seriesBox=modal.querySelector('.bookSeries');
  if(have && seriesBox && !seriesList.length){
    void ensureSeries().then(()=>{
      if(seriesBox.isConnected && seriesList.length) seriesBox.outerHTML=bookSeries(b,f);
    }).catch(report);
  }
  if (delivery) void libraryActions(delivery, b, f, {
    copies:copies(b,f), getState:()=>state, modal, api, openDialog, mutate, ruleFor, languageLabel, report, toast
  }).catch(report);
  if (suggest) {
    modal.classList.add('withMatches');
    cancelSuggestions = showSuggestions(modal.querySelector('.bookMatches'), b, f, {
      api,
      refresh,
      noteField,
      mailField: file=>requestMail(f,b,file),
    });
  }
}
function requestMail(f,b={},file={}) {
  return (f==='book'?categoryField(state,b,file):'')+mailPreference(state.mail,f,file.size,file.ext);
}
function request(b, f) {
  if (!state.user) return login(() => details(b, f));
  if (ruleFor(f,b) === 'deny') return blocked();
  openDialog(tr('Nouvelle demande'),requestForm(b,f));
}
function requestForm(b, f) {
  const auto = ruleFor(f,b) === 'auto';
  return `<div class="rqRow">${editionSummary(b,f,bookKind(f,b,state.classification))}</div>
    ${state.requestOnly ? `<p>${tr('Le responsable de la demande recherchera le fichier et décidera du téléchargement.')}</p>` : ''}
    ${auto ? localize('<p>La demande sera approuvée automatiquement. Lectivane cherchera le meilleur fichier et lancera le téléchargement si un résultat correspond.</p>') : ''}
    <form data-form="request" ${dataId(b.id)} data-format="${f}">${noteField}${requestMail(f,b)}${submit(auto ? tr('Lancer la recherche automatique') : tr('Envoyer la demande'), auto ? 'Download' : 'Plus')}</form>`;
}
function newRequest() {
  if (!state.user) return login(newRequest);
  if (!Object.keys(allowedFormats()).length) return blocked();
  cancelSuggestions=openRequestSearch({modal,openDialog,query,getState:()=>state,lang:readingLanguage(),api,owned,pending,
    details:(book,f)=>{books.set(book.id,book);details(book,f)},confirm:requestForm,manual:manualRequestForm});
}
function manualRequestForm(title) {
  const allowed=allowedFormats(),preferred=transportFormat(format);
  const initial=Object.hasOwn(allowed,preferred)?preferred:Object.keys(allowed)[0];
  return localize`<form data-form="request">
    ${field('title', tr('Titre'), 'text', title, 'required maxlength="250"')}${field('author', tr('Auteur'), 'text', '', 'required maxlength="200"')}
    ${select('format', tr('Format'), allowed, initial)}<small>${modeSummary(state.policy.rules)}</small>${noteField}
    <div id="manualMail">${requestMail(initial)}</div>
    <label class="check confirmSearch"><input type="checkbox" name="searchConfirmed" required>
      <span>${state.requestOnly?tr('J’ai vérifié que ce titre est absent de la bibliothèque dans le format souhaité.'):tr('J’ai cherché ce titre dans la bibliothèque et dans « Fichiers à télécharger » sans le trouver dans le format souhaité.')}</span></label>
    ${submit(tr('Envoyer la demande'), 'Plus')}</form>`;
}
const issueById = (id) => state.issues.find(i => i.id === Number(id));
async function openIssue(id) {
  const item = issueById(id);
  if (!item) return toast(tr('Ce signalement est indisponible.'));
  const book = books.get(item.book.id);
  const link = book && state.links.some(l => l.id === item.origin) && copies(book, item.format)
    .some(c => c.origin === item.origin && c.book.id === book.id)
    ? originLink(book, item.format, item.origin) : '';
  const correction=item.category==='edition' ? editionActions(state,state.library.filter(c=>c.origin===item.origin && c.book.id===item.book.id && c.format===item.format),originName) : '';
  openDialog(tr('Signalement n° ') + id, threadForm(item, link+correction), true);
  await updateThread();
}
async function updateThread() {
  const form = modal.querySelector('[data-form="issue"]');
  if (!form) return;
  const item = issueById(form.dataset.id);
  if (!item) return modal.close();
  if (Number(form.dataset.updated) === item.updated) return;
  const { events } = await api('issues/' + item.id);
  if (!form.isConnected || !modal.open || issueById(item.id)?.updated !== item.updated) return;
  // Keep the draft and keyboard focus while another person replies.
  form.querySelector('#issueHistory').innerHTML = threadHistory(events, state.user);
  const list = form.querySelector('.issueThread');
  list.scrollTop = list.scrollHeight;
  const stage=item.purgeAt?'archived':item.status;
  if (form.dataset.status !== stage) {
    form.querySelector('.issueCommands').innerHTML = threadCommands(item, state.user);
    form.dataset.status = stage;
  }
  form.dataset.updated = item.updated;
}
let activityFilter = 'all',
  activityLimit = 12;
function updateActivity() {
  const bell = $('#account .bell');
  if (bell) bell.classList.toggle('dot', !!unread(state));
  const list = $('#activityContent');
  if (!list || !modal.open || !state.user) return;
  const focus = list.contains(document.activeElement) ? document.activeElement?.dataset : null;
  const scroll = modal.scrollTop;
  list.innerHTML = activityView(state, activityFilter, activityLimit);
  if (focus?.action)
    [...list.querySelectorAll('button')]
      .find((el) => el.dataset.action === focus.action && el.dataset.id === focus.id)
      ?.focus({ preventScroll: true });
  modal.scrollTop = scroll;
}
function profile() {
  if (!state.user) return login();
  const kobo=button('kobo-settings',state.kobo?.linked?tr('Ma Kobo'):tr('Associer ma Kobo'),'BookOpen');
  if (state.user.proxy)
    return openDialog(
      tr('Mon profil'),
      localize`${profileHead(state)}<p>Connexion par proxy. Déconnectez-vous auprès du fournisseur d’identité.</p><div class="stack">${button('personal', tr('Personnaliser mon profil'), 'UserRound')}${kobo}${button('personalMail', tr('Mon adresse de réception'), 'Mail')}${button('notifications', tr('Activité récente'), 'Bell')}${button('settings', tr('Paramètres'), 'Settings')}</div>${accountRemoval(state)}`
    );
  openDialog(
    tr('Mon profil'),
    `${profileHead(state)}
    ${state.mail.address ? `<p>${esc(state.mail.address)} · ${state.mail.automatic ? tr('Envoi automatique') : tr('Envoi sur demande')}</p>` : ''}
    ${state.mail.device ? `<p>Liseuse · ${esc(state.mail.device)}</p>` : ''}
    <div class="stack">${button('personal', tr('Personnaliser mon profil'), 'UserRound')}${kobo}
    ${button('notifications', tr('Activité récente'), 'Bell')}
    ${state.profile?.canRename ? button('rename', tr('Changer mon identifiant'), 'Settings2') : ''}
    ${button('security',tr('Double authentification'),'ShieldCheck')}
    ${state.user.libraryProvider ? localize`<small>Connexion via ${esc(state.loginProviders?.find(p=>p.id===state.user.libraryProvider)?.name || state.user.libraryProvider)}. Modifiez le mot de passe dans votre bibliothèque.</small>` : state.user.oidcSession ? localize('<small>Session OpenID Connect. La déconnexion ferme cette session Lectivane.</small>') : button('changePass', tr('Modifier le mot de passe'), 'KeyRound')}
    ${!state.user.libraryProvider && !state.user.oidcSession && (state.oidc.enabled || state.user.oidcManaged === 0) ? button('linkAccount', state.user.oidcManaged === 0 ? tr('Dissocier mon identité OIDC') : tr('Associer mon identité OIDC'), 'ShieldCheck') : ''}
    ${button('settings', tr('Paramètres'), 'Settings')}${button('logout', tr('Se déconnecter'), 'LogOut')}</div>${accountRemoval(state)}`
  );
}
function drawSelection(form) {
  renderSelection(form,state,books,readingLanguage());
}
async function loadSelection(form,refresh=false) {
  const f=form.elements, cfg=highlightPreferences(f);
  const token=Symbol();
  form.rankToken=token;
  f.updateChart.value='';
  form.waiting=false;
  const previous=form.ranking||state.highlights;
  form.ranking=null;
  if (!cfg.provider) return drawSelection(form);
  if (!refresh && cfg.mode==='manual' && state.highlights.mode==='manual' &&
    cfg.provider===state.highlights.provider && cfg.source===state.highlights.source) return drawSelection(form);
  form.waiting=true;
  form.ranking={};
  drawSelection(form);
  try {
    const data=await api('highlights/ranking',{source:cfg.source,provider:cfg.provider,refresh});
    if (form.rankToken!==token) return;
    form.ranking=data;
    if (refresh) f.updateChart.value='1';
  } catch(e) {
    if (form.rankToken!==token) return;
    form.ranking={...(previous.provider===cfg.provider && previous.source===cfg.source?previous:{}),rankProblem:e.message};
  } finally {
    if(form.rankToken===token) {
      form.waiting=false;
      drawSelection(form);
    }
  }
}
function restoreDiscovery(draft) {
  if (!draft || !state.user?.admin) return;
  openDialog(tr('Accueil par défaut du serveur'),'',true);
  modal.querySelector('#formError').before(draft.form);
  drawSelection(draft.form);
  modal.scrollTop=draft.scroll;
  draft.form.querySelector('.featureDisclosure summary').focus({preventScroll:true});
}
function settings() {
  openDialog(
    tr('Paramètres'),
    localize`<div class="stack"><h3>Mes préférences</h3>${state.discovery ? button('discovery', tr('Découverte et langue'), 'Compass') : ''}
    ${button('theme', theme() === 'dark' ? tr('Passer en mode clair') : tr('Passer en mode sombre'), theme() === 'dark' ? 'Sun' : 'Moon')}
    ${state.user ? button('profile', tr('Mon profil'), 'UserRound') : button('login', state.setup ? tr('Créer le premier compte') : tr('Se connecter'), 'UserRound')}
    ${state.user?.admin?localize('<h3>Serveur</h3>')+(state.canSetInterfaceDefault?button('interfaceDefault',tr('Langue par défaut du serveur'),'Languages'):'')+button('nav',tr('Administration'),'LayoutGrid','',dataId('admin'))+(state.discovery?button('defaultDiscovery',tr('Accueil par défaut du serveur'),'Compass'):'')+button('nav',tr('Connexions'),'Link2','',dataId('services'))+button('nav',tr('Utilisateurs'),'Users','',dataId('users')):''}</div>`
  );
}
function filters() {
  if (fileView) return openDialog(tr('Filtres des fichiers'), `<form data-form="fileFilters">
    ${select('scope',tr('Type de fichier'),fileScopes(state.policy?.rules),fileView.scope)}
    ${languageSelect(readingLanguage())}${languageHelp}
    ${submit(tr('Appliquer les filtres'),'Check')}</form>`);
  const genres = Object.fromEntries(Object.keys(colors).map((k) => [k, tr(k)]));
  openDialog(
    tr('Filtres'),
    `<form data-form="filters">${select('format', tr('Format'), { all: tr('Tous les formats'), ...formatName, manga:tr('Manga'), bd:tr('Bande dessinée'), ...(unclassified()?{review:tr('À classer')}:{}) }, format)}
    ${state.discovery && ['home', 'browse'].includes(route) ? `<div class="languageField">${languageSelect(readingLanguage())}${languageHelp}</div>` : ''}
    ${select('genre', tr('Genre'), { '': tr('Tous les genres'), ...genres }, genre)}
    ${select('sort', tr('Trier par'), { default: tr('Pertinence'), title: tr('Titre de A à Z'), recent: tr('Année de parution décroissante') }, sorting)}
    ${state.user ? localize`<label class="check"><input type="checkbox" name="available" ${available ? 'checked' : ''}> Dans ma bibliothèque uniquement</label>` : ''}
    <div class="actions">${button('clear', tr('Réinitialiser'))}${submit(tr('Appliquer les filtres'), 'Check')}</div></form>`
  );
}
function editService(id) {
  const item = state.services.find((s) => s.id === id);
  const library = item.group === 'Bibliothèques';
  if (id === 'torrent') return openDialog(item.name, torrentForm(item.config, state.incomingConfigured, item.alternative), true, torrentLogoId(item.config.client));
  openDialog(
    item.name,
    localize`${library?'':`<p>${esc(item.help)}</p>`}<form data-form="service" ${dataId(id)}>
    <label class="check"><input type="checkbox" name="enabled" ${item.config.enabled ? 'checked' : ''}> ${library ? tr('Synchroniser le catalogue') : tr('Activer cette connexion')}</label>
    ${id === 'prowlarr' ? localize`<label class="check"><input type="checkbox" name="distantResults" ${item.config.distantResults ? 'checked' : ''}> Autoriser les lecteurs à afficher les résultats écartés</label>
      <small>En cas de doute sur le titre, le tome ou l’auteur, la validation reste obligatoire par défaut. Pour permettre à un lecteur de confirmer lui-même le fichier, ouvrez Utilisateurs → Autorisations. La langue, le format et les sources autorisées restent respectés.</small>` : ''}
    ${id === 'hardcover' ? localize`<label class="check"><input type="checkbox" name="series" ${item.config.series !== false ? 'checked' : ''}> Compléter les séries à l’ouverture</label>
      <small>Lectivane recherche la série, l’auteur ou l’ISBN sur Hardcover. Les résultats par langue sont conservés pendant 24 h.</small>` : ''}
    ${library ? localize`<label class="check"><input type="checkbox" name="shareFiles" ${item.config.shareFiles ? 'checked' : ''}> Autoriser les lecteurs à récupérer les fichiers</label>
      <small>Téléchargement et envoi à l’adresse du profil, selon les formats autorisés. Les administrateurs ont déjà accès aux fichiers.</small>` : ''}
    ${item.fields
      .map(([k, label, type]) => {
        const secret = type === 'password';
        if (library && type === 'url') return libraryField(k, label, item.config[k]);
        if (['komga','audiobookshelf','kavita','jellyfin'].includes(id) && k === 'libraryId')
          return libraryPicker(id,item.config.libraryId);
        if (library && ['grimmory','bookorbit'].includes(id) && ['username', 'password'].includes(k))
          label += ' OPDS';
        return field(
          k,
          label,
          type,
          secret ? '' : item.config[k],
          secret
            ? 'autocomplete="new-password" placeholder="' +
                (item.config[k] ? tr('Déjà renseigné · vide pour conserver') : '') +
                '"'
            : 'autocomplete="off"'
        );
      })
      .join('')}
    ${library ? readerLogin(item) + syncFields(item.config) + `<div id="testResult" role="status"></div><div class="actions">${button('testLibrary', tr('Tester la connexion'), 'Radio', '', dataId(id))}${submit(tr('Enregistrer'), 'Check')}</div>` : id==='comicvine' ? `<div id="testResult" role="status"></div><div class="actions">${button('testConnection',tr('Tester la clé'),'Radio')}${submit(tr('Enregistrer'),'Check')}</div>` : submit(tr('Enregistrer'), 'Check')}</form>`,
    library || ['hardcover', 'google', 'comicvine'].includes(id),
    id
  );
}
function completeAddresses(form) {
  for (const field of form.querySelectorAll('[data-library-address]'))
    field.value = completeLibraryURL(field.value);
}
const extSelect = (f) =>
  select('ext', tr('Type de fichier'), {
    '': tr('Détection automatique'),
    ...Object.fromEntries(
      (f === 'book'
        ? ['epub', 'pdf', 'mobi', 'azw3', 'fb2', 'txt', 'cbz', 'cbr', 'zip']
        : ['mp3', 'm4b', 'm4a', 'flac', 'ogg', 'opus', 'wav', 'zip']
      ).map((e) => [e, e.toUpperCase()])
    ),
  });
function manualSource(source, r) {
  const target = $('#manualSource');
  const config = state.services.find((s) => s.id === source);
  if (config && !config.config.enabled) {
    target.innerHTML = button('service', tr('Configurer ') + config.name, 'Settings', '', dataId(source));
    return;
  }
  target.innerHTML =
    {
      web:
        field('url', tr('Adresse directe du fichier'), 'url', '', 'required placeholder="https://…"') +
        extSelect(r.format),
      torrent: field('url', tr('Lien magnet ou URL du torrent'), 'text', '', 'required'),
      usenet: field('url', tr('URL du fichier NZB'), 'url', '', 'required'),
      webshare:
        field('ident', tr('Identifiant du fichier Webshare'), 'text', '', 'required') + extSelect(r.format),
      irc: field('pack', tr('Numéro de pack XDCC'), 'number', '', 'required min="1"'),
      soulseek:
        field('username', tr('Utilisateur Soulseek'), 'text', '', 'required') +
        field('filename', tr('Chemin partagé exact'), 'text', '', 'required') +
        field('size', tr('Taille en octets'), 'number', '', 'required min="1"'),
    }[source] + submit(r.status === 'pending' ? tr('Approuver et lancer') : tr('Lancer le transfert'), 'Download');
}
const requestTitle = r => formatEdition(r.book,r.format).title;
function choose(r) {
  const panel = localize`${r.proposal ? localize`<div class="service"><strong>Fichier proposé · ${sourceLabel[r.source]}</strong>${r.distantProposal ? localize('<small class="authorCaution">Correspondance éloignée · Vérifiez le titre, l’auteur et le tome.</small>') : ''}<small>${esc(r.proposal)}</small>${button('acceptOffer', tr('Examiner ce fichier'), 'ChevronRight', 'primary', dataId(r.id))}</div>` : ''}
    <form data-form="releases" class="line" ${dataId(r.id)}>
      <input type="search" name="q" value="${esc(requestTitle(r))}" aria-label="Recherche de fichiers" maxlength="160" required>
      ${submit(tr('Rechercher'), 'Search')}
    </form>
    <div id="results"></div>
    ${state.user.admin?localize`<details><summary>Indiquer une source manuellement</summary><form data-form="start" ${dataId(r.id)}>
      ${select('source', tr('Source'), sourceLabel, 'web')}<div id="manualSource"></div></form></details>
    <div class="actions">${r.status === 'pending' ? button('approve', tr('Approuver sans lancer'), 'Check', '', dataId(r.id)) : ''}${button('complete', tr('Déjà obtenu'), 'BookMarked', '', dataId(r.id))}</div>`:''}`;
  openDialog(tr('Choisir une source'), sourceLayout(panel, r.book, r.format, r.language, r.note), true);
  if (state.user.admin) manualSource('web', r);
  if (canKeepTorrentFile(state,r)) checkPacks(r).catch(report);
  else if (!r.proposal) loadReleases(r.id, requestTitle(r)).catch(report);
}
let currentSearch = 0;

let selection;
async function testDestination(form) {
  const result=form.querySelector('#testResult');
  result.classList.remove('danger');
  $('#formError').textContent='';
  result.textContent=tr('Connexion en cours…');
  completeAddresses(form);
  const data=destinationData(form);
  try {
    const { message, paths, advice }=await api('imports/'+form.dataset.id,{...data,test:true});
    if(!form.isConnected || !result.textContent) return;
    result.textContent=message;
    if(paths){
      redrawRoutes(form,paths);
      if(paths.length) result.textContent+=tr(' Choisissez une bibliothèque pour chaque type coché.');
      else result.classList.add('danger');
    }
    if(advice) result.textContent+=' '+advice;
    result.scrollIntoView({block:'nearest'});
  } catch(e) {
    if(form.isConnected && result.textContent){
      result.textContent=e.message;
      result.classList.add('danger');
      result.scrollIntoView({block:'nearest'});
    }
  }
}

async function simulateRouting(form) {
  invalidateSimulation(form);
  const current=form.simulation;
  const out=form.querySelector('#routePreview');
  const data=simulationData(form);
  out.textContent=tr('Vérification des règles…');
  try {
    if(!data.filename.trim()) throw new Error(tr('Indiquez un nom de fichier ou choisissez un exemple.'));
    const result=await api('routing/preview',data);
    if(form.isConnected && current===form.simulation) out.innerHTML=previewResult(result,data.user,!!data.draft);
  } catch(e) {
    if(form.isConnected && current===form.simulation) out.innerHTML=`<p class="danger">${esc(e.message)}</p>`;
  }
  if(form.isConnected && current===form.simulation) out.scrollIntoView({block:'nearest'});
}

async function inventoryChoices(form) {
  const c=form.inventory;
  const message=form.querySelector('[data-inventory-result]');
  message.textContent=tr('Lecture du catalogue…');
  try {
    const res=await api('test/library/'+form.dataset.id,{saved:true,test:true,url:c.url,username:c.username,libraryId:c.libraryId});
    if(!form.isConnected) return;
    const choices=res.shelves||res.libraries||[];
    if(choices.length){
      form.querySelector('#shelfFields').innerHTML=shelfFields(choices,{...c.shelfTypes,...shelfValues(form)});
      message.textContent='';
    } else message.textContent=tr('Aucune bibliothèque distincte visible avec ce compte.');
  } catch(e) {
    message.textContent=e.message;
  }
}
async function bookFiles(b, f) {
  if (!b || ruleFor(f,b) === 'deny') return blocked();
  const panel = localize`<form data-form="bookFiles" ${dataId(b.id)}>
    <input name="format" type="hidden" value="${esc(f)}">
    <div class="line"><input type="search" name="q" value="${esc(b.title)}" aria-label="Recherche de fichiers" placeholder="Titre ou auteur" maxlength="160" required autofocus>${submit(tr('Rechercher'), 'Search')}</div></form>
    <div id="results"></div>`;
  openDialog(tr('Choisir un fichier'), sourceLayout(panel, b, f, readingLanguage()), true);
  await searchFiles(modal.querySelector('form'));
}
async function searchFiles(form) {
  const no = ++currentSearch;
  const { q, format } = Object.fromEntries(new FormData(form));
  const book = books.get(form.dataset.id);
  $('#results').innerHTML = localize`<div class="loading">${icon('LoaderCircle', 17)} Recherche des fichiers…</div>`;
  try {
    const result = await api('offers', { id: book?.id, q, format });
    if (no === currentSearch && form.isConnected) showOffers({ ...result, book, q, format });
  } catch (e) {
    if (no === currentSearch && form.isConnected) {
      $('#results').innerHTML = '';
      throw e;
    }
  }
}
function showOffers(data) {
  selection = prepareOffers(data);
  $('#results').innerHTML = offersHTML(selection, state.user.admin);
}
function filterFileList(el, reset = false) {
  const panel = el.closest('.sourceWork');
  if (!panel) return;
  const inline = panel.classList.contains('filePage');
  const data = inline ? fileView?.result : selection;
  if (!data) return;
  data.filters = {};
  for (const select of panel.querySelectorAll('.offerFilters select')) {
    if (reset) select.selectedIndex = 0;
    data.filters[select.name] = select.value;
  }
  panel.querySelector('.offerList').innerHTML = offersList(data, state.user.admin, inline);
  if (reset) panel.querySelector('select')?.focus();
}
document.addEventListener('change', e => {
  if(route==='imports' && e.target.matches('[data-inbox-target],[data-all-offers],[data-offer]'))return inbox.change(e.target,box,state,tab);
  if(e.target.id==='virtualCollection'){virtualCollection=e.target.value;limit=48;render();return;}
  if (e.target.closest('.offerFilters')) filterFileList(e.target);
});
let previousResult;
function confirmOffer(ticket, request, proposal = false, results = selection) {
  const file = proposal
    ? { name: request.proposal, source: request.source, direct: true, distant:request.distantProposal }
    : [...results.rows, ...(results.distant||[])].find((row) => row.ticket === ticket);
  if (!file) throw new Error(tr('Résultat expiré. Relancez la recherche.'));
  const book = request ? request.book : results.book;
  const approving=request && (state.user.admin || request.managerReview);
  const label = approving && request.status === 'pending' ? tr('Approuver et lancer') : approving ? tr('Lancer le transfert') : file.direct ? tr('Télécharger') : tr('Envoyer la demande');
  const action = `<p>${approving || file.direct
    ? tr('Après confirmation, ce fichier sera ajouté à la file de téléchargement.')
    : tr('Ce fichier sera proposé à l’administrateur pour validation.')}</p>
    <form data-form="${request ? 'start' : 'selectOffer'}" ${request ? dataId(request.id) : ''}>
    ${proposal ? '<input type="hidden" name="proposal" value="1">' : `<input type="hidden" name="ticket" value="${esc(ticket)}">`}
    ${book ? '' : field('title', tr('Titre'), 'text', file.title || results.q, 'required maxlength="300"') +
      field('author', tr('Auteur'), 'text', file.author, 'required maxlength="250"')}
    ${request || file.direct ? '' : noteField}
    ${distantCheck(file)}
    ${request ? '' : requestMail(results.format,book||file,file)}
    ${submit(label, approving || file.direct ? 'Download' : 'Plus')}
  </form>`;
  const heading = approving || file.direct ? tr('Confirmer le transfert') : tr('Proposer ce fichier');
  const needsClient = !file.enabled && !proposal && state.user.admin;
  const content = reviewFile({ ...file, enabled: !needsClient }, book, action);
  if (!book && !request) {
    openDialog(heading, `<div class="sourceWork"><div id="sourceReview">${content}</div></div>`, true);
    return;
  }
  previousResult = {
    heading: $('#modalHeading').textContent, trigger: document.activeElement,
    top: modal.scrollTop, list: $('#offerRows')?.scrollTop || 0,
  };
  $('#modalHeading').textContent = heading;
  $('#sourceSearch').hidden = true;
  const review = $('#sourceReview');
  review.innerHTML = content;
  review.hidden = false;
  $('#formError').textContent = '';
  modal.scrollTop = 0;
  review.querySelector('button').focus({ preventScroll: true });
}
function backToFiles() {
  if (!previousResult) return modal.close();
  $('#modalHeading').textContent = previousResult.heading;
  $('#sourceReview').hidden = true;
  $('#sourceReview').replaceChildren();
  $('#sourceSearch').hidden = false;
  $('#formError').textContent = '';
  modal.scrollTop = previousResult.top;
  if ($('#offerRows')) $('#offerRows').scrollTop = previousResult.list;
  previousResult.trigger?.focus({ preventScroll: true });
  previousResult = null;
}
async function checkPacks(r) {
  const box=$('#results');
  box.innerHTML=localize`<div class="loading">${icon('LoaderCircle',17)} Vérification des intégrales dans qBittorrent…</div>`;
  const no=++currentSearch;
  let found;
  try {
    const {files}=await api('torrent/files?request='+r.id);
    found=files.length>0;
  } catch(e) {
    if(no===currentSearch && box.isConnected && modal.open) box.textContent=e.message;
    return;
  }
  if(no!==currentSearch || !box.isConnected || !modal.open) return;
  if(found) box.innerHTML=localize`<section class="packNote"><strong>Intégrale déjà téléchargée</strong>
    <small>Vérifiez l’édition proposée ou recherchez une autre source ci-dessus.</small>
    ${button('pickTorrent',tr('Vérifier le tome'),'BookOpen','primary',dataId(r.id))}</section>`;
  else if(!r.proposal) await loadReleases(r.id,requestTitle(r));
  else box.textContent=tr('Aucun tome correspondant dans les intégrales.');
}

async function loadReleases(id, q) {
  const no = ++currentSearch,
    version = dialogVersion;
  $('#results').innerHTML = localize`<div class="loading">${icon('LoaderCircle', 17)} Recherche des fichiers…</div>`;
  const response = await api('requests/' + id + '/releases', { q });
  if (no !== currentSearch || version !== dialogVersion || !modal.open) return;
  showOffers({ id, ...response, book: task(id)?.book });
}
const task = (id) => state.requests.find((r) => r.id === Number(id));

async function mutate(path, data, message) {
  const version = dialogVersion;
  const result = await api(path, data);
  const active = version === dialogVersion && modal.open;
  const editingService = active && path.startsWith('services/');
  if (active && !editingService) modal.close();
  try {
    await refresh();
  } finally {
    if (editingService && version === dialogVersion && modal.open) modal.close();
  }
  if (message) toast(typeof message === 'function' ? message(result) : message);
  return active && version === dialogVersion && !modal.open;
}
async function requestAction(id, action, options = {}) {
  await mutate(
    `requests/${id}/${action}`,
    options,
    {
      cancel: tr('Demande annulée'),
      retry: tr('Nouvelle tentative en file'),
      recover: tr('Suivi repris sans nouvel envoi'),
      approve: tr('Demande approuvée'),
      reselect: tr('Recherche automatique relancée'),
      complete: tr('Ajouté à la bibliothèque'),
      reject: tr('Demande refusée'),
      delete: tr('Demande supprimée'),
      start: tr('Transfert en file'),
    }[action]
  );
}
async function savePreferences(data, scope = 'preferences') {
  if (state.user) await api('discovery/' + scope, data);
  else localPreferences(data);
  expanded.clear();
  modal.close();
  await refresh();
}
function editableCopy({id,origin,format,revision}) {
  const [copy]=editableCopies(state,state.library.filter(c=>c.origin===origin && c.book.id===id && c.format===format));
  if(!copy || revision!==undefined && (copy.book.editionRevision||'')!==revision)
    throw new Error(tr('Cet exemplaire a changé ou vous n’y avez plus accès. Rouvrez sa fiche.'));
  return copy;
}
async function lookupVolume(form,refresh=false) {
  const panel=form.querySelector('.volumeResults');
  if(!panel || !form.elements.provider) return;
  const {id,format,number,origin,revision}=form.dataset;
  const query=Object.fromEntries(new FormData(form));
  form.lookup?.abort();
  const controller=form.lookup=new AbortController();
  form.items=[];
  panel.innerHTML=localize`<p>${icon('LoaderCircle',17)} Recherche des éditions${number?tr(' du tome ')+esc(number):''}…</p>`;
  try {
    const data=await api(origin?'library/editions':'series/references',{id,format,number,origin,revision,...query,...(!origin&&refresh?{refresh:true}:{})},controller.signal);
    if(!form.isConnected || controller.signal.aborted) return;
    form.items=data.books;
    form.lookupID=data.lookup;
    panel.innerHTML=(data.cached?'<small>'+esc(tr('Fiches déjà connues de Lectivane. Relancez la recherche pour interroger les sources.'))+'</small>':'')+referenceResults(data.books,data.errors,!!origin || !!state.user.admin,format,!!origin);
  } catch(e) {
    if(!controller.signal.aborted && form.isConnected) panel.textContent=e.message;
  }
}
async function click(el) {
  const { action: a, id, format: f, ticket } = el.dataset;
  const b = books.get(id);
  if(a.startsWith('kobo-'))return koboClick(el,state,{api,openDialog,modal,refresh,mutate,showShelf:()=>{
    shelfTab='kobo';
    navigate('favorites');
  }});
  if(a.startsWith('inbox-') && route==='imports')return inbox.click(el,box,state,tab,{openDialog,navigate});
  if(a.startsWith('cm-'))return communityClick(el,state,{api,openDialog,mutate,navigate,toast,refresh,modal});
  if(a.startsWith('mcp-')&&a!=='mcp-off')return reviewAction(el,state,{api,modal,refresh,toast});
  switch (a) {
    case 'source-check':
      updatePolicy(el.form,el.dataset.check);
      el.form.dispatchEvent(new Event('input',{bubbles:true}));
      return;
    case 'deposits':return showDeposits(state,{api,openDialog,modal,refresh});
    case 'mcp': return route==='library'?showMCP(state,{api,openDialog,modal}):showConnector(state.mcp,{modal,openDialog});
    case 'openAnalysis': return showMCP(state,{api,openDialog,modal});
    case 'mcp-off': return mutate('mcp/access',{mode:'off'},tr('Accès MCP désactivé'));
    case 'menu':
      document.body.classList.toggle('menuOpen');
      break;
    case 'close':
      if (modal.account) return modal.account.close();
      if (modal.querySelector('form')?.draft) return restoreDiscovery(modal.querySelector('form').draft);
      modal.close();
      break;
    case 'import-history':return navigate('imports','history');
    case 'nav':
      clearTimeout(debounce);
      if (id === 'series') {
        seriesOptions = seriesDefaults();
        seriesOptions.f=['book','bd','manga','audio'].includes(format)?format:state.profile?.format||'all';
      }
      navigate(id);
      break;
    case 'seriesRefresh':
      await updateSeries(seriesById(id),true);
      break;
    case 'seriesBatch':
      openDialog(tr('Compléter les séries'),localize`<form data-form="seriesBatch"><p>Les séries sans données récentes seront recherchées sur Hardcover à partir de leur nom, de leur auteur ou de leur ISBN. Vos corrections sont conservées.</p>
        <small>Le traitement continue en arrière-plan. Vous pouvez l’arrêter depuis la page Séries.</small>${submit(tr('Lancer la recherche'),'RefreshCw')}</form>`);
      break;
    case 'seriesStop':
      await api('series/batch',{stop:true});
      await watchSeriesBatch();
      break;
    case 'seriesOpen':
    case 'seriesBack':
      if(a==='seriesOpen') seriesOptions.listFormat=seriesOptions.f;
      else if(seriesOptions.listFormat) seriesOptions.f=seriesOptions.listFormat;
      Object.assign(seriesOptions,{id:id || '',onlyMissing:false,limit:36});
      if (f) seriesOptions.f = f;
      if (route !== 'series') navigate('series');
      else { modal.close(); drawSeries(); window.scrollTo(0,0); }
      break;
    case 'seriesMedium':
    case 'seriesFormat':
    case 'seriesFilter':
    case 'seriesMissing':
    case 'seriesMore':
      if (a === 'seriesFormat'||a==='seriesMedium') seriesOptions.f = id;
      if (a === 'seriesFilter') seriesOptions.filter = id;
      if (a === 'seriesMissing') seriesOptions.onlyMissing = id === 'missing';
      seriesOptions.limit = a === 'seriesMore' ? seriesOptions.limit+48 : 36;
      drawSeries();
      break;
    case 'seriesResume':
      await api('series/merge',{source:id,target:'',resume:true});
      seriesOptions.id='';
      await loadSeries();
      toast(tr('Rapprochement automatique réactivé'));
      break;
    case 'seriesMerge':
      openDialog(tr('Fusionner deux séries'),mergeSeriesForm(seriesList,seriesById(id)));
      break;
    case 'seriesUndo':
      openDialog(tr('Dissocier cette série ?'),localize`<form data-form="seriesUndo" ${dataId(seriesOptions.id)}><input type="hidden" name="source" value="${esc(id)}"><p>Les deux séries retrouveront leur numérotation d’origine. Les demandes sont conservées.</p>${submit(tr('Dissocier'),'Link2')}</form>`);
      break;
    case 'editEdition': {
      const copy=editableCopy(el.dataset);
      openDialog(tr('Corriger l’édition'),editionEditor(state,copy,originName(copy.origin)),true);
      await lookupVolume(modal.querySelector('[data-form="volumeLookup"]'));
      break;
    }
    case 'compareEdition':
    case 'restoreEdition': {
      const restore=a==='restoreEdition', form=el.form;
      const copy=editableCopy(restore?el.dataset:form.dataset);
      const next=restore?null:form.items.find(v=>v.id===id);
      if(!restore && (!next||!form.lookupID))return;
      openDialog(restore?tr('Restaurer la fiche ?'):tr('Vérifier l’édition'),editionConfirm(copy,originName(copy.origin),next),true);
      modal.querySelector('[data-form="confirmEdition"]').decision=restore?{action:'restore'}:{action:'select',choice:id,lookup:form.lookupID};
      break;
    }
    case 'findVolume': {
      const version=dialogVersion;
      await ensureSeries();
      if(version!==dialogVersion) return;
      const s=seriesById(id);
      if(!s) throw new Error(tr('Actualisez la liste des séries.'));
      openDialog(tr('Rechercher la fiche du tome'),referenceForm(state,s,el.dataset.number,f||'book'),true);
      await lookupVolume(modal.querySelector('form'));
      break;
    }
    case 'linkVolume': {
      const form=el.closest('form');
      const s=seriesById(form.dataset.id);
      const item=form.items?.find(v=>v.id===id);
      if(!s || !item || !state.user.admin) return;
      await mutate('series',{name:s.name,author:s.author,number:form.dataset.number,bookId:item.id,format:form.dataset.format,confirmReference:true},tr('Fiche rattachée · Aucun transfert lancé'));
      break;
    }
    case 'seriesEdit':
    case 'seriesAttach':
    case 'seriesTitle': {
      const attaching = a === 'seriesAttach';
      const version = dialogVersion;
      if (attaching) {
        const data = await api('series');
        if (version !== dialogVersion || !modal.open) return;
        seriesList = data.series;
      }
      const link = attaching && linkFor(id);
      const s = seriesById(attaching ? link?.id || b.seriesId : id);
      openDialog(attaching ? tr('Rattacher à une série') : a === 'seriesTitle' ? tr('Préciser le titre') : s ? tr('Modifier la série') : tr('Ajouter une série'),
        seriesForm(seriesList,s,attaching ? b : null,el.dataset.number,link),true);
      break;
    }
    case 'seriesUnlink':
    case 'seriesReset': {
      const unlink = a === 'seriesUnlink';
      const s = unlink ? linkFor(id) : seriesById(id);
      openDialog(unlink ? tr('Retirer ce rattachement ?') : tr('Réinitialiser la série ?'),
        localize`<form data-form="seriesReset" ${dataId(unlink ? id : '')}>
        <input type="hidden" name="name" value="${esc(s.name)}"><input type="hidden" name="number" value="${esc(s.number)}">
        <p>${esc(s.name)} · ${unlink ? tr('Ce livre retrouvera ses métadonnées d’origine.') : tr('Le total et les rattachements manuels seront retirés pour tous les lecteurs.')} Les livres et les demandes seront conservés.</p>
        ${submit(tr('Confirmer'),'Check')}</form>`);
      break;
    }
    case 'seriesRequest': {
      const kind = seriesOptions.f==='audio'?'audio':'book';
      openDialog(tr('Demander les tomes'),seriesRequestForm(seriesById(id),kind,el.dataset.number,noteField,requestMail(kind,seriesById(id)),state),true);
      break;
    }
    case 'all':
      navigate('browse');
      break;
    case 'more':
      limit += 48;
      render();
      break;
    case 'genre':
      navigate('browse');
      genre = id;
      shell();
      render();
      break;
    case 'genres':
      openDialog(
        tr('Tous les genres'),
        `<div class="stack">${Object.keys(colors)
          .map((g) => button('genre', tr(g), 'BookOpen', '', dataId(g)))
          .join('')}</div>`
      );
      break;
    case 'slide': {
      const focused = el.matches(':focus-visible');
      slide = Number(id);
      $('.hero').outerHTML = hero();
      if (focused) {
        const label = el.getAttribute('aria-label');
        const target = label === tr('Suivant') || label === tr('Précédent')
          ? $('.slideBtns [aria-label="' + label + '"]') : $('.dots [aria-pressed="true"]');
        target?.focus({ preventScroll: true });
      }
      break;
    }
    case 'format':
      format = id;
      limit = 48;
      expanded.clear();
      if (route === 'browse' && query) await runSearch();
      else {
        shell();
        render();
      }
      break;
    case 'bookSearch':
      navigate('browse');
      searchInput.focus();
      break;
    case 'adminQueue':
      navigate('requests',id);
      break;
    case 'adminTab':
      if ($('#serviceQuery')) $('#serviceQuery').value='';
      navigate('services',id);
      break;
    case 'simulate':
      openDialog(tr('Simuler un parcours'),simulationForm(state,id),true);
      modal.querySelector('form').oninput=e=>invalidateSimulation(e.currentTarget);
      break;
    case 'simulateExample':
    case 'simulateDraft':
      if(a==='simulateExample') simulationExample(el.form,id);
      await simulateRouting(el.form);
      break;
    case 'failedDeliveries':
      navigate('queue','failed');
      break;
    case 'clearConnectors':
      $('#serviceQuery').value = '';
      tab = 'all';
      render();
      $('#serviceQuery').focus();
      break;
    case 'retryCovers':
      if(route==='library') render();
      break;
    case 'connectLibrary':
      if (state.user?.admin) navigate('services','libraries');
      break;
    case 'serviceTab':
      $('#serviceQuery').value = '';
      tab = id;
      render();
      $('.serviceNav [aria-pressed="true"]').focus({ preventScroll: true });
      break;
    case 'tab':
      tab = id;
      render();
      box.querySelector('.segments [aria-pressed="true"]')?.focus({ preventScroll: true });
      break;
    case 'filters':
      filters();
      break;
    case 'clear':
      modal.close();
      genre = '';
      format = 'all';
      available = false;
      sorting = 'default';
      await runSearch();
      break;
    case 'theme': {
      document.documentElement.dataset.theme = theme() === 'dark' ? 'light' : 'dark';
      if (state.user) {
        await api('theme', { theme: theme() });
        state.profile.theme = theme();
      } else localStorage.setItem('theme', theme());
      shell();
      if (modal.open) settings();
      break;
    }
    case 'interfaceDefault':
      if (state.canSetInterfaceDefault) openDialog(tr('Langue par défaut du serveur'), localize`<form data-form="interfaceDefault">
        ${select('language', tr('Langue de l’interface'),
          {deployment:tr('Suivre le déploiement')+' · '+localeNames[state.deploymentLanguage || 'fr'], ...localeNames},
          state.usesDeploymentLanguage ? 'deployment' : state.defaultInterfaceLanguage)}
        <small>${tr('Langue du déploiement')} · <code>LECTIVANE_DEFAULT_LANGUAGE</code></small>
        <small>Ce choix s’applique à la page de connexion et aux comptes qui suivent la langue du serveur. Chacun peut choisir une autre langue dans son profil.</small>
        ${submit(tr('Enregistrer'),'Check')}
      </form>`);
      break;
    case 'settings':
      settings();
      break;
    case 'recentMore':
      recentLimit=Number(id)+24;
      expanded.add('recent');
      render();
      box.querySelectorAll('#titles-recent .cardFace')[Number(id)]?.focus({preventScroll:true});
      break;
    case 'expandSection':
      if(id==='recent') recentLimit=24;
      if (expanded.has(id)) expanded.delete(id);
      else expanded.add(id);
      render();
      box.querySelector('.expandSection[data-id="' + id + '"]')?.focus({ preventScroll: true });
      break;
    case 'discovery':
    case 'defaultDiscovery':
      openDialog(
        a === 'discovery' ? tr('Découverte et langue') : tr('Accueil par défaut du serveur'),
        discoveryForm(state, a === 'defaultDiscovery'),
        true
      );
      if(a==='defaultDiscovery') drawSelection(modal.querySelector('form'));
      break;
    case 'refreshRanking':
      await loadSelection(el.form,true);
      break;
    case 'moveUp':
    case 'moveDown':
      moveRow(el, a === 'moveUp');
      break;
    case 'resetDiscovery':
      await savePreferences({ layout: null }, el.form.dataset.scope);
      toast(tr('Présentation par défaut rétablie'));
      break;
    case 'refreshDiscovery':
      await api('discovery/refresh', {});
      await refresh();
      toast(tr('Actualisation des classements lancée'));
      break;
    case 'login':
      login();
      break;
    case 'logout':
      await mutate('logout', {}, tr('Vous êtes déconnecté.'));
      break;
    case 'profile':
      profile();
      break;
    case 'closeAccount':
      openDialog(tr('Supprimer mon compte'), removalForm(state));
      break;
    case 'security':
      return securityPanel({modal,openDialog,api});
    case 'changePass':
      openDialog(
        tr('Changer de mot de passe'),
        `<form data-form="password">${passwordField('current', tr('Mot de passe actuel'), true)}${passwordField('password', tr('Nouveau mot de passe'))}${submit(tr('Enregistrer'))}</form>`
      );
      break;
    case 'personalMail':
    case 'personal':
      openDialog(tr('Personnaliser mon profil'), personalForm(state), true);
      if (a === 'personalMail') modal.querySelector('[name="address"]').focus();
      break;
    case 'rename':
      openDialog(
        tr('Changer mon identifiant'),
        localize`<p>Votre identifiant de connexion actuel est <b>${esc(state.user.name)}</b>. Vos favoris et demandes seront conservés. Les autres sessions seront fermées.</p><form data-form="rename">${field('name', tr('Nouvel identifiant'), 'text', state.user.name, 'minlength="2" maxlength="50" autocomplete="username" required')}${passwordField('current', tr('Mot de passe actuel'), true)}${submit(tr('Modifier mon identifiant'), 'Check')}</form>`
      );
      break;
    case 'notifications':
      activityFilter = 'all';
      activityLimit = 12;
      openDialog(tr('Activité récente'), '<div id="activityContent"></div>', true);
      updateActivity();
      break;
    case 'activityFilter':
      activityFilter = id;
      activityLimit = 12;
      updateActivity();
      break;
    case 'moreActivity':
      activityLimit += 12;
      updateActivity();
      break;
    case 'readAll': {
      const seen = [...state.requests, ...state.issues, ...(state.community?.deliveries||[]).filter(d=>d.notify)].reduce((n, r) => Math.max(n, lastUpdate(r)), 0);
      if (seen) {
        await api('activity/read', { seen });
        state.profile.seen = seen;
        updateActivity();
      }
      break;
    }
    case 'activityItem': {
      const r = task(id);
      if (!r) break;
      navigate(['pending', 'rejected', 'cancelled'].includes(r.status) ? 'requests' : 'queue');
      const item = $(`[data-task="${r.id}"]`);
      item?.classList.add('focused');
      item?.focus({ preventScroll: true });
      item?.scrollIntoView({ block: 'center' });
      break;
    }
    case 'detail':
      details(b, f);
      break;
    case 'findArtwork':
      await searchArtwork(el.form,api);
      break;
    case 'useOpenverse':
      el.form.elements.artProvider.value='openverse';
      updateArtwork(el.form,'artProvider');
      await searchArtwork(el.form,api);
      break;
    case 'stepArt':
      await stepArtwork(el.form, Number(el.dataset.step));
      break;
    case 'frameArt':
      el.form.querySelector('.artWeb').open=false;
      el.form.elements.focusX.focus({preventScroll:true});
      el.form.querySelector('.artPreview').scrollIntoView({block:'start'});
      break;
    case 'pickArtwork':
      await selectArtwork(el.form,el.dataset.token);
      break;
    case 'searchArtBook':
    case 'editArt': {
      const draft=el.closest('.featureSettings') ? {form:el.form,scroll:modal.scrollTop} : null;
      if ((draft?.form.elements.highlightProvider.value ?? state.highlights?.source)==='local') return;
      const back=draft?button('backArt',tr('Retour aux réglages'),'ArrowLeft','link'):'';
      openDialog(tr('Modifier la une'),back+artworkForm(b,state.highlights),true);
      if (a==='searchArtBook') {
        modal.querySelector('.artWeb').open=true;
        const field=modal.querySelector('[name="artQuery"]');
        field.focus();
        field.select();
      }
      modal.querySelector('form').draft=draft;
      break;
    }
    case 'backArt':
      restoreDiscovery(modal.querySelector('form').draft);
      break;
    case 'removeArt': {
      const draft=el.form.draft;
      openDialog(tr('Retirer ce fond ?'),localize`<p>La fiche de « ${esc(b.title)} » et sa couverture seront conservées.</p>
        <form data-form="removeArt" ${dataId(id)}>${submit(tr('Retirer le fond'),'Check')}</form>`);
      modal.querySelector('form').draft=draft;
      break;
    }
    case 'reportIssue':
      openDialog(tr('Signaler un problème'), reportForm(state, b, f, copies(b, f)));
      break;
    case 'issue':
      await openIssue(id);
      break;
    case 'archiveIssue': {
      const item=issueById(id);
      if (!item?.delegated || item.status!=='resolved') return toast(tr('Ce signalement est indisponible.'));
      openDialog(item.purgeAt?tr('Restaurer le signalement'):tr('Archiver le signalement'), issueArchiveForm(item));
      break;
    }
    case 'shelfTab':
      if(!shelfAccessible(id))return;
      shelfTab=id;
      limit=60;
      render();
      break;
    case 'reading':
    case 'watchBook': {
      if(!state.user || !b)return;
      const watching=a==='watchBook';
      const remove=watching ? !!el.dataset.remove : el.getAttribute('aria-pressed')==='true';
      if(watching && !remove && !state.mail?.enabled)return toast(tr('L’administrateur doit activer l’envoi par mail.'));
      if(watching && !remove && !state.mail?.address){
        openDialog(tr('Recevoir une alerte'),localize`<p>Ajoutez votre adresse e-mail personnelle pour recevoir une alerte de disponibilité. Votre adresse de liseuse reste réservée aux livres.</p>${button('personalMail',tr('Ajouter mon adresse'),'Mail','primary')}`);
        return;
      }
      const version=dialogVersion;
      await api(watching?'availability':'shelf',watching?{id,format:f,remove}:{id,state:remove?'remove':el.dataset.state});
      await refresh();
      if(modal.open && dialogVersion===version && el.isConnected) {
        const tools=el.closest('.readerTools');
        if(watching && owned(b,f))details(b,f);
        else tools.outerHTML=readerActions(state, b, f, owned(b, f));
      }
      toast(watching?(remove?tr('Alerte arrêtée'):tr('Vous recevrez un e-mail dès que ce format sera en bibliothèque.')):(remove?tr('Statut de lecture retiré'):el.dataset.state==='read'?tr('Marqué comme lu'):tr('Ajouté à vos livres à lire')));
      break;
    }
    case 'favorite': {
      if (!state.user) return login(() => details(b));
      const remove = favorite(b);
      await api('favorites', { id, remove });
      await refresh();
      if (modal.open && el.isConnected && el.classList.contains('detailFavorite')) {
        el.outerHTML=favButton(b,'detailFavorite');
        modal.querySelector('.detailFavorite')?.focus({preventScroll:true});
      }
      toast(remove ? tr('Retiré des favoris') : tr('Ajouté aux favoris'));
      break;
    }
    case 'request':
      request(b, f);
      break;
    case 'manual':
      newRequest();
      break;
    case 'mark':
    case 'unmark': {
      if (!state.user) return login(() => details(b, f));
      const remove = a === 'unmark';
      await api('library', { id: remove ? ownCopy(b, f).book.id : id, format: f, remove });
      await refresh();
      details(b, f);
      toast(remove ? tr('Mention retirée dans Lectivane · Aucun fichier supprimé') : tr('Bibliothèque mise à jour'));
      break;
    }
    case 'importReaders':
      openDialog(tr('Importer des utilisateurs'), importSources(state), true);
      break;
    case 'librariesForReaders':
      navigate('services','libraries');
      break;
    case 'loadReaders': {
      const source=directoryServer(state,id);
      openDialog(tr('Accéder à la liste des utilisateurs'),credentialsForm(source),true);
      break;
    }
    case 'newUser':
      openDialog(
        tr('Ajouter un compte'),
        `<form data-form="users"><div class="fieldGrid">${username()}${passwordField()}</div>${accountRoleFields(state)}${approvalFields({},true,!!state.community?.owner)}${submit(tr('Créer le compte'))}</form>`, true
      );
      break;
    case 'editUser': {
      const u = state.users.find((u) => u.id === Number(id));
      openDialog(
        u.name,
        localize`<form data-form="editUser" ${dataId(id)}>${field('password',tr('Nouveau mot de passe'),'password','','required autocomplete="new-password" minlength="10" maxlength="256"')}<small>Enregistrer ces changements fermera les sessions actuelles du compte.</small>${submit(tr('Enregistrer'))}</form>${resetByMailForm(u,state.mail)}`
      );
      break;
    }
    case 'singleSignOn': {
      const { url } = await api('oidc/start', {});
      location.assign(url);
      break;
    }
    case 'linkAccount': {
      const unlink = state.user.oidcManaged === 0;
      openDialog(
        unlink ? tr('Dissocier mon identité OIDC') : tr('Associer mon identité OIDC'),
        `<p>${unlink ? tr('Les sessions OIDC de ce compte seront fermées.') : tr('Confirmez votre mot de passe local, puis connectez-vous à votre fournisseur pour conserver votre bibliothèque et vos demandes.')}</p>
        <form data-form="${unlink ? 'unlink' : 'link'}">${passwordField('password', tr('Mot de passe actuel'), true)}${submit(unlink ? tr('Dissocier') : tr('Continuer'), 'ShieldCheck')}</form>`
      );
      break;
    }
    case 'coverCache':
    case 'coverPreview': {
      const current = dialogVersion, preview = a === 'coverPreview';
      const snapshot = await api('cover-cache', {action:'preview'});
      if (current !== dialogVersion || preview && !modal.open) break;
      openDialog(preview ? tr('Vider le cache des jaquettes ?') : tr('Cache des jaquettes'),
        preview ? cachePreview(snapshot) : cachePanel(snapshot));
      break;
    }
    case 'oidc':
      openDialog('OpenID Connect', oidcForm(state.oidc), true, 'oidc');
      break;
    case 'smtp':
      openDialog(tr('Envoi par mail'), smtpForm(state.mail), true, 'smtp');
      break;
    case 'mailTemplate':
      openDialog(tr('Modèle du mail'), mailEditor(state.mailTemplate), true);
      modal.classList.add('mailEditor');
      previewEditor(modal.querySelector('form'),api);
      break;
    case 'restoreMail':
      for (const [k,v] of Object.entries(state.mailTemplate.defaults)) el.form.elements[k].value = v;
      el.form.dispatchEvent(new Event('input'));
      break;
    case 'emailBook':
      openDialog(tr('Envoi par mail'), mailForm(task(id), state));
      break;
    case 'sampleMail':
    case 'testConnection': {
      const form = el.form;
      const sample = el.dataset.action === 'sampleMail';
      if (sample && form.dataset.form !== 'smtp') break;
      if (form.dataset.form === 'smtp') validateSmtpHost(form, true);
      if (!form.reportValidity()) break;
      const name = form.dataset.form,
        output = $('#testResult');
      $('#formError').textContent = '';
      const selectedClient = form.elements.client?.value;
      output.textContent = sample ? tr('Envoi du mail de test…') : tr('Connexion en cours…');
      try {
        const result = await api(sample ? 'smtp/sample' : name === 'torrent' ? 'test/torrent' : name === 'service' && form.dataset.id==='comicvine' ? 'test/comicvine' : name, {
          ...settingsPayload(form),
          ...(sample ? { sampleAddress: state.mail.address } : {}),
          test: true,
        });
        if (!form.isConnected || selectedClient !== form.elements.client?.value) break;
        output.textContent = tr(result.message);
        if (name === 'torrent' && result.suggestedPrefix && !form.elements.prefix.value.trim()) {
          form.elements.prefix.value = result.suggestedPrefix;
          output.textContent += tr(' Chemin du client proposé dans le formulaire.');
        }
        if (result.folderCheck) {
          const note = document.createElement('small');
          note.className = result.folderReady ? 'folderStatus' : 'folderStatus authorCaution';
          note.textContent = (result.folderReady ? '' : tr('Import et envoi à vérifier. ')) + result.folderCheck;
          output.append(note);
        }
      } catch (e) {
        output.textContent = '';
        if (form.isConnected) throw e;
      }
      break;
    }
    case 'destination': {
      const c=state.destinations.find(c=>c.id===id);
      const config=state.services.find(s=>s.id===id)?.config||{};
      openDialog(tr('Classement et destinations'),destinationForm(c,config.url,state.classification,
        inventoryOptions(id,config),draftSimulation(state)),true,id,true);
      initializeRouting(modal.querySelector('form[data-form="destination"]'),config,c.folder);
      if(el.dataset.importHelp) modal.querySelector('.importSettings').open=true;
      break;
    }
    case 'inventoryChoices':
      await inventoryChoices(el.form);
      break;
    case 'testLibrary': {
      const form = el.form;
      completeAddresses(form);
      $('#formError').textContent = '';
      const result = $('#testResult');
      result.textContent = tr('Vérification du catalogue…');
      const values = Object.fromEntries(new FormData(form));
      try {
        const report = await api('test/library/' + id, values);
        if (form.isConnected && result.textContent) {
          refreshLibraryPicker(form,report);
          result.textContent = report.message;
          result.scrollIntoView({ block: 'nearest' });
        }
      } catch (e) {
        if (form.isConnected && result.textContent) {
          result.textContent = '';
          throw e;
        }
      }
      break;
    }
    case 'testDestination':
      await testDestination(el.form);
      break;
    case 'pickTorrent': {
      const r=task(id);
      if(!canKeepTorrentFile(state,r)) return;
      const title=r.status==='done'?tr('Choisir le fichier du tome'):tr('Vérifier le tome');
      openDialog(title,localize('<p role="status">Lecture des fichiers terminés dans qBittorrent…</p>'));
      const version=dialogVersion;
      try {
        const {files}=await api('torrent/files?request='+r.id);
        if(modal.open && version===dialogVersion) openDialog(title,files.length?torrentChoiceForm(r,files):
          localize('<p>Aucun fichier terminé ne correspond au numéro demandé. Vous pouvez rechercher une autre source.</p>')+button('choose',tr('Choisir la source'),'Search','',dataId(id)),true);
      } catch(err) {
        if(modal.open && version===dialogVersion) openDialog(title,'<p>'+esc(err.message)+'</p>');
      }
      break;
    }
    case 'sendFile': {
      const r = task(id);
      const allowed = state.destinations.filter((c) => canSend(c, r));
      openDialog(
        tr('Importer un fichier'),
        localize`<p>${esc(r.book.title)} · ${printNames[r.category]||formatName[r.format]}</p>
        <form data-form="sendFile" ${dataId(id)}>
        ${select('target', tr('Destination'), Object.fromEntries(allowed.map((c) => [c.id, targets[c.id]])))}
        ${r.external && !r.filename ? externalFileField(r, state) : ''}
        <small>Avant une nouvelle tentative, vérifiez que le livre est absent du catalogue distant. Le téléchargement sera conservé.</small>
        ${submit(tr('Envoyer le fichier'), 'ArrowUpRight')}</form>`
      );
      break;
    }
    case 'storage': {
      openDialog(tr('Faire de la place'),localize`<p role="status">Vérification en cours…</p>`);
      const version=dialogVersion;
      const items=await api('library/space');
      if(version!==dialogVersion || !modal.open) return;
      openDialog(tr('Faire de la place'), spacePreview(items,state.serverManagers));
      const form=modal.querySelector('form');
      if(form) {form.candidates=items;spaceTotal(form);}
      return;
    }
    case 'archiveLabels':
      openDialog(tr('Classer les archives'), archiveForm(state),true);
      break;
    case 'classification':
      openDialog(tr('Classement des demandes'),classificationForm(state.classification),true);
      break;
    case 'classify': {
      const r=task(id), rules=state.users.find(u=>u.id===r.user_id)?.rules;
      const options=Object.fromEntries(Object.entries(printNames).filter(([k])=>permission(rules,k)!=='deny'));
      openDialog(tr('Classer la demande'),`<form data-form="classify" ${dataId(id)}>
        <h3>${esc(r.book.title)}</h3><small>${esc(r.book.author)} · ${esc(r.name)}</small>
        ${r.chosenLabel||r.proposal?`<small>${esc(r.chosenLabel||r.proposal)}</small>`:''}
        <input type="hidden" name="updated" value="${r.updated}">
        ${select('category',tr('Type de livre'),{'':tr('Choisir un type'),...options},r.category==='review'?'':r.category,true)}
        <small>${r.status==='done'?tr('Les imports et l’envoi par mail prévus seront lancés dès la confirmation.'):tr('Ce choix s’applique uniquement à cette demande. Vous pourrez ensuite valider le fichier.')}</small>
        ${submit(tr('Confirmer le classement'),'Check')}</form>`);
      break;
    }
    case 'webhook':
      openDialog(tr('Notifications'), webhookForm(state.webhook), true, 'webhook');
      break;
    case 'scheduler':
      openDialog(
        tr('Réglages de la file'),
        localize`<form data-form="scheduler">
        <label class="check"><input type="checkbox" name="paused" ${state.paused ? 'checked' : ''}> Suspendre les nouveaux transferts</label>
        <small>Les transferts en cours, les imports et le suivi des clients externes continuent.</small>
        ${field('parallel', tr('Transferts Web, IRC et Webshare simultanés'), 'number', state.scheduler.parallel, 'required min="1" max="8"')}
        ${submit(tr('Enregistrer'), 'Check')}</form>`
      );
      break;
    case 'policy':
    case 'manage-account':
      return openAccountCenter(state,Number(id),el.dataset.section||'requests',{api,openDialog,modal,refresh,toast,report});
    case 'author':
      navigate('browse');
      searchInput.value = b.author;
      await runSearch();
      break;
    case 'searchTab':
      if (id === 'files') {
        if (!fileView) await findFiles();
      } else if (fileView) {
        stopFileSearch();
        if (query !== searchInput.value.trim()) await runSearch();
        else { shell(); render(); }
      }
      break;
    case 'fileScope':
      if (fileView && fileView.scope !== id) await findFiles(id);
      break;
    case 'searchFiles':
      if (fileView) await findFiles(fileView.scope);
      break;
    case 'editQuery':
      searchInput.focus();
      searchInput.select();
      break;
    case 'resetOffers':
      filterFileList(el, true);
      break;
    case 'reviewFile':
      if (fileView?.result) confirmOffer(ticket, null, false, fileView.result);
      break;
    case 'files':
      if (!state.user) return login();
      await bookFiles(b, f);
      break;
    case 'chooseFile':
      confirmOffer(ticket);
      break;
    case 'acceptOffer':
      confirmOffer('', task(id), true);
      break;
    case 'service':
      editService(id);
      break;
    case 'deferImport':
    case 'cancelDeferred': {
      const cancel=a==='cancelDeferred';
      await mutate('imports/'+el.dataset.target,{request:id,afterSync:!cancel,cancelAfterSync:cancel},
        cancel?tr('Reprise annulée'):tr('Import prévu après la prochaine synchronisation réussie'));
      break;
    }
    case 'scanGrimmory': {
      toast(tr('Demande d’analyse du dossier dans Grimmory…'));
      try {
        const result = await api('grimmory/refresh', { request:id });
        toast(tr(result.message));
      } finally {
        await refresh();
      }
      break;
    }
    case 'sync': {
      toast(tr('Lecture du catalogue en cours…'));
      const { count } = await api('sync/' + id, {});
      await refresh();
      toast(`${count.toLocaleString(uiLocale)} ${count > 1 ? tr('titres synchronisés') : tr('titre synchronisé')}`);
      break;
    }
    case 'choose':
      choose(task(id));
      break;
    case 'pick':
      confirmOffer(ticket, task(id));
      break;
    case 'backToFiles':
      backToFiles();
      break;
    case 'zoomJacket':
      $('#coverZoom').showModal();
      break;
    case 'closeJacket':
      $('#coverZoom').close();
      break;
    case 'refineFiles': {
      const input = $('#sourceSearch input[name="q"]');
      input.focus();
      input.select();
      break;
    }
    case 'deleteRequest': {
      const request = task(id);
      if (!request?.canDelete) {
        await refresh();
        return toast(tr('Cette demande a changé. Vérifiez son état.'));
      }
      const { book, status, format, name, created, updated } = request;
      openDialog(
        tr('Supprimer cette demande ?'),
        localize`<div class="removeSummary"><span class="thumb">${cover(book, format)}</span>
          <div><strong>${esc(book.title)}</strong><p>${esc(book.author)} · ${formatName[format]}</p>
          <p>${esc(name)} · ${date(created)}</p><span class="status ${status}">${esc(statusLabel[status])}</span></div></div>
        <p>Cette demande disparaîtra définitivement des demandes et de l’activité de tous les comptes concernés. Les fichiers et les livres en bibliothèque seront conservés.</p>
        ${request.filename || request.external ? localize('<p>Vous perdrez l’accès aux actions de récupération, d’import et d’envoi depuis cette demande.</p>') : ''}
        <form data-form="delete" ${dataId(id)}>
          <input type="hidden" name="status" value="${esc(status)}">
          <input type="hidden" name="updated" value="${esc(updated)}">
          <div class="actions">${button('close',tr('Conserver'),'','','autofocus')}
            <button type="submit" class="btn confirmRemoval">${icon('Trash2',18)} Supprimer</button></div>
        </form>`
      );
      break;
    }
    case 'reject':
      openDialog(
        tr('Refuser la demande'),
        `<p>${esc(task(id).book.title)}</p><form data-form="reject" ${dataId(id)}>${field('reason', 'Motif (facultatif)', 'text', '', 'maxlength="500"')}${submit(tr('Confirmer le refus'))}</form>`
      );
      break;
    case 'reselect':
    case 'approve':
      await requestAction(id, a);
      break;
    case 'recover': {
      const request = task(id);
      openDialog(
        tr('Reprendre le suivi ?'),
        localize`<p><b>${esc(request.book.title)}</b> · ${formatName[request.format]}</p>
        <p>Lectivane cherchera ce transfert dans ${request.torrentClient === 'transmission' ? 'Transmission' : 'qBittorrent'} sans envoyer de nouveau torrent. Si le transfert est terminé, les imports et envois automatiques configurés pourront démarrer.</p>
        <form data-form="recover" ${dataId(id)}><input type="hidden" name="updated" value="${esc(request.updated)}">${submit(tr('Reprendre le suivi'), 'Link2')}</form>`
      );
      break;
    }
    case 'complete':
    case 'cancel':
    case 'retry': {
      const label = {
        complete: tr('Marquer comme obtenu'),
        cancel: tr('Annuler la demande'),
        retry: tr('Relancer le transfert'),
      }[a];
      openDialog(
        label,
        `<p>${esc(task(id).book.title)} · ${formatName[task(id).format]}</p>
      ${a === 'retry' ? localize('<p>Vérifiez que le client externe n’a pas déjà récupéré ce titre.</p>') : ''}
      <form data-form="${a}" ${dataId(id)}>${submit(label)}</form>`
      );
      break;
    }
  }
}

async function submitForm(form, submitter) {
  completeAddresses(form);
  const { form: action, id, format: chosen } = form.dataset;
  const data = action==='service' ? settingsPayload(form) : Object.fromEntries(new FormData(form));
  if(action==='inbox-decision') return mutate('community/decisions',form.decision,form.decision.accept?tr('Import demandé après contrôle des doublons.'):tr('Sélection ignorée.'));
  if(action?.startsWith('cm-')){
    const saved=await communitySubmit(form,submitter,state,{api,mutate,refresh,toast,modal});
    if(saved && action==='cm-receive' && form.dataset.book && books.has(form.dataset.book))
      details(books.get(form.dataset.book),chosen);
    return;
  }
  if (action === 'request' || action === 'selectOffer') data.mail = !!form.elements.mail?.checked;
  if (action==='selectOffer' || action==='start') data.acknowledge=!!form.elements.acknowledge?.checked;
  if (action === 'request' && !id) data.searchConfirmed = !!form.elements.searchConfirmed?.checked;
  switch (action) {
    case 'mcp-lookup': {
      const version=dialogVersion;
      const online=form.elements.online.checked;
      await api('mcp/access',{mode:'lookup',online});
      await refresh();
      if(version===dialogVersion && modal.open) showConnector(state.mcp,{modal,openDialog},'',0);
      toast(tr('Accès mis à jour. La clé reste la même.'));
      return;
    }
    case 'mcp-access': {
      const version=dialogVersion;
      const online=state.mcp.enabled ? state.mcp.online : !!form.elements.online?.checked;
      const result=await api('mcp/access',{mode:data.mode,online});
      if(version===dialogVersion && modal.open) showConnector({...state.mcp,enabled:true,proposals:data.mode==='propose',online},{modal,openDialog},result.key);
      await refresh();
      return;
    }
    case 'simulate':
      await simulateRouting(form);
      return;
    case 'uploadArt':
    case 'removeArt': {
      const version=dialogVersion, remove=action==='removeArt';
      const payload=remove?{id,remove:true}:await artworkPayload(form,id);
      if(version!==dialogVersion || !modal.open) return;
      await api('highlights',payload);
      await refresh();
      if (version===dialogVersion && modal.open) {
        if(form.draft) restoreDiscovery(form.draft);
        else modal.close();
      }
      toast(remove?tr('Fond retiré'):tr('Personnalisation enregistrée'));
      break;
    }
    case 'seriesBatch': {
      const job = await api('series/batch',{});
      modal.close();
      await watchSeriesBatch(job);
      break;
    }
    case 'seriesMerge':
    case 'seriesUndo': {
      const remove=action==='seriesUndo';
      await api('series/merge',{...data,target:id,remove});
      modal.close();
      await loadSeries();
      toast(remove?tr('Séries dissociées'):tr('Séries fusionnées'));
      break;
    }
    case 'editionYear':
    case 'confirmEdition': {
      const {origin,format,revision}=form.dataset;
      editableCopy(form.dataset);
      const decision=action==='editionYear'?{action:'year',year:data.year}:form.decision;
      await mutate('library/edition',{origin,id,format,revision,...decision},decision.action==='restore'?tr('Fiche d’origine restaurée'):tr('Édition corrigée dans Lectivane'));
      break;
    }
    case 'volumeLookup':
      await lookupVolume(form,true);
      break;
    case 'seriesSave':
    case 'seriesReset': {
      const remove = action === 'seriesReset';
      const result = await api('series',{...data,bookId:id,remove});
      modal.close();
      seriesOptions.id = remove ? '' : result.id;
      seriesOptions.onlyMissing = false;
      await refresh();
      if (route !== 'series') navigate('series');
      toast(remove ? tr('Réglages manuels retirés') : tr('Série enregistrée'));
      break;
    }
    case 'seriesRequest': {
      const numbers = new FormData(form).getAll('numbers');
      const result = await api('series/request',{id,format:chosen,category:data.category,numbers,note:data.note,mail:!!data.mail,mailAddress:data.mailAddress});
      modal.close();
      await refresh();
      const n = result.created;
      toast((n>1 ? n+tr(' demandes créées') : n===1 ? tr('Une demande créée') : tr('Aucune nouvelle demande')) +
        (result.skipped ? ' · '+result.skipped+tr(' déjà en bibliothèque ou demandés') : ''));
      break;
    }
    case 'reportIssue': {
      const b = books.get(id);
      const option = issueOptions(state, b, chosen, copies(b, chosen)).find(o => o.origin === data.origin);
      if (!option) throw new Error(tr('Cet exemplaire a changé. Rouvrez la fiche du livre.'));
      if (option.existing) return openIssue(option.existing.id);
      const version = dialogVersion;
      const created = await api('issues', { ...data, book: option.id, format: chosen });
      await refresh();
      if (modal.open && version === dialogVersion) await openIssue(created.id);
      toast(tr('Signalement enregistré'));
      break;
    }
    case 'issueArchive': {
      const action=form.dataset.op;
      await mutate('issues/'+id,{action,updated:form.dataset.updated},
        action==='archive'?tr('Signalement archivé pour 30 jours'):tr('Signalement restauré dans « Résolus »'));
      break;
    }
    case 'issue': {
      if (form.dataset.sending || !form.dataset.updated) return;
      form.dataset.sending = '1';
      try {
        await api('issues/' + id, { message: data.message, updated: form.dataset.updated,
          status: submitter?.dataset.status || '' });
        if (form.elements.message.value === data.message) form.elements.message.value = '';
        await refresh();
        toast(tr('Suivi mis à jour'));
      } finally {
        delete form.dataset.sending;
      }
      break;
    }
    case 'interfaceDefault':
      await mutate('interface/default', { language: data.language }, tr('Langue du serveur enregistrée'));
      break;
    case 'profile':
      await mutate('profile', { ...profilePayload(form,data), automatic: !!data.automatic, useDisplayForLogin: !!data.useDisplayForLogin },
        data.useDisplayForLogin ? tr('Identifiant de connexion modifié') : tr('Préférences enregistrées'));
      break;
    case 'rename':
      await mutate('rename', data, tr('Identifiant de connexion modifié'));
      break;
    case 'resetByMail': {
      const edit = modal.querySelector('[data-form="editUser"]');
      if (edit.elements.password.value)
        throw new Error(tr('Enregistrez ou annulez les modifications du compte avant l’envoi.'));
      await api('reset-by-mail/' + id, { mailAddress: data.mailAddress });
      if (form.isConnected) modal.close();
      toast(tr('Mot de passe provisoire envoyé à ') + data.mailAddress);
      break;
    }
    case 'completeReset': {
      if (data.password !== data.confirm) throw new Error(tr('Les mots de passe ne sont pas identiques.'));
      const credentials = passwordResets.get(form);
      await api('password/reset', { ...credentials, password: data.password });
      passwordResets.delete(form);
      if (form.isConnected && modal.open) {
        login(afterLogin);
        modal.querySelector('[name="name"]').value = credentials.name;
        modal.querySelector('[name="password"]').focus();
      }
      toast(tr('Mot de passe enregistré. Reconnectez-vous.'));
      break;
    }
    case 'login':
    case 'setup': {
      const cb = afterLogin;
      afterLogin = null;
      try {
        const result = await api(action, data);
        if(result.mfa){location.assign('/connexion?mfa=1');return}
        if (result.changeRequired) {
          afterLogin = cb;
          if (!form.isConnected || !modal.open) return;
          form.elements.password.value = '';
          openDialog(tr('Nouveau mot de passe'), localize`<p>Choisissez un mot de passe personnel pour ${esc(data.name)}. Vos sessions précédentes seront fermées.</p>
            <form data-form="completeReset">
            ${passwordField('password',tr('Nouveau mot de passe'))}
            ${passwordField('confirm',tr('Confirmer le mot de passe'))}
            ${submit(tr('Enregistrer le mot de passe'),'Check')}</form>`);
          passwordResets.set(modal.querySelector('form'), { name: data.name, token: data.password });
          modal.querySelector('[name="password"]').focus();
          return;
        }
      } catch (e) {
        afterLogin = cb;
        if(e.status===401 && data.loginProvider==='auto' && form.isConnected) form.querySelector('.loginChoice').open=true;
        throw e;
      }
      modal.close();
      await refresh();
      if (cb) cb();
      else toast(action === 'setup' ? tr('Compte administrateur créé') : tr('Connexion réussie'));
      break;
    }
    case 'fileFilters':
      if (data.language && data.language !== readingLanguage()) {
        await savePreferences({language: data.language});
      } else modal.close();
      await findFiles(data.scope);
      break;
    case 'filters':
      format = data.format;
      limit = 48;
      genre = data.genre;
      sorting = data.sort;
      available = !!data.available;
      if (data.language && data.language !== readingLanguage()) {
        const searching = route === 'browse' && !!query;
        await savePreferences({ language: data.language });
        toast(tr('Langue des éditions enregistrée'));
        if (searching) break;
      }
      modal.close();
      if (['library', 'favorites'].includes(route)) {
        shell();
        render();
      } else await runSearch();
      break;
    case 'discovery':
      if (form.waiting && form.elements.showHighlights?.checked) throw new Error(tr('Attendez la fin de l’actualisation.'));
      await savePreferences(formPreferences(form, state), form.dataset.scope);
      toast(tr('Préférences enregistrées'));
      break;
    case 'request':
      if (id) {
        data.id = id;
        data.format = chosen;
      }
      await mutate(
        'requests',
        data,
        tr('Demande enregistrée')
      );
      navigate('requests');
      break;
    case 'deleteAccount':
      form.elements.current.value='';
      await mutate('account/delete', { current:data.current, confirm:!!data.confirm }, tr('Votre compte a été supprimé.'));
      break;
    case 'password':
      await mutate('password', data, tr('Mot de passe mis à jour'));
      break;
    case 'previewReaders': {
      const version=dialogVersion;
      const source=directoryServer(state,id);
      if (!source?.directoryServer || source.directoryServer!==form.dataset.server) {
        form.elements.password.value='';
        throw new Error(tr('La connexion a changé. Rouvrez l’import pour vérifier le serveur.'));
      }
      const preview=api('account-import/preview',{...data,provider:id,server:source.directoryServer});
      form.elements.password.value='';
      delete data.password;
      const result=await preview;
      if(version!==dialogVersion || !modal.open) return;
      openDialog(tr('Choisir les lecteurs à importer'),selectionForm(source,result),true);
      bindSelection(modal.querySelector('.accountSelection'));
      break;
    }
    case 'confirmReaders': {
      const version=dialogVersion;
      const keys=new FormData(form).getAll('readerKey');
      const {added,existing}=await api('account-import/confirm',{token:form.dataset.token,keys});
      const showImported = modal.open && version===dialogVersion;
      if(showImported) modal.close();
      await refresh();
      if(showImported && route==='services' && !modal.open && version===dialogVersion) navigate('users');
      if(showImported && route==='users' && $('#directorySource')){
        $('#directorySource').value=id;
        $('#directorySearch').value='';
        $('#directorySource').dispatchEvent(new Event('change'));
      }
      toast(added+' profil'+(added>1?tr('s importés'):tr(' importé'))+(existing?' · '+existing+tr(' déjà présent')+(existing>1?'s':''):''));
      break;
    }
    case 'users':
      await mutate('users', accountPayload(data), tr('Compte créé'));
      break;
    case 'editUser':
      await mutate('users/' + id, { password:data.password }, tr('Compte mis à jour'));
      break;
    case 'mailTemplate':
      await mutate('smtp/template',data,tr('Modèle de mail enregistré'));
      break;
    case 'coverRetention':
      await mutate('cover-cache', {action:'save', days:Number(data.days)}, tr('Durée de conservation enregistrée'));
      break;
    case 'coverClear': {
      const current = dialogVersion;
      const result = await api('cover-cache', {action:'clear',through:Number(data.through),confirm:true});
      if (current===dialogVersion && modal.open) openDialog(tr('Cache des jaquettes'), cacheResult(result));
      break;
    }
    case 'oidc':
    case 'smtp':
    case 'torrent':
      await mutate(
        action === 'torrent' ? 'services/torrent' : action,
        settingsPayload(form),
        tr('Connexion enregistrée')
      );
      break;
    case 'link': {
      const { url } = await api('oidc/start', { link: true, password: data.password });
      location.assign(url);
      break;
    }
    case 'unlink':
      await mutate('oidc/unlink', data, tr('Identité dissociée'));
      break;
    case 'emailBook':
      await mutate('mail', { ...data, id, resend: !!data.resend }, tr('Envoi par mail ajouté à la file'));
      break;
    case 'keepTorrent': {
      if(!data.ref || form.getAttribute('aria-busy')==='true') return;
      form.setAttribute('aria-busy','true');
      const status=form.querySelector('[role=status]');
      status.textContent=tr('Copie et vérification du fichier en cours…');
      form.querySelector('fieldset').disabled=true;
      try {
        await mutate('torrent/keep',{request:id,ref:data.ref},tr('Fichier conservé dans Lectivane'));
      } finally {
        form.removeAttribute('aria-busy');
        form.querySelector('fieldset').disabled=false;
        status.textContent='';
      }
      break;
    }
    case 'sendFile':
      await mutate('imports/' + data.target, { request: id, file: data.file }, tr('Import en attente'));
      break;
    case 'destination': {
      const payload=routingPayload(form);
      if(payload.keepDestination && !payload.classification && !payload.inventory) {
        modal.close();
        toast(tr('Aucun changement à enregistrer'));
        break;
      }
      await mutate('imports/'+id,payload,tr('Classement et destinations enregistrés'));
      break;
    }
    case 'storage': return removeCopies(form,{api,refresh,modal,openDialog});
    case 'archiveLabels': {
      const labels={...state.archiveLabels};
      for (const {book} of state.library) if (book.archiveLegacyGroup) delete labels[book.archiveLegacyGroup];
      for (const [k,v] of Object.entries(data)) {
        if (v) labels[k]=v;
        else delete labels[k];
      }
      await mutate('archive-labels',{labels},tr('Catégories enregistrées'));
      break;
    }
    case 'classification':
      await mutate('classification',classificationData(form),tr('Classement enregistré'));
      break;
    case 'classify':
      await mutate('requests/'+id+'/classify',data,tr('Demande classée'));
      break;
    case 'webhook':
      await mutate(
        'webhook',
        {
          url: data.url,
          token: data.token,
          clearToken: !!data.clearToken,
          enabled: !!data.enabled,
          events: Object.keys(data).filter((k) => data[k] === 'on'),
        },
        tr('Notifications enregistrées')
      );
      break;
    case 'scheduler':
      await mutate('scheduler', { paused: !!data.paused, parallel: data.parallel }, tr('File mise à jour'));
      break;
    case 'bookFiles':
      await searchFiles(form);
      break;
    case 'selectOffer': {
      const result = await api('select', data);
      await refresh();
      navigate(result.direct ? 'queue' : 'requests');
      toast(result.direct ? tr('Transfert en file') : tr('Fichier proposé à l’administrateur'));
      break;
    }
    case 'service':
      if (data.syncMinutes === 'custom') data.syncMinutes = data.customMinutes;
      delete data.customMinutes;
      await mutate('services/' + id, { ...data, syncNow: true }, tr('Connexion enregistrée'));
      break;
    case 'releases':
      await loadReleases(id, data.q);
      break;
    case 'start':
      if (!state.user.admin && !task(id).managerReview) {
        const result=await api('requests/'+id+'/choose',data);
        modal.close();
        await refresh();
        toast(result.direct?tr('Transfert en file'):tr('Fichier proposé à l’administrateur'));
        break;
      }
      if (data.proposal) data.proposal = true;
      await requestAction(id, task(id).status === 'pending' ? 'approve' : 'start', data);
      break;
    default:
      await requestAction(id, action, data);
  }
}
let swipe;
box.addEventListener('touchstart', (e) => {
  swipe = e.touches.length === 1 && e.target.closest('.hero') ? e.touches[0] : null;
}, { passive: true });
box.addEventListener('touchcancel', () => { swipe = null; });
box.addEventListener('touchend', (e) => {
  if (!swipe) return;
  const dx = e.changedTouches[0].clientX - swipe.clientX;
  const dy = e.changedTouches[0].clientY - swipe.clientY;
  swipe = null;
  if (Math.abs(dx) > Math.max(50, Math.abs(dy) * 1.6)) {
    $(dx < 0 ? '.slideBtns button:last-child' : '.slideBtns button:first-child')?.click();
  }
}, { passive: true });
box.addEventListener('toggle', (e) => {
  const menu = e.target;
  if (!menu.matches('.taskMore[open]')) return;
  const { top, bottom } = menu.getBoundingClientRect();
  const height = menu.querySelector('.taskOptions').offsetHeight + 10;
  menu.classList.toggle('above', bottom + height > window.innerHeight && top > height);
}, true);
document.addEventListener('focusin', (e) => {
  const menu = box.querySelector('.taskMore[open]');
  if (menu && !menu.contains(e.target)) menu.open = false;
});
document.addEventListener('click', async (e) => {
  const menu = box.querySelector('.taskMore[open]');
  if (menu && !e.target.closest('.taskMore summary')) {
    if (menu.contains(e.target)) menu.querySelector('summary').focus({ preventScroll: true });
    menu.open = false;
  }
  const el = e.target.closest('[data-action]');
  if (!el || el.disabled) return;
  el.disabled = true;
  try {
    await click(el);
  } catch (err) {
    report(err);
  } finally {
    el.disabled = false;
  }
});
modal.addEventListener('click', (e) => {
  if (e.target !== modal) return;
  const r = modal.getBoundingClientRect();
  if (e.clientX < r.left || e.clientX > r.right || e.clientY < r.top || e.clientY > r.bottom) modal.account ? modal.account.close() : modal.close();
});
modal.addEventListener('submit', async (e) => {
  e.preventDefault();
  $('#formError').textContent = '';
  const btn = e.submitter;
  if (btn) btn.disabled = true;
  try {
    await submitForm(e.target, btn);
  } catch (err) {
    report(err);
  } finally {
    if (btn) btn.disabled = false;
  }
});
modal.addEventListener('focusout', (e) => {
  if (e.target.matches('[data-library-address]')) e.target.value = completeLibraryURL(e.target.value);
});
function validateSmtpHost(form, testing = false) {
  const host = form.elements.host;
  const error = testing || form.elements.enabled.checked ? smtpHostError(host.value) : '';
  host.setCustomValidity(error);
  host.setAttribute('aria-invalid', String(!!error));
  $('#smtpHint').textContent =
    error || tr('Indiquez le nom d’hôte fourni par votre hébergeur, par exemple smtp.exemple.fr.');
}
modal.addEventListener('keydown', (e) => {
  if (e.target.closest('.artViewer, .artResults') && ['ArrowLeft','ArrowRight'].includes(e.key)) {
    e.preventDefault();
    if (!e.repeat) stepArtwork(e.target.closest('form'),e.key==='ArrowLeft'?-1:1)?.catch(report);
    return;
  }
  if(e.key==='Enter' && !e.isComposing && e.target.closest('.routingEditor .simulation') && e.target.matches('input')){
    e.preventDefault();
    e.target.form.querySelector('[data-action="simulateDraft"]').click();
    return;
  }
  if (e.key==='Enter' && e.target.name==='artQuery' && !e.isComposing) {
    e.preventDefault();
    const search=e.target.form.querySelector('[data-action="findArtwork"]');
    if (!search.hidden) search.click();
  }
});
modal.addEventListener('input', (e) => {
  if(e.target.form?.dataset.form==='keepTorrent') return filterTorrentChoices(e.target.form);
  const consent = e.target.form?.elements.searchConfirmed;
  if (consent && ['title','author','format','category'].includes(e.target.name)) consent.checked = false;

  if (e.target.form?.elements.allowLogin) updateReaderLogin(e.target.form);
  if(['cm-resource','cm-limits'].includes(e.target.form?.dataset.form))updateServicesForm(e.target.form);
  if (e.target.name==='scope' && e.target.form?.dataset.form==='cm-connection') {
    const {scope,syncMinutes,customMinutes}=e.target.form.elements;
    customMinutes.disabled=scope.value==='off'||syncMinutes.value!=='custom';
  }
  if(e.target.form?.dataset.form==='uploadArt') updateArtwork(e.target.form,e.target.name);
  if (e.target.form?.dataset.form === 'profile') preview(e.target.form, state.user);
  if (e.target.form?.dataset.form === 'smtp') {
    $('#formError').textContent = '';
    updateSender(e.target.form);
    validateSmtpHost(e.target.form);
  }
  if (['url', 'username', 'password', 'key'].includes(e.target.name)) {
    if(e.target.form?.dataset.form==='destination') redrawRoutes(e.target.form,undefined,true);
    refreshLibraryPicker(e.target.form);
    if (e.target.form?.dataset.form==='cm-connection') {
      e.target.form.checkId=null;
      e.target.form.querySelector('[data-check]').textContent='';
    }
  }
  if (e.target.form?.querySelector('[data-library-address]')) $('#formError').textContent = '';
  if (e.target.name === 'base' && $('#callbackUrl'))
    $('#callbackUrl').textContent = e.target.value.replace(/\/+$/, '') + '/api/oidc/callback';
  if ($('#testResult') && !e.target.closest('.routingEditor .simulation, .routingEditor .shelfOptions')) $('#testResult').textContent = '';
});
modal.addEventListener('change', (e) => {
  if(e.target.matches('.avatarUpload input[type=file]')) return preparePhoto(e.target,state.user).catch(report);
  if(e.target.form?.dataset.form==='storage') return spaceTotal(e.target.form);
  const input = e.target,
    fields = input.form?.elements;
  if (input.form?.dataset.form==='policy' && (Object.hasOwn(sourceLabel,input.name) || input.name==='delivery')) return updatePolicy(input.form);
  if (input.form?.dataset.form === 'cm-server' && input.name === 'provider') changeServerProvider(input);
  if (input.form?.dataset.form === 'users' && input.name === 'accountRole') {
    const manager = input.value === 'manager';
    input.form.querySelector('[data-reader-help]').hidden = manager;
    input.form.querySelector('[data-manager-help]').hidden = !manager;
    if (fields.quota) {
      fields.quota.disabled = !manager;
      fields.directLibraryAdd.disabled = !manager;
      input.form.querySelector('[data-manager-quota]').hidden = !manager;
    }
  }
  if(input.form?.dataset.form==='reportIssue' && input.name==='category')
    input.form.querySelector('[data-edition-hint]').hidden=input.value!=='edition';
  if (input.name === 'client' && input.form?.dataset.form === 'torrent') {
    changeTorrentClient(input.form);
    modal.querySelector('.modalHead .serviceLogo img').src = serviceLogoPath(torrentLogoId(input.value));
    $('#formError').textContent = '';
  }
  if (input.name === 'syncMinutes') changeSyncInterval(input);
  if(input.name==='showHighlights') {
    const options=input.form.querySelector('#highlightOptions');
    options.hidden=options.disabled=!input.checked;
    input.form.querySelector('#highlightHelp').textContent=highlightHelp(input.checked);
    if (input.checked) drawSelection(input.form);
  }
  if(input.name==='localBook'){
    fields.localSelection.value=JSON.stringify([...input.form.querySelectorAll('input[name="localBook"]:checked')].map(box=>box.value));
    drawSelection(input.form);
  }
  if(input.name==='highlightCount') drawSelection(input.form);
  if(['highlightProvider','highlightSource','highlightMode','autoArt'].includes(input.name)){
    if(input.name==='highlightProvider') input.form.querySelector('#chartFields').innerHTML=chartFields(input.value);
    loadSelection(input.form).catch(report);
  }
  if (input.name==='highlightProvider' && input.value==='feed') {
    fields.highlightURL.closest('details').open=true;
    fields.highlightURL.focus();
  }
  if (input.name==='picture') {
    $('#formError').textContent='';
    clearArtwork(input.form);
    previewArtwork(input).catch(report);
  }
  if (input.name==='loginProvider') {
    input.closest('details').querySelector('summary').textContent=input.value==='auto'?tr('Choisir mon compte'):'Compte · '+input.selectedOptions[0].textContent;
    input.form.elements.password.value='';
    input.form.elements.password.focus();
  }
  if (input.form?.dataset.form === 'seriesMerge') $('#mergePreview').innerHTML=previewMerge(seriesList,input.form);
  if (input.form?.dataset.form === 'seriesRequest' && ['numbers','checkAll'].includes(input.name)) checkVolumes(input);
  if (input.form?.dataset.form === 'seriesSave' && input.name === 'name') {
    const known = seriesList.find(s => norm(s.name) === norm(input.value));
    if (known) {
      fields.total.value = (known.metadata?.localTotal ?? known.total) || '';
      if (fields.reference) fields.reference.value = known.reference || '';
      fields.author.value = known.author || fields.author.value;
    }
  }
  if (input.name === 'format' && input.form?.dataset.form === 'request' && $('#manualMail'))
    $('#manualMail').innerHTML = requestMail(input.value);
  if (input.name === 'retrieval') {
    const shared = $('[data-retrieval="folder"]');
    shared.hidden = input.value === 'api';
    shared.open = input.value === 'folder';
    $('[data-retrieval="auto"]').hidden = input.value !== 'auto';
    $('[data-retrieval="api"]').hidden = input.value === 'folder';
    $('#testResult').textContent = '';
  }
  if (input.name === 'auth')
    modal
      .querySelectorAll('[data-auth]')
      .forEach((group) => (group.hidden = group.dataset.auth !== input.value));
  if (input.name === 'security') {
    $('#smtpLogin').hidden = input.value === 'relay';
    fields.port.value = { starttls: 587, tls: 465, relay: 25 }[input.value];
  }
  if (input.name === 'method') $('#oidcSecret').hidden = input.value === 'none';
  if(input.form?.dataset.form==='destination'){
    if(input.closest('[data-shelf-id]')) input.form.shelvesChanged=true;
    if(input.name==='mode') redrawRoutes(input.form);
    else updateRouting(input.form);
  }
  if(input.form?.dataset.form==='classification') updateRouting(input.form);
  if(input.name==='source' && $('#manualSource')) manualSource(input.value, task(input.form.dataset.id));
});
document.addEventListener(
  'error',
  (e) => {
    if (e.target.matches?.('.artPick img')) {
      const fallback=document.createElement('small');
      fallback.textContent=tr('Voir en grand');
      e.target.replaceWith(fallback);
    }
    if (e.target.matches?.('.generated img')) {
      const warning = $('#coverWarning');
      if(warning && box.contains(e.target) && e.target.getAttribute('src')?.startsWith('/api/covers/')) {
        const failed = Number(warning.dataset.failed||0)+1;
        warning.dataset.failed=String(failed);
        if(failed>=3) warning.hidden=false;
      }
      const { jacket }=e.target.dataset;
      if (jacket) { delete e.target.dataset.jacket; e.target.src=jacket; }
      else e.target.remove();
    }
  },
  true
);
document.addEventListener('keydown', (e) => {
  if (e.key === 'Escape') {
    document.body.classList.remove('menuOpen');
    const menu = box.querySelector('.taskMore[open]');
    if (menu) {
      menu.open = false;
      menu.querySelector('summary').focus();
    }
  }
  if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') {
    e.preventDefault();
    if (modal.account && modal.open) return;
    modal.close();
    if (manage[route]) navigate('browse');
    searchInput.focus();
    searchInput.select();
  }
});
$('#searchbar').addEventListener('submit', (e) => {
  e.preventDefault();
  (fileView ? findFiles(fileView.scope) : runSearch()).catch(report);
});
searchInput.addEventListener('input', () => {
  clearTimeout(debounce);
  if (fileView) {
    const q = searchInput.value.trim(), scope = fileView.scope;
    if (!q) return runSearch().catch(report);
    if (fileView.q === q) return;
    stopFileSearch();
    fileView = {scope, q};
    render();
    return;
  }
  activeSearch?.abort();
  searchId++;
  debounce = setTimeout(() => runSearch().catch(report), 430);
});
const narrow = matchMedia('(max-width: 580px)');
const searchHelp = () => {
  searchInput.placeholder = narrow.matches
    ? tr('Titre, auteur, ISBN…')
    : tr('Rechercher un titre, un auteur, un ISBN…');
};
narrow.addEventListener('change', searchHelp);
searchHelp();
window.addEventListener('pageshow', (e) => {
  if (e.persisted) location.reload();
});
document.addEventListener('visibilitychange', () => {
  if (!document.hidden && !state.user && state.discovery) refresh().catch(report);
});
// The fragment is private to the browser. Only a fixed-format key can be
// resumed after sign-in, never a URL supplied by the visitor.
function mailLinkKey() {
  const match=location.hash.match(/^#retrait=([0-9a-f]{64})$/);
  let saved;
  try {
    saved=sessionStorage.getItem('lectivane-retrait');
    sessionStorage.removeItem('lectivane-retrait');
  } catch { /* Le lien de la page fonctionne aussi sans stockage de session. */ }
  if(match) {
    history.replaceState(null,'','/');
    return match[1];
  }
  if(new URLSearchParams(location.search).get('oidc')==='signedin' && /^[0-9a-f]{64}$/.test(saved))return saved;
}
async function showMailLink(key) {
  if(!state.user) {
    location.replace('/connexion#retrait='+key);
    return;
  }
  const path='mail-link/'+key;
  try {
    const file=await api(path);
    openDialog(tr('Votre téléchargement'),localize`<h3>${esc(file.title)}</h3><p>${esc(file.author)}</p>
      <p>Ce lien personnel est valable jusqu’au ${esc(date(file.expires))}.</p>
      <div class="actions"><a class="btn primary" download href="/api/${path}?file=1">${icon('Download',17)} Télécharger</a></div>`);
  } catch(e) {
    openDialog(tr('Lien indisponible'),`<p>${esc(e.message)}</p>`+button('close',tr('Fermer')));
  }
}
const pendingMailLink=mailLinkKey();
refresh()
  .then(() => {
    const result = new URLSearchParams(location.search).get('oidc');
    navigationReady=true;
    if(pendingMailLink){
      rememberPage();
      return showMailLink(pendingMailLink);
    }
    if (!result) {
      if(location.hash)restorePage();
      else rememberPage();
      return;
    }
    history.replaceState(null, '', '/');
    rememberPage();
    const messages = {
      signedin: tr('Connexion réussie'),
      linked: tr('Identité OIDC associée'),
      denied: tr('Session expirée ou accès non autorisé. Vérifiez le compte et les groupes.'),
      conflict: tr('Cette identité est déjà associée à un compte.'),
      error: tr('Connexion OIDC impossible. Vérifiez le client et les réglages du fournisseur.'),
    };
    if (['signedin', 'linked'].includes(result)) toast(messages[result]);
    else
      openDialog(
        tr('Connexion OIDC'),
        `<p>${esc(messages[result] || messages.error)}</p>${button('close', tr('Fermer'))}`
      );
  })
  .catch((e) => {
    box.innerHTML = empty('CircleAlert', tr('Serveur indisponible'), tr('Actualisez la page pour réessayer.'));
    report(e);
  });
