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

const help=()=>`<ol class="koboSteps">
  <li>${tr('Branchez la liseuse en USB et sauvegardez ce fichier avant de le modifier.')}<code>.kobo/Kobo/Kobo eReader.conf</code></li>
  <li>${tr('Dans [OneStoreServices], remplacez la ligne api_endpoint par la ligne copiée. Gardez une seule ligne et enregistrez.')}</li>
  <li>${tr('Éjectez la liseuse et lancez la synchronisation en Wi-Fi. Pour revenir au service précédent, restaurez la ligne sauvegardée.')}</li>
</ol>`;

function needsHTTPS(owner) {
  return `<div class="koboUnavailable">
    <strong>${icon('Clock',17)}${tr('Synchronisation indisponible')}</strong>
    ${owner?`<p>${tr('Votre liseuse doit pouvoir joindre Lectivane en Wi-Fi à une adresse HTTPS.')}</p>
        <details><summary>${tr('Activer la synchronisation pour tous')}</summary>
        <p>${tr('Dans la configuration du serveur, définissez la variable suivante avec votre adresse HTTPS, puis redémarrez Lectivane.')}</p>
        <code>LECTIVANE_PUBLIC_URL=https://livres.example.org</code>
        <small>${tr('Remplacez l’adresse d’exemple par celle de votre instance.')}</small></details>`:
      `<p>${tr('Le propriétaire de Lectivane doit d’abord activer la synchronisation Kobo. Vous pouvez lui en faire la demande.')}</p>
       <small>${tr('Vous n’avez rien à modifier sur votre liseuse pour le moment. Une fois le service activé, revenez ici pour créer votre adresse privée.')}</small>`}
  </div>`;
}

function progressSettings(device) {
  if (!device.canProgress) return `<small>${tr('Le suivi de lecture nécessite l’étagère personnelle. Vous pouvez toujours envoyer vos EPUB.')}</small>`;
  const label=tr('Synchroniser ma progression de lecture');
  const control=device.linked
    ? button('kobo-progress',device.progress?tr('Désactiver'):tr('Activer'),'RefreshCw','',`data-paired="${device.paired}" aria-pressed="${device.progress}"`)
    : '';
  return `<div class="koboProgress">
    ${device.linked?`<div><strong>${device.progress?tr('Synchronisation de la progression activée'):tr('Synchronisation de la progression désactivée')}</strong>${control}</div>`:
      `<label><input type="checkbox" data-progress-kobo checked> ${label}</label>`}
    <p>${tr('Fermez le livre, puis synchronisez votre Kobo en Wi-Fi. Le dernier emplacement enregistré est repris dans les deux sens, même si vous revenez en arrière.')}</p>
    <small>${tr('Seuls les EPUB de Ma Kobo sont concernés. La reprise peut être approximative. Vos notes et signets restent dans Lectivane.')}</small>
  </div>`;
}

function settings(device,owner) {
  return `<section class="koboSetup">
    <div class="koboIntro">${icon('BookOpen',24)}<div><strong>${device.linked?tr('Kobo associée'):tr('Associer ma Kobo')}</strong>
      <p>${tr('Choisissez vos EPUB dans Lectivane et retrouvez-les sur votre liseuse après une synchronisation Wi-Fi.')}</p></div></div>
    ${device.configured?`<p>${tr('Une seule liseuse par compte. Cette configuration remplace la connexion à la boutique Kobo ou à une autre bibliothèque. Les achats Kobo ne sont pas synchronisés.')}</p>
      ${progressSettings(device)}
      <small>${tr('Jusqu’à 50 EPUB non protégés, 128 Mio maximum par fichier selon la limite du serveur.')}</small>
      <details><summary>${tr('Comment configurer la liseuse ?')}</summary>${help()}</details>
      ${device.linked?button('kobo-open',tr('Ma Kobo'),'BookOpen','primary'):button('kobo-create',tr('Créer mon adresse privée'),'Link2','primary')}`:
      needsHTTPS(owner)}
    ${device.linked?`<div class="actions">${device.configured?button('kobo-renew',tr('Remplacer l’adresse'),'RefreshCw'):''}${button('kobo-unlink',tr('Dissocier ma Kobo'),'X')}</div>`:''}
  </section>`;
}

