import { localize, tr, uiLocale } from './locale.js';
import {catalogueOnly,roleChange,manageButton,avatar,button,dataId,date,esc,field,formatEdition,icon,pageTitle,select,serviceLogo,submit,targets} from './ui.js';
import {readerLogin,settingsPayload,libraryPicker,refreshLibraryPicker} from './settings.js';
import {syncFields} from './sync.js';
import { resourcesView, transferRows, serverActions, spaceDialog, spacePayload } from './spaces.js';
import {libraryAccountGuide} from './guides.js';

const formats={book:tr('Livres numériques'),audio:tr('Livres audio'),manga:tr('Mangas'),bd:tr('Bandes dessinées')};
const decisions={off:tr('Ne pas importer'),ask:tr('Me demander'),auto:tr('Automatique')};
const receptionModes={inherit:tr('Selon les réglages de la bibliothèque'),...decisions};
const modeName={off:tr('Ne pas partager'),catalog:tr('Voir les fiches'),ask:tr('Télécharger sur demande'),files:tr('Télécharger directement')};
export const deliveryStatuses={offered:tr('À décider'),present:tr('Déjà présent'),queued:tr('En attente'),deferred:tr('Après synchronisation'),running:tr('Import en cours'),accepted:tr('Envoyé'),delivered:tr('Déposé'),confirmed:tr('Présence confirmée'),declined:tr('Non retenu'),failed:tr('Échec')};
const instance=/^(grimmory|bookorbit|kavita|komga|calibre|calibreserver|audiobookshelf|jellyfin|opds|plex)-[a-f0-9]{12}$/;
export function setServerLabels(labels={}){
  for(const key of Object.keys(targets))if(instance.test(key))delete targets[key];
  for(const [key,value] of Object.entries(labels))if(instance.test(key))targets[key]=value;
}
export function roleName(user){
  return user.role==='owner'?tr('Propriétaire'):user.role==='manager'||user.admin?tr('Administrateur'):tr('Lecteur');
}
export function directoryServer(state,id){
  const server=state.community?.servers.find(s=>s.id===id);
  return server?{...server,name:server.label}:state.services?.find(s=>s.id===id);
}
const control=(key,label,glyph,id='',style='',extra='')=>button('cm-'+key,label,glyph,style,dataId(id)+' '+extra);
const options=list=>Object.fromEntries(list.map(x=>[x.id,x.name]));
const check=(k,label,value=false,other='')=>`<label class="check"><input name="${k}" type="checkbox" ${value?'checked':''} ${other}> ${esc(label)}</label>`;
const tag=(s,style='')=>`<span class="cmTag ${style}">${esc(s)}</span>`;
const times=t=>t?date(t):tr('Pas encore effectuée');
const info=(title,text,actions='')=>`<section class="cmIntro"><div> <h2>${esc(title)}</h2><p>${esc(text)}</p></div>${actions}</section>`;
const blank=(title,text)=>`<div class="cmBlank">${icon('BookOpen',26)}<b>${esc(title)}</b><p>${esc(text)}</p></div>`;
const entry=(name,hint,actions,start='',status='')=>`<article class="cmEntry">${start}<div class="cmBody"><b>${esc(name)} ${status}</b><small>${esc(hint)}</small></div><div class="cmActions">${actions}</div></article>`;
function importOverride(view,id){
  switch(view.reception?.find(r=>r.id===id)?.mode){
    case 'off':return tr('Les imports de nouveaux livres sont suspendus dans « Imports et accès ».');
    case 'ask':return tr('« Imports et accès » demande votre accord pour toutes les catégories activées.');
    case 'auto':return tr('« Imports et accès » active la copie automatique pour toutes les catégories activées.');
    default:return '';
  }
}
function copySummary(s,view){
  if(!s.receive)return tr('Le propriétaire doit autoriser les copies vers cette bibliothèque.');
  if(!s.config.enabled)return tr('Activez le partage du catalogue pour vérifier les doublons avant de copier des livres.');
  const active=Object.entries(s.destination?.decisions||{}).filter(([,v])=>v==='ask'||v==='auto');
  if(!active.length)return tr('Aucun import actif. Choisissez les livres à copier dans votre bibliothèque, sur demande ou automatiquement.');
  const rule=importOverride(view,s.id);
  if(rule)return rule+' '+active.map(([k])=>formats[k]).join(' · ');
  return active.map(([k,v])=>formats[k]+' · '+decisions[v]).join(' / ');
}
function identityView(state){
  const c=state.community,owner=state.user.id===c.owner;
  const servers=(c.identities||[]).map(s=>{
    const approve=owner&&!s.approved?control('plex-approve',tr('Autoriser'),'Check',s.id,'primary'):'';
    const requests=(c.plexRequests||[]).filter(r=>r.source===s.id).map(r=>entry(r.login,s.label,
      control('plex-reject',tr('Refuser'),'X',s.id,'',dataTicket(r.id))+control('plex-accept',tr('Ajouter le lecteur'),'Check',s.id,'primary',dataTicket(r.id)),icon('Users'))).join('');
    return entry(s.label,'Plex · '+(c.admins.find(row=>row.id===s.manager)?.name||'')+' · '+s.readers+' '+tr('lecteurs importés'),approve+control('plex-remove',tr('Retirer'),'Trash2',s.id),serviceLogo('plex'),tag(s.approved?tr('Actif'):tr('À valider'),s.approved?'ok':'wait'))+requests;
  }).join('');
  const sources=[...(state.services||[]).filter(s=>s.group==='Bibliothèques' && s.config?.url),...c.servers.filter(s=>s.manager===state.user.id&&s.approved)].filter(s=>!catalogueOnly(s.provider||s.id) && (s.provider||s.id)!=='plex');
  const controls=sources.map(s=>entry(s.label||s.name,s.directoryServer?tr('Connexion autorisée'):tr('Connexion désactivée'),(s.directoryServer?button('loadReaders',tr('Importer les lecteurs'),'Users','',dataId(s.id)):'')+(s.provider?control('config',tr('Configurer'),'Settings2',s.id):button('service',tr('Configurer'),'Settings2','',dataId(s.id))),serviceLogo(s.provider||s.id))).join('');
  return info(tr('Comptes des lecteurs'),tr('Chaque service vérifie ses propres identifiants. Le partage des livres se règle séparément dans Bibliothèques.'))+
    info('Plex',tr('Plex vérifie les comptes sans partager de médias. Chaque lecteur demande un accès que vous validez ici.'),control('plex-start',tr('Associer un serveur Plex'),'Plus','','primary'))+
    '<div class="cmRows">'+servers+'</div>'+info(tr('Autres comptes'),tr('Autorisez la connexion avec le compte existant du lecteur ou importez les profils de votre choix.'),owner?button('oidc','OpenID Connect','ShieldCheck'):'')+'<div class="cmRows">'+controls+'</div>';
}
const dataTicket=id=>'data-ticket="'+esc(id)+'"';
function serverCard(s,view,owner){
  const {id,config:c}=s;
  const mine=!owner || s.manager===view.owner;
  const admin=view.admins.find(row=>row.id===s.manager);
  const scope=!c.enabled?'off':c.shareFiles?'files':c.askFiles?'ask':'catalog';
  const {name,imports}=view.applications.find(row=>row.id===s.provider);
  const access=control('access',owner?tr('Accès'):tr('Retirer'),owner?'Settings2':'Trash2',id,'link');
  const section=(title,hint,actions,style='')=>`<section class="cmTask ${style}"><div class="cmBody"><b>${esc(title)}</b>
    <small>${esc(hint)}</small></div>${actions?`<div class="cmActions">${actions}</div>`:''}</section>`;
  return `<article class="cmCard">
    <div class="cmTop">${serviceLogo(s.provider)}<div class="cmBody"><h3>${esc(s.label)}</h3><small>${esc(name)} · ${esc(admin?.name)}</small></div>
    ${!s.approved?tag(tr('À valider'),'wait'):s.sync.syncing?tag(tr('Synchronisation…'),'wait'):s.problem?tag(tr('À vérifier'),'wait'):tag(modeName[scope],scope!=='off'?'ok':'')}</div>
    <div class="cmServerLine"><p class="cmAddress">${esc(s.url)}</p>${s.approved&&owner?access:""}</div>
    ${s.approved?`<div class="cmStats"><span><b>${s.inventory.toLocaleString(uiLocale)}</b> ${s.inventory>1 ? tr('titres') : tr('titre')}</span><span><b>${s.readers}</b> ${s.readers>1?tr('lecteurs importés'):tr('lecteur importé')}</span></div>
    ${section(tr('Catalogue partagé'),c.enabled?[tr('Dernière synchro')+' · '+times(s.last),tr('Prochaine')+' · '+(s.sync.nextSync?date(s.sync.nextSync):s.sync.syncing?tr('En cours'):tr('Manuelle'))].join('  /  '):tr('Le catalogue reste masqué tant que le partage est désactivé.'),
      (mine?control('config',tr('Configurer'),'Settings2',id):'')+(c.enabled?control('sync',tr('Synchroniser'),'RefreshCw',id,'',s.sync.syncing?'disabled':''):''))}
    ${s.problem?`<small class="danger">${esc(s.problem)}</small>`:''}
    ${mine&&imports?section(tr('Importer depuis Lectivane'),copySummary(s,view),s.receive?control('receive',tr('Configurer les imports'),'ArrowDownToLine',id):'',s.receive?'cmCopies':''):''}
    ${mine&&s.directoryServer?section(tr('Mes lecteurs'),tr('Ajoutez les personnes qui pourront se connecter avec leur compte sur ce serveur.'),
      button('loadReaders',tr('Importer les lecteurs'),'Users','',dataId(id))+serverActions(view,s)):''}
    ${!catalogueOnly(s.provider) && admin && owner && admin.id!==view.owner?
      `<small class="cmManaged">${icon('Users',15)} ${esc(tr('Seul {nom} peut importer les lecteurs de ce serveur.').replace('{nom}',()=>admin.name))}</small>`:''}
    ${mine&&(!owner||view.successors?.length)?`<details class="cmMaintenance"><summary>${tr('Gestion du serveur')}</summary>
      <div class="cmActions">${view.successors?.length?control('handoff',tr('Transférer'),'ArrowRight',id):''}${!owner?access:''}</div></details>`:''}`:
    `<small>${owner?tr('Vérifiez cette adresse avant toute connexion.'):tr('En attente de l’accord du propriétaire. Aucun identifiant à fournir pour le moment.')}</small><div class="cmActions">${owner?control('access',tr('Vérifier la proposition'),'ShieldCheck',id,'primary'):access}</div>`}
    </article>`;
}

