import { localize, tr } from './locale.js';
import { esc, icon, button, dataId, submit, formatIcon, norm, empty, cover, pageTitle, segments, bookKind } from './ui.js';

// Keep original identifiers, matching, permissions and downloads separate from
// the approved display metadata. Never pass this projection to a write API.
export function displayRecord(book) {
  const change=book.annotation;
  if(!change) return book;
  return {...book,...change,bookEdition:change.cover?{...book.bookEdition,cover:change.cover}:book.bookEdition,
    audioEdition:change.cover?{...book.audioEdition,cover:change.cover}:book.audioEdition};
}

export function collectionSelect(list,selected) {
  if(!list.length) return '';
  return localize`<label class="virtualCollection">Collection Lectivane
    <select id="virtualCollection"><option value="">Toutes les collections</option>
    ${list.map(s=>`<option ${s===selected?'selected':''}>${esc(s)}</option>`).join('')}</select></label>`;
}

const formats = { all:tr('Tous'), book:tr('Livres'), audio:tr('Livres audio'), manga:tr('Mangas'), bd:tr('BD') };
const support=f=>f==='audio'?'audio':'book';
const formatSwitch = (f) => segments('seriesFormat', formats, f, formatIcon);
const position = (n) => tr('Tome ') + String(n).replace('.', ',');
const count = (n, word) => n + ' ' + tr(word + (n === 1 ? '' : 's'));
const seriesTool = (id = '') => button('seriesEdit', id ? tr('Modifier la série') : tr('Ajouter une série'),
  id ? 'Pencil' : 'Plus', id ? '' : 'primary', dataId(id));
export function batchInfo(job) {
  if (!job) return '';
  const info=job.error || (job.active ? tr('Actualisation en cours') : job.stopped ? tr('Traitement arrêté') : tr('Actualisation terminée'));
  return `<div class="seriesSource"><span role="status">${esc(info)} · ${job.processed} / ${job.total} · ${count(job.matched,'correspondance')}</span>${job.active ? button('seriesStop',tr('Arrêter'),'X','link'):''}</div>`;
}

function progress(s, c) {
  const end = s.total ? tr('Total indiqué · ') + count(s.total,'tome') : s.through ? tr('Jusqu’au tome ') + s.through + tr(' · total inconnu') : tr('Total inconnu');
  return localize`<span class="seriesProgress">
    <span>${c.owned} sur ${c.all} en bibliothèque${c.pending ? ' · ' + c.pending + tr(' en attente') : ''}</span>
    <progress max="${c.all || 1}" value="${c.owned}" aria-label="Tomes en bibliothèque"></progress>
    <small>${end}</small></span>`;
}

function seriesCard(s, c, f) {
  const main = s.jackets[f];
  const art = main?.title ? main : {title:s.name, author:s.author};
  const label = c.missing ? count(c.missing, 'manquant') : s.total && c.owned === c.all ? tr('Complète') : c.pending ? tr('Demandes en cours') : c.all ? tr('Aucun manque repéré') : tr('À numéroter');
  return `<button type="button" class="seriesCard" data-action="seriesOpen" ${dataId(s.id)}>
    <span class="seriesJacket">${cover(art, f, main?.mediaKind||s.mediaKind||bookKind(f,art))}</span>
    <span class="seriesCardText">
      <strong>${esc(s.name)}</strong><small>${esc(s.author)}</small>
      ${progress(s,c)}
      <span class="seriesFoot ${c.missing ? 'gaps' : 'known'}">${label} ${icon('ArrowRight',16)}</span>
    </span></button>`;
}

export function seriesResults(list, options) {
  const {filter, search, limit} = options;
  const f=support(options.f);
  const term=norm(search);
  const rows=list.filter(s=>!term || s.search.includes(term))
    .filter(s=>!options.f || ['all','audio'].includes(options.f) || bookKind('book',s)===options.f)
    .map(s => ({s,c:s.counts[f]}))
    .filter(({c}) => filter === 'all' || c[filter]>0);
  return `<p class="seriesCount" role="status">${count(rows.length, 'série')}</p>` +
    (rows.length ? `<div class="seriesCards">${rows.slice(0,limit).map(({s,c}) => seriesCard(s,c,f)).join('')}</div>
      ${limit < rows.length ? button('seriesMore',tr('Voir plus de séries'),'ChevronDown','seriesMore') : ''}`
      : empty('SearchX',tr('Aucune série trouvée'),tr('Essayez un autre nom ou changez de filtre.')));
}

export function paintVolumes(root,page,books) {
  root.innerHTML=page.html;
  for(const book of page.linked)books.set(book.id,book);
  for(const slot of root.querySelectorAll('[data-volume-cover]'))
    slot.parentElement.innerHTML=cover(page.covers[slot.dataset.volumeCover],page.format);
  for(const link of root.querySelectorAll('[data-series-book]')) {
    if (books.has(link.dataset.id))continue;
    const label=document.createElement(link.classList.contains('volumeTitle')?'div':'p');
    if(label.tagName==='DIV')label.className='volumeTitle';
    label.append(...link.childNodes);
    link.replaceWith(label);
  }
}

