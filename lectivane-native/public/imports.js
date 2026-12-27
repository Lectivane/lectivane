import { tr } from './locale.js';
import { button, categoryName, cover, dataId, date, empty, esc, icon, pageTitle, serviceLogo } from './ui.js';
import { deliveryStatuses } from './community.js';

// The unit of a decision is one request for one destination. A replacement
// offer, even for the same title, must never inherit an earlier selection.
const key = d => [d.target, d.request, d.updated].join(':');
const pageSize = 50;
export function importPage(community, history, target, page) {
  const deliveries = community?.deliveries || [];
  const pending = deliveries.filter(d => d.status === 'offered');
  const source = history ? deliveries.filter(d => d.status !== 'offered') : pending;
  const matches = target ? source.filter(d => d.target === target) : source;
  const pages = Math.ceil(matches.length / pageSize);
  const index = Math.max(0, Math.min(page, pages - 1));
  return {pending:pending.length, filtered:target?pending.filter(d=>d.target===target).length:pending.length, pages, index, items:matches.slice(index*pageSize,(index+1)*pageSize)};
}

function card(d, history, selected, annotations) {
  const b = {...d.book, ...annotations?.['local:'+d.format+':'+d.book?.id]};
  const title = b.title || d.title;
  const kind = d.format === 'audio' ? 'audio' : d.category || d.format;
  const controls = history
    ? `<span class="importState ${['confirmed','present'].includes(d.status)?'ok':''}">${esc(deliveryStatuses[d.status]||d.status)}</span>${d.status==='failed'?button('cm-decide',tr('Réexaminer'),'RefreshCw','compact',dataId(d.target)+' data-request="'+d.request+'"'):''}`
    : button('inbox-accept',tr('Importer'),'ArrowDownToLine','compact primary',dataId(key(d))) +
      button('inbox-ignore',tr('Ignorer'),'X','compact',dataId(key(d)));
  return `<article class="importCard">
    ${history?'':`<input type="checkbox" data-offer="${esc(key(d))}" aria-label="${esc(title+' · '+d.label)}" ${selected.has(key(d))?'checked':''}>`}
    <span class="importJacket">${cover({...b,title},d.format)}</span>
    <div class="importBook">
      <small>${esc(categoryName[kind]||categoryName.book)} · ${esc(date(d.updated))}</small>
      <h2>${esc(title)}</h2>
      <p>${esc([b.author,b.year].filter(Boolean).join(' · '))}</p>
      <div class="importTarget">${serviceLogo(d.target)}<span>${esc(d.label)}</span></div>
      ${history && d.error?`<small class="danger">${esc(d.error)}</small>`:''}
    </div>
    <div class="importActions">${controls}</div>
  </article>`;
}