export function followingView(state){
  const access=state.fileRequests?.length?localize`<section class="cmPage cmFollowing"><h2>Mes demandes d’accès</h2>
    <div class="cmRows">${state.fileRequests.map(r=>entry(r.title,r.label+' · '+(r.state==='allowed'?tr('Accès jusqu’au ')+date(r.expires):r.state==='pending'?tr('En attente'):tr('Accès refusé')),button('detail',tr('Voir la fiche'),'BookOpen','',dataId(r.book)+` data-format="${esc(r.format)}"`))).join('')}</div></section>`:'';
  if(!state.following?.length)return access;
  const labels={pending:tr('À valider'),waiting:tr('Source à choisir'),queued:tr('En attente'),running:tr('En cours'),failed:tr('En échec'),done:tr('Téléchargement terminé'),rejected:tr('Refusée'),cancelled:tr('Annulée'),canceled:tr('Annulée')};
  return access+`<section class="cmPage cmFollowing">${info(tr('Demandes suivies'),tr('Suivre une demande évite un second téléchargement. L’accès au fichier dépend du partage de la bibliothèque.'))}
    <div class="cmRows">${state.following.map(r=>entry(r.book.title,(r.book.author||tr('Auteur inconnu'))+' · '+(formats[r.category]||formats[r.format]),button('detail',tr('Voir la fiche'),'BookOpen','',dataId(r.book.id)+` data-format="${esc(r.format)}"`)+control('follow',tr('Ne plus suivre'),'X',r.id),'',tag(labels[r.status]||r.status))).join('')}</div></section>`;
}
export function communityView(state,tab='all'){
  const c=state.community, owner=state.user.role==='owner';
  const me=c.admins.find(a=>a.id===state.user.id);
  const direct=owner||!!me?.directLibraryAdd;
  const offers=c.deliveries.filter(d=>d.status==='offered').length+(c.fileReviews?.filter(x=>x.state==='pending').length||0);
  const tabs={all:tr('Bibliothèques'),identities:tr('Connexions des lecteurs'),resources:owner?tr('Téléchargements'):tr('Mes téléchargements'),team:owner?tr('Administrateurs'):tr('Mes lecteurs'),deliveries:tr('Imports et accès'),events:tr('Journal')};
  let body=pageTitle(owner?tr('Communauté'):tr('Mon espace administrateur'),tab==='all'?control('new',direct?tr('Ajouter un serveur'):tr('Proposer un serveur'),'Plus','','primary',!owner&&me.used>=me.quota?'disabled':''):tab==='team'&&owner?button('newUser',tr('Ajouter un compte'),'UserRoundPlus','primary'):'');
  body+=localize`<nav class="cmTabs" aria-label="Communauté">${Object.entries(tabs).map(([id,name])=>{
    const count=id==='identities'?(c.plexRequests?.length||0)+(owner?(c.identities||[]).filter(s=>!s.approved).length:0):id==='deliveries'?offers:id==='team'?c.reviews?.length:0;
    return `<button type="button" aria-current="${id===tab?'page':'false'}" data-action="cm-tab" ${dataId(id)}>${name}${count?` <span class="count">${count}</span>`:''}</button>`;
  }).join('')}</nav>`;
  if(tab==='resources')body+=resourcesView(state);
  else if(tab==='identities')body+=identityView(state);
  else if(tab==='all'){
    body+=transferRows(c,state.user.id);
    body+=info(owner?tr('Un catalogue commun'):tr('Mes serveurs · ')+me.used+tr(' sur ')+me.quota,
      owner?tr('Les fiches sont communes. Chaque responsable gère ses services et ses bibliothèques.'):
      direct?tr('Vous pouvez ajouter vos serveurs directement. Chaque serveur compte pour une connexion.'):tr('Chaque serveur compte pour une connexion, même avec plusieurs collections. Le propriétaire valide son adresse avant la première synchronisation.'),
      owner?button('nav',tr('Ressources communes'),'Link2','',dataId('services')):'');
    if(owner){
      const existing=state.services.filter(s=>s.group==='Bibliothèques' && s.config.enabled);
      body+='<div class="cmRows">'+entry(tr('Lectivane · Fichiers locaux'),c.shareLocal?tr('Partagés avec les lecteurs autorisés'):tr('Accès réservé au demandeur et au propriétaire'),control('local',tr('Partage'),'Settings2'),icon('BookOpen'))+'</div>';
      if(existing.length)body+=`<div class="cmRows">${existing.map(s=>entry(s.name,tr('Serveur principal · ')+s.inventory.toLocaleString(uiLocale)+(s.inventory>1?' titres · ':' titre · ')+(s.config.shareFiles?tr('Catalogue et fichiers'):tr('Catalogue seul')),button('service',tr('Configurer'),'Settings2','',dataId(s.id)),serviceLogo(s.id))).join('')}</div>`;
    }
    const libraryServers=c.servers;
    body+=libraryServers.length?`<div class="cmGrid">${libraryServers.map(s=>serverCard(s,c,owner)).join('')}</div>`:blank(tr('Aucun serveur supplémentaire'),tr('Ajoutez un autre Grimmory, Kavita ou une autre bibliothèque pour partager son catalogue.'));
  }else if(tab==='team'&&owner){
    const eligible=state.users.filter(u=>roleChange(state,u)==='promote');
    body+=info(tr('Responsables des bibliothèques'),tr('Chaque administrateur gère ses serveurs, ses lecteurs importés et les lecteurs locaux qu’il accepte.'),
      eligible.length?control('promote',tr('Nommer un administrateur'),'UserRoundPlus'):button('nav',tr('Gérer les utilisateurs'),'Users','',dataId('users')));
    body+=`<div class="cmRows">${c.admins.map(a=>entry(a.name,a.id===c.owner?tr('Ressources communes et délégation'):a.used+' / '+a.quota+' connexions · '+(a.enabled?(a.directLibraryAdd?tr('Ajout direct'):tr('Validation du propriétaire')):tr('Désactivé')),a.id===c.owner?'':manageButton(a,'admin'),avatar(a),tag(a.id===c.owner?tr('Propriétaire'):tr('Administrateur'),a.id===c.owner?'ok':''))).join('')}</div>`;
  }else if(tab==='team'){
    body+=info(tr('Mes lecteurs')+' · '+c.readers.length,tr('Vous gérez ici les lecteurs importés de vos bibliothèques et les lecteurs locaux que vous avez acceptés.'));
    if(c.reviews?.length) {
      const tasks=new Map(state.requests?.filter(r=>r.managerReview && r.status==='pending').map(r=>[r.id,r]));
      body+=localize`<h3>Demandes à valider</h3><div class="cmRows">${c.reviews.map(r=>{
        const task=tasks.get(r.id);
        const edition=task && formatEdition(task.book,task.format);
        const reference=[r.name,edition?.author,edition?.year,edition?.isbn && 'ISBN '+edition.isbn,r.label].filter(Boolean).join(' · ');
        const search=task && !task.unassigned && !r.label ? button('choose',tr('Rechercher le fichier'),'Search','primary',dataId(r.id)) : '';
        return entry(edition?.title||r.title,reference,search+control('review',tr('Examiner'),'BookOpen',r.id));
      }).join('')}</div>`;
    }
    body+=`<div class="cmRows">${c.readers.map(r=>entry(r.libraryLogin||r.name,(r.origin||'Lectivane · local')+' · '+(r.enabled?tr('Actif'):tr('Désactivé')),manageButton(r),avatar(r))).join('')}</div>`;
  }else if(tab==='deliveries'){
    body+=info(tr('Mes règles d’import'),tr('Choisissez comment copier les nouveaux livres de Lectivane dans vos bibliothèques. Seules les catégories autorisées sont proposées.'));
    body+=c.reception?.length?`<div class="cmRows">${c.reception.map(row=>entry(row.label,
      [receptionModes[row.mode],row.notify?tr('Notifications activées'):'',row.ownOnly?tr('Uniquement mes demandes et celles de mes lecteurs importés'):''].filter(Boolean).join(' · '),
      control('reception',tr('Configurer'),'Settings2',row.id),serviceLogo(row.id.split('-')[0]))).join('')}</div>`:
      blank(tr('Aucune destination active'),tr('Configurez d’abord une destination d’import pour votre bibliothèque.'));
    if(c.fileReviews?.length) body+=localize`<h2>Accès aux fichiers</h2><div class="cmRows">${c.fileReviews.map(r=>entry(r.title,[r.author,r.label,r.name,r.state==='allowed'?tr('Jusqu’au ')+date(r.expires):tr('Accès demandé')].filter(Boolean).join(' · '),control('grant',r.state==='allowed'?tr('Retirer l’accès'):tr('Décider'),'ShieldCheck',r.origin,'',`data-ticket="${r.id}"`))).join('')}</div>`;
    body+=info(tr('Imports dans mes bibliothèques'),tr('Vérifiez les livres proposés dans « À importer ». Pour choisir les catégories de chaque serveur, ouvrez Bibliothèques → Configurer les imports.'),button('nav',tr('À importer'),'Inbox','compact',dataId('imports')));

  }else{
    body+=info(tr('Activité récente'),tr('Les 30 derniers changements de la communauté. Les identifiants de connexion et les habitudes de lecture restent privés.'));
    body+=`<div class="cmRows">${c.events.map(e=>entry(e.action,[e.name,e.subject,date(e.happened)].filter(Boolean).join(' · '),'',icon('History'))).join('')}</div>`;
  }
  return `<section class="cmPage">${body}</section>`;
}

