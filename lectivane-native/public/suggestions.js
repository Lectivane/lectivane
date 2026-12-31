import { localize, tr } from './locale.js';
import { esc, icon, button, submit, dataId, bytes, formatName } from './ui.js';

import { authorHint, distantDisclosure, otherFormatsDisclosure, distantCheck } from './selection.js';
const control = (key, label, glyph, extra = '') =>
  `<button type="button" class="btn ${extra}" data-choice="${key}">${icon(glyph, 16)}${esc(label)}</button>`;

function fileInfo(o) {
  const tags = [
    o.lang,
    bytes(o.size),
    o.source,
    o.indexer,
    o.seeds == null ? '' : o.seeds + ' source' + (o.seeds === 1 ? '' : 's'),
  ].filter(Boolean);
  return `<div class="fileSummary">
    <div class="matchTags">${o.type ? `<span class="fileExt">${esc(o.type)}</span>` : ''}
      <span class="matchReason ${o.strongMatch ? 'strongMatch' : ''}">${esc(o.match)}</span>
      ${o.seeds === 0 ? localize('<span class="danger">Sans source</span>') : ''}
    </div>
    <strong>${esc(o.title)}</strong><small>${esc(tags.join(' · '))}</small>
    ${o.comparison?`<small class="matchEvidence">${esc(o.comparison)}</small>`:''}
  </div>`;
}