function credentials(url) {
  return `<section class="koboSetup">
    <p>${tr('Copiez cette ligne maintenant et gardez-la secrète. Elle donne accès à vos EPUB sélectionnés et, si vous l’activez, à la lecture et à la modification de votre progression.')}</p>
    <div class="koboSecret">
      <input type="password" aria-label="api_endpoint" readonly autocomplete="off" data-kobo-key value="api_endpoint=${esc(url)}">
      ${button('kobo-reveal',tr('Afficher'),'Eye')}
    </div>
    ${button('kobo-copy',tr('Copier la ligne'),'Link2','primary')}
    <small role="status"></small>
    ${help()}
    ${button('kobo-open',tr('Ma Kobo'),'BookOpen')}
  </section>`;
}

export async function koboClick(el,state,{api,openDialog,modal,refresh,mutate,showShelf}) {
  const k=state.kobo;
  if (!k) return;
  const {action,id,origin,ref}=el.dataset;
  const title=tr('Ma Kobo');
  switch(action) {
    case 'kobo-settings':return openDialog(title, settings(k,state.canSetInterfaceDefault));
    case 'kobo-open':return showShelf();
    case 'kobo-refresh':return refresh();
    case 'kobo-progress':
      return mutate('kobo/progress',{paired:Number(el.dataset.paired),enabled:!k.progress},
        k.progress?tr('Synchronisation de la progression désactivée'):tr('Progression activée. Synchronisez votre Kobo en Wi-Fi.'));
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
      const unlink=action==='kobo-unlink';
      const text=unlink?tr('Dissocier ma Kobo'):tr('Remplacer l’adresse');
      const warning=unlink
        ? tr('L’adresse sera désactivée et votre sélection Kobo sera vidée. Les livres déjà téléchargés resteront sur la liseuse.')
        : tr('L’ancienne adresse cessera de fonctionner. Votre sélection sera conservée. Mettez à jour le fichier de la liseuse.');
      return openDialog(text,`<div class="koboSetup"><p>${warning}</p>
        <div class="actions">${button('kobo-settings',tr('Annuler'))}${button(unlink?'kobo-revoke':'kobo-create',text,'Check','primary',`data-paired="${k.paired}"`)}</div></div>`);
    }
    case 'kobo-revoke':return mutate('kobo/revoke',{confirm:true,paired:Number(el.dataset.paired)},tr('Kobo dissociée'));
    case 'kobo-create':{
      const progress=modal.querySelector('[data-progress-kobo]')?.checked ?? k.progress;
      const data=await api('kobo/pair',{confirm:true,paired:Number(el.dataset.paired||0),progress});
      if (el.isConnected && modal.open) openDialog(title,credentials(data.url));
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

export async function renderKobo(root,{api,books,device,owner}) {
  root.innerHTML=`<div class="koboBar"><div>
    <strong>${tr('Ma Kobo')} · ${device.books.length} / ${device.capacity}</strong>
    <small>${device.synced?tr('Dernière synchronisation')+' · '+date(device.synced):tr('En attente de la première synchronisation Wi-Fi')}</small>
    ${device.configured&&device.canProgress?`<small>${device.progress?tr('Synchronisation de la progression activée'):tr('Synchronisation de la progression désactivée')}</small>`:''}
    </div><div class="actions">${button('kobo-refresh',tr('Actualiser'),'RefreshCw')}${button('kobo-settings',tr('Configurer'),'Settings2')}</div></div>
    ${device.configured?`<p>${tr('Lancez la synchronisation sur votre Kobo. Retirer un titre ici ne supprime aucune copie sur la liseuse.')}</p>`:needsHTTPS(owner)}
    <div role="status">${tr('Chargement…')}</div>`;
  const list=root.querySelector('[role=status]');
  try {
    const {items}=await api('kobo');
    if (list.isConnected) list.innerHTML=koboRows(items,books);
  } catch (error) {
    if (list.isConnected) list.textContent=error.message;
  }
}
