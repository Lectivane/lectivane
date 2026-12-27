import { localize, tr } from './locale.js';
import {button, dataId, esc, icon, pageTitle, permission, segments, select, sourceLabel} from './ui.js';
import {languageCode, languageNames} from './languages.js';
import {fileLabel, distantDisclosure} from './selection.js';
import {noMatch} from './suggestions.js';

export function fileScopes(rules) {
  const scopes = {};
  if (permission(rules,'book') !== 'deny') scopes.books = tr('Livres');
  if (permission(rules,'audio') !== 'deny') scopes.audio = tr('Livres audio');
  const manga = permission(rules,'manga') !== 'deny', bd = permission(rules,'bd') !== 'deny';
  if (manga || bd) scopes.comics = manga && bd ? tr('Mangas et BD') : manga ? tr('Mangas') : tr('BD');
  return scopes;
}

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

const extension = /\b(epub|zip|pdf|mobi|azw3|m4b|mp3|flac|cbz|cbr|opus|m4a|ogg|txt|fb2|wav)\b/i;
export function prepareOffers(data) {
  for (const o of [...data.rows, ...(data.distant || [])]) {
    o.type = (o.ext || o.name?.match(extension)?.[1] || '').toUpperCase();
    o.lang = languageNames[languageCode(o.language)] || o.language || tr('Inconnue');
  }
  return data;
}

export function filterOffers(rows, {bySource, byType, byLanguage, byOrder} = {}) {
  const list = rows.filter(o =>
    (!bySource || sourceLabel[o.source] === bySource) &&
    (!byType || o.type === byType) && (!byLanguage || o.lang === byLanguage)
  );
  if (byOrder === 'small') list.sort((a,b) => (a.size || Infinity) - (b.size || Infinity));
  if (byOrder === 'large') list.sort((a,b) => (b.size || 0) - (a.size || 0));
  if (byOrder === 'seeds') list.sort((a,b) => (b.seeds ?? -1) - (a.seeds ?? -1));
  return list;
}

function offerButton(o, id, admin, inline) {
  const label = !o.enabled && (id || admin) ? tr('Client à configurer') : o.distant ? tr('Examiner') :
    !inline ? tr('Choisir') : o.direct ? tr('Télécharger') : tr('Demander');
  return `<button type="button" class="release" data-action="${id ? 'pick' : inline ? 'reviewFile' : 'chooseFile'}" ${dataId(id || '')} data-ticket="${esc(o.ticket)}">
    <span class="releaseCopy"><b>${esc(o.title || o.name)}</b>${fileLabel(o)}</span>
    <span class="pickFile">${label}${icon('ChevronRight', 16)}</span></button>`;
}

export function offersList(data, admin, inline = false) {
  const list = filterOffers(data.rows, data.filters);
  return list.map(o => offerButton(o, data.id, admin, inline)).join('') ||
    localize`<div class="noFiles"><p>Aucun fichier ne correspond aux filtres.</p>${button('resetOffers',tr('Effacer les filtres'),'RotateCcw','link')}</div>`;
}

function offerFilters(data, inline) {
  const field = (name, label, values, all) => {
    const choices = values.map ? {
      '': all, ...Object.fromEntries([...new Set(values.filter(Boolean))].sort().map(v => [v,v]))
    } : values;
    return select(name, label, choices, data.filters?.[name] || '');
  };
  return `<div ${inline ? '' : 'id="resultFilters"'} class="offerFilters">
    ${field('bySource',tr('Source'),data.rows.map(o => sourceLabel[o.source]),tr('Toutes'))}
    ${field('byType',tr('Fichier'),data.rows.map(o => o.type),tr('Tous'))}
    ${field('byLanguage',tr('Langue estimée'),data.rows.map(o => o.lang),tr('Toutes'))}
    ${field('byOrder',tr('Trier par'),{default:tr('Pertinence'), small:tr('Taille croissante'), large:tr('Taille décroissante'), seeds:tr('Sources torrent')})}
  </div>`;
}

export function offersHTML(data, admin, inline = false) {
  const count = data.rows.length;
  const refine = button(inline ? 'editQuery' : 'refineFiles', count ? tr('Affiner') : tr('Affiner la recherche'), 'Search', 'link');
  const message = data.book ? noMatch(data.excluded,tr('La recherche')) : !count && data.errors.length
    ? tr('Aucun fichier trouvé auprès des sources disponibles.') : tr('Aucun fichier trouvé pour cette recherche.');
  const caption = count + (count === 1 ? tr(' fichier') : tr(' fichiers'));
  return (languageNames[data.language] && !inline
    ? localize`<small class="languageHint">${icon('Languages',15)} ${languageNames[data.language]} uniquement</small>` : '') +
    (data.errors.length ? `<p class="notice">Indisponible · ${esc(data.errors.join(', '))}</p>` : '') +
    (count
      ? `<div class="line resultCount"><b role="status">${caption}${inline ? tr(' pour « ') + esc(data.q) + ' »' : ''}</b>${refine}</div>
        ${offerFilters(data,inline)}
        <div ${inline ? '' : 'id="offerRows"'} class="offerList">${offersList(data, admin, inline)}</div>`
      : `<div class="noFiles" role="status">${icon('SearchX',23)}<p>${esc(message)}</p>${refine}</div>`) +
    (data.distant?.length ? distantDisclosure(data.distant, data.distant.map(o => offerButton(o,data.id,admin,inline)).join('')) : '');
}

export function filesPage(view, scopes, admin, language) {
  let body;
  if (view.pending) {
    body = localize`<div class="loading" role="status">${icon('LoaderCircle',17)} Recherche des fichiers pour « ${esc(view.q)} »…</div>`;
  } else if (view.result) {
    body = offersHTML(view.result, admin, true);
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