const form=(op,id,body,label=tr('Enregistrer'),extra='')=>`<form class="cmForm" data-form="cm-${op}" ${dataId(id)} ${extra}>${body}${submit(label,'Check')}</form>`;
export const quota=(value,disabled=false)=>field('quota',tr('Nombre maximal de serveurs'),'number',value,'min="0" max="50" required'+(disabled?' disabled':''));
export const libraryPermission=(current=false,disabled=false)=>`<div class="cmPermission">
  ${check('directLibraryAdd',tr('Ajouter des bibliothèques sans ma validation'),current,disabled?'disabled':'')}
  <small>${tr('Par défaut, vous validez chaque nouveau serveur. Ce choix ne modifie ni les demandes en attente ni les droits d’import.')}</small></div>`;
const managerHelp=()=>tr('Chaque administrateur gère ses serveurs, ses lecteurs importés et les lecteurs locaux qu’il accepte.');

export function accountRoleFields(state) {
  const owner=state.user.role==='owner' && state.user.id===state.community?.owner;
  if (!owner && (!state.user.admin || state.community)) {
    return localize('<small>Ce compte sera créé comme lecteur. Seul le propriétaire peut nommer un administrateur.</small>');
  }
  return localize`<div class="approvalFields"><fieldset class="accountRole">
    <legend>Rôle du compte</legend>
    <div>
      <label><input type="radio" name="accountRole" value="reader" checked><span>${icon('UserRound',16)} Lecteur</span></label>
      <label><input type="radio" name="accountRole" value="manager"><span>${icon('ShieldCheck',16)} Administrateur</span></label>
    </div>
    <small data-reader-help>Le lecteur consulte le catalogue et fait des demandes selon les autorisations ci-dessous.</small>
    <small data-manager-help hidden>${owner ? managerHelp() : tr('Un administrateur peut gérer tous les comptes et les réglages de cette instance.')}</small>
  </fieldset></div>${owner?`<div data-manager-quota hidden>${quota(3,true)}${libraryPermission(false,true)}</div>`:''}`;
}
export function accountPayload({accountRole,quota,directLibraryAdd,...data}) {
  const admin=accountRole==='manager';
  return {...data,admin,...(admin && quota!==undefined ? {managerQuota:Number(quota),...(directLibraryAdd?{directLibraryAdd:true}:{})} : {})};
}
function roleConfirm(op,id,body,label) {
  return `<form class="cmForm" data-form="cm-${op}" ${dataId(id)}>${body}
    <small>${tr('Le compte est conservé. Ses sessions seront fermées et une nouvelle connexion sera nécessaire.')}</small>
    <div class="actions">${button('close',tr('Annuler'))}${submit(label,'Check')}</div></form>`;
}
export function demoteForm(admin,c) {
  const count=Number(c.resources.find(r=>r.id===admin.id)?.readers||0);
  const used=Number(admin.used);
  const servers=[...c.servers,...(c.identities||[])].filter(s=>s.manager===admin.id).map(s=>esc(s.label)).join(' · ');
  const impact=used ? `<div class="cmRoleImpact" id="cmRoleEffects">
    <div>${icon('Library',19)}<div>
      <strong>${used} ${used===1?tr('bibliothèque déconnectée'):tr('bibliothèques déconnectées')}</strong>
      ${servers?`<span>${servers}</span>`:''}
      <small>${tr('Les fichiers restent sur les serveurs d’origine.')}</small>
    </div></div>
    ${count?`<div>${icon('Users',19)}<div>
      <strong>${count} ${count===1?tr('lecteur importé'):tr('lecteurs importés')}</strong>
      <small>${tr('Les comptes importés depuis ces bibliothèques perdront leur accès à Lectivane.')}</small>
    </div></div>`:''}
    <input type="hidden" name="servers" value="${used}"><input type="hidden" name="readers" value="${count}">
  </div>`:'';
  return `<form class="cmForm cmRoleChange" data-form="cm-demote" ${dataId(admin.id)}>
    <div class="cmRoleUser">${avatar(admin)}<div><strong>${esc(admin.name)}</strong>
      <div>${tr('Administrateur')} ${icon('ArrowRight',16)} <b>${tr('Lecteur')}</b></div>
    </div></div>
    <p>${tr('Ce compte conservera ses droits de lecture et devra se reconnecter.')}</p>
    ${impact}
    <div class="cmRoleNotice">${icon('CircleAlert',18)}<span>${tr('Les demandes de téléchargement encore confiées à ce compte seront annulées.')}</span></div>
    ${used?check('confirmRemoval',tr('Je confirme le retrait des accès indiqués'),false,'required aria-describedby="cmRoleEffects"'):''}
    <div class="actions">${button('close',tr('Annuler'))}${submit(tr('Repasser en lecteur'),'UserRound')}</div>
  </form>`;
}
const sharingHints={
  off:tr('Les titres sont masqués. La connexion des lecteurs se règle séparément.'),
  catalog:tr('Les lecteurs voient les fiches sans pouvoir télécharger les fichiers de ce serveur.'),
  ask:tr('Après validation, le lecteur peut télécharger cet exemplaire pendant 7 jours.'),
  files:tr('Chacun peut télécharger les formats autorisés pour son compte sans attendre votre validation.')
};

