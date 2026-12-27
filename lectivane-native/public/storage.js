import {localize,tr} from './locale.js';
import {bytes,esc,button,submit} from './ui.js';
import {originLabel,libraryLogo} from './holdings.js';

const size = items => bytes(items.reduce((total,x)=>total+x.bytes,0)) || '0';
export function spacePreview(items, managers) {
  if(!items.length) return localize`<p>Aucune copie locale ne peut être retirée pour le moment.</p><small>Il faut une autre copie téléchargeable. Les imports en cours et les liens de téléchargement actifs sont protégés.</small>`;
  return localize`<form data-form="storage">
    <p>Choisissez les fichiers à retirer de Lectivane. Avant chaque suppression, Lectivane relira la copie distante et comparera les deux fichiers. En cas de doute, la copie locale sera conservée.</p>
    <strong>${items.length} · ${size(items)}</strong>
    <div class="spaceList">${items.map(item=>`<label class="check"><input type="checkbox" name="copy" value="${item.id}"><span>${esc(item.title)}<small>${esc(item.author)} · ${esc(item.ext.toUpperCase())} · ${bytes(item.bytes)}</small><small>${libraryLogo(item.origin)} ${esc(originLabel(item.origin,managers))}</small></span></label>`).join('')}</div>
    <output aria-live="polite"></output>
    <label class="check"><input type="checkbox" name="confirm" required>Je confirme la suppression définitive des copies locales sélectionnées. Les bibliothèques connectées restent intactes.</label>
    <div class="actions">${button('close',tr('Annuler'))}${submit(tr('Supprimer les copies locales'),'Trash2')}</div></form>`;
}

function selected(form) {
  const ids=new Set(new FormData(form).getAll('copy'));
  return form.candidates.filter(x=>ids.has(String(x.id)));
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
