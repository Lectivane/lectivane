import { localize, tr } from './locale.js';
import { esc, icon, button, ib, dataId, submit, formatName, formatIcon, norm, empty, cover, pageTitle, segments, permission, bookKind } from './ui.js';

const formats = { all:tr('Tous'), book:tr('Livres'), audio:tr('Livres audio'), manga:tr('Mangas'), bd:tr('BD') };
const support=f=>f==='audio'?'audio':'book';
const formatSwitch = (f) => segments('seriesFormat', formats, f, formatIcon);
const position = (n) => tr('Tome ') + String(n).replace('.', ',');
const count = (n, word) => n + ' ' + tr(word + (n === 1 ? '' : 's'));
const seriesTool = (id = '') => button('seriesEdit', id ? tr('Modifier la série') : tr('Ajouter une série'),
  id ? 'Pencil' : 'Plus', id ? '' : 'primary', dataId(id));
const viewState = (v, f) => v[f] || 'missing';

export function volumeRows(s,format) {
  const byPosition = new Map(s.volumes.map(v => [v.number, v]));
  for (let i = 1; i <= s.through; i++) {
    if (!byPosition.has(String(i))) byPosition.set(String(i), { number: String(i), provisional: true });
  }
  return [...byPosition.values()].sort((a,b) => Number(a.number) - Number(b.number)).map(v => {
    const ed = v.editions?.[format];
    const copy = v.copies?.[format];
    if (copy) return {...v,...copy,provisional:false,title:ed?.title || copy.title,cover:copy.cover || ed?.cover || v.cover};
    if (v.linkedBook || !ed || v[format]==='owned' || v.id?.startsWith('series:')) return v;
    return {...v, title:ed.title, cover:ed.cover || v.cover};
  });
}

function providerInfo(s,options,admin) {
  const m=s.metadata;
  const url = m?.slug && /^[-_a-zA-Z0-9]+$/.test(m.slug) ? 'https://hardcover.app/series/'+m.slug : '';
  const link=url ? `<a href="${esc(url)}" target="_blank" rel="noopener noreferrer">Hardcover ${icon('ExternalLink',14)}</a>` : '<b>Hardcover</b>';
  const status=options.error || (options.busy ? tr('Recherche des éditions…') :
    m?.status==='error' ? tr('Service indisponible. Les données précédentes restent visibles.') :
    m?.status==='unmatched' ? tr('Aucune correspondance fiable.')+(admin ? tr(' Vous pouvez indiquer le lien dans « Modifier la série ».') : '') :
    m?.through ? count(m.through,'tome')+' · '+(m.complete ? tr('série terminée') : tr('total final inconnu'))+tr(' · éditions ')+s.language.toUpperCase() : tr('Compléter les tomes et les couvertures'));
  return `<div class="seriesSource"><div role="status">${link} · ${esc(status)}</div>
    ${admin && !options.busy ? button('seriesRefresh',tr('Actualiser'),'RefreshCw','link',dataId(s.id)):''}</div>`;
}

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
  const main = s.volumes[c.jacket];
  const art = main?.title ? main : {title:s.name, author:s.author};
  const label = c.missing ? count(c.missing, 'manquant') : s.total && c.owned === c.all ? tr('Complète') : c.pending ? tr('Demandes en cours') : c.all ? tr('Aucun manque repéré') : tr('À numéroter');
  return `<button type="button" class="seriesCard" data-action="seriesOpen" ${dataId(s.id)}>
    <span class="seriesJacket">${cover(art, f)}</span>
    <span class="seriesCardText">
      <strong>${esc(s.name)}</strong><small>${esc(s.author)}</small>
      ${progress(s,c)}
      <span class="seriesFoot ${c.missing ? 'gaps' : 'known'}">${label} ${icon('ArrowRight',16)}</span>
    </span></button>`;
}

export function seriesResults(list, options) {
  const {filter, search, limit} = options;
  const f=support(options.f);
  const rows=list.filter(s => !search || norm([s.name,s.author,...(s.aliases||[]).map(a=>a.name),...s.volumes.flatMap(v => [v.title,v.editions?.book?.title,v.editions?.audio?.title])].join(' ')).includes(norm(search)))
    .filter(s=>!options.f || ['all','audio'].includes(options.f) || bookKind('book',s)===options.f)
    .map(s => ({s,c:s.counts[f]}))
    .filter(({c}) => filter === 'all' || c[filter]>0);
  return `<p class="seriesCount" role="status">${count(rows.length, 'série')}</p>` +
    (rows.length ? `<div class="seriesCards">${rows.slice(0,limit).map(({s,c}) => seriesCard(s,c,f)).join('')}</div>
      ${limit < rows.length ? button('seriesMore',tr('Voir plus de séries'),'ChevronDown','seriesMore') : ''}`
      : empty('SearchX',tr('Aucune série trouvée'),tr('Essayez un autre nom ou changez de filtre.')));
}