function sharingFields(provider,cfg){
  const scope=!cfg.enabled?'off':cfg.shareFiles?'files':cfg.askFiles?'ask':'catalog';
  const modes=Object.keys(modeName);
  return `<fieldset class="cmShare" aria-describedby="cmShareAudience">
    <legend>${tr('Quel accès donner aux lecteurs de Lectivane ?')}</legend>
    <small id="cmShareAudience">${tr('Ce choix s’applique à tous les lecteurs, locaux et importés, quel que soit l’administrateur qui les gère.')}</small>
    <div>${modes.map(key=>`<label class="loginChoice">
      <input type="radio" name="scope" value="${key}" ${key===scope?'checked':''} required>
      <span><strong>${modeName[key]}${key==='files'?` <span class="cmRecommended">${tr('Recommandé')}</span>`:''}</strong><small>${sharingHints[key]}</small></span>
    </label>`).join('')}</div>
    <div class="cmExtras">
      <small class="cmAccessHelp">${tr('Le responsable traite les demandes dans Communauté → Imports et accès. Il peut aussi retirer un accès.')}</small>
      ${check('shareMail',tr('Autoriser aussi l’envoi des fichiers par mail'),cfg.shareMail)}
      ${catalogueOnly(provider)?'':check('public',tr('Afficher le lien vers ce serveur aux lecteurs'),cfg.public)}
    </div>
  </fieldset>`;
}

