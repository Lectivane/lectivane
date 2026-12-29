import { tr } from './locale.js';
import {bookKind} from './ui.js';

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
  for (const {book,format,origin} of state.library) {
    book.annotation=state.annotations?.[origin+':'+format+':'+book.id];
    if (!book.archiveGroup) continue;
    book.archiveLabel=labels[book.archiveGroup] || (book.archiveLegacyGroup && labels[book.archiveLegacyGroup]);
    book.relatedCategory=state.archiveRelations?.[book.archiveGroup];
  }
}
