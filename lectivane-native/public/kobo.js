import {tr} from './locale.js';
import {button,bytes,cover,dataId,date,esc,icon} from './ui.js';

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

export function koboRows(items,books) {
  if (!items.length) return `<div class="koboEmpty">${icon('BookOpen',30)}<h2>${tr('Choisissez votre premier EPUB')}</h2>
    <p>${tr('Ouvrez une fiche dans la bibliothèque et choisissez « Ajouter à ma Kobo » à côté du téléchargement.')}</p>
    ${button('nav',tr('Bibliothèque'),'Library','primary',dataId('library'))}</div>`;
  return items.map(item=>{
    const book=books.get(item.book);
    const status=!item.available?tr('Accès indisponible'):item.sent?tr('Transmis'):tr('Prêt à synchroniser');
    const title=esc(item.title||book?.title||'EPUB');
    const info=`<span class="rqCover">${item.available&&book?cover(book,'book'):icon('BookOpen',26)}</span>
      <span class="koboInfo"><strong>${title}</strong><small>${esc(item.author)}</small><small>EPUB · ${esc(bytes(item.bytes))}</small>
        ${item.reselect?`<small>${tr('Pour synchroniser la progression, retirez cet ancien envoi et ajoutez à nouveau l’EPUB.')}</small>`:''}
        ${item.available&&Number.isFinite(item.progress)?`<span class="koboPlace">
          <progress aria-label="${tr('Progression de lecture')}" max="100" value="${item.progress}"></progress>
          <small><b>${item.progress} %</b> · ${item.fromKobo?'Kobo':'Lectivane'} · ${date(item.changed)}</small></span>`:''}
      </span>`;
    return `<article class="koboRow">
      ${book&&item.available?`<button class="koboBook" data-action="detail" ${dataId(item.book)} data-format="book">${info}</button>`:`<div class="koboBook">${info}</div>`}
      <div class="koboState"><span class="${!item.available?'blocked':item.sent?'sent':'ready'}">${icon(!item.available?'Lock':item.sent?'Check':'RefreshCw',15)}${status}</span>
      ${item.sent?`<small>${date(item.sent)}</small>`:''}</div>
      ${button('kobo-remove',tr('Retirer'),'X','',dataId(item.id)+` aria-label="${tr('Retirer')} · ${title}"`)}
    </article>`;
  }).join('');
}

export async function renderKobo(root,{api,books,device}) {
  root.innerHTML=`<div class="koboBar"><div>
    <strong>${tr('Ma Kobo')} · ${device.books.length} / ${device.capacity}</strong>
    <small>${device.synced?tr('Dernière synchronisation')+' · '+date(device.synced):tr('En attente de la première synchronisation Wi-Fi')}</small>
    ${device.configured&&device.canProgress?`<small>${device.progress?tr('Synchronisation de la progression activée'):tr('Synchronisation de la progression désactivée')}</small>`:''}
    </div><div class="actions">${button('kobo-refresh',tr('Actualiser'),'RefreshCw')}${button('kobo-settings',tr('Configurer'),'Settings2')}</div></div>
    ${device.configured?`<p>${tr('Lancez la synchronisation sur votre Kobo. Retirer un titre ici ne supprime aucune copie sur la liseuse.')}</p>`:'<div data-kobo-notice></div>'}
    <div role="status">${tr('Chargement…')}</div>`;
  const list=root.querySelector('[role=status]');
  try {
    const {items,notice}=await api('kobo');
    const target=root.querySelector('[data-kobo-notice]');
    if (target?.isConnected && notice) target.innerHTML=notice;
    if (list.isConnected) list.innerHTML=koboRows(items,books);
  } catch (error) {
    if (list.isConnected) list.textContent=error.message;
  }
}