function connectionForm(s,c,owner,userId){
  const d=c.applications.find(a=>a.id===s.provider);
  const fields=d.fields.filter(([k])=>!['url','public','libraryId'].includes(k));
  const cfg=s.config;
  const manager={mine:s.manager===userId,name:c.admins.find(row=>row.id===s.manager)?.name||tr('Responsable')};
  const kavita=s.provider==='kavita';
  const opds=['bookorbit','grimmory'].includes(s.provider);
  const hasLibraries=d.fields.some(([k])=>k==='libraryId');
  const inputs=fields.map(([k,label,type])=>{
    const password=type==='password';
    if(opds && k==='username')label=tr('Identifiant OPDS');
    if(opds && k==='password')label=tr('Mot de passe OPDS');
    return field(k,kavita && k==='key'?tr('Clé API Kavita (Auth Key)'):label,type||'text',password?'':cfg[k]||'',
      password?'autocomplete="new-password" '+(cfg[k]?'placeholder="'+esc(tr('Vide pour conserver'))+'"':''):'autocomplete="off"');
  }).join('');
  return form('connection',s.id,`<div class="cmHost">${serviceLogo(s.provider)}
      <div><strong>${esc(d.name)}</strong><small class="cmAddress">${esc(s.url)}</small></div>
      ${control('test',tr('Tester la connexion'),'RefreshCw',s.id)}</div>
    ${libraryAccountGuide(s.provider,{community:true})}
    <div class="cmCredentials">
      <div class="fieldGrid">${inputs}${hasLibraries?libraryPicker(s.provider,cfg.libraryId):''}</div>
      <small role="status" data-check></small>
    </div>
    ${sharingFields(s.provider,cfg)}
    ${readerLogin({id:s.provider,name:d.name,config:{...cfg,url:s.url,onlyImported:cfg.onlyImported!==false}},owner,manager)}
    ${syncFields(cfg)}`);
}
function receiveForm(s,view){
  const d=s.destination||{}, folderOnly=['komga','kavita','jellyfin','audiobookshelf'].includes(s.provider);
  const paths=['grimmory','bookorbit'].includes(s.provider);
  const rule=importOverride(view,s.id);
  return form('receive',s.id,localize`<p>${esc(tr('Choisissez les livres à copier de Lectivane vers {nom}. Une synchronisation récente permet de vérifier que le livre est absent.').replace('{nom}',()=>s.label))}</p>
    ${folderOnly?localize`<small>Volume dédié · ${s.id.toUpperCase().replace('-','_')}_DROP_DIR · ${s.mounted?tr('configuré'):tr('à monter sur le serveur')}</small>`:
    `<div class="fieldGrid">${s.provider==='bookorbit'?'':field('username',tr('Compte d’import'),'text',d.username||'','autocomplete="off"')}${field('password',s.provider==='bookorbit'?tr('Clé API'):tr('Mot de passe'),'password','','autocomplete="new-password" '+(d.password?'placeholder="Vide pour conserver"':''))}</div>
    ${control('paths',paths?tr('Charger les bibliothèques'):tr('Tester le compte'),'RefreshCw',s.id)}<small role="status" data-check></small>`}
    ${check('ownOnly',tr('Uniquement mes demandes et celles de mes lecteurs importés'),d.ownOnly!==false)}
    <small class="${rule?'cmImportRule':''}">${esc(rule||tr('Avec « Me demander », chaque titre est proposé dans « À importer ». Avec « Automatique », les titres absents sont copiés sans validation.'))}</small>
    <div class="cmPanel">${Object.entries(formats).filter(([k])=>s.provider==='audiobookshelf'?k==='audio':s.provider==='jellyfin'||!folderOnly||k!=='audio').map(([k,name])=>{
      const rule=k==='book'?d:d.routes?.[k]||{};
      return `<div class="cmPair">${select(k,name,decisions,d.decisions?.[k]||'off')}${paths?select('path_'+k,tr('Destination'),{'':tr('Choisir…'),...(rule.libraryId?{saved:rule.pathLabel||tr('Bibliothèque enregistrée')}:{})},rule.libraryId?'saved':''):folderOnly&&k!=='book'?field('folder_'+k,tr('Sous-dossier facultatif'),'text',rule.folder||''):''}</div>`;
    }).join('')}</div>
    <small>Une modification des règles annule les propositions et livraisons en attente de ce serveur.</small>`);
}

