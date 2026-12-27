import {tr,localize} from './locale.js';
import {esc,button,norm,select} from './ui.js';
import {comparison,reviewHeader,taskForm,selectionLines,taskStatus} from './review-actions.js';
import {originLabel} from './holdings.js';

// Keep original identifiers, matching, permissions and downloads separate from
// the approved display metadata. Never pass this projection to a write API.
export function displayRecord(book) {
  const change=book.annotation;
  if(!change) return book;
  return {...book,...change,bookEdition:change.cover?{...book.bookEdition,cover:change.cover}:book.bookEdition,
    audioEdition:change.cover?{...book.audioEdition,cover:change.cover}:book.audioEdition};
}

export function collections(state) {
  return [...new Set(state.library.map(({book})=>book.annotation?.collection).filter(Boolean))].sort((a,b)=>a.localeCompare(b));
}
export function collectionSelect(list,selected) {
  if(!list.length) return '';
  return localize`<label class="virtualCollection">Collection Lectivane
    <select id="virtualCollection"><option value="">Toutes les collections</option>
    ${list.map(s=>`<option ${s===selected?'selected':''}>${esc(s)}</option>`).join('')}</select></label>`;
}

export function reviewPage(rows,view={}) {
  const {approved=false,minimum=0,query='',page=0}=view;
  const term=norm(query);
  const filtered=rows.filter(r=>!!r.approved===approved &&
    (!view.engine || r.engine===view.engine) &&
    (!minimum || r.confidence>=minimum) &&
    (!term || norm([r.current.title,r.current.author,r.changes.title,r.changes.author,r.changes.genre,r.changes.collection,r.current.isbn].filter(Boolean).join(' ')).includes(term)));
  const pages=Math.max(1,Math.ceil(filtered.length/20));
  const index=Math.max(0,Math.min(pages-1,page));
  return {rows:filtered.slice(index*20,index*20+20),count:filtered.length,pages,index};
}

function explanation(row) {
  if(row.placeholder)return tr('Ce genre a été déduit d’un nom d’auteur inconnu. Refusez cette proposition.');
  const {signal,neighbours,support,source}=row.evidence||{};
  if(signal==='isbn')return [tr('Même ISBN et même titre'),source].filter(Boolean).join(' · ');
  if(signal==='work')return [tr('Même titre et même auteur'),source].filter(Boolean).join(' · ');
  if(signal==='series'||signal==='author'){
    return (signal==='series'?tr('Même série et même auteur'):tr('Autres titres du même auteur'))+' · '+
      support+' / '+neighbours+' '+tr('avec ce genre');
  }
  return row.changes.reason || '';
}

const selectable=row=>row.approved || row.valid && row.evidence?.signal!=='illustration';
function suggestion(row,state){
  const illustration=row.evidence?.signal==='illustration';
  const edition=illustration?[row.evidence.source,row.evidence.publisher,row.evidence.year,row.evidence.isbn].filter(Boolean).join(' · '):'';
  const old=row.current;
  const action=(decision,label,glyph)=>button('mcp-review',label,glyph,'compact '+(decision==='accept'?'primary':''),`data-id="${row.id}" data-decision="${decision}"`);
  const score=Number.isInteger(row.confidence)?row.confidence:null;
  const tier=score>=90?'strong':score>=80?'medium':'';
  const name=old.title||tr('Fiche indisponible');
  return localize`<article class="mcpRow">
    <div class="reviewLead">
      <label class="reviewTitle"><input type="checkbox" name="reviewId" value="${row.id}" ${selectable(row)?'':'disabled'}>
        <span><strong>${esc(name)}</strong><small>${esc([old.author,originLabel(row.origin,state.serverManagers),old.isbn].filter(Boolean).join(' · '))}</small></span>
      </label>
      <span class="confidence ${tier}" title="${esc(tr('Indice de confiance'))}">${score===null?tr('Sans indice'):score+' / 100'}</span>
    </div>
    ${!row.valid&&!row.placeholder?`<small class="invalidReview">${tr('La fiche a changé. Demandez une nouvelle proposition.')}</small>`:''}
    ${!row.approved&&row.replaces?`<small class="invalidReview">${tr('La validation remplacera la correction précédente pour cet exemplaire.')}</small>`:''}
    ${illustration?`<small class="invalidReview"><strong>${tr('Illustration à vérifier · édition sans ISBN')}</strong> · ${esc(edition)}<br>${tr('Vérifiez l’image avant de la valider individuellement. Seule la jaquette changera dans Lectivane.')}</small>`:''}
    ${comparison(row)}
    <div class="reviewFoot"><small>${row.engine==='local'?tr('Analyse locale'):'MCP'} · ${esc(explanation(row))}</small>
    <div class="actions">${row.approved?action('undo',tr('Annuler la correction'),'RotateCcw'):action('reject',tr('Refuser'),'X')+(row.valid?action('accept',tr('Valider'),'Check'):'')}</div></div></article>`;
}

