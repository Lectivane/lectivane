import { tr } from './locale.js';
import {bookKind, norm} from './ui.js';

// Manga and BD remain digital books in the search API and on download.
export const transportFormat = value => ['manga','bd','review'].includes(value) ? 'book' : value;
export function archiveEvidence(book) {
  if (!book) return '';
  if (book.archiveLabel) return tr('Choix de l’administrateur');
  if (book.annotation?.category) return tr('Correction validée dans Lectivane');
  if (book.copyCategory) return tr('Catégorie de la demande');
  if (bookKind('book',book,{})!=='book') return '';
  if (book.relatedCategory) return tr('Autre exemplaire reconnu');
  if (book.archiveShelf==='review') return tr('Bibliothèques en désaccord');
  if (book.archiveShelf) return tr('Bibliothèque d’origine');
  if (book.archiveMatch) return tr('Autre exemplaire reconnu');
  return '';
}
export function displayKind(book, format, settings) {
  if (format==='audio') return 'audio';
  if (book.archiveLabel) return book.archiveLabel;
  if (book.annotation?.category) return book.annotation.category;
  if (['manga','bd'].includes(book.copyCategory)) return book.copyCategory;
  const explicit=bookKind('book',book,{});
  if (explicit!=='book') return explicit;
  if (book.relatedCategory) return book.relatedCategory;
  if (['book','manga','bd','review'].includes(book.archiveShelf)) return book.archiveShelf;
  if (['manga','bd'].includes(book.archiveMatch)) return book.archiveMatch;
  if (['cbz','cbr'].includes(book.archiveFormat)) {
    return settings?.enabled ? settings[book.archiveFormat] || 'review' : 'review';
  }
  return 'book';
}

export function matchesFormat(book, filter, settings, chosen) {
  if (!book) return false;
  if (filter==='all') return true;
  const format=transportFormat(filter);
  return (!chosen || chosen===format) && book.formats.includes(format) &&
    displayKind(book, format, settings)===filter;
}

export function applyArchiveLabels(state) {
  const labels=state.archiveLabels || {};
  const series=new Map(), editions=new Map(), isolated=[];
  function remember(index,key,kind){
    if(!index.has(key)) index.set(key,kind);
    else if(index.get(key)!==kind) index.set(key,'review');
  }
  for (const {book,format,origin} of state.library) {
    book.annotation=state.annotations?.[origin+':'+format+':'+book.id];
    if (!book.archiveGroup) continue;
    delete book.relatedCategory;
    book.archiveLabel=labels[book.archiveGroup] || (book.archiveLegacyGroup && labels[book.archiveLegacyGroup]);
    const name=norm(book.seriesName||''), title=norm(book.title||''), author=norm(book.author||'');
    const kind=book.archiveLabel || book.copyCategory || book.archiveShelf;
    if(name.length>=6 && book.archiveLabel) remember(series,origin+':'+name,kind);
    const identity=title && author && !['auteur inconnu','unknown','anonyme'].includes(author) ?
      [origin,title,author,book.seriesNumber||''].join('|') : '';
    if(identity && ['manga','bd'].includes(kind)) remember(editions,identity,kind);
    if(!name && !book.archiveLabel && (!kind || kind==='book')) isolated.push({book,origin,title,identity});
  }
  // Only infer a missing series for archives from this same server. A generic
  // shelf can contain comics. Never use a substring or guess from CBZ alone.
  for (const {book,origin,title,identity} of isolated) {
    const prefix=title.match(/^(.+?) (?:(?:(?:tome|vol|t) ?)?\d{1,3}|artbook)\b/)?.[1];
    const kind=editions.get(identity) || (prefix && series.get(origin+':'+prefix));
    if(kind && kind!=='book') book.relatedCategory=kind;
  }
}
