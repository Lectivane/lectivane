import {tr,localize} from './locale.js';
import {esc,button,select} from './ui.js';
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

// Search terms belong in the request body, not in browser history or URL logs.
export function fetchReviewPage(api,{approved=false,minimum=0,query='',engine='',page=0}={},signal){
  return api('mcp/inbox',{approved,minimum,query,engine,page},signal);
}

function bindPaging(box,state,view,modal,api){
  let timer,lookup;
  const cancel=()=>{
    clearTimeout(timer);
    lookup?.abort();
  };
  modal.addEventListener('close',cancel,{once:true});
  box.loadPage=(delay=0,scroll=false)=>{
    cancel();
    const results=box.querySelector('.reviewResults');
    const header=box.querySelector('.analysisIntro');
    const controller=lookup=new AbortController();
    const active=()=>!controller.signal.aborted && modal.open && results.isConnected;
    view.inbox=[];
    header.inert=true;
    results.setAttribute('aria-busy','true');
    results.innerHTML=localize`<div role="status">Chargement…</div>`;
    timer=setTimeout(async()=>{
      if(!active())return;
      try{
        const data=await fetchReviewPage(api,view,controller.signal);
        if(!active())return;
        Object.assign(view,data);
        results.innerHTML=resultList(state,view);
        for(const name of ['pending','applied'])box.querySelector('[data-total='+name+']').textContent=view[name];
        if(scroll)box.querySelector('.reviewViews').scrollIntoView({block:'start'});
      }catch(error){
        if(active()){
          results.innerHTML='<p role="alert">'+esc(error.message)+'</p>';
          Object.assign(view,{count:0,pages:1,page:0});
        }
      }finally{
        if(active()){
          results.removeAttribute('aria-busy');
          header.inert=false;
        }
      }
    },delay);
  };
  box.cancelPage=cancel;
}

const selectable=row=>row.selectable;
function suggestion(row,state){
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
      <span class="confidence" data-tier="${tier}" title="${esc(tr('Indice de confiance'))}">${score===null?tr('Sans indice'):score+' / 100'}</span>
    </div>
    ${row.stale?`<small class="invalidReview">${tr('La fiche a changé. Demandez une nouvelle proposition.')}</small>`:''}
    ${row.replaces?`<small class="invalidReview">${tr('La validation remplacera la correction précédente pour cet exemplaire.')}</small>`:''}
    ${row.edition!==undefined?`<small class="invalidReview"><strong>${tr('Illustration à vérifier · édition sans ISBN')}</strong> · ${esc(row.edition)}<br>${tr('Vérifiez l’image avant de la valider individuellement. Seule la jaquette changera dans Lectivane.')}</small>`:''}
    ${comparison(row)}
    <div class="reviewFoot"><small>${row.engine==='local'?tr('Analyse locale'):'MCP'} · ${esc(row.explanation||'')}</small>
    <div class="actions">${row.approved?action('undo',tr('Annuler la correction'),'RotateCcw'):action('reject',tr('Refuser'),'X')+(row.valid?action('accept',tr('Valider'),'Check'):'')}</div></div></article>`;
}

function resultList(state,view){

  const decision=view.approved?'undo':'accept';
  const batch=(action,label)=>button('mcp-batch',label,'',action==='reject'?'compact':'compact primary',`disabled data-decision="${action}"`);
  if(!view.count) return localize`<p class="reviewEmpty">Aucune proposition à afficher.</p>`;
  return localize`<div class="reviewTools">
    <label class="check"><input type="checkbox" name="reviewPage" ${view.inbox.some(selectable)?'':'disabled'}>Sélectionner cette page</label>
    <div class="actions">
      ${view.approved?'':batch('reject',tr('Refuser'))}
      ${view.approved||view.inbox.some(selectable)?batch(decision,view.approved?tr('Annuler les corrections'):tr('Valider la sélection')):''}
    </div></div>
    <div class="reviewStatus" aria-live="polite">${view.count} ${tr('propositions')}</div>
    ${view.inbox.map(row=>suggestion(row,state)).join('')}
    ${view.pages>1?`<div class="reviewPages">
       ${button('mcp-prev',tr('Précédent'),'ChevronLeft','compact',view.page===0?'disabled':'')}
       <span>${view.page+1} / ${view.pages}</span>
       ${button('mcp-next',tr('Suivant'),'ChevronRight','compact',view.page+1===view.pages?'disabled':'')}
     </div>`:''}`;
}

function reviewContent(state,view){
  return localize`${reviewHeader(state,view)}
  <div class="reviewViews">
    <div class="segments">
      <button type="button" data-action="mcp-pending" aria-pressed="${!view.approved}">À valider · <span data-total="pending">${view.pending}</span></button>
      <button type="button" data-action="mcp-applied" aria-pressed="${!!view.approved}">Appliquées · <span data-total="applied">${view.applied}</span></button>
    </div>
    ${button('mcp-reload',tr('Actualiser'),'RefreshCw','compact link')}
  </div>
  <div class="reviewFilters">
    <label class="field">Rechercher<input name="reviewQuery" type="text" inputmode="search" maxlength="256" value="${esc(view.query||'')}" placeholder="Titre, auteur, genre…"></label>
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
  const view=await fetchReviewPage(api);
  if(!loading.isConnected||!modal.open)return;
  if(state.mcp.proposals)view.task=await api('mcp/task',{scope:'status'});
  if(!loading.isConnected||!modal.open)return;
  openDialog(heading,mcpPanel(state,location.origin,view),true);
  const box=modal.querySelector('.reviewBox');
  box.review=view;
  bindPaging(box,state,view,modal,api);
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
      box.loadPage(t.name==='reviewQuery'?220:0);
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
    view.approved=action==='mcp-applied';
    view.page=0;
    for(const button of box.querySelectorAll('.reviewViews .segments button'))button.setAttribute('aria-pressed',String(button===el));
    box.loadPage();return;
  }
  if(action==='mcp-prev'||action==='mcp-next'){
    view.page+=action==='mcp-next'?1:-1;
    box.loadPage(0,true);return;
  }
  box.cancelPage();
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
    const updated=await fetchReviewPage(api,view);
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