function resultList(state,view){
  const page=reviewPage(view.inbox,view);
  const decision=view.approved?'undo':'accept';
  const batch=(action,label)=>button('mcp-batch',label,'',action==='reject'?'compact':'compact primary',`disabled data-decision="${action}"`);
  if(!page.count) return localize`<p class="reviewEmpty">Aucune proposition à afficher.</p>`;
  return localize`<div class="reviewTools">
    <label class="check"><input type="checkbox" name="reviewPage" ${page.rows.some(selectable)?'':'disabled'}>Sélectionner cette page</label>
    <div class="actions">
      ${view.approved?'':batch('reject',tr('Refuser'))}
      ${view.approved||page.rows.some(selectable)?batch(decision,view.approved?tr('Annuler les corrections'):tr('Valider la sélection')):''}
    </div></div>
    <div class="reviewStatus" aria-live="polite">${page.count} ${tr('propositions')}</div>
    ${page.rows.map(row=>suggestion(row,state)).join('')}
    ${page.pages>1?`<div class="reviewPages">
       ${button('mcp-prev',tr('Précédent'),'ChevronLeft','compact',page.index===0?'disabled':'')}
       <span>${page.index+1} / ${page.pages}</span>
       ${button('mcp-next',tr('Suivant'),'ChevronRight','compact',page.index+1===page.pages?'disabled':'')}
     </div>`:''}`;
}

function reviewContent(state,view){
  const pending=view.inbox.filter(r=>!r.approved).length;
  return localize`${reviewHeader(state,view)}
  <div class="reviewViews">
    <div class="segments">
      <button type="button" data-action="mcp-pending" aria-pressed="${!view.approved}">À valider · ${pending}</button>
      <button type="button" data-action="mcp-applied" aria-pressed="${!!view.approved}">Appliquées · ${view.inbox.length-pending}</button>
    </div>
    ${button('mcp-reload',tr('Actualiser'),'RefreshCw','compact link')}
  </div>
  <div class="reviewFilters">
    <label class="field">Rechercher<input name="reviewQuery" type="text" inputmode="search" value="${esc(view.query||'')}" placeholder="Titre, auteur, genre…"></label>
    ${select('reviewEngine',tr('Origine'),{'':tr('Toutes les analyses'),local:tr('Analyse locale'),mcp:'MCP'},view.engine||'')}
    ${select('minimum',tr('Indice de confiance'),{0:tr('Tous les indices'),80:tr('80 et plus'),90:tr('90 et plus')},String(view.minimum||0))}
  </div>
  <small>L’indice aide à prioriser les vérifications. Il ne garantit pas la correspondance. Pour MCP, l’assistant fournit sa propre estimation.</small>
  <div class="reviewResults">${resultList(state,view)}</div>`;
}

export function mcpPanel(state,origin,view={inbox:[],...state.mcp}){
  return `<div class="reviewBox">${reviewContent(state,view)}</div>`;
}

