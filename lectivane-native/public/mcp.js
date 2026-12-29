import {tr,localize} from './locale.js';
import {esc,button,select} from './ui.js';
import {taskForm,selectionLines} from './review-actions.js';
import {paintMeasurements} from './requests.js';
import {originLabel} from './holdings.js';

// Search terms belong in the request body, not in browser history or URL logs.
export function fetchReviewPage(api,{approved=false,minimum=0,query='',engine='',page=0}={},signal,controls=false){
  return api('mcp/inbox',{approved,minimum,query,engine,page,view:'results',...(controls?{controls:true}:{})},signal);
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
    view.results='';
    header.inert=true;
    results.setAttribute('aria-busy','true');
    results.innerHTML=localize`<div role="status">Chargement…</div>`;
    timer=setTimeout(async()=>{
      if(!active())return;
      try{
        const data=await fetchReviewPage(api,view,controller.signal);
        if(!active())return;
        Object.assign(view,data);
        results.innerHTML=view.results;
        labelOrigins(results,state);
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

function labelOrigins(box,state){
  paintMeasurements(box);
  for(const slot of box.querySelectorAll('[data-review-origin]')){
    slot.textContent=originLabel(slot.dataset.reviewOrigin,state.serverManagers);
  }
}

function reviewContent(view){
  return localize`${view.ai&&view.controls.ai || view.controls.local}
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
  <div class="reviewResults">${view.results||''}</div>`;
}

export function mcpPanel(state,origin,view=state.mcp){
  return `<div class="reviewBox">${reviewContent(view)}</div>`;
}

export async function showMCP(state,{api,openDialog,modal}){
  if(!state.mcp)return;
  const heading=tr('Vérification du catalogue');
  openDialog(heading,localize`<div class="reviewLoading" role="status">Chargement…</div>`,true);
  const loading=modal.querySelector('.reviewLoading');
  const view=await fetchReviewPage(api,{},undefined,true);
  if(!loading.isConnected||!modal.open)return;
  openDialog(heading,mcpPanel(state,location.origin,view),true);
  const box=modal.querySelector('.reviewBox');
  box.review=view;
  labelOrigins(box,state);
  bindPaging(box,state,view,modal,api);
  if(view.controls.proposals){
    const poll=async()=>{
      if(!box.isConnected||!modal.open)return;
      if(view.ai&&!view.busy&&box.querySelector('.taskLive')){
        try{
          const live=box.querySelector('.taskLive');
          const next=await api('mcp/inbox',{view:'progress'});
          if(!view.busy&&live.isConnected&&view.ai){
            live.innerHTML=next.html;
            box.querySelectorAll('.analysisButtons button').forEach(b=>b.disabled=next.active);
            view.controls.ai=box.querySelector('.analysisIntro').outerHTML;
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
      view.term=t.value;view.offset=0;view.matches=null;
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

function reviewConfirm(box,ids,decision){
  const label={accept:tr('Appliquer dans Lectivane'),reject:tr('Refuser la sélection'),undo:tr('Annuler les corrections')}[decision];
  const rows=[...box.querySelectorAll('[name=reviewId]:checked:enabled')].map(input=>input.closest('.mcpRow'));
  box.innerHTML=localize`<div class="reviewConfirm"><h3>${esc(label)} · ${ids.length}</h3>
   <p>Cette action reste dans Lectivane. Les fichiers et les bibliothèques connectées ne seront pas modifiés.</p>
   <ul></ul>
   <div class="actions">${button('mcp-back',tr('Retour'),'ChevronLeft')}${button('mcp-confirm',tr('Confirmer'),'Check','primary')}</div></div>`;
  const list=box.querySelector('.reviewConfirm ul');
  for(const row of rows){
    const item=document.createElement('li');
    item.append(row.querySelector('strong').textContent+' · '+row.querySelector('.confidence').textContent,row.querySelector('.compareRows'));
    list.append(item);
  }
}

export async function reviewAction(el,state,{api,modal,refresh,toast}){
  const box=el.closest('.reviewBox'),view=box?.review;
  if(!view||view.busy)return;
  const {action,decision,id}=el.dataset;
  const redraw=()=>{box.innerHTML=reviewContent(view);labelOrigins(box,state)};
  if(action==='mcp-ai'||action==='mcp-local'){
    view.ai=action==='mcp-ai'&&!!view.controls.ai;
    redraw();return;
  }
  if(action==='mcp-return'){redraw();modal.scrollTop=0;return;}
  if(action==='mcp-pick-page'){
    view.offset=Math.max(0,Number(id));
    box.querySelector('.selectionLines').innerHTML=selectionLines(view);
    box.querySelector('[name=reviewTerm]').focus({preventScroll:true});modal.scrollTop=0;return;
  }
  if(action==='mcp-analyze'&&(id!=='all'||view.ai)){
    if(view.ai&&!view.controls.proposals)return;
    taskForm(box,state,view,id);
    modal.scrollTop=0;return;
  }
  if(action==='mcp-batch'){
    const ids=[...box.querySelectorAll('[name=reviewId]:checked:enabled')].map(x=>Number(x.value));
    if(!ids.length)return;
    view.batch={ids,decision,confirm:true};
    reviewConfirm(box,ids,decision);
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
      if(view.ai)await api('mcp/task',payload);
      else await api('mcp/analyze',payload);
      Object.assign(view,{approved:false,page:0,query:'',minimum:0,engine:view.ai?'mcp':'local'});
      modal.scrollTop=0;
    }else if(action==='mcp-stop'){
      await api('mcp/task',{scope:'stop'});
    }else if(action==='mcp-review'||action==='mcp-confirm'){
      const payload=action==='mcp-confirm'?view.batch:{id:Number(id),decision};
      if(!payload)return;
      await api('mcp/review',payload);
      const batch=!!view.batch;
      delete view.batch;
      if(batch)modal.scrollTop=0;
      toast(tr('Modifications enregistrées'));
    }
    const updated=await fetchReviewPage(api,view,undefined,true);
    if(!updated.controls.ai)view.ai=false;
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

