import {tr} from './locale.js';
import {esc,button,norm,dataId} from './ui.js';
import {originLabel} from './holdings.js';
import {editableCopies} from './collections.js';

export function selectionLines(view){
 const query=norm(view.term||'');
 // Page changes reuse the same filtered order and stable checkbox indices.
 const items=view.matches ||= query ? view.items.filter(x=>{
   x.key??=norm([x.book.title,x.book.author,x.book.isbn].join(' '));
   return x.key.includes(query);
 }) : view.items;
 const start=(view.offset||0);
 const list=items.slice(start,start+12);
 return `<div class="reviewPickList">${list.map(({i,book,format,origin,label})=>`<div class="pickRow">
   <label class="check"><input type="checkbox" name="reviewPick" value="${i}" ${view.chosen.has(i)?'checked':''}>
   <span>${esc(book.title)}<small>${esc([book.author,label,book.isbn].filter(Boolean).join(' · '))}</small></span></label>
   ${view.scope==='missing'?button('editEdition',tr('Rechercher la fiche'),'Search','compact link',dataId(book.id)+` data-origin="${esc(origin)}" data-format="${format}" data-revision="${esc(book.editionRevision||'')}"`):''}</div>`).join('')||tr('Aucune fiche trouvée.')}</div>
   ${items.length>12?`<div class="reviewPages">${button('mcp-pick-page',tr('Précédent'),'ChevronLeft','compact',dataId(start-12)+(start?'':' disabled'))}<span>${start/12+1} / ${Math.ceil(items.length/12)}</span>${button('mcp-pick-page',tr('Suivant'),'ChevronRight','compact',dataId(start+12)+(start+12>=items.length?' disabled':''))}</div>`:''}`;
}
export function taskForm(box,state,view,scope){
 const form=view.controls[(view.ai?'ai-':'local-')+scope];
 if(!form)return;
 box.innerHTML=form;
 view.scope=scope; view.offset=0;view.term='';view.chosen=new Set();view.matches=null;
 view.items=[];
 if(scope==='all')return;
 const labels=new Map();
 for(const {origin,format,book} of editableCopies(state,state.library||[])){
   if(book.annotation||book.editionRevision)continue;
   if(scope==='missing'&&(book.cover||book.opdsCover)&&book.author&&!book.provisional&&
       !/^(auteur )?inconnu(e| e)?$|^unknown$/.test(norm(book.author)))continue;
   if(!labels.has(origin))labels.set(origin,originLabel(origin,state.serverManagers));
   view.items.push({origin,format,book,i:view.items.length,label:labels.get(origin)});
 }
 if(scope==='missing'){
   const pending=(state.requests||[]).filter(r=>r.book?.provisional&&r.book.seriesId&&['pending','waiting','failed'].includes(r.status));
   if(pending.length)box.querySelector('[data-missing]').innerHTML=`<details><summary>${tr('Demandes sans fiche')} · ${pending.length}</summary>${pending.map(r=>button('findVolume',r.book.title,'Search','link',dataId(r.book.seriesId)+` data-number="${esc(r.book.seriesNumber)}" data-format="${esc(r.format)}"`)).join('')}</details>`;
 }
 box.querySelector('.selectionLines').innerHTML=selectionLines(view);
}
