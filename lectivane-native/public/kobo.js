import {tr} from './locale.js';
import {button,cover,dataId,esc} from './ui.js';
import {paintMeasurements} from './requests.js';

export function koboButton(state, file) {
  const k=state.kobo;
  if (!k?.linked || !k.configured || file.params.format!=='book' || !['epub','original'].includes(file.ext)) return '';
  const {id,origin,ref}=file.params;
  if (k.books.includes(id)) return button('kobo-open',tr('Dans Ma Kobo'),'Check');
  const label=file.ext==='original'?tr('Vérifier pour ma Kobo'):tr('Ajouter à ma Kobo');
  return button('kobo-add',label,'BookOpen','',dataId(id)+` data-origin="${esc(origin)}" data-ref="${esc(ref)}"`);
}

export async function koboClick(el,state,{api,adminForm,openDialog,modal,refresh,mutate,showShelf}) {
  const k=state.kobo;
  if (!k) return;
  const {action,id,origin,ref}=el.dataset;
  const title=tr('Ma Kobo');
  switch(action) {
    case 'kobo-settings':return adminForm('kobo',title,false,null,{service:''});
    case 'kobo-open':return showShelf();
    case 'kobo-refresh':return refresh();
    case 'kobo-progress': {
      const enabled=el.getAttribute('aria-pressed')!=='true';
      return mutate('kobo/progress',{paired:Number(el.dataset.paired),enabled},
        enabled?tr('Progression activée. Synchronisez votre Kobo en Wi-Fi.'):tr('Synchronisation de la progression désactivée'));
    }
    case 'kobo-add': {
      const previous=[...el.childNodes];
      el.setAttribute('aria-busy','true');
      el.textContent=tr('Vérification de l’EPUB…');
      try {
        return await mutate('kobo/add',{id,origin,ref,format:'book'},tr('EPUB ajouté. Lancez la synchronisation Wi-Fi sur votre Kobo.'));
      } finally {el.removeAttribute('aria-busy');el.replaceChildren(...previous)}
    }
    case 'kobo-remove':
      return mutate('kobo/remove',{id},tr('Titre retiré. Les copies déjà téléchargées restent sur la liseuse.'));
    case 'kobo-renew':case 'kobo-unlink': {
      const warning=modal.querySelector(`template[data-confirm="${action}"]`);
      if (warning) return openDialog(el.textContent.trim(),warning.innerHTML);
      return;
    }
    case 'kobo-revoke':return mutate('kobo/revoke',{confirm:true,paired:Number(el.dataset.paired)},tr('Kobo dissociée'));
    case 'kobo-create':{
      const progress=modal.querySelector('[data-progress-kobo]')?.checked ?? k.progress;
      const data=await api('kobo/pair',{render:true,confirm:true,paired:Number(el.dataset.paired||0),progress});
      if (el.isConnected && modal.open) openDialog(title,data.html);
      return refresh();
    }
    case 'kobo-reveal':case 'kobo-copy': {
      const input=modal.querySelector('[data-kobo-key]');
      if (!input) return;
      if (action==='kobo-reveal') {
        input.type=input.type==='password'?'text':'password';
        el.textContent=input.type==='password'?tr('Afficher'):tr('Masquer');
        return;
      }
      const note=modal.querySelector('.koboSetup [role=status]');
      try {
        await navigator.clipboard.writeText(input.value);
        note.textContent=tr('Ligne copiée');
      } catch {
        input.type='text';
        input.focus();
        input.select();
        modal.querySelector('[data-action=kobo-reveal]').textContent=tr('Masquer');
        note.textContent=tr('Copiez la ligne sélectionnée.');
      }
      break;
    }
  }
}

export async function renderKobo(root,{api,books,page,onPage}) {
  root.setAttribute('aria-busy','true');
  root.setAttribute('aria-live','polite');
  root.textContent=tr('Chargement…');
  try {
    const data=await api('kobo?view=shelf&page='+page);
    if(!root.isConnected)return;
    onPage(data.page);
    root.innerHTML=data.html;
    for(const el of root.querySelectorAll('button.koboBook')) {
      const book=books.get(el.dataset.id);
      if(book)el.querySelector('.rqCover').innerHTML=cover(book,'book');
      else el.disabled=true;
    }
    paintMeasurements(root);
  } catch(error) {
    if(root.isConnected)root.textContent=error.message;
  } finally {root.removeAttribute('aria-busy');}
}