function connectionData(element,s){
  const data=settingsPayload(element);
  const {scope,customMinutes,...config}=data;
  if(config.syncMinutes==='custom') config.syncMinutes=scope==='off'?(s.config.syncMinutes??60):customMinutes;
  return {id:s.id,config:{...config,enabled:['catalog','ask','files'].includes(scope),askFiles:scope==='ask',
    shareFiles:scope==='files',public:data.public?s.url:'',allowLogin:!!data.allowLogin,
    shareMail:['ask','files'].includes(scope) && !!data.shareMail,syncNow:true}};
}
export function receptionData(element,s,test=false){
  const data=Object.fromEntries(new FormData(element)), d=s.destination||{};
  const mode=['komga','kavita','jellyfin','audiobookshelf'].includes(s.provider)?'folder':'upload';
  const config={mode,username:data.username,password:data.password,routes:{}};
  const choices={};
  if(!test) for(const key of Object.keys(formats)){
    const value=data[key]||'off';
    choices[key]=value;
    if(value==='off')continue;
    const field='path_'+key;
    if(field in data){
      const choice=data[field];
      const route=choice==='saved'?(key==='book'?d:d.routes?.[key]):element.paths?.[choice];
      if(!route?.libraryId)throw new Error(tr('Choisissez une destination pour ')+formats[key].toLowerCase()+'.');
      const path={libraryId:String(route.libraryId),pathId:String(route.pathId||''),pathLabel:route.label||route.pathLabel};
      if(key==='book')Object.assign(config,path);
      else config.routes[key]={...path,mode:'library'};
    }else if(key!=='book'){
      const folder=data['folder_'+key]?.trim();
      config.routes[key]=folder?{mode:'folder',folder}:{mode:'same'};
    }
  }
  return {id:s.id,decisions:choices,ownOnly:!!data.ownOnly,config,test};
}

function applicationPicker(apps){
  const cards=apps.toSorted((a,b)=>a.name.localeCompare(b.name,uiLocale)).map(({id,name,imports})=>
    `<label>
      <input type="radio" name="provider" value="${esc(id)}" data-name="${esc(name)}" data-imports="${!!imports}" required ${id==='grimmory'?'checked':''}>
      ${serviceLogo(id)}<span>${esc(name)}</span>${icon('Check',15)}
    </label>`).join('');
  return `<fieldset class="cmApps"><legend>${tr('Application')}</legend><div>${cards}</div></fieldset>`;
}

export function changeServerProvider(input){
  const receive=input.form.elements.receive;
  if(receive){
    receive.disabled=input.dataset.imports!=='true';
    receive.closest('label').hidden=receive.disabled;
    if(receive.disabled) receive.checked=false;
  }
  const box=input.form.querySelector('[data-connection-advice]');
  if(!box)return;
  box.innerHTML=libraryAccountGuide(input.value,{community:true,open:!!box.querySelector('details[open]')});
  input.form.elements.label.placeholder=input.dataset.name+' · '+tr('Maison');
}

