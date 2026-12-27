import { openReading, readableCopy } from './reading.js';
import { koboButton } from './kobo.js';
import { localize, tr } from './locale.js';
import { esc, icon, button, dataId, select, submit, bytes, mailSizeWarning } from './ui.js';
import { downloadCandidates, libraryLogo, originLabel } from './holdings.js';
import { canMailLink, deviceWarning, deliveryAddresses, destinationField } from './reader.js';

const fileType = file => file.ext==='original' ? tr('Fichier original') : file.ext.toUpperCase();

// Keep each choice short. Only add a detail if it separates otherwise identical choices.
export function downloadLabels(files,managers,languageLabel){
  const labels=files.map(f=>originLabel(f.params.origin,managers,false));
  const details=[f=>originLabel(f.params.origin,managers),fileType,f=>languageLabel(f.language),f=>f.isbn,f=>bytes(f.bytes)];
  for(const detail of details){
    const groups=new Map();
    labels.forEach((name,i)=>{
      if(!groups.has(name))groups.set(name,[]);
      groups.get(name).push(i);
    });
    if(groups.size===files.length)break;
    for(const indices of groups.values()){
      if(indices.length===1)continue;
      const values=indices.map(i=>detail(files[i]) || '');
      if(new Set(values).size===1)continue;
      indices.forEach((i,j)=>{
        if(values[j])labels[i]=detail===details[0] ? values[j] : labels[i]+' · '+values[j];
      });
    }
  }
  const used=new Map();
  return labels.map(label=>{
    const n=(used.get(label)||0)+1;
    used.set(label,n);
    return n===1 ? label : label+' ('+n+')';
  });
}

export function receptionLinks(item, state, book, format) {
  if (!item.importSetup?.length || !['owner','manager'].includes(state.user.role)) return '';
  const categories={book:tr('Livres numériques'),audio:tr('Livres audio'),manga:tr('Mangas'),bd:tr('Bandes dessinées')};
  return item.importSetup.map(({id,kind})=>{
    const server=state.community?.servers?.find(s=>s.id===id);
    if (!server?.approved || !server.receive || server.manager!==state.user.id || !Object.hasOwn(categories,kind)) return '';
    const needsFolder=['kavita','komga','jellyfin','audiobookshelf'].includes(server.provider) && !server.mounted;
    const reason=needsFolder ? tr('Configurez le dossier partagé sur le serveur.') : categories[kind]+' · '+tr('Imports désactivés');
    const label=tr('Configurer les imports dans {nom}').replace('{nom}',()=>server.label);
    const attrs=dataId(id)+` data-kind="${kind}" data-book="${esc(book.id)}" data-format="${esc(format)}"`;
    return `<div class="copySetup"><small>${esc(reason)}</small>${button('cm-receive',label,'Settings2','link',attrs)}</div>`;
  }).join('');
}

// Preserve the preferred source order even when remote libraries answer first.
// Stop asking for new files as soon as the user closes or replaces this panel.
export async function availableFiles(candidates, format, api, current) {
  const results = [];
  let next = 0;
  async function worker() {
    while (next < candidates.length && current()) {
      const index = next++;
      const c = candidates[index];
      const params = {origin:c.origin, id:c.book.id, format};
      try {
        const {files,access} = await api('library/files?'+new URLSearchParams(params));
        results[index] = {params, access, files:files.map(file => ({...file, params:{...params, ref:file.ref}}))};
      } catch {
        results[index] = {unavailable:true};
      }
    }
  }
  await Promise.all(Array.from({length:Math.min(4, candidates.length)}, worker));
  return results;
}

