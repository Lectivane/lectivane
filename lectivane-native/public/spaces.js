import { tr, uiLocale } from './locale.js';
import { avatar, bytes, icon, serviceLogo, torrentLogoId, torrentTagField, button, dataId, esc, field, select, submit } from './ui.js';

const action=(op,id,label,icon='Settings2',style='')=>button('cm-'+op,label,icon,style,dataId(id));
const row=(name,hint,actions)=>`<article class="cmEntry"><div class="cmBody"><b>${esc(name)}</b><small>${esc(hint)}</small></div><div class="cmActions">${actions}</div></article>`;
const explain=msg=>`<p>${esc(msg)}</p>`;
const names=list=>Object.fromEntries(list.map(x=>[x.id,x.name]));
const form=(op,id,body,label=tr('Enregistrer'),version=0)=>`<form class="cmForm" data-form="cm-${op}" ${dataId(id)} data-revision="${Number(version)}">${body}${submit(label,'Check')}</form>`;
const secret=(key,label,stored)=>field(key,label,'password','','autocomplete="new-password"'+(stored?' placeholder="'+esc(tr('Vide pour conserver'))+'"':''));
const modes={off:tr('Non configuré'),pending:tr('À valider'),active:tr('Actif'),suspended:tr('Suspendu')};
const heading=text=>`<h3>${esc(text)}</h3>`;
const approveLabel=tr('Autoriser ces services');
const mib=1024**2;
const amount=n=>n?bytes(n):'0 '+tr('Mio');
const groupCount=()=>tr('Demandes du groupe');
const groupSize=()=>tr('Volume total du groupe');
const pretty=n=>Number(n).toLocaleString(uiLocale);
const sizeHint=n=>n>=1024?(n%256?'≈ ':'= ')+(n/1024).toLocaleString(uiLocale,{maximumFractionDigits:2})+' '+tr('Gio'):'';
function cap(key,label,value,max,hint,size=false) {
  const unit=size?tr('Mio'):tr('demandes');
  return `<div class="cmCap">
    <label for="cap-${key}">${label}</label>
    <div><input id="cap-${key}" name="${key}" type="number" inputmode="numeric" min="1" max="${Number(max)}" value="${Number(value)}" required aria-describedby="hint-${key} unit-${key}">
      <span id="unit-${key}">${unit}</span></div>
    <small id="hint-${key}">${hint}</small>
    <small class="cmCapRange">1 ${size?unit+' ':''}– ${size && max>=1024 && max%1024===0?amount(max*mib):pretty(max)+' '+unit}${size?`<output for="cap-${key}" data-size="${key}">${sizeHint(value)}</output>`:''}</small>
  </div>`;
}
function quotas(r,owner) {
  const count=cap(owner?'maxDaily':'daily',groupCount(),owner?r.maxDaily:r.daily,owner?500:r.maxDaily,
    tr('Nombre de demandes autorisées, hors refus et annulations.'));
  const volume=cap(owner?'maxMB':'volumeMB',groupSize(),owner?r.maxMB:r.volumeMB,owner?1048576:r.maxMB,
    tr('Taille cumulée des fichiers téléchargés et des transferts prévus dont la taille est connue.'),true);
  return `<div class="cmQuotas">${count}${volume}${owner?'':cap('readerMB',tr('Volume par lecteur'),r.readerMB,r.maxMB,
    tr('Chaque lecteur peut utiliser cette part du volume total, dans la limite du solde du groupe.'),true)}</div>`;
}
function usage(r) {
  const meter=(title,value,maximum,label)=>`<div><span>${title}</span><b>${label}</b>
    <progress aria-label="${title}" value="${Math.min(value,maximum)}" max="${maximum}"></progress></div>`;
  return `<section class="cmUsage"><small>${icon('Clock',15)}${tr('Dernières 24 heures')}</small>
    ${meter(groupCount(),r.requests,r.daily,pretty(r.requests)+' / '+pretty(r.daily))}
    ${meter(groupSize(),r.bytes,r.volumeMB*mib,amount(r.bytes)+' / '+amount(r.volumeMB*mib))}
  </section>`;
}

