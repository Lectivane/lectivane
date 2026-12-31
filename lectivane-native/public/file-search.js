import { localize, tr } from './locale.js';
import {button, dataId, esc, icon, pageTitle, segments} from './ui.js';
import {languageNames} from './languages.js';
import {fileLabel, distantDisclosure, otherFormatsDisclosure} from './selection.js';

export const fileScopes = policy => Object.fromEntries(policy.scopes);

export function initialScope(scopes, format) {
  const preferred = format === 'audio' ? 'audio' : ['manga','bd','review'].includes(format) ? 'comics' : 'books';
  return scopes[preferred] ? preferred : Object.keys(scopes)[0];
}

export function searchTabs(files = false) {
  return localize`<div class="searchTabs" role="group" aria-label="Rechercher dans">
    <button type="button" data-action="searchTab" data-id="catalogue" aria-pressed="${!files}">${icon('BookOpen',17)} Catalogue</button>
    <button type="button" data-action="searchTab" data-id="files" aria-pressed="${files}">${icon('Download',17)} Fichiers à télécharger</button>
  </div>`;
}

export function prepareOffers(data) {
  data.errors ||= [];
  data.byTicket = new Map([...data.rows,...(data.otherFormats||[]),...(data.distant||[])].map(row=>[row.ticket,row]));
  return data;
}

export function filterOffers(rows, {bySource, byType, byLanguage, byOrder} = {}) {
  const list = rows.filter(o =>
    (!bySource || o.source === bySource) &&
    (!byType || o.type === byType) && (!byLanguage || o.lang === byLanguage)
  );
  if (byOrder === 'small') list.sort((a,b) => (a.size || Infinity) - (b.size || Infinity));
  if (byOrder === 'large') list.sort((a,b) => (b.size || 0) - (a.size || 0));
  if (byOrder === 'seeds') list.sort((a,b) => (b.seeds ?? -1) - (a.seeds ?? -1));
  return list;
}

function offerButton(o, id, inline) {
  return `<button type="button" class="release" data-action="${id ? 'pick' : inline ? 'reviewFile' : 'chooseFile'}" ${dataId(id || '')} data-ticket="${esc(o.ticket)}">
    <span class="releaseCopy"><b>${esc(o.title || o.name)}</b>${fileLabel(o)}</span>
    <span class="pickFile">${esc(o.label)}${icon('ChevronRight', 16)}</span></button>`;
}

const windowSize=40;
const limits = {moreOffers:'limit',moreDistant:'farLimit',moreFormats:'formatsLimit'};
function offerWindow(list,data,inline,action='moreOffers') {
  const size=data[limits[action]];
  const shown=list.slice(0,size||windowSize);
  const more=list.length-shown.length;
  return shown.map(o=>offerButton(o,data.id,inline)).join('')+
    (more ? button(action,tr('Afficher plus de fichiers (')+more+')','ChevronDown','link moreFiles') : '');
}
export function offersList(data, inline = false) {
  const list = filterOffers(data.rows, data.filters);
  return offerWindow(list,data,inline) ||
    localize`<div class="noFiles"><p>Aucun fichier ne correspond aux filtres.</p>${button('resetOffers',tr('Effacer les filtres'),'RotateCcw','link')}</div>`;
}

export function expandOffers(area,data,inline,action) {
  const key=limits[action];
  const at=data[key]||windowSize;
  data[key]=at+windowSize;
  const list=action==='moreDistant'?data.distant:data.otherFormats;
  area.innerHTML=action==='moreOffers'?offersList(data,inline):offerWindow(list,data,inline,action);
  area.querySelectorAll('.release')[at]?.focus({preventScroll:true});
}

export function offersHTML(data, inline = false) {
  const count = data.rows.length;
  const refine = button(inline ? 'editQuery' : 'refineFiles', count ? tr('Affiner') : tr('Affiner la recherche'), 'Search', 'link');
  const message = data.message || tr('Aucun fichier trouvé pour cette recherche.');
  const caption = count + (count === 1 ? tr(' fichier') : tr(' fichiers'));
  return (languageNames[data.language] && !inline
    ? localize`<small class="languageHint">${icon('Languages',15)} ${languageNames[data.language]} uniquement</small>` : '') +
    (data.errors.length ? `<p class="notice">Indisponible · ${esc(data.errors.join(', '))}</p>` : '') +
    (count
      ? `<div class="line resultCount"><b role="status">${caption}${inline ? tr(' pour « ') + esc(data.q) + ' »' : ''}</b>${refine}</div>
        ${data.filtersHTML}
        <div ${inline ? '' : 'id="offerRows"'} class="offerList">${offersList(data, inline)}</div>`
      : `<div class="noFiles" role="status">${icon('SearchX',23)}<p>${esc(message)}</p>${refine}</div>`) +
    (data.otherFormats?.length ? otherFormatsDisclosure(data.otherFormats, offerWindow(data.otherFormats,data,inline,'moreFormats')) : '') +
    (data.distant?.length ? distantDisclosure(data.distant, offerWindow(data.distant,data,inline,'moreDistant')) : '');
}

export function filesPage(view, scopes, language) {
  let body;
  if (view.pending) {
    body = localize`<div class="loading" role="status">${icon('LoaderCircle',17)} Recherche des fichiers pour « ${esc(view.q)} »…</div>`;
  } else if (view.result) {
    body = offersHTML(view.result, true);
  } else {
    const valid = [...view.q].length >= 2;
    const hint = view.error || (valid ? tr('Rechercher des fichiers pour « ') + view.q + ' »' : tr('Saisissez au moins deux caractères dans la barre de recherche.'));
    body = `<div class="noFiles" role="status"><p>${esc(hint)}</p>${valid ? button('searchFiles',view.error ? tr('Réessayer') : tr('Rechercher'),'Search','primary') : ''}</div>`;
  }
  return pageTitle(tr('Résultats de recherche')) + searchTabs(true) + localize`<section class="sourceWork filePage" aria-label="Fichiers à télécharger">
    <div class="sectionHead">
      ${segments('fileScope', scopes, view.scope, {books:'BookOpen', comics:'BookCopy', audio:'Headphones'})}
      ${languageNames[language] ? button('filters', languageNames[language]+tr(' uniquement'), 'Languages', 'link searchLang') : ''}
    </div>
    ${body}
  </section>`;
}