export async function libraryActions(root, b, format, {
  copies, getState, modal, api, openDialog, mutate, ruleFor, languageLabel, report, toast
}) {
  const user = getState().user.id;
  const originName = id => originLabel(id, getState().serverManagers);
  const candidates = downloadCandidates(copies, b, getState().localCopies);
  if (!candidates.length) return;
  const current = () => root.isConnected && modal.open && getState().user?.id===user;
  root.innerHTML = localize('<small role="status">Vérification des fichiers disponibles…</small>');
  const results = await availableFiles(candidates, format, api, current);
  if (!current()) return;
  const options = results.flatMap(r => r.files || []);
  if (!options.length) {
    const choices = results.filter(r => r.access);
    const state = getState();
    const unavailable=results.some(r=>r.unavailable)?tr('Fichiers indisponibles pour le moment.'):tr('Ce titre figure au catalogue. Aucun fichier n’est partagé avec votre compte.');
    root.innerHTML=choices.length?`<div class="libraryDelivery">${choices.map(({params,access})=>{
      const attrs=dataId(params.origin)+` data-book="${esc(params.id)}" data-format="${format}"`;
      return `<div class="actions"><b class="readerOrigin">${libraryLogo(params.origin)}${esc(originName(params.origin))}</b>${access==='ask'?button('cm-request-file',tr('Demander l’accès'),'BookOpen','',attrs):access==='pending'?localize('<small>Accès demandé</small>')+button('cm-cancel-file',tr('Annuler'),'X','link',attrs):localize('<small>Accès refusé</small>')}</div>`;
    }).join('')}</div>`:`<small role="status">${unavailable}</small>`;
    if(state.user?.role && state.mail?.enabled && ruleFor(format,b)!=='deny' && !state.watches?.some(w=>w.book.id===b.id&&w.format===format))
      root.insertAdjacentHTML('beforeend','<div class="readerTools fileAlert">'+button('watchBook',tr('Me prévenir quand le fichier sera accessible'),'Bell','link',dataId(b.id)+' data-format="'+format+'"')+'</div>');
    return;
  }
  const metadata = file => [fileType(file),languageLabel(file.language),file.isbn,bytes(file.bytes)].filter(Boolean).join(' · ');
  const describe = file => originName(file.params.origin)+' · '+metadata(file);
  const labels=downloadLabels(options,getState().serverManagers,languageLabel);
  root.innerHTML = `<div class="libraryDelivery">
    ${options.length>1 ? select('libraryEdition',tr('Source du téléchargement'),Object.fromEntries(labels.entries()),'0') : ''}
    <div class="fileDelivery"></div></div>`;
  const picker = root.querySelector('select');
  const area = root.querySelector('.fileDelivery');
  const render = () => {
    const item = options[Number(picker?.value || 0)];
    const mail = getState().mail;
    const enabled = item.mailAllowed!==false && mail?.enabled && mail.formats.includes(format);
    const url = '/api/library/file?'+new URLSearchParams(item.params);
    const info = item.title!==b.title || item.author!==b.author ? `<small>${esc(item.title)} · ${esc(item.author)}</small>` : '';
    area.innerHTML = localize`<strong class="readerOrigin" aria-live="polite">${libraryLogo(item.params.origin)}${esc(picker ? metadata(item) : labels[0])}</strong>${info}<div class="actions">
      ${readableCopy(item)?'<button type="button" class="btn primary" data-open-reader>'+icon('BookOpen',16)+' '+tr('Lire')+'</button>':''}
      <a class="btn primary" download href="${esc(url)}">${icon('Download',16)} Télécharger</a>
      ${koboButton(getState(),item)}
      ${!enabled?'':mail.address ? localize`<button type="button" class="btn" data-send-copy="personal" aria-describedby="mailSize" disabled>${icon('Mail',16)} M’envoyer par mail</button>` : mail.device && format==='book'?'':button('personalMail',tr('Ajouter mon adresse'),'Mail')}
      ${enabled && mail.device && format==='book'?localize`<button type="button" class="btn" data-send-copy="device" aria-describedby="mailSize" disabled>${icon('BookOpen',16)} Envoyer sur la liseuse</button>`:''}
      </div><small id="mailSize" class="sizeNote" role="status"></small><div class="deliveryConfirm" role="status"></div>
      ${!picker ? `<small class="editionNote">${esc(metadata(item))}</small>`:''}
      ${receptionLinks(item,getState(),b,format)}`;
    area.querySelector('[data-open-reader]')?.addEventListener('click',()=>{
      if(current())openReading(item,{api,getState,report}).catch(report);
    });
    if (item.importTargets?.length) {
      const targets = item.importTargets;
      const importButton=document.createElement('button');
      importButton.type='button';
      importButton.className='btn';
      const label=targets.length===1 ? tr('Importer dans {nom}').replace('{nom}',()=>targets[0].label) : tr('Importer dans ma bibliothèque');
      importButton.innerHTML=icon('ArrowDownToLine',16)+' '+esc(label);
      area.querySelector('.actions').append(importButton);
      importButton.addEventListener('click',()=>{
        openDialog(tr('Importer dans ma bibliothèque'),`<form id="copyToLibrary">
          <strong>${esc(item.title)}</strong><small>${esc(describe(item))}</small>
          ${select('target',tr('Destination'),Object.fromEntries(targets.map(d=>[d.id,originName(d.id)])),targets[0].id)}
          <small>${tr('Lectivane vérifie les doublons, transmet une copie et efface le fichier temporaire. L’original reste en place.')}</small>
          ${submit(tr('Confirmer l’import'),'ArrowDownToLine')}${button('close',tr('Annuler'))}</form>`);
        modal.querySelector('#copyToLibrary').onsubmit=async event=>{
          event.preventDefault();
          event.stopPropagation();
          const form=event.currentTarget, target=targets.find(d=>d.id===form.elements.target.value);
          if(!target||form.hasAttribute('aria-busy'))return;
          form.setAttribute('aria-busy','true');
          const send=form.querySelector('button[type=submit]');
          send.disabled=true;
          try {
            await mutate('library/import',{...item.params,target:target.id,ticket:target.ticket,confirm:true},tr('Fichier transmis. La prochaine synchronisation confirmera sa présence.'));
          } catch(error) {report(error)}
          finally {form.removeAttribute('aria-busy');send.disabled=false}
        };
      });
    }
    const buttons = [...area.querySelectorAll('[data-send-copy]')];
    if (!buttons.length) return;
    const note=area.querySelector('#mailSize');
    const checkSize=()=>{
      const warning=mailSizeWarning(item.bytes,mail.maxMB);
      const link=warning && canMailLink(mail);
      const deviceInfo=format==='book'?deviceWarning(mail.device,item.ext,item.bytes):'';
      for (const btn of buttons) {
        const personal=btn.dataset.sendCopy==='personal';
        if(personal && link)btn.innerHTML=icon('Mail',16)+tr(' M’envoyer un lien');
        btn.title=personal ? (link?'':warning) : warning || deviceInfo;
        btn.disabled=!!btn.title;
      }
      note.textContent=link ? localize`Au-delà de ${mail.maxMB} Mio, vous recevrez un lien personnel valable 48 h.`+(mail.device && format==='book'?tr(' La liseuse exige une pièce jointe.'):'')
        : warning || deviceInfo || (item.bytes ? '' : canMailLink(mail)?localize`Un lien remplacera la pièce jointe au-delà de ${mail.maxMB} Mio pour votre adresse personnelle.`:localize`Taille inconnue. Vérification avant envoi (${mail.maxMB} Mio maximum).`);
      const info=area.querySelector('.editionNote');
      if (info) info.textContent=[fileType(item),languageLabel(item.language),bytes(item.bytes)].filter(Boolean).join(' · ');
    };
    if (!item.bytes && item.params.origin!=='local' && !item.measured) {
      note.textContent=tr('Vérification de la taille…');
      item.measure ||= api('library/file-size?'+new URLSearchParams(item.params)).catch(()=>({}));
      item.measure.then(result=>{
        item.bytes=result.bytes;
        item.measured=true;
        if (current() && note.isConnected) checkSize();
      });
    } else checkSize();
    for (const ask of buttons) ask.onclick = () => {
      const sendToDevice=ask.dataset.sendCopy==='device';
      const address=sendToDevice?mail.device:mail.address;
      const box = area.querySelector('.deliveryConfirm');
      const link=!sendToDevice && canMailLink(mail) && !!mailSizeWarning(item.bytes,mail.maxMB);
      box.innerHTML = localize`<small>Envoyer ${link?tr('un lien pour '):''}« ${esc(item.title)} » ${sendToDevice?tr('à votre liseuse'):tr('à')} <b>${esc(address)}</b> ?</small><div class="actions"><button type="button" class="btn" data-cancel>Annuler</button><button type="button" class="btn primary" data-confirm>Confirmer l’envoi</button></div>`;
      for (const btn of buttons) btn.hidden=true;
      box.querySelector('[data-cancel]').onclick = render;
      box.querySelector('[data-confirm]').onclick = async () => {
        if (picker) picker.disabled = true;
        box.innerHTML = localize('<small>Préparation du livre et envoi en cours…</small>');
        try {
          const sent=await api('library/mail',{...item.params,mailAddress:address,sendToDevice});
          const label=sent.linked?tr('Lien envoyé par mail'):tr('Mail envoyé');
          if (current()) {
            box.innerHTML = localize`<span class="status done">${icon('CircleCheck',16)} ${label} à ${esc(address)}</span>`;
            for(const btn of buttons) if(btn!==ask) btn.hidden=false;
          }
          else if(getState().user?.id===user) toast(label);
        } catch(e) {
          if (current()) {
            box.innerHTML = `<small class="danger">${esc(e.message)}</small>`;
            for(const btn of buttons) btn.hidden=false;
          } else if(getState().user?.id===user) toast(e.message);
        } finally { if (picker) picker.disabled = false; }
      };
    };
  };
  if (picker) picker.onchange = render;
  render();
}