export function seriesView(list, options, state) {
  const admin = state.user.admin;
  return `<section class="seriesView">
      ${pageTitle(tr('Séries'),admin ? `<div class="actions">${state.seriesProvider && list.length ? button('seriesBatch',tr('Compléter avec Hardcover'),'RefreshCw'):''}${seriesTool()}</div>` : '')}
      <div id="seriesBatch">${batchInfo(options.job)}</div>
      ${!list.length ? empty('BookCopy',tr('Aucune série pour le moment'),tr('Les séries de la bibliothèque et des favoris apparaîtront ici après synchronisation.') +
        (admin ? tr(' Vous pouvez aussi rattacher un livre à une série depuis sa fiche.') : '')) :
      localize`<div class="seriesTools">
        <label class="seriesSearch">${icon('Search',18)}<input type="search" id="seriesSearch" placeholder="Série, auteur ou tome…" aria-label="Filtrer les séries" value="${esc(options.search)}"></label>
        ${segments('seriesFilter',{all:tr('Toutes'),missing:tr('À compléter'),pending:tr('En attente')},options.filter)}
        ${formatSwitch(options.f)}</div>
        <div id="seriesResults">${seriesResults(list,options)}</div>`}</section>`;
}

export function previewMerge(list,form){
  const src=list.find(s=>s.id===form.elements.source.value);
  const shift=Number(form.elements.shift.value);
  return src ? (src.preview||[]).map(v=>`<div>${position(v.number)} → <strong>${position(Number(v.number)+shift)}</strong> · ${esc(v.title||tr('Titre à confirmer'))}</div>`).join('')+(src.more?'…':'') : '';
}

export function checkVolumes(input) {
  const form = input.form, max = Number(form.dataset.max);
  const items = [...form.querySelectorAll('input[name="numbers"]')];
  const toggle = form.elements.checkAll;
  if (input === toggle) items.forEach((v,i) => {v.checked = toggle.checked && i<max;});
  const n = items.filter(v => v.checked).length;
  if (toggle) {
    toggle.checked = n === Math.min(items.length,max);
    toggle.indeterminate = n>0 && !toggle.checked;
  }
  const send = form.querySelector('button[type="submit"]');
  send.disabled = !n || n>max;
  send.textContent = n>max ? tr('Maximum de ') + max + tr(' tomes') : tr('Envoyer la sélection (')+n+')';
}

const editionAttributes=({origin,book})=>`data-origin="${esc(origin)}" data-revision="${esc(book.editionRevision||'')}"`;
export function editableCopies(state,copies) {
  const {user,community,localCopies}=state;
  return copies.filter(({origin,format,book})=>{
    if(!user || origin.startsWith('personal:'))return false;
    if(origin==='local')return !!user.admin && !!localCopies?.[format+':'+book.id];
    return !!user.admin || user.role==='manager' && !!community?.servers.some(s=>s.id===origin && s.approved && s.manager===user.id);
  });
}
export function editionActions(state,copies,name) {
  const writable=editableCopies(state,copies);
  return writable.map(({origin,book,format})=>{
    const same=writable.filter(c=>c.origin===origin).length>1;
    const label=tr('Corriger l’édition')+(copies.length>1?' · '+name(origin):'')+
      (same?' · '+[book.title,book.year,book.isbn].filter(Boolean).join(' · '):'');
    return button('editEdition',label,'Pencil','link',dataId(book.id)+` data-origin="${esc(origin)}" data-format="${format}"`);
  }).join('');
}
export function editionCard(b,format,label) {
  return `<article class="referenceChoice editionCard"><span class="volumeArt">${cover(b,format)}</span>
    <div><small>${esc(label)}</small><strong>${esc(b.title)}</strong>
    <span>${esc([b.year||tr('Année inconnue'),b.publisher,b.isbn && 'ISBN '+b.isbn].filter(Boolean).join(' · '))}</span>
    <small>${esc([b.author,b.editionSource||b.provider].filter(Boolean).join(' · '))}</small></div></article>`;
}
export function editionConfirm(copy,label,next) {
  const {book,format}=copy;
  return localize`<form data-form="confirmEdition" ${dataId(book.id)} ${editionAttributes(copy)} data-format="${format}">
    ${editionCard(book,format,tr('Édition actuelle · ')+label)}
    ${next?editionCard(next,format,tr('Édition choisie')):localize('<p>La fiche d’origine sera de nouveau affichée, avec ses dernières données synchronisées.</p>')}
    <small>Cette modification sera visible par les lecteurs de ${esc(label)}. Aucun fichier ne sera remplacé ou transféré.</small>
    <div class="actions">${button('editEdition',tr('Retour'),'ArrowLeft','',dataId(book.id)+` data-format="${format}" ${editionAttributes(copy)}`)}
    ${submit(next?tr('Confirmer cette édition'):tr('Restaurer la fiche'),'Check')}</div></form>`;
}
