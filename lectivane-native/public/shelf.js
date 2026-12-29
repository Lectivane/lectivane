import { localize, tr } from './locale.js';
import { button, dataId, esc, icon, segments } from './ui.js';

export function shelfBooks(state, tab) {
  if (tab === 'kobo') return [];
  if (tab === 'alerts') {
    // A book may be watched separately as an ebook and an audiobook.
    return (state.watches || []).map(({ book, format }) => ({
      ...book, preferred: format, formats: [format],
    }));
  }
  if (tab === 'favorites') return state.favorites;
  if (!state.shelfEnabled) return [];
  return (state.shelf || []).filter(row => row.state === tab).map(row => row.book);
}

export function shelfFilters(state, tab) {
  const tabs = {
    favorites: tr('Favoris'),
    ...(state.shelfEnabled ? {reading:tr('Mes lectures'), want: tr('À lire'), read: tr('Lus')} : {}),
    alerts: tr('Alertes'),
    ...(state.kobo?.linked ? {kobo: tr('Ma Kobo')} : {}),
  };
  const counts = Object.fromEntries(Object.keys(tabs).map(k => [k, shelfBooks(state, k).length]));
  if (tabs.kobo) counts.kobo=state.kobo.books.length;
  delete counts.reading;
  const glyphs = {reading:'BookOpen', kobo:'BookOpen', favorites: 'Bookmark', want: 'BookOpen', read: 'CheckCheck', alerts: 'Bell'};
  const hint = tab==='reading' ? tr('Vos 20 dernières lectures disponibles. La progression, les signets et les notes sont privés.') : tab === 'kobo' ? '' : tab === 'alerts'
    ? state.watchesPaused ? tr('Alertes en pause. Réactivez-les dans Mes notifications.') : tr('Vous recevrez un e-mail personnel quand le format choisi sera disponible. Ouvrez la fiche pour arrêter une alerte.')
    : state.shelfEnabled ? tr('Cette étagère est privée. Sur une fiche, choisissez « À lire » ou « Lu ». Le marque-page garde vos favoris à part.') : '';
  return `<div class="shelfTabs">
    ${segments('shelfTab', tabs, tab, glyphs, counts)}
    ${tab==='alerts'?button('noticeSettings',tr('Mes notifications'),'Settings2','link'):''}
    ${hint ? `<small>${hint}</small>` : ''}
  </div>`;
}

export function readerActions(state, book, format, have) {
  if (!state.user) return '';
  const status = state.shelf?.find(row => row.book.id === book.id)?.state;
  const alert = state.watches?.find(row => row.book.id === book.id && row.format === format);
  const data = dataId(book.id) + ' data-format="' + esc(format) + '"';
  const statusButton = (value, label, glyph) => {
    const active = status === value;
    const hint = active ? tr('Retirer le statut « ') + label + ' »' : tr('Marquer ce titre comme « ') + label + ' »';
    return `<button type="button" class="btn" data-action="reading" data-state="${value}" ${data}
      aria-pressed="${active}" title="${hint}">${icon(active ? 'Check' : glyph, 15)}${label}</button>`;
  };
  const reading = state.shelfEnabled
    ? localize`<div role="group" aria-label="Mon étagère">${statusButton('want', tr('À lire'), 'BookOpen')}${statusButton('read', tr('Lu'), 'CheckCheck')}</div>`
    : '';
  const watch = alert
    ? button('watchBook', tr('Arrêter l’alerte'), 'Bell', 'link', data + ' data-remove="1"')
    : have ? '' : button('watchBook', tr('Me prévenir dès disponibilité'), 'Bell', 'link', data);
  return watch || reading ? `<div class="readerTools">${reading}${watch}
    ${alert?.attempts ? localize('<small role="status">Envoi retardé. Lectivane réessaiera automatiquement.</small>') : ''}</div>` : '';
}