export function showSuggestions(root, book, format, { api, refresh, noteField, mailField }) {
  let rows = [],
    others = [],
    distant = [],
    choices = [],
    formatsOpen = false,
    expanded = false,
    empty = '',
    limit = 4,
    request,
    selected,
    submitting = false,
    term = book.title;
  const dialog = root.closest('dialog');
  const current = () => root.isConnected && dialog.open;
  root.innerHTML = localize`<div class="matchHeader"><h3>Fichiers sur Prowlarr <span class="matchCount"></span></h3>
    ${control('edit', tr('Affiner'), 'Search', 'link')}</div>
    <form class="line matchSearch" hidden>
      <input type="search" name="q" value="${esc(term)}" aria-label="Recherche sur Prowlarr" maxlength="160" required>
      ${submit(tr('Rechercher'), 'Search')}
    </form>
    <div class="matchResults" aria-live="polite"></div>`;
  const search = root.querySelector('form'),
    edit = root.querySelector('[data-choice="edit"]'),
    count = root.querySelector('.matchCount'),
    results = root.querySelector('.matchResults');
  function list() {
    selected = null;
    edit.hidden = false;
    count.textContent = rows.length || '';
    results.innerHTML = rows.length
      ? `<div class="matchList">${rows
          .slice(0, limit)
          .map(
            (o, i) => localize`<article class="matchRow">
        ${fileInfo(o)}
        <button type="button" class="btn pickMatch" data-choice="${i}" aria-label="Choisir ${esc(o.title)} · ${esc(o.indexer || o.source)}">Choisir ${icon('ChevronRight', 15)}</button>
      </article>`
          )
          .join('')}</div>
      ${rows.length > limit ? control('more', tr('Afficher plus de fichiers (') + (rows.length - limit) + ')', 'ChevronDown', 'link moreFiles') : ''}`
      : `<div class="matchEmpty">${icon('Search', 19)}<span>${esc(empty)}</span></div>`;
    const examine = (files, offset) => files.map((o,i) =>
      localize`<article class="matchRow">${fileInfo(o)}
        <button type="button" class="btn pickMatch" data-choice="${offset+i}" aria-label="Examiner ${esc(o.title)}">Examiner ${icon('ChevronRight',15)}</button>
      </article>`).join('');
    if (others.length) results.insertAdjacentHTML('beforeend', otherFormatsDisclosure(others, examine(others, rows.length), formatsOpen));
    if (distant.length) results.insertAdjacentHTML('beforeend', distantDisclosure(distant, examine(distant, rows.length+others.length), expanded));
  }
  async function load(force = false) {
    request?.abort();
    const ctrl = (request = new AbortController());
    selected = null;
    count.textContent = '';
    results.innerHTML = localize`<div class="matchEmpty loading">${icon('LoaderCircle', 17)} Recherche des fichiers ${format === 'audio' ? 'audio ' : ''}disponibles…</div>`;
    try {
      const data = await api('suggestions', { id: book.id, format, q: term, refresh: force, view:'cards' }, ctrl.signal);
      if (!current() || ctrl.signal.aborted) return;
      const header=root.querySelector('.matchHeader h3');
      header.firstChild.textContent=data.pack?tr('Intégrale déjà téléchargée '):tr('Fichiers sur Prowlarr ');
      if(data.pack){
        results.innerHTML=localize`<div class="matchEmpty">${icon('BookCopy',17)}<span>Un fichier porte ce numéro dans qBittorrent. Envoyez votre demande pour vérifier l’édition avant tout nouveau téléchargement.</span></div>`;
        return;
      }
      rows = data.rows;
      others = data.otherFormats || [];
      distant = data.distant || [];
      choices = [...rows,...others,...distant];
      formatsOpen = false;
      expanded = false;
      limit = 4;
      empty = data.message || tr('Aucun fichier trouvé pour cette recherche.');
      list();
    } catch (error) {
      if (!current() || ctrl.signal.aborted) return;
      results.innerHTML = `<div class="matchEmpty">${icon('CircleAlert', 18)}<span>${esc(error.message === 'Failed to fetch' ? tr('Serveur inaccessible.') : error.message)}</span>${control('retry', tr('Réessayer'), 'RefreshCw', 'link')}</div>`;
    }
  }
  function choose(i) {
    formatsOpen = !!results.querySelector('.otherFormats')?.open;
    expanded = !!results.querySelector('.distantFiles:not(.otherFormats)')?.open;
    const row = (selected = choices[i]);
    edit.hidden = true;
    search.hidden = true;
    count.textContent = '';
    results.innerHTML = `<form class="confirmMatch">
      ${control('back', tr('Retour aux résultats'), 'ArrowLeft', 'link')}
      ${fileInfo(row)}
      ${row.partial ? localize('<small class="authorCaution">Correspondance partielle. Vérifiez le titre et le numéro du tome avant de confirmer.</small>') : ''}
      ${authorHint(row)}
      <small>${esc(formatName[format])} · ${esc(book.title)} · ${esc(book.author)}</small>
      ${row.unavailable ? localize('<small>Le client de téléchargement doit être configuré par l’administrateur avant le transfert.</small>') : ''}
      ${row.direct ? '' : noteField}
      ${typeof mailField==='function'?mailField(row):mailField}
      ${distantCheck(row)}
      <div role="alert" class="danger"></div>
      ${submit(row.direct ? tr('Télécharger ce fichier') : tr('Demander ce fichier'), row.direct ? 'Download' : 'Plus')}
    </form>`;
    results.querySelector('[data-choice="back"]').focus({ preventScroll: true });
    root.scrollIntoView({ block: 'nearest' });
  }
  root.addEventListener('click', (event) => {
    const key = event.target.closest('[data-choice]')?.dataset.choice;
    if (key === undefined || submitting) return;
    if (key === 'edit') {
      search.hidden = !search.hidden;
      if (!search.hidden) {
        search.elements.q.focus();
        search.elements.q.select();
      }
    } else if (key === 'retry') load(true);
    else if (key === 'more') {
      const first = limit;
      limit += 8;
      list();
      results.querySelector('[data-choice="' + first + '"]')?.focus({ preventScroll: true });
    } else if (key === 'back') {
      const i = choices.indexOf(selected);
      list();
      results.querySelector('[data-choice="' + i + '"]')?.focus();
    } else choose(Number(key));
  });
  root.addEventListener('submit', async (event) => {
    event.preventDefault();
    event.stopPropagation();
    if (submitting) return;
    const form = event.target;
    if (form === search) {
      term = search.elements.q.value.trim() || book.title;
      await load(true);
      return;
    }
    const row = selected,
      alert = form.querySelector('[role="alert"]');
    submitting = true;
    for (const b of form.querySelectorAll('button')) b.disabled = true;
    try {
      const result = await api('select', { ticket: row.ticket, acknowledge:!!form.elements.acknowledge?.checked, category:form.elements.category?.value, note: form.elements.note?.value || '', mail: !!form.elements.mail?.checked, mailAddress: form.elements.mailAddress?.value });
      if (current()) {
        dialog.querySelector('.bookActions').hidden = true;
        results.innerHTML = `<div class="matchReceipt" role="status">
          ${icon('CircleCheck', 22)}<div><strong>${result.direct ? tr('Fichier ajouté à la file') : tr('Demande envoyée')}</strong>
          <small>${esc(row.title)}</small></div>
          ${button('nav', result.direct ? tr('Voir la file') : tr('Voir mes demandes'), 'ArrowRight', 'link', dataId(result.direct ? 'queue' : 'requests'))}</div>`;
      }
      await refresh();
    } catch (error) {
      if (current() && form.isConnected) {
        alert.textContent = error.message;
        for (const b of form.querySelectorAll('button')) b.disabled = false;
        alert.append(control('retry', tr('Actualiser les résultats'), 'RefreshCw', 'link'));
      }
    } finally {
      submitting = false;
    }
  });
  load();
  return () => request?.abort();
}