export function mailPreference(mail,f,size,ext) {
  if (!mail?.enabled || !mail.formats.includes(f)) return '';
  const warning=mailSizeWarning(size,mail.maxMB);
  const link=warning && canMailLink(mail);
  if (warning && !link) return localize`<div class="deliveryChoice"><label class="check"><input type="checkbox" disabled>Recevoir ce livre par mail</label><small>${esc(warning)}</small></div>`;
  const options=deliveryAddresses(link?{address:mail.address}:mail,f,ext,size);
  if (!Object.keys(options).length) return `<small>${esc(deviceWarning(mail.device,ext,size)||tr('Pour recevoir vos livres par mail, renseignez votre adresse dans Mon profil → Personnaliser mon profil.'))}</small>`;
  return `<div class="deliveryChoice"><label class="check">
    <input type="checkbox" name="mail" ${mail.automatic ? 'checked' : ''}> ${link?tr('Recevoir un lien par mail'):tr('Recevoir ce livre par mail')}</label>
    ${destinationField(options,'mailAddress')}
    <small>${canMailLink(mail)?localize`Au-delà de ${esc(mail.maxMB)} Mio, un lien valable 48 h sera envoyé à votre adresse personnelle si le fichier est conservé dans Lectivane.`:localize`Après téléchargement · ${esc(mail.maxMB)} Mio maximum`}${mail.device && f==='book'?tr(' · La liseuse doit accepter le format reçu.'):''}</small></div>`;
}