function volumeLine(s, v, f, admin, blocked, books) {
  const status = viewState(v,f);
  if(v.linkedBook) books.set(v.linkedBook.id,v.linkedBook);
  const title = v.provisional ? tr('Titre à confirmer') : v.title;
  const canOpen = books.has(v.id);
  const attrs = dataId(s.id) + ` data-number="${esc(v.number)}"`;
  const jacket = v.title && !v.provisional ? cover(v, f) : icon('BookCopy',23);
  let action = status === 'owned' ? localize`<span class="status done">${icon('CircleCheck',15)} En bibliothèque</span>`
    : status === 'pending' ? localize`<span class="status pending">${icon('Clock',15)} Déjà demandé</span>`
    : blocked ? localize`<span class="status rejected">${icon('Lock',15)} Bloqué</span>`
    : button('seriesRequest',tr('Demander'),'Plus','',attrs);
  const opposite = f === 'book' ? 'audio' : 'book';
  const extra = (v[opposite] === 'owned' ? ' · ' + formatName[opposite] + ' disponible' : '') +
    (v.hardcover && !v[f] ? (v.editions?.[f] ? ' · Hardcover' : tr(' · Édition à vérifier')) : '');
  const description = `<span class="volumeArt">${jacket}</span><span><small>${position(v.number)}${extra}</small>
    <strong>${esc(title)}</strong>${v.copies?.[f] ? `<small>${esc([v.provider,v.editions?.[f]?.confirmedBy && tr('Vérifié avec Hardcover et ')+v.editions[f].confirmedBy].filter(Boolean).join(' · '))}</small>` : ''}</span>`;
  return `<div class="volumeLine">
    ${canOpen ? `<button class="volumeTitle" data-action="detail" ${dataId(v.id)} data-format="${f}">${description}</button>` : `<div class="volumeTitle">${description}</div>`}
    <div class="actions">${action}${!blocked && (v.provisional || !v.title || v.id?.startsWith('series:')) ? button('findVolume',tr('Rechercher la fiche'),'Search','',attrs+` data-format="${f}"`) : ''}${admin && (v.provisional || v.id?.startsWith('series:') || v.hardcover && !v[f]) ? ib('seriesTitle',tr('Préciser le titre du tome ') + v.number,'Pencil','',attrs) : ''}</div>
    </div>`;
}

export function seriesView(list, options, state, books) {
  const { id, onlyMissing, limit } = options;
  const f=support(options.f);
  const admin = state.user.admin;
  const s = list.find(item => item.id === id);
  if (!s) {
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
  const rows = volumeRows(s,f), missing = rows.filter(v => !v[f]);
  const c = s.counts[f], blocked = permission(state.policy?.rules,bookKind(f,s)) === 'deny';
  const displayed = onlyMissing ? missing : rows;
  return `<section class="seriesView">
    ${button('seriesBack',tr('Toutes les séries'),'ArrowLeft','link')}
    ${pageTitle(s.name,admin ? `<div class="actions">${list.length>1 ? button('seriesMerge',tr('Fusionner'),'Link2','',dataId(s.id)):''}${seriesTool(s.id)}</div>` : '')}
    ${s.separate && admin ? button('seriesResume',tr('Réactiver le rapprochement automatique'),'Link2','link',dataId(s.id)):''}
    ${s.aliases?.length ? `<details class="seriesAliases"><summary>${s.aliases.length===1?tr('1 autre appellation'):s.aliases.length+tr(' autres appellations')}</summary>${s.aliases.map(alias=>`<div><span>${esc(alias.name)}<small>${alias.manual?tr('Fusion manuelle'):alias.partial?tr('Tome identifié par son titre'):tr('Rapprochement automatique')}${alias.shift?tr(' · décalage de ')+alias.shift:''}</small></span>${admin ? button('seriesUndo',tr('Dissocier'),'Link2','link',dataId(alias.id)):''}</div>`).join('')}</details>` : ''}
    <div class="seriesInfo">
      <div><h3>${esc(s.author || tr('Série'))}</h3>${progress(s,c)}</div>
      <div class="seriesCommands">${segments('seriesMedium',{book:formats[bookKind('book',s)]||formats.book,audio:formats.audio},f,formatIcon)}
      ${blocked ? localize`<small>${icon('Lock',15)} Demandes bloquées pour ce format</small>` :
        missing.length ? button('seriesRequest', tr('Demander les manquants (') + missing.length + ')', 'ListChecks','primary',dataId(id))
        : localize`<span class="status done">${icon('Check',15)} Aucun manque connu</span>`}</div>
    </div>
    ${state.seriesProvider ? providerInfo(s,options,admin) : ''}
    ${!s.total && !s.metadata?.through ? localize('<p class="seriesNote">Le total est inconnu. Seuls les numéros absents jusqu’au dernier tome repéré sont proposés.</p>') : ''}
    <div class="seriesTools">${segments('seriesMissing',{all:tr('Tous les tomes'),missing:tr('Manquants')},onlyMissing ? 'missing':'all',{},c)}</div>
    <div class="volumeList">${displayed.slice(0,limit).map(v => volumeLine(s,v,f,admin,blocked,books)).join('') || localize('<p class="seriesNote">Aucun tome à afficher.</p>')}</div>
    ${limit < displayed.length ? button('seriesMore',tr('Voir plus de tomes'),'ChevronDown','seriesMore') : ''}
    ${s.unplaced.length ? localize`<h3>Tomes sans numéro</h3><p class="seriesNote">Ces livres sont exclus des demandes groupées.</p>${s.unplaced.map(v => books.has(v.id) ? button('detail',v.title,'BookOpen','link',dataId(v.id)) : `<p>${esc(v.title)}</p>`).join('')}` : ''}
  </section>`;
}


export function previewMerge(list,form){
  const src=list.find(s=>s.id===form.elements.source.value);
  const shift=Number(form.elements.shift.value);
  return src ? src.volumes.slice(0,20).map(v=>`<div>${position(v.number)} → <strong>${position(Number(v.number)+shift)}</strong> · ${esc(v.title||tr('Titre à confirmer'))}</div>`).join('')+(src.volumes.length>20?'…':'') : '';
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