export async function showMCP(state,{api,openDialog,modal}){
  if(!state.mcp)return;
  const heading=tr('Vérification du catalogue');
  openDialog(heading,localize`<div class="reviewLoading" role="status">Chargement…</div>`,true);
  const loading=modal.querySelector('.reviewLoading');
  const view=await api('mcp/inbox');
  if(state.mcp.proposals)view.task=await api('mcp/task',{scope:'status'});
  if(!loading.isConnected||!modal.open)return;
  openDialog(heading,mcpPanel(state,location.origin,view),true);
  const box=modal.querySelector('.reviewBox');
  box.review=view;
  if(state.mcp.proposals){
    const poll=async()=>{
      if(!box.isConnected||!modal.open)return;
      if(view.ai&&!view.busy&&box.querySelector('.taskLive')){
        try{
          const next=await api('mcp/task',{scope:'status'});
          const finished=view.task?.active&&!next.active;
          if(!view.busy&&box.isConnected&&view.ai){
            view.task=next;
            const live=box.querySelector('.taskLive');
            if(live)live.innerHTML=taskStatus(view);
            if(finished)box.querySelectorAll('.analysisButtons button').forEach(b=>b.disabled=false);
          }
        }catch{return}
      }
      setTimeout(poll,4000);
    };
    setTimeout(poll,4000);
  }
  box.addEventListener('input',e=>{
    if(view.busy)return;
    const t=e.target, results=box.querySelector('.reviewResults');
    if(t.name==='reviewTerm'){
      view.term=t.value;view.offset=0;
      box.querySelector('.selectionLines').innerHTML=selectionLines(view);
      return;
    }
    if(t.name==='reviewPick'){
      const id=Number(t.value);
      if(t.checked&&view.chosen.size>=50)t.checked=false;
      if(t.checked)view.chosen.add(id);else view.chosen.delete(id);
      box.querySelector('.pickCount').textContent=view.chosen.size+' / 50';
      box.querySelector('[data-action=mcp-start]').disabled=view.scope==='selection'&&!view.chosen.size;
      return;
    }
    if(['minimum','reviewQuery','reviewEngine'].includes(t.name)){
      view.engine=box.querySelector('[name=reviewEngine]').value;
      view.minimum=Number(box.querySelector('[name=minimum]').value);
      view.query=box.querySelector('[name=reviewQuery]').value;
      view.page=0;
      results.innerHTML=resultList(state,view);
    }else if(t.name==='reviewId'||t.name==='reviewPage'){
      const all=[...results.querySelectorAll('[name=reviewId]:enabled')];
      const check=results.querySelector('[name=reviewPage]');
      if(t===check) for(const c of all)c.checked=t.checked;
      const n=all.filter(c=>c.checked).length;
      check.checked=n===all.length;
      check.indeterminate=n>0&&n<all.length;
      for(const b of results.querySelectorAll('[data-action=mcp-batch]'))b.disabled=!n;
      results.querySelector('.reviewStatus').textContent=n?tr('Sélection')+' · '+n:'';
    }
  });
}

function reviewConfirm(view,ids,decision){
  const label={accept:tr('Appliquer dans Lectivane'),reject:tr('Refuser la sélection'),undo:tr('Annuler les corrections')}[decision];
  const rows=view.inbox.filter(row=>ids.includes(row.id));
  return localize`<div class="reviewConfirm"><h3>${esc(label)} · ${ids.length}</h3>
   <p>Cette action reste dans Lectivane. Les fichiers et les bibliothèques connectées ne seront pas modifiés.</p>
   <ul>${rows.map(r=>`<li>${esc(r.current.title||tr('Fiche indisponible'))} · ${r.confidence==null?tr('Sans indice'):r.confidence+' / 100'}${comparison(r)}</li>`).join('')}</ul>
   <div class="actions">${button('mcp-back',tr('Retour'),'ChevronLeft')}${button('mcp-confirm',tr('Confirmer'),'Check','primary')}</div></div>`;
}

