import {localize,tr} from './locale.js';
import {bytes,esc} from './ui.js';

const size = items => bytes(items.reduce((total,x)=>total+x.bytes,0)) || '0';
function selected(form) {
  return [...form.querySelectorAll('[name=copy]:checked')].map(input => ({
    id: Number(input.value), ref: input.dataset.ref, bytes:Number(input.dataset.size),
    title: input.closest('label').querySelector('[data-title]').textContent,
  }));
}
export function spaceTotal(form) {
  const list=selected(form);
  form.querySelector('output').textContent=tr('Sélection')+' · '+list.length+' · '+size(list);
  form.querySelector('[type=submit]').disabled=!list.length || !form.elements.confirm.checked;
}
export async function removeCopies(form,{api,refresh,modal,openDialog}) {
  const list=selected(form);
  if(!list.length || !form.elements.confirm.checked || form.busy) return;
  form.busy=true;
  const kept=[],removed=[];
  for(const input of form.elements) input.disabled=true;
  for(const item of list) {
    if(!modal.open || !form.isConnected) break;
    form.querySelector('output').textContent=tr('Vérification en cours…')+' '+item.title;
    try {
      removed.push(await api('library/space',{id:item.id,ref:item.ref,confirm:true}));
    } catch(err) {
      kept.push(`<li>${esc(item.title)} · ${esc(err.message)}</li>`);
    }
  }
  if(modal.open && form.isConnected) openDialog(tr('Faire de la place'),localize`<p>Copies supprimées · ${removed.length} · ${size(removed)}</p>${kept.length?`<ul>${kept.join('')}</ul>`:''}`);
  await refresh();
}
