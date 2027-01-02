import { localeNames, localizeServices, interfaceLanguage, localize, tr, uiLocale } from './locale.js';
import { readReply } from './http-reply.js';
import { editableCopies, editionActions, editionCard, editionConfirm } from './collections.js';
import {
  $,
  esc,
  icon,
  button,
  ib,
  dataId,
  field,
  select,
  submit,
  formatName,
  printNames, permission, bookKind, detailHeading, resetByMailForm, categoryField,
  formatIcon,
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
  serviceLogo,
  serviceLogoPath,
  torrentLogoId,
  updatePolicy,
} from './ui.js';
import { seriesResults, seriesView, paintVolumes, checkVolumes, batchInfo, previewMerge } from './collections.js';
import { taskQuery, paintTasks, filterTorrentChoices } from './requests.js';
import { issueLink, issueOptions, reportForm, paintIssuePage, paintIssue, updateIssueView } from './issues.js';
import { setConnectionGuides } from './guides.js';
import { displayRecord, collectionSelect } from './collections.js';
import { spaceTotal, removeCopies } from './storage.js';
import {catalogueRank,localSearch,catalogueSelection,searchResults} from './catalogue-search.js';
import {openRequestSearch,editionSummary} from './request-search.js';
import {pageLink,readPage} from './navigation.js';
import {classificationData,destinationData,initializeRouting,initializeSimulation,simulationExample,invalidateSimulation,redrawRoutes,routingPayload,simulationData,updateRouting} from './routing.js';
import { changeSyncInterval } from './sync.js';
import { showSuggestions } from './suggestions.js';
import { highlights, slideBackground, framing, prepareArtwork, previewArtwork, updateArtwork, artworkPayload, slideIndicators, highlightHelp, renderSelection, prepareHighlights, chartFields, highlightPreferences, searchArtwork, selectArtwork, stepArtwork, clearArtwork, jacketArt, jacketError } from './highlights.js';
import { buildHoldings, pendingLookup, availabilityBadge, libraryOrigins, libraryLogo, originLabel } from './holdings.js';
import { closeReading, renderReadings } from './reading.js';
import { koboClick, renderKobo } from './kobo.js';
import { readerActions, shelfBooks, shelfFilters } from './shelf.js';
import { userDirectory, directoryLogos, bindSelection, readerProfile, openReaderGroup } from './account-import.js';
import {showDeposits} from './deposits.js';
import { updateServicesForm } from './spaces.js';
import { returnFromPlex } from './plex.js';
import { communityView, hydrateCommunity, communityClick, finishPlexSetup, communitySubmit, changeServerProvider, accountPayload, directoryServer, setServerLabels } from './community.js';
import { detailByline, localSummary, showSummary } from './summary.js';
import { displayKind, transportFormat, matchesFormat, applyArchiveLabels, archiveEvidence, needsClassification } from './media.js';
import { followChanges } from './live.js';
import { libraryActions, mailPreference } from './book-delivery.js';
import { sourceLayout, reviewFile } from './selection.js';
import {fileScopes, initialScope, searchTabs, prepareOffers, offersHTML, offersList, filesPage, expandOffers} from './file-search.js';
import { languageCode, languageNames, inLanguage } from './languages.js';
import { completeLibraryURL } from './library-url.js';
import {
  discoveryView,
  prepareDiscovery,
  guestLanguage,
  localPreferences,
  moveRow,
  formPreferences,
  sourceStatus,
  languageSelect,
  languageHelp,
} from './discovery.js';
import { changeTorrentClient, settingsPayload, updateReaderLogin, refreshLibraryPicker, shelfFields, shelfValues } from './settings.js';
import { smtpHostError, updateSender } from './smtp.js';
import { profileCounts, preview, preparePhoto, profilePayload, unread, paintActivity } from './personal.js';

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
let shelfTab='favorites', koboPage=0;
const hasShelf=()=>state.shelfEnabled || state.kobo?.linked;
const shelfAccessible=tab=>tab==='kobo' ? state.kobo?.linked : state.shelfEnabled || ['favorites','alerts'].includes(tab);
let virtualCollection='';
// Shuffle once per page load. Refreshes from the queue must leave the current book in place.
let inbox, connectionsView;
const communityPage=id=>id==='imports'||id==='community';
const managedPage=id=>['admin','community','imports','services','users'].includes(id);
const genres=['Science-fiction','Roman','Thriller','Fantastique','Aventure','Jeunesse','Romance'];
const theme = () => document.documentElement.dataset.theme;
const resolveTheme = value => value === 'device' ? (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light') : value;
document.documentElement.dataset.theme = resolveTheme(theme() || localStorage.getItem('theme') || 'light');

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
  const result = await readReply(res);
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
    activity: () => api('activity?lang='+interfaceLanguage+'&'+taskQuery(route,tab,taskIndex,taskFocus)),
    onActivity({requests,requestTotals,requestActivity,taskPage}) {
      if (requestActivity.seen !== state.profile?.seen || requestTotals.grimmoryWarning !== state.requestTotals?.grimmoryWarning) return refresh().catch(report);
      state.requestActivity = requestActivity;
      state.requestTotals = requestTotals;
      state.requests = requests;
      state.taskPage = taskPage;
      for (const section of ['requests','queue']) {
        const count=requestTotals[section];
        const badge = $(`#side .navItem[data-id="${section}"] .count`);
        if (badge) badge.textContent = count || '';
      }
      updateActivity();
      if (['queue','requests','admin','services'].includes(route)) render();
    },
  });
}
function refresh() {
  latestRefresh = refreshState(++refreshNo);
  return latestRefresh;
}
async function refreshState(no) {
  const previous = state.libraryVersion;
  const activeAccount = modal.account?.id;
  const data = await api(
    'state?lang=' + guestLanguage() + (previous ? '&libraryVersion=' + encodeURIComponent(previous) : '') +
      (state.volumeVersion ? '&volumeVersion='+encodeURIComponent(state.volumeVersion) : '') +
      '&archiveVersion=' + encodeURIComponent(state.archiveVersion || '') +
      '&'+taskQuery(route,tab,taskIndex,taskFocus)+'&forms=lazy&directory=lazy&policy=display&imports=lazy&issues=brief' + (activeAccount?'&activeAccount='+encodeURIComponent(activeAccount):'') +
      '&connectors=cards&guides=inline&guideVersion=' + encodeURIComponent(state.guideVersion || '') +
      '&homeVersion=' + encodeURIComponent(state.homeVersion || '') +
      '&pendingVersion=' + encodeURIComponent(state.pendingVersion || '') +
      '&menuVersion=' + encodeURIComponent(state.menuVersion || '') +
      '&overviewVersion=' + encodeURIComponent(state.overviewVersion || '') +
      '&connectorVersion=' + encodeURIComponent(state.connectorVersion || '') +
      '&team=dialogs&communityVersion=' + (route==='community'?encodeURIComponent(state.communityVersion||''):'brief')
  );
  // A live update can supersede the reload after a save. Its caller still
  // needs to wait for the newest state before reopening a settings form.
  if (no !== refreshNo) return latestRefresh;
  // A directory refresh can start before a dialog opens. Request the new
  // account's authority before treating a missing record as revoked.
  if (modal.open && modal.account && activeAccount !== modal.account.id &&
      data.user?.admin && data.user.id === state.user?.id) return refresh();
  if ((data.profile?.interfaceLanguage || data.defaultInterfaceLanguage || 'fr') !== interfaceLanguage && !modal.open) {
    location.reload();
    return;
  }
  localizeServices(data.services);
  if (data.connectionGuides || !data.guideVersion) setConnectionGuides(data.connectionGuides);
  updates?.invalidate();
  const changed = state.user?.id !== data.user?.id;
  if(!changed && data.homeVersion && state.homeVersion===data.homeVersion){
    data.catalogue=state.catalogue;
    data.discovery=state.discovery;
    data.highlights=state.highlights;
  }
  if(!changed && data.pendingVersion && state.pendingVersion===data.pendingVersion)data.pending=state.pending;
  else pending=pendingLookup(data.pending||[]);
  if(!changed && data.menuVersion && state.menuVersion===data.menuVersion)data.menu=state.menu;
  if(!changed && data.connectorVersion && state.connectorVersion===data.connectorVersion && !data.services){
    data.services=state.services;
    data.destinations=state.destinations;
  }
  if (!changed && data.overviewVersion && data.overviewVersion===state.overviewVersion)
    data.overviewHTML=state.overviewHTML;
  if(!changed && data.communityVersion && data.communityVersion===state.communityVersion)
    data.communityHTML=state.communityHTML;
  if (changed) closeReading();
  const permissionsChanged = state.policy?.version !== data.policy?.version || state.user?.admin !== data.user?.admin;
  if (changed) {
    seriesList = [];
    seriesOptions = seriesDefaults();
  }
  seriesLoad++;
  const reuseLibrary = !changed && !!previous && data.libraryVersion === previous && !data.library;
  if (reuseLibrary) data.library = state.library;
  if (reuseLibrary && data.archiveVersion && data.archiveVersion===state.archiveVersion && !data.archiveRelations)
    data.archiveRelations=state.archiveRelations;
  const reuseVolumes=reuseLibrary && data.volumeVersion===state.volumeVersion && !data.libraryVolumes;
  if (reuseVolumes) {
    data.libraryVolumes=state.libraryVolumes;
  }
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
  if(changed || !state.community)inbox?.reset();
  if(communityPage(route)&&!state.community)route='home';
  if (changed || !shelfAccessible(shelfTab)) shelfTab='favorites';
  if (changed || !state.kobo?.linked) koboPage=0;
  if (state.user && modal.open) updateThread().catch(report);
  if (state.profile) {
    document.documentElement.dataset.theme = resolveTheme(state.profile.theme);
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
    ...[...(state.shelf||[]),...(state.watches||[])].map(item=>item.book),
    ...(reuseLibrary ? [] : state.library.map((x) => x.book)),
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
let pending=pendingLookup([]);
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
  book.archiveGroup && needsClassification(book,state.classification)));
