import { localize, tr } from './locale.js';
import {
  button, cover, dataId, date, empty, esc, formatIcon, formatName, icon, pageTitle,
  segments, select, submit, targets,
} from './ui.js';

const reasons = {
  wrong: tr('Mauvais livre'),
  edition: tr('Mauvaise édition'),
  file: tr('Fichier illisible ou incomplet'),
  audio: tr('Problème de son ou de chapitres'),
  language: tr('Langue incorrecte'),
  missing: tr('Livre inaccessible ou manquant'),
  metadata: tr('Erreur sur la fiche ou la couverture'),
  other: tr('Autre problème'),
};
const labels = { open: tr('Ouvert'), working: tr('En cours'), resolved: tr('Résolu'), archive: tr('Archivé'), restore: tr('Restauré') };
export const issueStatus = (item) => `<span class="status issueStatus ${item.purgeAt?'archive':esc(item.status)}">${esc(labels[item.purgeAt?'archive':item.status])}</span>`;
const source = (origin) => targets[origin] || (origin === 'local' ? 'Lectivane' : origin ? tr('Bibliothèque personnelle') : tr('Catalogue'));
const edition = (item) => `${icon(formatIcon[item.format], 14)} ${formatName[item.format]} · ${esc(source(item.origin))}`;
const thumb = (book, format) => `<span class="issueCover">${cover(book, format)}</span>`;

export function issueOptions(state, b, format, copies) {
  // Prefer the actual edition from the library, even on a search result from a different provider.
  const editions = new Map();
  for (const { origin, book } of copies) {
    if (!editions.has(origin) || book.id === b.id) editions.set(origin, book.id);
  }
  if (!editions.size) editions.set('', b.id);
  return [...editions].map(([origin, id]) => ({
    origin, id,
    existing: state.issues.find(i => i.user_id === state.user.id && i.book.id === id &&
      i.origin === origin && i.format === format && i.status !== 'resolved'),
  }));
}

export function issueLink(state, book, format, copies) {
  if (!state.user) return '';
  const options = issueOptions(state, book, format, copies);
  const links = options.filter(o => o.existing).map(o =>
    button('issue', tr('Suivre le signalement') + (options.length > 1 ? ' · ' + source(o.origin) : ''),
      'History', 'link', dataId(o.existing.id)));
  if (options.some(o => !o.existing))
    links.push(button('reportIssue', tr('Signaler un problème'), 'CircleAlert', 'link',
      dataId(book.id) + ` data-format="${format}"`));
  return `<div class="issueLinks">${links.join('')}</div>`;
}

export function reportForm(state, book, format, copies) {
  const available = issueOptions(state, book, format, copies).filter(o => !o.existing);
  const choices = Object.fromEntries(available.map(o => [o.origin, source(o.origin)]));
  const categories = { ...reasons };
  if (format !== 'audio') delete categories.audio;
  return localize`<form data-form="reportIssue" ${dataId(book.id)} data-format="${format}">
    <div class="issueBook">${thumb(book, format)}
      <div><strong>${esc(book.title)}</strong><small>${esc(book.author)}</small>
        <small>${icon(formatIcon[format], 15)} ${formatName[format]}</small></div>
    </div>
    ${select('origin', tr('Exemplaire concerné'), choices, available[0]?.origin)}
    ${select('category', tr('Nature du problème'), { '': tr('Choisir un motif'), ...categories }, '', true)}
    <small data-edition-hint hidden>Indiquez le tome, l’année de l’édition attendue et, si possible, son éditeur ou son ISBN. Le responsable de cette bibliothèque pourra lire ce signalement.</small>
    <label class="field">Description<textarea name="message" rows="4" maxlength="2000" required
      placeholder="Que se passe-t-il ? Indiquez par exemple la page ou le chapitre."></textarea></label>
    <small>Seuls les administrateurs et vous pouvez lire cet échange.</small>
    ${submit(tr('Envoyer le signalement'), 'CircleAlert')}
  </form>`;
}

const expiry=item=>tr('Suppression définitive le')+' '+date(item.purgeAt);
function archiveControl(item) {
  if (!item.delegated || item.status!=='resolved') return '';
  const label=item.purgeAt?tr('Restaurer'):tr('Archiver');
  return button('archiveIssue',label,item.purgeAt?'RotateCcw':'Archive','',dataId(item.id)+
    ` aria-label="${esc(label+' · '+item.book.title)}"`);
}