export function resourcesView(state) {
  const c=state.community, owner=state.user.id===c.owner;
  const intro=owner?tr('Par défaut, vous traitez toutes les demandes. En mode avancé, chaque administrateur utilise ses propres services après votre validation.'):
    tr('Les dépôts dans Lectivane et les copies vers vos bibliothèques gardent leurs propres autorisations.');
  const cards=(c.resources||[]).map(r=>{
    const mine=!owner, active=r.state==='active', suspended=r.state==='suspended';
    const admin=c.admins.find(a=>a.id===r.id);
    if(!admin)return '';
    const person=`<div class="cmIdentity">${avatar(admin)}<div><strong>${esc(admin.name)}</strong>
      <small>${r.delegated?tr('Mode avancé'):mine?tr('Téléchargements centralisés'):tr('Mode centralisé')}</small></div></div>`;
    if(!r.delegated) {
      const info=mine?tr('Envoyez une demande depuis la fiche du livre. Le propriétaire choisit le fichier et lance le téléchargement pour vous et vos lecteurs.'):
        tr('Vous traitez les demandes de cet administrateur et de ses lecteurs.');
      const ops=mine?(r.state!=='off'?action('off',r.id,tr('Déconnecter'),'X'):''):action('delegate',r.id,tr('Autoriser le mode avancé'),'Settings2');
      return `<article class="cmEntry cmService">${person}<div class="cmActions">${ops}</div><p>${info}</p></article>`;
    }
    const controls=mine?
      (suspended?'':action('resource',r.id,tr('Configurer'),'Settings2','primary')+(r.state!=='off'?action('off',r.id,tr('Déconnecter'),'X'):'')):
      (r.state==='pending'?action('approve',r.id,approveLabel,'ShieldCheck','primary'):'')+
      (suspended?action('resume',r.id,tr('Réactiver'),'Check'):r.state!=='off'?action('suspend',r.id,tr('Suspendre'),'X'):'')+
      action('limits',r.id,tr('Plafonds'))+action('centralize',r.id,tr('Revenir au mode centralisé'),'ArrowLeft');
    const storage=r.torrent.retrieval==='folder'?`<small>${esc(r.folderVariable)} · ${r.mounted?tr('configuré'):tr('à monter sur le serveur')}</small>`:'';
    return `<article class="cmCard cmAdvanced">
      <div class="cmTop">${person}<span class="cmTag ${active?'ok':'wait'}">${modes[r.state]}</span></div>
      ${active?explain(mine?tr('Vous traitez les demandes de vos lecteurs avec vos propres services.'):tr('Cet administrateur traite les demandes de son groupe avec ses propres services.')):''}
      ${r.prowlarr.url?`<div class="cmEndpoints"><b>${serviceLogo('prowlarr')}Prowlarr</b><span>${esc(r.prowlarr.url)}</span>
      <b>${serviceLogo(torrentLogoId(r.torrent.client))}${r.torrent.client==='transmission'?'Transmission':'qBittorrent'}</b><span>${esc(r.torrent.url)}</span></div>${storage}`:
      explain(tr('Sans services actifs, les demandes restent en attente.'))}
      ${usage(r)}
      <div class="cmActions">${controls}</div></article>`;
  }).join('');
  const people=(c.sponsors||[]).map(p=>{
    const label=p.manager?
      (p.accepted?tr('Actif'):tr('En attente'))+(owner?' · '+names(c.admins)[p.manager]:''):tr('Sans responsable');
    return row(p.name,label,owner?action('assign',p.id,tr('Responsable')):
       (p.accepted?'':action('accept-reader',p.id,tr('Accepter'),'Check','primary'))+action('decline-reader',p.id,p.accepted?tr('Retirer'):tr('Refuser'),'X'));
  }).join('');
  return `<section class="cmIntro"><div><h2>${owner?tr('Services des administrateurs'):tr('Mes téléchargements')}</h2>${explain(intro)}</div></section>
   <div class="cmGrid cmServices">${cards}</div>
   <section class="cmLocals"><div class="cmIntro"><div>
     <h2>${tr('Lecteurs locaux')} <span class="cmTag">${c.sponsors?.length||0}</span></h2>
     ${explain(tr('Sans responsable, les demandes vont au propriétaire. Seul un responsable en mode avancé peut utiliser son propre client.'))}
   </div></div><div class="cmRows">${people||`<div class="cmNoReaders">${icon('Users',19)}${tr('Aucun lecteur à prendre en charge.')}</div>`}</div></section>`;
}
export function transferRows(c,user) {
  return (c.handoffs||[]).map(h=>row(h.label,tr('Transfert proposé'),
    (user===h.recipient?action('take',h.server,tr('Accepter'),'Check'):'')+
     action('undo-transfer',h.server,user===h.recipient?tr('Refuser'):tr('Annuler'),'X'))).join('');
}
export function serverActions(c,s) {
  const linked=c.links?.find(x=>x.server===s.id);
  return s.directoryServer?action('personal',s.id,linked?tr('Compte personnel lié'):tr('Lier mon compte personnel'),'Link2','link'):'';
}
function personalAccount(state,s,linked,openDialog){
  if(!s || s.manager!==state.user.id)return;
  const app=state.community.applications.find(a=>a.id===s.provider)?.name || s.label;
  const account=name=>`<strong>${esc(name)}</strong>`;
  const purpose=explain(tr('Une fois lié, votre compte personnel sur {nom} est exclu des imports de lecteurs. Il ne peut pas créer un deuxième profil à la connexion.').replace('{nom}',()=>s.label));
  if(linked)return openDialog(tr('Compte personnel lié'),form('unlink',s.id,
    account(state.user.name+' · Lectivane')+account(linked.login+' · '+s.label)+purpose+
    explain(tr('Après dissociation, ce compte pourra de nouveau être importé comme lecteur.')),tr('Dissocier')));
  const remote=phrase=>phrase.replace('{nom}',()=>app);
  const reception=s.receive && s.approved ? action('receive',s.id,tr('Configurer les imports'),'ArrowDownToLine','link') : '';
  return openDialog(tr('Lier mon compte personnel'),form('personal',s.id,
    `<div class="cmLinkPurpose">${purpose}<small>${esc(tr('Cette étape est facultative. Vous pouvez la passer pour importer des livres.'))}</small>${reception}</div>
     <fieldset><legend>${esc('Lectivane · '+state.user.name)}</legend>
       ${field('current',tr('Mot de passe Lectivane'),'password','','required autocomplete="section-local current-password" aria-describedby="cmKeep"')}
       <small id="cmKeep">${esc(tr('Vous gardez votre rôle et vous continuez à vous connecter avec votre identifiant Lectivane.'))}</small>
     </fieldset>
     <fieldset><legend>${esc(s.label)}<small>${esc(s.directoryServer)}</small></legend>
       <small id="cmPersonalHint">${esc(tr('Utilisez votre compte personnel. Le compte de synchronisation reste séparé.'))}</small>
       ${field('login',remote(tr('Identifiant {nom}')),'text','','required autocomplete="off" autocapitalize="none" spellcheck="false" aria-describedby="cmPersonalHint"')}
       ${field('password',remote(tr('Mot de passe {nom}')),'password','','required autocomplete="off" aria-describedby="cmPasswordUse"')}
       <small id="cmPasswordUse">${esc(tr('Lectivane vérifie ce mot de passe auprès du serveur et ne le conserve pas.'))}</small>
     </fieldset>`,tr('Vérifier et lier')));
}
function servicesForm(r) {
  const t=r.torrent,p=r.prowlarr;
  return form('resource',r.id,
    explain(tr('Le propriétaire valide les adresses. Vos clés restent masquées. Un changement de client exige une nouvelle validation.'))+
    heading('Prowlarr')+field('indexer',tr('Adresse de Prowlarr'),'url',p.url||'','required placeholder="https://index.example.org"')+
    secret('key',tr('Clé API'),p.key)+
    `<label class="check"><input type="checkbox" name="distantResults" ${p.distantResults?'checked':''}>${tr('Afficher les résultats écartés')}</label>`+
    heading(tr('Client torrent'))+select('client',tr('Application'),{qbittorrent:'qBittorrent',transmission:'Transmission'},t.client||'qbittorrent')+
    torrentTagField(t)+field('url',tr('Adresse du client'),'url',t.url||'','required placeholder="https://client.example.org"')+
    select('auth',tr('Authentification'),{password:tr('Identifiant et mot de passe'),token:tr('Clé API qBittorrent')},t.auth||'password')+
    `<div class="fieldGrid" data-credentials>${field('username',tr('Identifiant'),'text',t.username||'','autocomplete="off"')}${secret('password',tr('Mot de passe'),t.password)}</div>
     <div data-token>${secret('token',tr('Clé API qBittorrent'),t.token)}</div>`+
    select('retrieval',tr('Récupération du fichier'),{api:tr('API qBittorrent 5.3 ou ultérieur'),folder:tr('Dossier partagé')},t.retrieval||'api')+
    `<div data-mount>${field('prefix',tr('Chemin vu par le client'),'text',t.prefix||'','placeholder="/downloads"')}<small>${esc(r.folderVariable)} · ${r.mounted?tr('configuré'):tr('à monter sur le serveur')}</small></div>`+
    heading(tr('Plafonds sur 24 heures'))+
    explain(tr('Ces limites s’appliquent à vous et à vos lecteurs sur les 24 dernières heures. Le propriétaire fixe les maximums.'))+
    quotas(r,false),
    tr('Enregistrer'),r.revision);
}
export function updateServicesForm(f) {
  f?.querySelectorAll('output[data-size]').forEach(o=>{
    o.textContent=sizeHint(f.elements[o.dataset.size].valueAsNumber);
  });
  if(f?.dataset.form!=='cm-resource')return;
  const e=f.elements, transmission=e.client.value==='transmission';
  if(transmission){e.auth.value='password';e.retrieval.value='folder'}
  e.auth.options[1].disabled=transmission;
  e.retrieval.options[0].disabled=transmission;
  const token=e.auth.value==='token';
  for(const [key,visible] of Object.entries({credentials:!token,token,mount:e.retrieval.value==='folder'})){
    const group=f.querySelector('[data-'+key+']');
    group.hidden=!visible;
    group.querySelectorAll('input').forEach(input=>input.disabled=!visible);
  }
}
export function spaceDialog(op,id,state,openDialog,modal) {
  const c=state.community,r=c.resources?.find(x=>x.id===Number(id)),s=c.servers.find(x=>x.id===id);
  const p=c.sponsors?.find(x=>x.id===Number(id)),h=c.handoffs?.find(x=>x.server===id);
  const linked=c.links?.find(x=>x.server===id);
  switch(op) {
    case 'cm-delegate':case 'cm-centralize': {
      const enable=op==='cm-delegate';
      const label=enable?tr('Autoriser le mode avancé'):tr('Revenir au mode centralisé');
      const hint=enable?tr('Les demandes sans fichier choisi passent à cet administrateur. Elles attendront la validation de son Prowlarr et de son client torrent.'):
        tr('Vous reprendrez les demandes sans fichier choisi. Les services privés seront désactivés et nécessiteront une nouvelle validation.');
      return openDialog(label,form(op.slice(3),id,heading(names(c.admins)[r.id])+explain(hint),label,r.revision));
    }
    case 'cm-resource':
      openDialog(tr('Mes services privés'),servicesForm(r),true);
      return updateServicesForm(modal.querySelector('[data-form="cm-resource"]'));
    case 'cm-limits':return openDialog(tr('Plafonds sur 24 heures'),form('limits',id,
      `<div class="cmIdentity cmCapOwner">${avatar(c.admins.find(a=>a.id===r.id))}<div>
        <strong>${esc(names(c.admins)[r.id])}</strong><small>${tr('Cet administrateur et ses lecteurs partagent ces plafonds.')}</small></div></div>`+
      quotas(r,true)+explain(tr('Les limites portent sur les 24 dernières heures. Une baisse réduit aussi les réglages du groupe. Une hausse permet à l’administrateur de les augmenter.')),
      tr('Enregistrer les plafonds'),r.revision));
    case 'cm-approve':case 'cm-resume':case 'cm-suspend':case 'cm-off': {
      const label={'cm-approve':approveLabel,'cm-resume':tr('Réactiver'),'cm-suspend':tr('Suspendre'),'cm-off':tr('Déconnecter')}[op];
      const hint=op==='cm-off'?tr('Les accès actuels seront retirés. Les livres déjà partagés resteront disponibles.'):
        op==='cm-suspend'?tr('Les envois sont bloqués. Les torrents déjà lancés restent dans le client.'):
          tr('Autorisez uniquement des serveurs de confiance.');
      return openDialog(label,form(op.slice(3),id,explain(hint)+explain(r.prowlarr.url||'')+explain(r.torrent.url||''),label,r.revision));
    }
    case 'cm-assign':return openDialog(p.name,form('assign',id,
      select('manager',tr('Responsable'),{0:tr('Sans responsable'),...names(c.admins.filter(a=>a.enabled))},String(p.manager||0))+
      explain(tr('Le responsable peut accepter ou refuser. En attendant, les demandes vont au propriétaire.'))));
    case 'cm-accept-reader':case 'cm-decline-reader':return openDialog(p.name,form(op.slice(3),id,explain(tr('Ce choix concerne les demandes de ce lecteur.')),tr('Confirmer')));
    case 'cm-handoff':return openDialog(s.label,form('handoff',id,
      select('recipient',tr('Nouveau responsable'),names(c.successors),'',true)+
      explain(tr('Le destinataire doit accepter. Il devra reconfigurer les accès et les imports.')),tr('Proposer le transfert'),s.revision));
    case 'cm-take':case 'cm-undo-transfer':return openDialog(h.label,form(op.slice(3),id,
      explain(tr('Le transfert conserve les lecteurs et retire les identifiants du serveur.')),tr('Confirmer'),h.revision));
    case 'cm-personal':return personalAccount(state,s,linked,openDialog);
  }
}