export async function communityClick(el,state,{api,openDialog,mutate,navigate,modal}){
  const {action,id}=el.dataset;
  if(action==='cm-request-file'||action==='cm-cancel-file'){
    const cancel=action==='cm-cancel-file';
    const {book,format}=el.dataset;
    if(cancel)return mutate('community/request-file',{origin:id,book,format,cancel},tr('Demande d’accès annulée'));
    return openDialog(tr('Demander l’accès'),form('request-file',id,localize`<p>Le responsable de ${esc(targets[id])} verra votre identifiant et le titre demandé. Après son accord, vous pourrez récupérer cet exemplaire pendant sept jours depuis Mes demandes.</p>`,tr('Envoyer la demande'),`data-book="${esc(book)}" data-format="${esc(format)}"`));
  }
  if(action==='cm-follow'){
    const remove=state.following?.some(r=>r.id===Number(id));
    return mutate('community/follow',{request:id,remove},remove?tr('Suivi retiré'):tr('Retrouvez ce suivi dans Demandes'));
  }
  const c=state.community, owner=state.user.role==='owner';
  const direct=owner||!!c.admins.find(a=>a.id===state.user.id)?.directLibraryAdd;
  const s=c.servers.find(x=>x.id===id);
  const a=c.admins.find(x=>x.id===Number(id));
  const admins=options(c.admins.filter(a=>a.enabled||a.id===s?.manager));
  switch(action){
    case 'cm-plex-start': {
      const result=await api('plex/start',{});
      openDialog('Plex',`<div class="stack"><a href="${esc(result.url)}" target="_blank" rel="noopener noreferrer">${tr('Autoriser Lectivane sur Plex')} ${icon('ExternalLink',16)}</a><small>${tr('Revenez ici après autorisation. Le lien expire après cinq minutes.')}</small>${control('plex-finish',tr('J’ai terminé sur Plex'),'Check',result.state,'primary')}</div>`);
      break;
    }
    case 'cm-plex-finish': {
      const result=await api('plex/finish',{state:id});
      openDialog('Plex',form('plex-add',result.state,
        select('ref',tr('Serveur Plex'),Object.fromEntries(result.servers.map(s=>[s.ref,s.name])))+
        field('label',tr('Nom visible à la connexion'),'text','','maxlength="64" required minlength="2"')+
        '<small>'+tr('Seuls les comptes qui ont accès à ce serveur peuvent vous demander un profil lecteur.')+'</small>'));
      break;
    }
    case 'cm-plex-remove':
      return openDialog('Plex',form('plex-remove',id,check('confirm',tr('Désactiver les lecteurs liés et fermer leurs sessions Lectivane'),false,'required'),tr('Retirer')));
    case 'cm-plex-approve':case 'cm-plex-accept':case 'cm-plex-reject':
      return mutate('plex/manage',{id,action:action.slice(8),request:el.dataset.ticket},tr('Modifications enregistrées'));
    case 'cm-tab':if(modal?.open)modal.close();return navigate('community',id==='plex'?'identities':id);
    case 'cm-reception':{
      const row=c.reception.find(r=>r.id===id);
      if(!row)return;
      return openDialog(row.label,form('reception',id,select('mode',tr('Imports dans mes bibliothèques'),receptionModes,row.mode)+
        '<small>'+tr('Me demander ajoute une proposition à valider. Automatique importe les nouveaux titres après contrôle des doublons.')+'</small>'+
        check('notify',tr('Me prévenir dans Lectivane pour chaque import ou proposition'),row.notify)+
        (row.inventory?'':'<small>'+tr('Activez l’inventaire pour vérifier les doublons.')+'</small>')));
    }
    case 'cm-grant':{
      const r=c.fileReviews.find(x=>x.id===Number(el.dataset.ticket)&&x.origin===id);
      const revoke=r.state==='allowed';
      return openDialog(r.title,form('grant',id,`<p>${esc(r.name)} · ${esc(r.label)} · ${esc(r.author)}</p>`+(revoke?localize('<p>Ce lecteur perdra son accès à cet exemplaire.</p>'):select('answer',tr('Accès à cet exemplaire'),{allowed:tr('Autoriser pendant 7 jours'),denied:tr('Refuser')},'allowed')),revoke?tr('Retirer l’accès'):tr('Confirmer'),`data-ticket="${r.id}"`));
    }
    case 'cm-local':return openDialog(tr('Fichiers locaux'),form('local','',check('shareFiles',tr('Partager les fichiers conservés dans Lectivane'),c.shareLocal)+localize('<p>Les lecteurs pourront récupérer les fichiers déjà présents et les prochains téléchargements, dans la limite des formats autorisés pour leur compte. Les fichiers des serveurs connectés gardent leurs propres règles.</p>')));
    case 'cm-new':
      return openDialog(direct?tr('Ajouter un serveur'):tr('Proposer un serveur'),form('server','',
        applicationPicker(c.applications)+
        `<div data-connection-advice aria-live="polite">${libraryAccountGuide('grimmory',{community:true})}</div>`+
        '<div class="cmPair">'+field('label',tr('Nom affiché'),'text','','required minlength="2" maxlength="64" placeholder="Grimmory · Maison"')+
        field('url',tr('Adresse du serveur'),'url','','required maxlength="500" placeholder="https://livres.exemple.fr"')+'</div>'+
        (owner?select('manager',tr('Responsable'),admins,String(state.user.id))+check('receive',tr('Autoriser les copies de Lectivane vers cette bibliothèque')):
        direct?'<small>'+tr('Vous pourrez configurer le partage dès l’ajout. Les copies vers ce serveur nécessitent l’accord du propriétaire.')+'</small>':
        localize('<small>Le propriétaire doit accepter cette adresse avant que vous puissiez connecter la bibliothèque.</small>')),direct?tr('Ajouter le serveur'):tr('Envoyer la proposition')),true);
    case 'cm-promote':{
      if(!owner)return;
      const eligible=state.users.filter(u=>roleChange(state,u)==='promote');
      const target=eligible.find(u=>u.id===Number(id));
      if(!eligible.length || (id && !target))return;
      const picker=target?'':select('user',tr('Compte local'),options(eligible),'',true);
      return openDialog(tr('Nommer un administrateur')+(target?' · '+target.name:''),
        roleConfirm('promote',id||'',picker+`<p>${managerHelp()}</p>`+quota(3)+libraryPermission(),tr('Confirmer la nomination')));
    }
    case 'cm-demote':
      if(!owner || !a || a.id===c.owner)return;
      return openDialog(tr('Repasser en lecteur'),demoteForm(a,c));
    case 'cm-access':
      return openDialog(s.label,`<p class="cmAddress">${esc(s.url)}</p>`+
        (owner&&s.manager!==state.user.id&&s.config.allowLogin?form('admission',id,select('access',tr('Qui peut se connecter ?'),{invite:tr('Sur invitation'),all:tr('Tous les comptes du serveur')},s.config.onlyImported?'invite':'all')):'')+
        (owner?form('access',id,`<input type="hidden" name="manager" value="${s.manager}">`+
        (c.applications.find(x=>x.id===s.provider).imports?check('receive',tr('Autoriser les copies de Lectivane vers cette bibliothèque'),s.receive):'')+
        localize('<small>Vérifiez que le serveur est de confiance. Modifier l’accès annule les imports en attente.</small>'),s.approved?tr('Enregistrer les accès'):tr('Autoriser ce serveur'),`data-revision="${s.revision}"`):'')+
        localize`<details><summary>Retirer cette connexion</summary>${form('retire',id,localize('<p>Les titres partagés seront retirés du catalogue et les lecteurs de ce serveur seront déconnectés. Les fichiers d’origine seront conservés.</p>')+check('confirm',tr('Je confirme le retrait'),false,'required'),tr('Retirer le serveur'),`data-revision="${s.revision}"`)}</details>`);
    case 'cm-config':return openDialog(s.label,connectionForm(s,c,owner,state.user.id),true);
    case 'cm-receive':{
      if(!s?.approved || !s.receive || s.manager!==state.user.id)return;
      openDialog(tr('Importer depuis Lectivane')+' · '+s.label,receiveForm(s,c),true);
      const {book,format,kind}=el.dataset;
      if(book && Object.hasOwn(formats,kind)){
        const f=modal.querySelector('[data-form="cm-receive"]');
        f.dataset.book=book;
        f.dataset.format=format;
        f.elements.namedItem(kind)?.focus();
      }
      return;
    }
    case 'cm-sync':return mutate('community/sync',{id},tr('Synchronisation demandée'));
    case 'cm-paths':
    case 'cm-test':{
      const f=el.form,paths=action==='cm-paths';
      const out=f.querySelector('[data-check]');
      out.classList.remove('danger');
      out.textContent=tr('Vérification en cours…');
      const checkId=Symbol();
      f.checkId=checkId;
      try{
        const res=await api(paths?'community/receive':'community/connection',paths?receptionData(f,s,true):{...connectionData(f,s),test:true});
        if(!f.isConnected||!modal.open||f.checkId!==checkId)return;
        if(!paths)refreshLibraryPicker(f,res);
        out.textContent=[res.message,res.advice].filter(Boolean).join(' ');
        if(paths && res.paths){
          f.paths=res.paths;
          for(const input of f.querySelectorAll('select[name^="path_"]')){
            const current=input.selectedOptions[0]?.textContent;
            for(const opt of [...input.options])if(!['','saved'].includes(opt.value))opt.remove();
            res.paths.forEach((v,i)=>input.add(new Option(v.label,String(i),false,v.label===current)));
          }
        }
      }catch(e){
        if(!f.isConnected||!modal.open||f.checkId!==checkId)return;
        if(paths){out.textContent='';throw e}
        out.classList.add('danger');
        out.textContent=e.message;
      }
      return;
    }
    case 'cm-review':{
      const r=c.reviews.find(x=>x.id===Number(id));
      return openDialog(r.title,form('review',id,`<p>${esc(r.name)} · ${esc(r.label||tr('Vous pouvez approuver la recherche ou refuser la demande.'))}</p>`+
        select('decision',tr('Décision'),r.label?{approve:tr('Approuver le fichier proposé'),reject:tr('Refuser')}:{approve:tr('Approuver'),reject:tr('Refuser')},'')+
        (r.distant?check('acknowledge',tr('J’ai vérifié cette correspondance incertaine')):'')+field('reason',tr('Motif du refus (facultatif)')),tr('Confirmer')));
    }
    case 'cm-decide':{
      const d=c.deliveries.find(x=>x.target===id&&x.request===Number(el.dataset.request));
      return openDialog(d.title,form('decision',id,localize`<p>Recevoir ce fichier sur <b>${esc(d.label)}</b> ? Les autres bibliothèques garderont leur propre choix.</p>`+select('answer',tr('Décision'),{accept:tr('Accepter après contrôle des doublons'),decline:tr('Ne pas recevoir')},'accept'),tr('Confirmer'),`data-request="${d.request}" data-updated="${d.updated}"`));
    }
    default:return spaceDialog(action,id,state,openDialog,modal);
  }
}
export async function communitySubmit(f,submitter,state,{mutate}){
  const {id,form:op}=f.dataset;
  const data=Object.fromEntries(new FormData(f));
  const send=(path,b,message=tr('Modifications enregistrées'))=>mutate('community/'+path,b,message);
  const space=spacePayload(f,data);
  if(space)return send(...space);
  switch(op){
    case 'cm-plex-add':return mutate('plex/manage',{action:'add',state:id,...data},tr('Modifications enregistrées'));
    case 'cm-plex-remove':return mutate('plex/manage',{action:'remove',id,confirm:!!data.confirm},tr('Modifications enregistrées'));
    case 'cm-reception':return send('reception',{id,mode:data.mode,notify:!!data.notify});
    case 'cm-request-file':return send('request-file',{origin:id,book:f.dataset.book,format:f.dataset.format},tr('Demande d’accès envoyée'));
    case 'cm-grant':return send('grant',{id,ticket:f.dataset.ticket,answer:data.answer||'revoke'},tr('Accès mis à jour'));
    case 'cm-local':return send('local',{shareFiles:!!data.shareFiles});
    case 'cm-server':return send('server',data,result=>result.approved?tr('Serveur ajouté · configurez le partage'):tr('Proposition envoyée'));
    case 'cm-promote':
    case 'cm-demote':{
      const demote=op==='cm-demote';
      return send('role',{user:id||data.user,quota:data.quota,...(demote?{servers:data.servers,readers:data.readers,confirmRemoval:!!data.confirmRemoval}:{}),
        ...(!demote && f.elements.directLibraryAdd && f.elements.directLibraryAdd.defaultChecked!==!!data.directLibraryAdd ? {directLibraryAdd:!!data.directLibraryAdd}:{}),role:demote?'reader':'manager',expectedRole:demote?'manager':'reader'},
        demote?tr('Rôle de lecteur rétabli'):tr('Administrateur nommé'));
    }
    case 'cm-access':
    case 'cm-retire':return send('access',{id,revision:f.dataset.revision,manager:data.manager,receive:!!data.receive,retire:op==='cm-retire'});
    case 'cm-connection':return send('connection',connectionData(f,state.community.servers.find(s=>s.id===id)));
    case 'cm-receive':return send('receive',receptionData(f,state.community.servers.find(s=>s.id===id)));
    case 'cm-review':return send('review',{request:id,action:data.decision,reason:data.reason,acknowledge:!!data.acknowledge});
    case 'cm-decision':return send('decision',{id,request:f.dataset.request,updated:f.dataset.updated,accept:data.answer==='accept'},tr('Décision enregistrée'));
  }
}