export function importInbox() {
  let target='', page=0, history=false, current=[], user;
  const selected=new Set();
  function reset() {
    current=[];
    page=0;
    selected.clear();
  }
  function bar(root) {
    const all=root.querySelector('[data-all-offers]');
    if (!all) return;
    const n=selected.size;
    all.checked=n===current.length;
    all.indeterminate=n>0 && n<current.length;
    root.querySelector('[data-selection]').textContent=n ? tr('Sélection')+' · '+n : '';
    for (const el of root.querySelectorAll('.importBar button')) el.disabled=!n;
    for (const el of root.querySelectorAll('[data-offer]')) el.checked=selected.has(el.dataset.offer);
  }
  function render(root,state,tab) {
    const c=state.community;
    if (!c) {root.innerHTML='';return;}
    const destinations=c.reception||[];
    if (user!==state.user.id || history!==(tab==='history') || (target && !destinations.some(d=>d.id===target))) {
      if (user!==state.user.id || !destinations.some(d=>d.id===target)) target='';
      user=state.user.id;
      history=tab==='history';
      reset();
    }
    const view=importPage(c,history,target,page);
    current=view.items;
    page=view.index;
    const active=new Set(current.map(key));
    for (const id of selected) if (!active.has(id)) selected.delete(id);
    const settings=button('cm-tab',tr('Règles d’import'),'Settings2','compact',dataId('deliveries'));
    const tabs=`<nav class="cmTabs" aria-label="${tr('À importer')}">
      <button data-action="inbox-pending" aria-current="${!history?'page':'false'}">${tr('À décider')} <span class="count">${target?view.filtered+" / ":""}${view.pending}</span></button>
      <button data-action="inbox-history" aria-current="${history?'page':'false'}">${tr('Historique récent')}</button></nav>`;
    const filter=destinations.length>1 ? `<select data-inbox-target aria-label="${tr('Destination')}">
      <option value="">${tr('Toutes les destinations')}</option>${destinations.map(d=>`<option value="${esc(d.id)}" ${d.id===target?'selected':''}>${esc(d.label)}</option>`).join('')}</select>`:'';
    const bulk=!history && current.length ? `<div class="importBar">
      <label class="check"><input type="checkbox" data-all-offers>${view.pages>1?tr('Sélectionner cette page'):tr('Tout sélectionner')}</label>
      <span data-selection aria-live="polite"></span>
      <div class="importActions">${button('inbox-accept',tr('Importer'),'ArrowDownToLine','compact primary','disabled')}
      ${button('inbox-ignore',tr('Ignorer'),'X','compact','disabled')}</div></div>`:'';
    const pagination=view.pages>1?`<div class="importPager">${button('inbox-prev',tr('Précédent'),'ChevronLeft','compact',page?'':'disabled')}
      <span>${page+1} / ${view.pages}</span>${button('inbox-next',tr('Suivant'),'ChevronRight','compact',page+1===view.pages?'disabled':'')}</div>`:'';
    const hint=target && !history && view.pending?tr('Aucun livre en attente'):!destinations.length?tr('Configurez d’abord une destination d’import pour votre bibliothèque.'):
      history?tr('Aucune livraison'):tr('Choisissez « Me demander » dans les règles d’import pour examiner les prochains livres.');
    root.innerHTML=`<section class="cmPage importInbox ${history?'importHistory':''}">
      ${pageTitle(tr('À importer'),settings)}
      <p>${history?tr('Dernières décisions et livraisons de vos bibliothèques.'):tr('Choisissez les livres à recevoir. Chaque décision concerne uniquement la bibliothèque indiquée.')}</p>
      <div class="importNav">${tabs}${filter}</div>${bulk}
      ${current.length?`<div class="importList">${current.map(d=>card(d,history,selected,state.annotations)).join('')}</div>`:
        empty('Inbox',history?tr('Historique récent'):tr('Aucun livre en attente'),hint, !history && view.pending?button('inbox-reset',tr('Toutes les destinations'),'Library','compact'):'')}
      ${pagination}</section>`;
    bar(root);
  }
  function change(el,root,state,tab) {
    if(el.matches('[data-inbox-target]')) {
      target=el.value;
      reset();
      return render(root,state,tab);
    }
    const keys=el.hasAttribute('data-all-offers')?current.map(key):[el.dataset.offer];
    for(const id of keys) el.checked?selected.add(id):selected.delete(id);
    bar(root);
  }
  function click(el,root,state,tab,{openDialog,navigate}) {
    const {action,id}=el.dataset;
    if(action==='inbox-history'||action==='inbox-pending') return navigate('imports',action==='inbox-history'?'history':'all');
    if(action==='inbox-reset'||action==='inbox-prev'||action==='inbox-next'){
      if(action==='inbox-reset') target='';
      page+=action==='inbox-next'?1:action==='inbox-prev'?-1:0;
      selected.clear();
      render(root,state,tab);
      root.querySelector('.importNav')?.scrollIntoView({block:'nearest'});
      return;
    }
    if(history || !['inbox-accept','inbox-ignore'].includes(action))return;
    const rows=current.filter(d=>id?key(d)===id:selected.has(key(d)));
    if(!rows.length) return;
    const accept=action==='inbox-accept';
    const label=accept?tr('Importer'):tr('Ignorer');
    const explanation=accept?tr('Les doublons seront vérifiés avant chaque envoi.'):tr('Les fichiers restent dans Lectivane et les autres bibliothèques gardent leur choix.');
    const form=`<form data-form="inbox-decision"><p>${explanation}</p><ul class="importReview">
      ${rows.map(d=>`<li><strong>${esc(state.annotations?.[`local:${d.format}:${d.book?.id}`]?.title||d.title)}</strong><small>${esc(d.label)}</small></li>`).join('')}</ul>
      <div class="importActions">${button('close',tr('Annuler'))}<button type="submit" class="btn primary">${icon(accept?'ArrowDownToLine':'Check',18)}${label} · ${rows.length}</button></div></form>`;
    openDialog(label, form);
    // Keep an immutable list when a live refresh changes the inbox under the modal.
    document.querySelector('form[data-form="inbox-decision"]').decision={
      accept,items:rows.map(d=>({id:d.target,request:d.request,updated:d.updated}))
    };
  }
  return {reset(){reset();target='';},render,change,click};
}