export async function reviewAction(el,state,{api,modal,refresh,toast}){
  const box=el.closest('.reviewBox'),view=box?.review;
  if(!view||view.busy)return;
  const {action,decision,id}=el.dataset;
  const redraw=()=>{box.innerHTML=reviewContent(state,view)};
  if(action==='mcp-ai'||action==='mcp-local'){
    view.ai=action==='mcp-ai'&&!!state.mcp.enabled;
    redraw();return;
  }
  if(action==='mcp-return'){redraw();modal.scrollTop=0;return;}
  if(action==='mcp-pick-page'){
    view.offset=Math.max(0,Number(id));
    box.querySelector('.selectionLines').innerHTML=selectionLines(view);
    box.querySelector('[name=reviewTerm]').focus({preventScroll:true});modal.scrollTop=0;return;
  }
  if(action==='mcp-analyze'&&(id!=='all'||view.ai)){
    if(view.ai&&!state.mcp.proposals)return;
    box.innerHTML=taskForm(state,view,id);
    modal.scrollTop=0;return;
  }
  if(action==='mcp-batch'){
    const ids=[...box.querySelectorAll('[name=reviewId]:checked:enabled')].map(x=>Number(x.value));
    if(!ids.length)return;
    view.batch={ids,decision,confirm:true};
    box.innerHTML=reviewConfirm(view,ids,decision);
    modal.scrollTop=0;
    return;
  }
  if(action==='mcp-back'){
    const ids=view.batch.ids;
    delete view.batch;redraw();
    for(const input of box.querySelectorAll('[name=reviewId]:enabled'))input.checked=ids.includes(Number(input.value));
    box.querySelector('[name=reviewId]')?.dispatchEvent(new Event('input',{bubbles:true}));
    box.querySelector('.reviewTools')?.scrollIntoView({block:'start'});
    return;
  }
  if(action==='mcp-pending'||action==='mcp-applied'){
    view.approved=action==='mcp-applied';view.page=0;redraw();return;
  }
  if(action==='mcp-prev'||action==='mcp-next'){
    view.page=reviewPage(view.inbox,view).index+(action==='mcp-next'?1:-1);
    redraw();box.querySelector('.reviewViews').scrollIntoView({block:'start'});return;
  }
  view.busy=true;
  const error=modal.querySelector('#formError');
  error.textContent='';
  box.inert=true;
  try {
    if(action==='mcp-analyze'||action==='mcp-start'){
      const chosen=action==='mcp-start'?[...view.chosen].map(i=>{
        const {origin,format,book}=view.items[i];
        return {origin,format,id:book.id};
      }):[];
      const scope=chosen.length?'selection':action==='mcp-start'?view.scope:'all';
      if(scope==='selection'&&!chosen.length)return;
      const payload={scope,...(chosen.length?{selected:chosen}:{})};
      el.textContent=tr('Analyse en cours…');
      if(view.ai)view.task=await api('mcp/task',payload);
      else await api('mcp/analyze',payload);
      Object.assign(view,{approved:false,page:0,query:'',minimum:0,engine:view.ai?'mcp':'local'});
      modal.scrollTop=0;
    }else if(action==='mcp-stop'){
      view.task=await api('mcp/task',{scope:'stop'});
    }else if(action==='mcp-review'||action==='mcp-confirm'){
      const payload=action==='mcp-confirm'?view.batch:{id:Number(id),decision};
      if(!payload)return;
      await api('mcp/review',payload);
      const batch=!!view.batch;
      delete view.batch;
      if(batch)modal.scrollTop=0;
      toast(tr('Modifications enregistrées'));
    }
    const updated=await api('mcp/inbox');
    if(view.ai&&state.mcp.proposals)view.task=await api('mcp/task',{scope:'status'});
    Object.assign(view,updated);
    if(modal.open&&box.isConnected)redraw();
    await refresh();
  } catch(e) {
    if(modal.open&&box.isConnected){
      delete view.batch;
      redraw();
    }
    throw e;
  } finally {box.inert=false;view.busy=false}
}

