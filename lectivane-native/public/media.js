import { tr } from './locale.js';
import {displayKind} from './ui.js';
export {displayKind};

// Manga and BD remain digital books in the search API and on download.
export const transportFormat = value => ['manga','bd','review'].includes(value) ? 'book' : value;
export function archiveEvidence(book) {
  if (!book) return '';
  if (book.archiveLabel) return tr('Choix de l’administrateur');
  if (book.annotation?.category) return tr('Correction validée dans Lectivane');
  if (book.copyCategory) return tr('Catégorie de la demande');
  if (book.mediaKind && book.mediaKind!=='book' && book.mediaKind!==(book.relatedCategory||book.archiveShelf||book.archiveMatch)) return '';
  if (book.relatedCategory) return tr('Autre exemplaire reconnu');
  if (book.archiveShelf==='review') return tr('Bibliothèques en désaccord');
  if (book.archiveShelf) return tr('Bibliothèque d’origine');
  if (book.archiveMatch) return tr('Autre exemplaire reconnu');
  return '';
}
// An unlabelled archive is a book by default. Keep it discoverable in
// the owner's review list, independently of its display profile.
export function needsClassification(book,settings) {
  const kind=displayKind(book,'book',settings);
  return kind==='review' || (kind==='book' && ['cbz','cbr'].includes(book.archiveFormat) &&
    !book.archiveLabel && !book.annotation?.category && !book.copyCategory && !book.archiveShelf &&
    !book.relatedCategory && !settings?.enabled);
}

export function matchesFormat(book, filter, settings, chosen) {
  if (!book) return false;
  if (filter==='all') return true;
  const format=transportFormat(filter);
  return (!chosen || chosen===format) && book.formats.includes(format) &&
    (filter==='review'?needsClassification(book,settings):displayKind(book, format, settings)===filter);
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