export function spacePayload(f,data) {
  const {id,form:op,revision}=f.dataset;
  const base={manager:id,revision};
  switch(op) {
    case 'cm-resource':return ['resources',{...base,action:'save',daily:data.daily,volumeMB:data.volumeMB,readerMB:data.readerMB,
      prowlarr:{url:data.indexer,key:data.key,distantResults:!!data.distantResults},
      torrent:{tag:data.tag,url:data.url,client:data.client,auth:data.auth,token:data.token,username:data.username,password:data.password,prefix:data.prefix,retrieval:data.retrieval}}];
    case 'cm-delegate':case 'cm-centralize':case 'cm-limits':case 'cm-approve':case 'cm-resume':case 'cm-suspend':case 'cm-off':
      return ['resources',{...base,...data,action:op.slice(3)}];
    case 'cm-assign':case 'cm-accept-reader':case 'cm-decline-reader':
      return ['sponsor',{user:id,manager:data.manager,action:op.slice(3).split('-')[0]}];
    case 'cm-handoff':case 'cm-take':case 'cm-undo-transfer':
      return ['space',{id,revision,recipient:data.recipient,action:op==='cm-take'?'accept':op==='cm-handoff'?'offer':'decline'}];
    case 'cm-personal':case 'cm-unlink':return ['link',{id,...data,remove:op==='cm-unlink'}];
    case 'cm-admission':return ['connection',{id,config:{onlyImported:data.access==='invite'}}];
  }
}