const formatSwitch = () => segments('format', { all: tr('Tous'), book: tr('Livres'), audio: tr('Livres audio'),
  manga:tr('Mangas'), bd:tr('BD'), ...(unclassified()?{review:tr('À classer')}:{}) }, format, formatIcon);
function shell() {
  const user = state.user;
  $('#vineCredit').hidden = !state.providers?.includes('comicvine') && ![...books.keys()].some(id=>String(id).startsWith('cv:'));
  document.body.classList.toggle('adminView',managedPage(route) && (!!user?.admin||!!state.community));
  const counts={...state.requestTotals,...state.navigationTotals};
  const side=$('#side');
  if(side.view!==state.menu.side){
    const focus=document.activeElement?.matches('#side .sourceLink');
    side.innerHTML=side.view=state.menu.side;
    if(focus)side.querySelector('.sourceLink').focus({preventScroll:true});
  }
  for(const link of side.querySelectorAll('.navItem[data-action=nav]')){
    const id=link.dataset.id;
    link.classList.toggle('active',id===route);
    const count=link.querySelector('.count');
    if(count)count.textContent=counts[id]||'';
  }
  for(const link of side.querySelectorAll('[data-action=genre]'))link.classList.toggle('chosen',link.dataset.id===genre);
  side.querySelector('[data-action=genres] span').textContent=tr(genre||'Tous les genres');
  $('#serverText').textContent=document.body.classList.contains('offline')?tr('Reconnexion…'):tr('Serveur en ligne');
  const account=$('#account');
  if(account.view!==state.menu.account||account.theme!==theme()||!account.hasChildNodes()){
    account.view=state.menu.account;
    account.theme=theme();
    account.innerHTML=ib('theme',theme()==='dark'?tr('Mode clair'):tr('Mode sombre'),theme()==='dark'?'Sun':'Moon','theme')+
      (user?ib('notifications',tr('Activité récente'),'Bell','bell'):'')+'<span class="separator"></span>'+
      (state.menu.account||'<a class="btn login" href="/connexion">'+icon('UserRound',18)+esc(tr('Se connecter'))+'</a>');
  }
  account.querySelector('.bell')?.classList.toggle('dot',!!unread(state));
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
      <span class="jacket">${cover(view, chosen, kind)}<span class="medium" role="img" aria-label="${esc(duration ? tr('Livre audio · ') + duration : medium)}">${icon(formatIcon[kind], 16)}${audio ? audioInfo : ''}</span>
      ${badge}</span>
      <strong>${esc(view.title)}</strong><small>${esc(view.author)}</small>${meta}
    </button>${favButton(b, 'saveCard')}
  </article>`;
}
const grid = (list) => `<div class="grid">${list.map((b) => card(b)).join('')}</div>`;
function hero() {
  const { slides: current, fallback } = highlights(state, books, readingLanguage(), format);
  const artwork = new Map(current.map(b=>[b.id,b]));
  const shuffle=state.highlights?.source==='local' && state.highlights.shuffleLocal;
  const signature = JSON.stringify([state.highlights?.source,state.highlights?.provider,shuffle,...artwork.keys()]);
  if (signature !== slideSignature) {
    slideSignature = signature;
    slides = current.map(b=>b.id);
    // Shuffle a presentation copy only. Repainting a slide must not reshuffle it.
    if(shuffle) for(let i=slides.length-1;i>0;i--){
      const j=Math.floor(Math.random()*(i+1));
      [slides[i],slides[j]]=[slides[j],slides[i]];
    }
    slide = 0;
  }
  const visible = slides.map((_,i)=>i);
  if (!visible.length) return '';
  if (!visible.includes(slide)) slide=0;
  const b = artwork.get(slides[slide]);
  const title=b.caption?.title||b.title, description=b.caption?.description||b.description;
  const background = slideBackground(b);
  const at = visible.indexOf(slide);
  return localize`<section class="hero${title.length > 12 ? ' longTitle' : ''}" data-art="${b.jacket?'jacket':background?'custom':esc(b.illustration)}" aria-label="À la une" aria-roledescription="carrousel">
    ${b.jacket ? jacketArt(b,true) : background ? `<img class="heroBackground" style="${framing(b)}" alt="" src="${background}" fetchpriority="high">` : ''}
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

function libraryTools() {
  const canImport = Object.keys(state.deposits?.rights || {}).length > 0;
  const tools = canImport ? button('deposits', tr('Importer dans Lectivane'), 'BookPlus', 'primary') : '';
  if (!state.user?.admin) return tools ? `<div class="actions libraryTools">${tools}</div>` : '';
  const options = [];
  if (state.mcp) {
    const pending = state.mcp.pending ? ' · ' + state.mcp.pending : '';
    options.push(button('mcp', tr('Vérification du catalogue') + pending, 'ListChecks'));
  }
  if (state.library.some(({book}) => book.archiveGroup))
    options.push(button('archiveLabels', tr('Classer les archives'), 'Folder'));
  if (state.canSetInterfaceDefault && Object.keys(state.localCopies || {}).length)
    options.push(button('storage', tr('Faire de la place'), 'HardDrive'));
  options.push(button('connectLibrary', tr('Connecter une bibliothèque'), 'Link2'));
  const label = esc(tr('Gérer la bibliothèque'));
  const manageTools = options.length === 1 ? options[0] : `<details class="taskMore libraryMenu">
    <summary class="btn" aria-label="${label}">${icon('Settings2',18)}<span>${label}</span><span>${esc(tr('Gérer'))}</span>${icon('ChevronDown',16)}</summary>
    <div class="taskOptions">${options.join('')}</div>
  </details>`;
  return `<div class="actions libraryTools">${tools}${manageTools}</div>`;
}

function renderCollection() {
  const library = route === 'library',
    fav = route === 'favorites';
  const groups=library && state.virtualCollections ? [...state.virtualCollections].sort((a,b)=>a.localeCompare(b)):[];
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
  const canFindFiles = !state.requestOnly && !library && !fav && !available && state.user && [...query].length >= 2 && state.policy.scopes.length > 0;
  const title = library
    ? tr('Bibliothèque')
    : fav
      ? hasShelf() ? tr('Mon étagère') : tr('Mes favoris')
      : query ? tr('Résultats de recherche') : genre || tr('Tous les livres');
  renderWithActions(
    pageTitle(title, library ? libraryTools() : '') +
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
    seriesLimit:seriesOptions.limit,volumePage:seriesOptions.volumePage||0,id:route==='series'?seriesOptions.id:''};
  const old=history.state;
  if(location.hash===hash && old && old.query===saved.query && old.search===saved.search && old.limit===limit && old.seriesLimit===saved.seriesLimit && old.volumePage===saved.volumePage && old.user===saved.user)return;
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
  const page=readPage(location.hash,state.user,genres);
  if(!page){navigate('home');return}
  const saved=history.state?.user===state.user?.id && history.state?.route===page.route?history.state:{};
  stopFileSearch();
  clearTimeout(debounce);
  searchId++;
  activeSearch?.abort();
  modal.close();
  document.body.classList.remove('menuOpen');
  if(page.route!==route)inbox?.reset();
  ({route,format,genre,available,sorting,shelfTab,tab}=page);
  if(!shelfAccessible(shelfTab))shelfTab='favorites';
  seriesOptions={...seriesDefaults(),...page.series,search:saved.search||'',limit:saved.seriesLimit||36,volumePage:saved.volumePage||0};
  limit=saved.limit||48;
  query=route==='browse'?saved.query||'':'';
  searchInput.value=query;
  remote=[];problems=[];loading=false;
  if(query){runSearch(true).catch(report);return}
  shell();
  render();
}
window.addEventListener('popstate',restorePage);
// Keep admin-only code out of the reader's initial module graph.
async function renderAdminView() {
  const snapshot=state, view=route, section=tab;
  const current=()=>snapshot===state && view===route && section===tab;
  if (view==='services' && connectionsView) return connectionsView(box,state,tab);
  if (view==='imports' && inbox) return inbox.render(box,state,tab);
  if (!box.querySelector('#serviceQuery') || view!=='services')
    box.innerHTML=localize('<p role="status">Chargement…</p>');
  try {
    if (view==='imports') {
      const {importInbox}=await import('./imports.js');
      if(!current()) return;
      inbox??=importInbox(api,report);
      await inbox.render(box,state,tab);
    } else {
      ({connectionsView}=await import('./connections.js'));
      if(current()) connectionsView(box,state,tab);
    }
  } catch(error) {
    if(!current()) return;
    box.replaceChildren();
    report(error);
  }
}
let communityPending;
let directoryLoad, importedOrigin, directoryTimer;
function cancelDirectory(){
  clearTimeout(directoryTimer);
  directoryLoad?.abort();
  directoryLoad=undefined;
}
function renderUsers(page,delay=0) {
  cancelDirectory();
  const snapshot=state,controller=directoryLoad=new AbortController();
  const current=()=>!controller.signal.aborted && snapshot===state && route==='users';
  const search=box.querySelector('#directorySearch');
  const query=importedOrigin?'':search?.value||'';
  const origin=importedOrigin||box.querySelector('#directorySource')?.value||'all';
  const version=importedOrigin?undefined:search?.dataset.version;
  const body={query,origin,version,page:page??(importedOrigin?0:Number(search?.dataset.page||0))};
  if (!search) box.innerHTML=localize('<p role="status">Chargement…</p>');
  directoryTimer=setTimeout(async()=>{
    if(!current())return;
    try {
      const result=await api('forms/users',body,controller.signal);
      if(!current() || (search && !importedOrigin && search.value!==query))return;
      if (result.version!==version && result.account===snapshot.user.id) {
        userDirectory(box,result,query,renderUsers);
        box.querySelector('#directorySearch').dataset.version=result.version;
      }
      importedOrigin=undefined;
    } catch (error) {
      if(!current())return;
      box.replaceChildren();
      report(error);
    }
  },delay);
}
function render() {
  if(route!=='imports')inbox?.reset();
  taskLoad?.abort();
  issueLoad?.abort();
  searchObserver?.disconnect();
  searchObserver=undefined;
  if(route!=='users') {
    cancelDirectory();
    importedOrigin=undefined;
  }
  rememberPage();
  const heading=[...$('#side').querySelectorAll('.navItem[data-action=nav]')].find(link=>link.dataset.id===route);
  document.title=(heading?.dataset.title||tr('Catalogue'))+' · Lectivane';
  if (route==='favorites' && shelfTab==='reading' && state.shelfEnabled) {
    box.innerHTML=pageTitle(tr('Mon étagère'))+shelfFilters(state,shelfTab)+'<section class="readingShelf" aria-live="polite"></section>';
    renderReadings(box.querySelector('.readingShelf'),{api,getState:()=>state,report}).catch(report);
    return;
  }
  if (route==='favorites' && shelfTab==='kobo' && state.kobo?.linked) {
    box.innerHTML=pageTitle(tr('Mon étagère'))+shelfFilters(state,shelfTab)+'<section class="koboShelf"></section>';
    renderKobo(box.querySelector('.koboShelf'),{api,books,page:koboPage,onPage:index=>{koboPage=index;}}).catch(report);
    return;
  }
  if (route === 'browse' && fileView) {
    document.title = tr('Fichiers à télécharger · Lectivane');
    box.innerHTML = filesPage(fileView, fileScopes(state.policy), readingLanguage());
    return;
  }
  if (route === 'home') {
    box.innerHTML =
      hero() +
      (state.discovery
        ? discoveryView(state, format, formatSwitch(), card, expanded, recentLimit)
        : titleLine(tr('Sélection Lectivane'), formatSwitch()) + grid(state.catalogue));
  } else if (['library', 'favorites', 'browse'].includes(route)) renderCollection();
  else if (['requests', 'queue'].includes(route)) renderRequests().catch(report);
  else if (route === 'issues') renderIssues().catch(report);
  else if (route === 'series') loadSeries().catch(report);
  else if (route === 'admin') {
    box.innerHTML=state.overviewHTML || '';
    const next=box.querySelector('time[data-next]');
    if(next) next.textContent=date(Number(next.dataset.next));
  }
  else if (route === 'imports' || route === 'services') renderAdminView().catch(report);
  else if (route === 'community') {
    if (!state.communityHTML) {
      box.innerHTML=localize('<p role="status">Chargement…</p>');
      communityPending??=refresh().catch(report).finally(()=>{communityPending=null});
      return;
    }
    const previousSource=box.querySelector('.cmReaderFilter')?.value;
    box.innerHTML=communityView(state,tab);
    hydrateCommunity(box,tab,previousSource);
  }
  else if (route === 'users') renderUsers();
}
const seriesDefaults = () => ({ id: '', search: '', filter:'all', f:'all', onlyMissing:false, limit:36 });
let seriesList = [], seriesOptions = seriesDefaults(), seriesLoad = 0;
const seriesById = id => seriesList.find(s => s.id === id) || seriesList.find(s=>s.aliases?.includes(id));
function seriesIndex(data) {
  return data.series.map(s=>({...s,search:norm(s.search)}));
}
let seriesRead;
async function ensureSeries(){
  if (!state.user || seriesList.length) return;
  const generation=seriesLoad;
  if (!seriesRead || seriesRead.generation!==generation) seriesRead={generation,promise:api('series?view=index')};
  try {
    const data=await seriesRead.promise;
    if(generation===seriesLoad) seriesList=seriesIndex(data);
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
  showEnrichment(s);
  try {
    await api('series/enrich',{id:s.id,force});
    seriesUpdates.set(key,{retry:Date.now()+60000});
    if (route==='series' && seriesOptions.id===s.id) {await loadSeries();return;}
  } catch (e) {
    seriesUpdates.set(key,{error:e.message, retry:Date.now()+60000});
  }
  showEnrichment(s);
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
function showEnrichment(s) {
  if(route!=='series' || !state.user || seriesOptions.id!==s.id)return;
  const pending=seriesUpdates.get(seriesKey(s));
  const status=box.querySelector('[data-enrichment]');
  if(status && (pending?.busy || pending?.error))status.textContent=pending.error||tr('Recherche des éditions…');
  const reload=box.querySelector('[data-action=seriesRefresh]');
  if(reload)reload.disabled=!!pending?.busy;
}
function drawSeries() {
  rememberPage();
  if(seriesOptions.id)return loadSeries(false);
  seriesLoad++;
  const active = document.activeElement?.id === 'seriesSearch' && document.activeElement;
  box.innerHTML = seriesView(seriesList,seriesOptions,state);
  const search = $('#seriesSearch');
  if (active && search) {
    search.focus({preventScroll:true});
    search.setSelectionRange(active.selectionStart,active.selectionEnd);
  }
}
let seriesController;
async function loadSeries(index=true) {
  const n=++seriesLoad;
  seriesController?.abort();
  const controller=seriesController=new AbortController();
  if (!box.querySelector('.seriesView')) box.innerHTML = pageTitle(tr('Séries'))+localize('<p class="muted" role="status">Lecture des séries…</p>');
  const {id,f,onlyMissing,volumePage}=seriesOptions;
  const params=new URLSearchParams({view:index?'index':'volumes',id,format:f==='audio'?'audio':'book',only:onlyMissing?'missing':'all',page:volumePage||0});
  try {
    const data=await api('series?'+params,undefined,controller.signal);
    if(n!==seriesLoad||route!=='series'||state.user?.id!==data.account)return;
    if(index)seriesList=seriesIndex(data);
    const s=data.detail&&seriesById(data.detail.id);
    if(s){
      seriesOptions.id=s.id;
      seriesOptions.volumePage=data.detail.page;
      paintVolumes(box,data.detail,books);
      rememberPage();
      const pending=seriesUpdates.get(seriesKey(s));
      if(state.seriesProvider&&!pending?.busy&&!(pending?.retry>Date.now())&&!(s.retry>Date.now()))void updateSeries(s);
      else showEnrichment(s);
      return;
    }
    if (id) {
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
  const link=linkFor(b.id)||copies.series(b.id,f);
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
let taskIndex=0,taskFocus,taskLoad;
async function renderRequests() {
  const snapshot=state, currentRoute=route, currentTab=tab, rows=state.requests;
  let page=state.taskPage;
  let list=rows;
  const previous=box.querySelector('.taskList');
  if(!page || page.route!==route || page.tab!==tab || page.index!==taskIndex || taskFocus){
    const loading=taskLoad=new AbortController();
    const current=()=>!loading.signal.aborted && state===snapshot && route===currentRoute && tab===currentTab && state.requests===rows;
    if(!previous)box.innerHTML=localize('<p role="status">Chargement…</p>');
    try{
      const data=await api('activity?lang='+interfaceLanguage+'&'+taskQuery(route,tab,taskIndex,taskFocus),undefined,loading.signal);
      if(!current())return;
      page=data.taskPage;
      list=data.requests;
      if(!page || page.account!==state.user?.id) return refresh();
      state.taskPage=page;
      state.requests=list;
      state.requestTotals=data.requestTotals;
    } catch(error) {
      if(current()){
        box.innerHTML='<p role="alert">'+esc(error.message)+'</p>';
        report(error);
      }
      return;
    }
  }
  if(page.account!==state.user?.id)return;
  taskIndex=page.index;
  tab=page.tab;
  const focused=taskFocus;
  taskFocus=undefined;
  const tabFocus=box.querySelector('.segments button:focus');
  for(const row of list) books.set(row.book.id,row.book);
  for(const book of page.followed||[]) books.set(book.id,book);
  renderWithActions(page.html);
  paintTasks(box,list);
  if(tabFocus)box.querySelector('.segments [aria-pressed="true"]')?.focus({preventScroll:true});
  if(focused) {
    const item=box.querySelector(`[data-task="${Number(focused)}"]`);
    item?.classList.add('focused');
    item?.focus({preventScroll:true});
    item?.scrollIntoView({block:'center'});
  }
}
function renderWithActions(html) {
  // Live updates may rebuild the library or request cards during keyboard navigation.
  const previous = box.querySelector('.taskMore[open], .taskMore:focus-within');
  const taskId = previous?.closest('[data-task]')?.dataset.task;
  const focused = previous?.contains(document.activeElement);
  const expanded = previous?.open;
  const current = focused && document.activeElement.dataset.action;
  box.innerHTML = html;
  if (!previous) return;
  const menu = box.querySelector(taskId ? `[data-task="${taskId}"] .taskMore` : '.libraryMenu');
  if (!menu) return;
  menu.open = expanded;
  if (focused) {
    const option = current && menu.querySelector(`[data-action="${current}"]`);
    (option || menu.querySelector('summary')).focus({ preventScroll: true });
  }
}
function navigate(id, initialTab = 'all', focusRequest) {
  if(id==='home' && route!=='home' && state.highlights?.shuffleLocal) slideSignature='';
  taskIndex=0;
  taskFocus=focusRequest;
  issueIndex=0;
  if(id==='queue'&&!state.user?.admin) id='requests';
  stopFileSearch();
  limit = 48;
  document.body.classList.remove('menuOpen');
  if (!['home', 'browse'].includes(id) && !state.user) return login(() => navigate(id));
  if (communityPage(id) ? !state.community : managedPage(id) && !state.user?.admin) return;
  modal.close();
  if(route!==id) inbox?.reset();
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
  const scopes = fileScopes(state.policy);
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
    const data = await api('offers', {q, ...params, view:'cards'}, view.controller.signal);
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
let cancelSuggestions, cancelSummary, copyLookup;
function stopSuggestions() {
  copyLookup?.abort();
  copyLookup = null;
  cancelSummary?.();
  cancelSummary = null;
  cancelSuggestions?.();
  cancelSuggestions = null;
}
modal.addEventListener('close', () => {
  if (!modal.open && modal.querySelector('.accountSelection, [data-form="previewReaders"], [data-mcp-key], [data-kobo-key], [name="peerKey"]')) modal.replaceChildren();
  if (!modal.open) {
    stopSuggestions();
    if (modal.account) { modal.account.dispose(); modal.replaceChildren(); }
  }
});
function openDialog(title, html, wide = false, service = '') {
  modal.account?.dispose();
  stopSuggestions();
  previousResult = null;
  dialogVersion++;
  modal.className = wide ? 'wide' : '';
  modal.innerHTML = `<div class="modalHead">${service ? serviceLogo(service) : ''}<h2 id="modalHeading">${esc(title)}</h2>${ib('close', tr('Fermer'), 'X')}</div>${html}<p class="danger" id="formError" role="alert"></p>`;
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
const ownerRequest = () => state.user?.role === 'owner' && !state.requestOnly;
function noteField() {
  const label = ownerRequest() ? tr('Note facultative') : tr('Note pour l’administrateur (facultatif)');
  return localize`<label class="field">${esc(label)}<textarea name="note" rows="2" maxlength="500" placeholder="Langue, édition ou narration souhaitée…"></textarea></label>`;
}
import {securityPanel} from './security.js';
const passwordResets = new WeakMap();
function login(next) {
  afterLogin = next;
  openDialog(
    state.setup ? tr('Bienvenue sur Lectivane') : tr('Se connecter'),
    `<p>${state.setup ? tr('Le premier compte devient propriétaire du serveur.') : tr('Accédez à vos favoris, vos demandes et vos téléchargements.')}</p>
    <form data-form="${state.setup ? 'setup' : 'login'}">
    ${state.setup ? username()+passwordField() : field('name',tr('Identifiant ou e-mail'),'text','','autocomplete="username" maxlength="254" required')+field('password',tr('Mot de passe'),'password','','autocomplete="current-password" maxlength="256" required')}
    ${state.setup && state.tokenRequired ? field('token', tr('Code d’installation'), 'password', '', 'required') : ''}
    ${submit(state.setup ? tr('Créer le compte propriétaire') : tr('Se connecter'), 'LogIn')}
    ${!state.setup?`<a href="/connexion?forgot=1">${tr('Mot de passe oublié ?')}</a>`:''}
    ${!state.setup && (state.loginProviders?.length || state.plex) ? `<details class="loginChoice"><summary>${state.plex?tr('Autres modes de connexion'):tr('Choisir mon compte')}</summary>${state.loginProviders?.length ? localize`
      <small>Première connexion avec une bibliothèque ou identifiant partagé entre plusieurs comptes ? Choisissez votre application.</small>
      ${select('loginProvider',tr('Compte à utiliser'),{auto:tr('Détection automatique'),'':'Lectivane',...Object.fromEntries(state.loginProviders.map(p=>[p.id,p.name]))},'auto')}` : ''}
    ${state.plex?'<a class="button" href="/connexion?mode=plex">'+tr('Continuer avec Plex')+'</a>':''}</details>`:''}
    ${!state.setup && state.oidc?.enabled ? button('singleSignOn', state.oidc.label, 'ShieldCheck') : ''}</form>`
  );
}
const ruleFor = (f,b) => permission(state.policy?.rules,bookKind(f,b,state.classification));
const allowedFormats = () => Object.fromEntries(state.policy.formats.map(k=>[k,formatName[k]]));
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
  const ownSearch=ownerRequest() && state.acquisitionReady!==false;
  const transfer = !have && state.requests?.find(r=>r.bookNotice && (r.bookId||r.book?.id)===b.id && r.format===f);
  const recover = transfer?.canPickTorrent && mode!=='deny';
  const pack = transfer?.bookNotice==='pack';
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
    `<div class="bookInfo"><div class="detailCover">${cover(view, f, medium(f))}${presence(b, f, true)}</div><div>${detailByline(b,have)}<h2>${esc(view.title)}</h2><p>${esc(view.author)}</p>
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
    ${transfer ? `<section class="packNote">
      <strong>${pack?tr('Tome repéré dans une intégrale'):tr('Transfert terminé · Copie en bibliothèque à vérifier')}</strong>
      <small>${pack?tr('Plusieurs éditions sont possibles. Un administrateur doit confirmer le fichier.'):tr('Aucun fichier disponible ici pour le moment. ')+(transfer.deliveryFailed?tr('Une livraison a échoué. '):'')+(recover?tr('Récupérez le fichier depuis qBittorrent sans relancer le torrent.'):tr('Un administrateur peut vérifier le transfert.'))}</small>
      ${recover ? button('pickTorrent',tr('Choisir le fichier du tome'),'Download','primary',dataId(transfer.id)):''}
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
            : ownSearch
              ? button('files', tr('Rechercher le fichier'), 'Search', 'primary', d) +
                button('request', mode === 'auto' ? tr('Laisser Lectivane choisir') : tr('Choisir plus tard'), 'Plus', '', d)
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
       <div>${!have && !requested && !suggest && !ownSearch && !state.requestOnly && mode!=='deny' ? button('files',tr('Rechercher dans les sources'),'Search','link',d):''}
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
  if (delivery) {
    copyLookup = new AbortController();
    void libraryActions(delivery, b, f, {
      copies:copies(b,f), getState:()=>state, modal, api, openDialog, mutate, ruleFor, languageLabel, report, toast,
      signal:copyLookup.signal
    }).catch(report);
  }
  if (suggest) {
    modal.classList.add('withMatches');
    cancelSuggestions = showSuggestions(modal.querySelector('.bookMatches'), b, f, {
      api,
      refresh,
      noteField:noteField(),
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
  openDialog(ownerRequest() && ruleFor(f,b)!=='auto' ? tr('Choisir plus tard') : tr('Nouvelle demande'),requestForm(b,f));
}
function requestForm(b, f) {
  const auto = ruleFor(f,b) === 'auto';
  const later = ownerRequest() && !auto;
  const label = auto ? tr('Lancer la recherche automatique') : later ? tr('Enregistrer') : tr('Envoyer la demande');
  return `<div class="rqRow">${editionSummary(b,f,bookKind(f,b,state.classification))}</div>
    ${later ? `<p>${tr('Vous pourrez choisir le fichier plus tard dans Demandes.')}</p>` : ''}
    ${state.requestOnly ? `<p>${tr('Le responsable de la demande recherchera le fichier et décidera du téléchargement.')}</p>` : ''}
    ${auto ? localize('<p>La demande sera approuvée automatiquement. Lectivane cherchera le meilleur fichier et lancera le téléchargement si un résultat correspond.</p>') : ''}
    <form data-form="request" ${dataId(b.id)} data-format="${f}"${later ? ' data-later' : ''}>${noteField()}${requestMail(f,b)}${submit(label, auto ? 'Download' : later ? 'Check' : 'Plus')}</form>`;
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
    ${select('format', tr('Format'), allowed, initial)}<small>${esc(state.policy.summary)}</small>${noteField()}
    <div id="manualMail">${requestMail(initial)}</div>
    <label class="check confirmSearch"><input type="checkbox" name="searchConfirmed" required>
      <span>${state.requestOnly?tr('J’ai vérifié que ce titre est absent de la bibliothèque dans le format souhaité.'):tr('J’ai cherché ce titre dans la bibliothèque et dans « Fichiers à télécharger » sans le trouver dans le format souhaité.')}</span></label>
    ${submit(ownerRequest() ? tr('Enregistrer') : tr('Envoyer la demande'), 'Plus')}</form>`;
}
let issueIndex=0,issueLoad;
async function renderIssues() {
  const controller=issueLoad=new AbortController();
  const current=()=>!controller.signal.aborted && route==='issues';
  if(!box.querySelector('.issueList'))box.innerHTML=localize('<p role="status">Chargement…</p>');
  try {
    const params=new URLSearchParams({view:'list',filter:tab,page:issueIndex});
    const page=await api('issues?'+params,undefined,controller.signal);
    if(!current()||page.account!==state.user?.id)return;
    issueIndex=page.index;
    paintIssuePage(box,page);
  } catch(error) {
    if(current())box.innerHTML='<p role="alert">'+esc(error.message)+'</p>';
  }
}

const issueById = (id) => state.issues.find(i => i.id === Number(id));
async function openIssue(id,op='',updated='') {
  const title=op ? (op==='restore'?tr('Restaurer le signalement'):tr('Archiver le signalement')) : tr('Signalement n° ')+id;
  openDialog(title,localize('<p role="status">Chargement…</p>'),!op);
  const version=dialogVersion;
  const query=new URLSearchParams(op?{view:'archive',op,updated}:{view:'thread',form:'open'});
  let result;
  try {
    result=await api('issues/'+id+'?'+query);
  }catch(error){
    if(modal.open&&version===dialogVersion){modal.close();report(error)}
    return;
  }
  const item=op?result:result.dialog;
  if(!modal.open||version!==dialogVersion||item.account!==state.user?.id)return;
  openDialog(title,item.html,!op);
  paintIssue(modal,item);
  if(op)return;
  const book = books.get(item.book.id);
  const link = book && state.links.some(l => l.id === item.origin) && copies(book, item.format)
    .some(c => c.origin === item.origin && c.book.id === book.id)
    ? originLink(book, item.format, item.origin) : '';
  const correction=item.category==='edition' ? editionActions(state,state.library.filter(c=>c.origin===item.origin && c.book.id===item.book.id && c.format===item.format),originName) : '';
  modal.querySelector('[data-issue-tools]').outerHTML=link+correction;
  updateIssueView(modal.querySelector('[data-form="issue"]'),item,result);
}
async function updateThread() {
  const form = modal.querySelector('[data-form="issue"]');
  if (!form) return;
  const item = issueById(form.dataset.id);
  if (!item) return modal.close();
  if (Number(form.dataset.updated) === item.updated && form.delegated === item.delegated) return;
  const token=Symbol();
  form.threadRequest=token;
  const query=new URLSearchParams({view:'thread',seen:form.threadCount||0,cursor:form.threadCursor||''});
  const result=await api('issues/'+item.id+'?'+query);
  if (!form.isConnected || !modal.open || form.threadRequest!==token ||
    issueById(item.id)!==item || result.updated<Number(form.dataset.updated)) return;
  updateIssueView(form,item,result);
}
let activityFilter = 'all',
  activityPage = 0, activityLoad;
function updateActivity() {
  const bell = $('#account .bell');
  if (bell) bell.classList.toggle('dot', !!unread(state));
  const list = $('#activityContent');
  if (!list || !modal.open || !state.user) return;
  activityLoad?.abort();
  const controller=activityLoad=new AbortController();
  const current=()=>!controller.signal.aborted && modal.open && list.isConnected && state.user?.id===account;
  const account=state.user.id;
  list.setAttribute('aria-busy','true');
  if(!list.childElementCount)list.innerHTML=localize('<p role="status">Chargement…</p>');
  api('activity?feed='+encodeURIComponent(activityFilter)+'&page='+activityPage,undefined,controller.signal).then(page=>{
    if(!current()||page.account!==account)return;
    const focus = list.contains(document.activeElement) ? document.activeElement?.dataset : null;
    const scroll = modal.scrollTop;
    activityPage=page.index;
    list.dataset.latest=page.latest;
    paintActivity(list,page);
    if (focus?.action) {
      const active=[...list.querySelectorAll('button:enabled')]
        .find((el) => el.dataset.action === focus.action && el.dataset.id === focus.id);
      (active || list.querySelector('[data-action=noticeSettings]'))?.focus({preventScroll:true});
    }
    modal.scrollTop = scroll;
  }).catch(error=>{
    if(current())list.innerHTML='<p role="alert">'+esc(error.message)+'</p>';
  }).finally(()=>{if(current())list.removeAttribute('aria-busy')});
}
function selfForm(kind,title,focusMail=false) {
  return adminForm('self',title,kind==='profile',null,{service:'',params:[kind],setup:form=>{
    if (focusMail) form.elements.address.focus();
  }});
}
function profile() {
  if (!state.user) return login();
  openDialog(tr('Mon profil'),state.menu.profile);
  const counters=profileCounts(state);
  modal.querySelectorAll('.profileStats b').forEach((el,i)=>el.textContent=counters[i]);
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
  openDialog(tr('Paramètres'),state.menu.settings);
  const dark=theme()==='dark';
  modal.querySelector('[data-theme-control]').outerHTML=button('theme',dark?tr('Passer en mode clair'):tr('Passer en mode sombre'),dark?'Sun':'Moon');
}
function filters() {
  if (fileView) return openDialog(tr('Filtres des fichiers'), `<form data-form="fileFilters">
    ${select('scope',tr('Type de fichier'),fileScopes(state.policy),fileView.scope)}
    ${languageSelect(readingLanguage())}${languageHelp}
    ${submit(tr('Appliquer les filtres'),'Check')}</form>`);
  const options = Object.fromEntries(genres.map((k) => [k, tr(k)]));
  openDialog(
    tr('Filtres'),
    `<form data-form="filters">${select('format', tr('Format'), { all: tr('Tous les formats'), ...formatName, manga:tr('Manga'), bd:tr('Bande dessinée'), ...(unclassified()?{review:tr('À classer')}:{}) }, format)}
    ${state.discovery && ['home', 'browse'].includes(route) ? `<div class="languageField">${languageSelect(readingLanguage())}${languageHelp}</div>` : ''}
    ${select('genre', tr('Genre'), { '': tr('Tous les genres'), ...options }, genre)}
    ${select('sort', tr('Trier par'), { default: tr('Pertinence'), title: tr('Titre de A à Z'), recent: tr('Année de parution décroissante') }, sorting)}
    ${state.user ? localize`<label class="check"><input type="checkbox" name="available" ${available ? 'checked' : ''}> Dans ma bibliothèque uniquement</label>` : ''}
    <div class="actions">${button('clear', tr('Réinitialiser'))}${submit(tr('Appliquer les filtres'), 'Check')}</div></form>`
  );
}
async function adminForm(id, title, wide = true, wrap = null, options = {}) {
  const account = state.user?.id, importing = id === 'destination';
  const display = (html) => openDialog(title, html, wide, options.service ?? (wrap || id === 'mailTemplate' ? '' : id));
  display(localize('<p role="status">Chargement…</p>'));
  const version = dialogVersion;
  const parts = importing ? [id,options.service] : [id,...(options.params || [])];
  const params=new URLSearchParams(options.query);
  if(options.service!=='' || (id==='space' && parts[1]==='new')) params.set('guides','inline');
  const path='forms/' + parts.map(encodeURIComponent).join('/') + (params.size?'?'+params:'');
  const current = () => modal.open && version === dialogVersion && state.user?.id === account;
  let result, editor;
  try {
    const module = id==='mailTemplate' ? import('./mail-editor.js') :
      id==='account' && options.open ? import('./account-center.js') : undefined;
    [result,editor]=await Promise.all([api(path),module]);
  } catch (error) {
    if (!current()) return;
    display('');
    throw error;
  }
  if (!current()) return;
  if (options.open) return options.open(result,editor);
  if(result.title) title=result.title;
  const fields=(result.guide || '')+result.html;
  display(wrap ? wrap(fields) : fields);
  const form = modal.querySelector('form');
  if (options.setup) options.setup(form,result);
  refreshLibraryPicker(form);
  if (id === 'mailTemplate') {
    modal.classList.add('mailEditor');
    form.mailDefaults = result.defaults;
    editor.previewEditor(form,api);
  }
  if (id === 'smtp') updateSender(form);
  if (id === 'simulate') initializeSimulation(form,state,options.user);
  if (importing) {
    initializeRouting(form,state,result);
    if(options.help) form.querySelector('.importSettings').open=true;
  }
  if (id === 'oidc' && !form.elements.base.value) {
    form.elements.base.value = location.origin;
    form.querySelector('#callbackUrl').textContent = location.origin + '/api/oidc/callback';
  }
  for (const time of modal.querySelectorAll('time[data-synced]')) time.textContent = date(Number(time.dataset.synced));
  if (form?.classList.contains('noticeForm')) {
    for (const card of form.querySelectorAll('[data-channel]')) {
      const via = card.dataset.channel;
      const toggle = form.elements[via+'Enabled'];
      const ready = via !== 'email' || !!form.elements.recipient;
      if (toggle && !ready && !toggle.checked) toggle.disabled = true;
      const update = () => {
        for (const item of form.querySelectorAll('[data-via="'+via+'"]'))
          item.disabled = !ready || !!toggle && !toggle.checked;
      };
      update();
      toggle?.addEventListener('change', () => {
        update();
        if (via==='webhook' && toggle.checked && !form.elements.url.value && !card.querySelector('[data-configured]')) {
          card.querySelector('details').open = true;
          form.elements.url.focus();
        }
      });
    }
  }
}
async function editService(id) {
  const item = state.services.find((s) => s.id === id);
  const library = item.group === 'libraries';
  if (id === 'torrent') {
    openDialog(item.name,localize('<p role="status">Chargement…</p>'),true,item.logo || item.id);
    const version=dialogVersion;
    const profiles=await api('torrent/setup?guides=inline');
    if(modal.open && version===dialogVersion) openDialog(item.name,profiles.html,true,torrentLogoId(profiles.client));
    return;
  }
  return adminForm(id,item.name,library || ['hardcover','google','comicvine'].includes(id));
}
function completeAddresses(form) {
  for (const field of form.querySelectorAll('[data-library-address]'))
    field.value = completeLibraryURL(field.value);
}
function manualSource(source) {
  const box = $('#manualSource');
  const template = [...box.parentElement.querySelectorAll('template[data-manual]')].find(t => t.dataset.manual === source);
  box.replaceChildren(...(template ? [template.content.cloneNode(true)] : []));
}
function choose(r) {
  if (!r) return refresh();
  return adminForm('request',tr('Choisir une source'),true,
    html => sourceLayout(html,r.book,r.format,r.language,r.note), {
      params:['choose',r.id],
      setup(form,result) {
        if ($('#manualSource')) manualSource('web');
        if (result.pack) checkPacks(r.id,result.proposed).catch(report);
        else if (!result.proposed) loadReleases(r.id,form.elements.q.value).catch(report);
      },
    });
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
    const result=await api('routing/preview',{...data,render:true});
    if(form.isConnected && current===form.simulation) out.innerHTML=result.html;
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
  const later = ownerRequest() && ruleFor(f,b)!=='auto'
    ? button('request', tr('Choisir plus tard'), 'Plus', 'link', dataId(b.id)+` data-format="${esc(f)}"`)
    : '';
  const panel = localize`<form data-form="bookFiles" ${dataId(b.id)}>
    <input name="format" type="hidden" value="${esc(f)}">
    <div class="line"><input type="search" name="q" value="${esc(b.title)}" aria-label="Recherche de fichiers" placeholder="Titre ou auteur" maxlength="160" required autofocus>${submit(tr('Rechercher'), 'Search')}</div></form>
    <div id="results"></div>${later}`;
  openDialog(tr('Choisir un fichier'), sourceLayout(panel, b, f, readingLanguage()), true);
  await searchFiles(modal.querySelector('form'));
}
async function searchFiles(form) {
  const no = ++currentSearch;
  const { q, format } = Object.fromEntries(new FormData(form));
  const book = books.get(form.dataset.id);
  $('#results').innerHTML = localize`<div class="loading">${icon('LoaderCircle', 17)} Recherche des fichiers…</div>`;
  try {
    const result = await api('offers', { id: book?.id, q, format, view:'cards' });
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
  $('#results').innerHTML = offersHTML(selection);
}
function filterFileList(el, reset = false) {
  const panel = el.closest('.sourceWork');
  if (!panel) return;
  const inline = panel.classList.contains('filePage');
  const data = inline ? fileView?.result : selection;
  if (!data) return;
  data.filters = {};
  data.limit = 0;
  for (const select of panel.querySelectorAll('.offerFilters select')) {
    if (reset) select.selectedIndex = 0;
    data.filters[select.name] = select.value;
  }
  panel.querySelector('.offerList').innerHTML = offersList(data, inline);
  if (reset) panel.querySelector('select')?.focus();
}
document.addEventListener('change', e => {
  if(route==='imports' && e.target.matches('[data-inbox-target],[data-all-offers],[data-offer]'))return inbox.change(e.target,box,state,tab);
  if(e.target.id==='virtualCollection'){virtualCollection=e.target.value;limit=48;render();return;}
  if (e.target.closest('.offerFilters')) filterFileList(e.target);
});
let previousResult;
function confirmOffer(ticket, request, proposal = false, results = selection) {
  const template=proposal && modal.querySelector('[data-offer-proposal]');
  const file=proposal && request
    ? {name:request.proposal,source:sourceLabel[request.source],direct:true,requireAck:request.distantProposal,checkAuthor:request.proposalAuthor}
    : results?.byTicket.get(ticket);
  const view=template ? {heading:template.dataset.heading,html:template.innerHTML} : results?.forms?.[file?.mode];
  if (!file || !view || (proposal && !template)) throw new Error(tr('Résultat expiré. Relancez la recherche.'));
  const {heading}=view;
  const book=request ? request.book : results.book;
  const content=reviewFile(view,file,request?'':requestMail(results.format,book||file,file),results?.q);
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
async function checkPacks(id,proposed) {
  const box=$('#results');
  box.innerHTML=localize`<div class="loading">${icon('LoaderCircle',17)} Vérification des intégrales dans qBittorrent…</div>`;
  const no=++currentSearch;
  let found;
  try {
    const result=await api('torrent/files?view=available&request='+id);
    found=result.available;
  } catch(e) {
    if(no===currentSearch && box.isConnected && modal.open) box.textContent=e.message;
    return;
  }
  if(no!==currentSearch || !box.isConnected || !modal.open) return;
  if(found) box.innerHTML=localize`<section class="packNote"><strong>Intégrale déjà téléchargée</strong>
    <small>Vérifiez l’édition proposée ou recherchez une autre source ci-dessus.</small>
    ${button('pickTorrent',tr('Vérifier le tome'),'BookOpen','primary',dataId(id))}</section>`;
  else if(!proposed) await loadReleases(id,$('#modal [data-form=releases] input[name=q]').value);
  else box.textContent=tr('Aucun tome correspondant dans les intégrales.');
}

async function loadReleases(id, q) {
  const no = ++currentSearch,
    version = dialogVersion;
  $('#results').innerHTML = localize`<div class="loading">${icon('LoaderCircle', 17)} Recherche des fichiers…</div>`;
  const response = await api('requests/' + id + '/releases', { q, view:'cards' });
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
    const data=await api(origin?'library/editions':'series/references',{id,format,number,origin,revision,render:true,...query,...(!origin&&refresh?{refresh:true}:{})},controller.signal);
    if(!form.isConnected || controller.signal.aborted) return;
    form.items=data.books;
    form.lookupID=data.lookup;
    panel.innerHTML=data.html;
    panel.querySelectorAll('.volumeArt').forEach((slot,i)=>{slot.innerHTML=cover(data.books[i],format);});
  } catch(e) {
    if(!controller.signal.aborted && form.isConnected) panel.textContent=e.message;
  }
}
async function openReview(){
  const version=dialogVersion, account=state.user.id, page=route, wasOpen=modal.open;
  const {showMCP}=await import('./mcp.js');
  if(version===dialogVersion && page===route && account===state.user?.id && state.mcp && wasOpen===modal.open)
    return showMCP(state,{api,openDialog,modal});
}
async function click(el) {
  const { action: a, id, format: f, ticket } = el.dataset;
  const b = books.get(id);
  if(a==='kobo-page'){
    koboPage=Number(id);
    render();
    return;
  }
  if(a.startsWith('kobo-'))return koboClick(el,state,{api,adminForm,openDialog,modal,refresh,mutate,showShelf:()=>{
    koboPage=0;
    shelfTab='kobo';
    navigate('favorites');
  }});
  if(a.startsWith('inbox-') && route==='imports')return inbox.click(el,box,state,tab,{openDialog,navigate});
  if(a.startsWith('cm-'))return communityClick(el,state,{api,openDialog,adminForm,mutate,navigate,toast,refresh,modal});
  if(a.startsWith('mcp-')&&a!=='mcp-off'){
    const {reviewAction}=await import('./mcp.js');
    if(el.isConnected && modal.open) return reviewAction(el,state,{api,modal,refresh,toast});
    return;
  }
  switch (a) {
    case 'source-check':
      updatePolicy(el.form,el.dataset.check);
      el.form.dispatchEvent(new Event('input',{bubbles:true}));
      return;
    case 'deposits':return adminForm('deposits',tr('Importer dans Lectivane'),true,null,{service:'',setup:(_,data)=>showDeposits(data,{api,modal,refresh})});
    case 'mcp': {
      if(route==='library')return openReview();
      const version=dialogVersion, account=state.user.id, page=route;
      const [setup,{showConnector}]=await Promise.all([api('mcp/setup'),import('./mcp-setup.js')]);
      if(version===dialogVersion && page===route && account===state.user?.id && state.mcp) showConnector(setup,{modal,openDialog});
      return;
    }
    case 'openAnalysis': return openReview();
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
      Object.assign(seriesOptions,{id:id || '',onlyMissing:false,volumePage:0,limit:36});
      if (f) seriesOptions.f = f;
      if (route !== 'series') navigate('series');
      else { modal.close(); drawSeries(); window.scrollTo(0,0); }
      break;
    case 'seriesVolumePage':
      seriesOptions.volumePage=Number(id);
      await drawSeries();
      box.querySelector('.seriesTools')?.scrollIntoView({block:'start'});
      break;
    case 'seriesMedium':
    case 'seriesFormat':
    case 'seriesFilter':
    case 'seriesMissing':
    case 'seriesMore':
      if (a === 'seriesFormat'||a==='seriesMedium') seriesOptions.f = id;
      if (a === 'seriesFilter') seriesOptions.filter = id;
      if (a === 'seriesMissing') seriesOptions.onlyMissing = id === 'missing';
      seriesOptions.volumePage=0;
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
    case 'seriesUndo':
      return adminForm('series',tr('Séries'),false,null,{service:'',query:a==='seriesUndo'?
        {action:'undo',id:seriesOptions.id,source:id}:{action:'merge',id}});
    case 'editEdition': {
      const copy=editableCopy(el.dataset);
      await adminForm('references',tr('Corriger l’édition'),true,null,{service:'',query:{id,format:f,origin:copy.origin,revision:copy.book.editionRevision||''},setup:()=>{
        modal.querySelector('[data-current-edition]').outerHTML=editionCard(copy.book,f,tr('Édition actuelle · ')+originName(copy.origin));
        void lookupVolume(modal.querySelector('[data-form="volumeLookup"]'));
      }});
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
      await adminForm('references',tr('Rechercher la fiche du tome'),true,null,{service:'',query:{id,format:f||'book',number:el.dataset.number},setup:form=>lookupVolume(form)});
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
    case 'seriesTitle':
    case 'seriesUnlink':
    case 'seriesReset': {
      const action=a.slice(6).toLowerCase();
      const query=['attach','unlink'].includes(action)?{action,book:id}:{action,id:id||''};
      if(action==='title') query.number=el.dataset.number;
      return adminForm('series',tr('Séries'),!['unlink','reset'].includes(action),null,{service:'',query});
    }
    case 'seriesRequest': {
      const kind = seriesOptions.f==='audio'?'audio':'book';
      return adminForm('volumes',tr('Demander les tomes'),true,null,{service:'',
        query:{id,format:kind,number:el.dataset.number||''},setup:form=>{
          form.querySelector('[data-volume-delivery]').innerHTML=requestMail(kind,seriesById(id)).replace(tr('ce livre'),tr('chaque tome'));
        }});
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
        `<div class="stack">${genres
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
      return adminForm('simulate',tr('Simuler un parcours'),true,null,{service:'',user:id});
    case 'simulateExample':
    case 'simulateDraft':
      if(a==='simulateExample') simulationExample(el);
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
    case 'issuePage':
      issueIndex=Number(id);
      render();
      window.scrollTo(0,0);
      break;
    case 'taskPage':
      taskIndex=Number(id);
      render();
      window.scrollTo(0,0);
      break;
    case 'tab':
      issueIndex=0;
      taskIndex=0;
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
      if(a==='defaultDiscovery'){
        return adminForm('home',tr('Accueil par défaut du serveur'),true,
          null,{service:'',query:{view:'layout'},setup:form=>{
            prepareDiscovery(form,state);
            prepareHighlights(form);
            drawSelection(form);
          }});
      }
      return adminForm('discovery',tr('Découverte et langue'),true,null,{service:'',setup:form=>prepareDiscovery(form,state)});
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
      return selfForm('delete',tr('Supprimer mon compte'));
    case 'security':
      return securityPanel({modal,openDialog,api});
    case 'changePass':
      return selfForm('password',tr('Changer de mot de passe'));
    case 'personalMail':
    case 'personal':
      return selfForm('profile',tr('Personnaliser mon profil'),a==='personalMail');
    case 'rename':
      return selfForm('rename',tr('Changer mon identifiant'));
    case 'notifications':
      activityFilter = 'all';
      activityPage = 0;
      openDialog(tr('Activité récente'), '<div id="activityContent"></div>', true);
      updateActivity();
      break;
    case 'activityFilter':
      activityFilter = id;
      activityPage = 0;
      updateActivity();
      break;
    case 'activityPage':
      activityPage=Number(id);
      modal.scrollTop=0;
      updateActivity();
      break;
    case 'readAll': {
      const seen = Number($('#activityContent')?.dataset.latest);
      if (seen) {
        await api('activity/read', { seen });
        await refresh();
      }
      break;
    }
    case 'activityItem': {
      const r = task(id);
      if (!r) break;
      navigate(['pending', 'rejected', 'cancelled'].includes(r.status) ? 'requests' : 'queue','all',r.id);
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
      const version=dialogVersion, account=state.user.id;
      const result=await api('forms/artwork?id='+encodeURIComponent(b.id));
      if(version!==dialogVersion || state.user?.id!==account) return;
      openDialog(tr('Modifier la une'),back+result.html,true);
      const form=modal.querySelector('form');
      form.draft=draft;
      prepareArtwork(form,b,state.highlights,result.hash);
      if (a==='searchArtBook') {
        form.querySelector('.artWeb').open=true;
        form.elements.artQuery.focus();
        form.elements.artQuery.select();
      }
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
      const {op,updated}=el.dataset;
      if(op) await openIssue(id,op,updated);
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
      toast(watching?(remove?tr('Alerte arrêtée'):state.watchesPaused?tr('Alertes en pause. Réactivez-les dans Mes notifications.'):tr('Vous recevrez un e-mail dès que ce format sera en bibliothèque.')):(remove?tr('Statut de lecture retiré'):el.dataset.state==='read'?tr('Marqué comme lu'):tr('Ajouté à vos livres à lire')));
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
    case 'readerGroup':
      return openReaderGroup({api,modal,openDialog,refresh,report,toast});
    case 'importReaders':
      return adminForm('directory',tr('Importer des utilisateurs'),true,null,{service:'',params:['list'],setup:()=>directoryLogos(modal)});
    case 'librariesForReaders':
      navigate('services','libraries');
      break;
    case 'loadReaders': {
      return adminForm('directory',tr('Accéder à la liste des utilisateurs'),true,null,{service:'',params:[id],setup:directoryLogos});
    }
    case 'newUser':
      return adminForm('account',tr('Ajouter un compte'),true,null,{service:'',params:['new']});
    case 'editUser': {
      const u=modal.account?.passwordTarget();
      if(!u || u.id!==Number(id)) return;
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
      return selfForm(unlink?'unlink':'link',unlink?tr('Dissocier mon identité OIDC'):tr('Associer mon identité OIDC'));
    }
    case 'peerShares':
      return adminForm('peer',tr('Partager mon catalogue'),false,null,{service:''});
    case 'peerCopy': {
      const input=modal.querySelector('[name=peerKey]');
      if (!input) return;
      try {
        await navigator.clipboard.writeText(input.value);
        toast(tr('Clé copiée'));
      } catch {
        input.focus();
        input.select();
        toast(tr('Copiez la ligne sélectionnée.'));
      }
      return;
    }
    case 'coverCache':
    case 'coverPreview': {
      const current = dialogVersion, preview = a === 'coverPreview';
      const [{html},{showCoverCache}]=await Promise.all([api('cover-cache', {action:'preview',view:preview?'confirm':'settings'}),import('./cover-cache.js')]);
      if (current !== dialogVersion || preview && !modal.open) break;
      showCoverCache(modal,openDialog,preview ? tr('Vider le cache des jaquettes ?') : tr('Cache des jaquettes'),html);
      break;
    }
    case 'oidc':
      return adminForm('oidc', 'OpenID Connect');
    case 'smtp':
      return adminForm('smtp', tr('Envoi par mail'));
    case 'mailTemplate':
      return adminForm('mailTemplate',tr('Modèle du mail'));
    case 'restoreMail':
      for (const [k,v] of Object.entries(el.form.mailDefaults)) el.form.elements[k].value = v;
      el.form.dispatchEvent(new Event('input'));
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
    case 'destination':
      return adminForm('destination',tr('Classement et destinations'),true,null,{service:id,help:el.dataset.importHelp});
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
      if(!r?.canPickTorrent) return;
      const title=r.status==='done'?tr('Choisir le fichier du tome'):tr('Vérifier le tome');
      openDialog(title,localize('<p role="status">Lecture des fichiers terminés dans qBittorrent…</p>'));
      const version=dialogVersion;
      try {
        const [{html},{showFileSizes}]=await Promise.all([api('torrent/files?view=choice&request='+r.id),import('./cover-cache.js')]);
        if(modal.open && version===dialogVersion) {
          openDialog(title,html,true);
          showFileSizes(modal);
        }
      } catch(err) {
        if(modal.open && version===dialogVersion) openDialog(title,'<p>'+esc(err.message)+'</p>');
      }
      break;
    }
    case 'storage': {
      openDialog(tr('Faire de la place'),localize`<p role="status">Vérification en cours…</p>`);
      const version=dialogVersion;
      const [{html},{showFileSizes}]=await Promise.all([api('library/space?view=form'),import('./cover-cache.js')]);
      if(version!==dialogVersion || !modal.open) return;
      openDialog(tr('Faire de la place'),html);
      showFileSizes(modal);
      for(const row of modal.querySelectorAll('.spaceList [data-origin]')) {
        const {origin}=row.dataset;
        row.innerHTML=libraryLogo(origin)+' '+esc(originName(origin));
      }
      const form=modal.querySelector('form');
      if(form) spaceTotal(form);
      return;
    }
    case 'archiveLabels':
      return adminForm('archives',tr('Classer les archives'),true,null,{service:''});
    case 'classification':
      return adminForm('classification',tr('Classement des demandes'),true,null,{service:''});
    case 'noticeBooks':
      shelfTab='alerts';
      return navigate('favorites');
    case 'noticeSettings':
      return adminForm('notifications',tr('Mes notifications'),true,null,{service:''});
    case 'webhook':
      return adminForm('webhook',tr('Notifications'),true,null,{service:''});
    case 'scheduler':
      return adminForm('scheduler',tr('Réglages de la file'),false,null,{service:''});
    case 'policy':
    case 'manage-account':
      return adminForm('account',tr('Gestion du compte'),true,null,{
        service:'',params:[id],query:{view:'center'},
        open:(fields,{openAccountCenter})=>openAccountCenter(state,Number(id),el.dataset.section||'requests',fields,{api,openDialog,modal,refresh,toast,report}),
      });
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
    case 'moreFormats':
    case 'moreDistant':
    case 'moreOffers': {
      const area=el.closest('.sourceWork');
      const inline=area.classList.contains('filePage');
      expandOffers(el.closest('.offerList,.distantList'),inline?fileView.result:selection,inline,a);
      break;
    }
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
      await editService(id);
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
      return choose(task(id));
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
    case 'reselect':
    case 'approve':
      await requestAction(id, a);
      break;
    case 'classify':
    case 'emailBook':
    case 'sendFile':
    case 'deleteRequest':
    case 'reject':
    case 'recover':
    case 'complete':
    case 'cancel':
    case 'retry':
      return adminForm('request',tr('Demandes'),false,null,{
        service:'',params:[a,id],
        setup() {
          const summary=modal.querySelector('.removeSummary');
          if (!summary) return;
          const request=task(id);
          if(request) summary.querySelector('.thumb').innerHTML=cover(request.book,request.format,request.category||undefined);
          const time=summary.querySelector('time');
          time.textContent=date(Number(time.dataset.created));
        },
      });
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
    case 'peerGrant':
    case 'peerRevoke': {
      const revoke=action==='peerRevoke', version=dialogVersion, account=state.user.id;
      if (revoke && !window.confirm(tr('Révoquer cette clé de partage ?'))) return;
      const payload=revoke?{action:'revoke',id,confirm:true}:{action:'create',label:data.label,files:!!form.elements.files?.checked};
      const {html}=await api('peer/grants',payload);
      if (modal.open && version===dialogVersion && state.user?.id===account)
        openDialog(tr('Partager mon catalogue'),html);
      return;
    }
    case 'mcp-lookup': {
      const version=dialogVersion;
      const online=form.elements.online.checked;
      await api('mcp/access',{mode:'lookup',online});
      await refresh();
      if(version===dialogVersion && modal.open){
        const [setup,{showConnector}]=await Promise.all([api('mcp/setup'),import('./mcp-setup.js')]);
        if(version===dialogVersion && modal.open) showConnector(setup,{modal,openDialog},'',0);
      }
      toast(tr('Accès mis à jour. La clé reste la même.'));
      return;
    }
    case 'mcp-access': {
      const version=dialogVersion;
      const online=state.mcp.enabled ? state.mcp.online : !!form.elements.online?.checked;
      const {showConnector}=await import('./mcp-setup.js');
      const result=await api('mcp/access',{mode:data.mode,online,setup:true});
      if(version===dialogVersion && modal.open) showConnector(result,{modal,openDialog},result.key);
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
      const origin = route;
      const remove = action === 'seriesReset';
      const result = await api('series',{...data,bookId:id,remove});
      modal.close();
      seriesOptions.id = remove ? '' : result.id;
      seriesOptions.onlyMissing = false;
      seriesOptions.volumePage=0;
      await refresh();
      if (route === origin && origin !== 'series') navigate('series');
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
      else toast(action === 'setup' ? tr('Compte propriétaire créé') : tr('Connexion réussie'));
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
        if (form.hasAttribute('data-later')) data.deferChoice = true;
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
      const preview=api('account-import/preview',{...data,render:true,provider:id,server:source.directoryServer});
      form.elements.password.value='';
      delete data.password;
      const result=await preview;
      if(version!==dialogVersion || !modal.open) return;
      openDialog(tr('Choisir les lecteurs à importer'),result.html,true);
      bindSelection(modal.querySelector('.accountSelection'),result.rows);
      break;
    }
    case 'confirmReaders': {
      const version=dialogVersion;
      const keys=new FormData(form).getAll('readerKey');
      const {added,existing}=await api('account-import/confirm',{token:form.dataset.token,keys,profile:readerProfile(form)});
      const showImported = modal.open && version===dialogVersion;
      if(showImported) modal.close();
      await refresh();
      if(showImported && !modal.open && version===dialogVersion && ['services','users'].includes(route)){
        importedOrigin=id;
        if(route==='services') navigate('users');
        else render();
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
      const [{html},{showCoverCache}]=await Promise.all([api('cover-cache', {action:'clear',through:Number(data.through),confirm:true,view:'result'}),import('./cover-cache.js')]);
      if (current===dialogVersion && modal.open) showCoverCache(modal,openDialog,tr('Cache des jaquettes'),html);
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
    case 'archiveLabels':
      await mutate('archive-labels',{fields:data},tr('Catégories enregistrées'));
      break;
    case 'classification':
      await mutate('classification',classificationData(form),tr('Classement enregistré'));
      break;
    case 'classify':
      await mutate('requests/'+id+'/classify',data,tr('Demande classée'));
      break;
    case 'notifications':
    case 'webhook': {
      const settings = {};
      for (const {dataset:{channel}} of form.querySelectorAll('[data-channel]')) {
        const events = [...form.querySelectorAll('[data-via="'+channel+'"]:checked')].map(el=>el.dataset.event);
        const enabled = form.elements[channel+'Enabled']?.checked ?? events.length>0;
        settings[channel] = {enabled, events};
      }
      Object.assign(settings.email,{recipient:data.recipient,pauseWatches:!data.watches});
      if(settings.webhook) Object.assign(settings.webhook,{url:data.url,token:data.token,clearToken:!!data.clearToken});
      await mutate('notifications',settings,tr('Notifications enregistrées'));
      break;
    }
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
    const selection=JSON.parse(fields.localSelection.value).filter(id=>id!==input.value);
    if(input.checked) selection.push(input.value);
    fields.localSelection.value=JSON.stringify(selection);
    drawSelection(input.form);
  }
  if(['highlightCount','shuffleLocal'].includes(input.name)) drawSelection(input.form);
  if(['highlightProvider','highlightSource','highlightMode','autoArt'].includes(input.name)){
    if(input.name==='highlightProvider') chartFields(input.form);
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
      fields.total.value = (known.localTotal ?? known.total) || '';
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
  if(input.name==='source' && $('#manualSource')) manualSource(input.value);
});
// Keep portrait artwork edge to edge, including the publisher's printed spine.
// Preserve the original ratio for outliers such as square covers and spreads.
document.addEventListener('load', ({target:img})=>{
  if(!img.matches?.('[data-binding] .cover img') || !img.naturalHeight)return;
  if(img.closest('[data-binding]').dataset.binding==='audio')return;
  const ratio=img.naturalWidth/img.naturalHeight;
  const unusual=ratio<.57 || ratio>.78;
  img.classList.toggle('unusualAspect',unusual);
  if(img.closest('.jacketArt'))return;
  if(unusual && img.currentSrc.startsWith(location.origin+'/')){
    img.parentElement.style.setProperty('--jacket','url('+JSON.stringify(img.currentSrc)+')');
  }else img.parentElement.style.removeProperty('--jacket');
},true);
document.addEventListener(
  'error',
  (e) => {
    if (e.target.matches?.('.jacketArt img')) jacketError(e.target);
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
    if (managedPage(route)) navigate('browse');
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
const plexSetup=returnFromPlex();
const pendingMailLink=mailLinkKey();
refresh()
  .then(() => {
    const result = new URLSearchParams(location.search).get('oidc');
    navigationReady=true;
    if(plexSetup){
      navigate('community','identities');
      return finishPlexSetup(plexSetup,state,{api,openDialog,modal}).catch(e=>
        openDialog('Plex','<p role="alert">'+esc(e.message)+'</p>'+button('close',tr('Fermer'))));
    }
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