export function issueArchiveForm(item) {
  return `<form data-form="issueArchive" ${dataId(item.id)} data-updated="${item.updated}" data-op="${item.purgeAt?'restore':'archive'}">
    <div class="issueBook">${thumb(item.book,item.format)}<div><strong>${esc(item.book.title)}</strong><small>${edition(item)}</small></div></div>
    <p>${item.purgeAt?tr('Ce signalement retrouvera sa place dans « Résolus ». Sa suppression sera annulée.'):
      tr('Le signalement quittera la liste pour tous les participants. Vous pourrez le restaurer dans « Archivés » pendant 30 jours.')}</p>
    ${item.purgeAt?'':`<p class="notice">${tr('Après ce délai, le signalement et ses messages seront supprimés définitivement. Le livre sera conservé.')}</p>`}
    <div class="issueCommands">${button('close',tr('Annuler'))}${submit(item.purgeAt?tr('Restaurer'):tr('Archiver'),item.purgeAt?'RotateCcw':'Archive')}</div>
  </form>`;
}

export function issuesView(state, tab) {
  const list = state.issues;
  const items = list.filter(i => i.purgeAt ? tab==='archived' : tab==='all' || i.status===tab);
  const tabs = { all: tr('Tous'), open: tr('Ouverts'), working: tr('En cours'), resolved: tr('Résolus'), archived:tr('Archivés') };
  const counts = { open: list.filter(i => i.status === 'open').length, archived:list.filter(i=>i.purgeAt).length };
  const header = pageTitle(state.user.admin || list.some(i=>i.delegated) ? tr('Signalements') : tr('Mes signalements'), '') +
    segments('tab', tabs, tab, {}, counts);
  if (tab==='archived' && !items.length) return header+empty('Archive',tr('Aucun signalement archivé'),tr('Les signalements archivés sont conservés pendant 30 jours.'));
  if (!items.length)
    return header + empty('CircleCheck', tab === 'all' ? tr('Aucun signalement') : tr('Aucun signalement dans cette catégorie'),
      tr('Pour signaler un problème, ouvrez la fiche du livre et choisissez le format concerné.'),
      button('nav', tr('Ma bibliothèque'), 'LibraryBig', '', dataId('library')));
  return header + `<div class="issueList">${items.map(i => `
    <article class="issueLine"><button class="issueRow" data-action="issue" ${dataId(i.id)}>
      ${thumb(i.book, i.format)}
      <span class="issueText">
        <span class="issueTag">${issueStatus(i)}<small>n° ${i.id} · ${edition(i)}</small></span>
        <strong>${esc(i.book.title)}</strong>
        <span>${esc(reasons[i.category])}</span>
        <small>${state.user.admin || i.delegated ? esc(i.name) + ' · ' : ''}${date(i.updated)}</small>
        ${i.purgeAt?`<small class="issueExpiry">${expiry(i)}</small>`:''}
      </span>
      ${icon('ChevronRight', 18)}
    </button>${archiveControl(i)}</article>`).join('')}</div>`;
}

export function threadForm(item, libraryLink = '') {
  return localize`<form data-form="issue" ${dataId(item.id)}>
    <div class="issueBook">${thumb(item.book, item.format)}
      <div><strong>${esc(item.book.title)}</strong>
        <small>${item.book.author ? esc(item.book.author) + ' · ' : ''}${edition(item)}</small>
        <span>${esc(reasons[item.category])}</span>${libraryLink}</div>
    </div>
    <div id="issueHistory" aria-live="polite">Chargement du suivi…</div>
    <label class="field">Message<textarea name="message" rows="3" maxlength="2000"
      placeholder="Ajoutez une précision ou une réponse…"></textarea></label>
    <div class="issueCommands"></div>
  </form>`;
}

export function threadHistory(rows, user) {
  return `<ol class="issueThread">${rows.map((event, index) => {
    const status = event.status === 'open' && index > 0 ? tr('Rouvert') : labels[event.status];
    return `<li class="${event.admin ? 'staff' : ''}">
      <div><b>${event.user_id === user.id ? tr('Vous') : esc(event.name)}</b>
        ${event.admin ? localize('<small>Administration</small>') : ''}
        <small>${date(event.created)}</small></div>
      ${status ? `<span class="status issueStatus ${esc(event.status)}">${status}</span>` : ''}
      ${event.message ? `<p>${esc(event.message)}</p>` : ''}
    </li>`;
  }).join('')}</ol>`;
}

export function threadCommands(item, user) {
  const change = (status, label, glyph) =>
    `<button type="submit" class="btn" data-status="${status}">${icon(glyph, 16)} ${label}</button>`;
  if (item.status === 'resolved')
    return (item.purgeAt?`<small class="issueExpiry">${expiry(item)}</small>`:'')+
      change('open', tr('Rouvrir le signalement'), 'RotateCcw')+archiveControl(item);
  return submit(tr('Répondre'), 'ArrowUpRight') + (user.admin || item.delegated
    ? (item.status === 'open' ? change('working', tr('Prendre en charge'), 'Clock') : '') +
      change('resolved', tr('Marquer résolu'), 'CircleCheck') : '');
}
