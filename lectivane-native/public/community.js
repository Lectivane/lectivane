import { localize, tr, uiLocale } from './locale.js';
import {bytes,avatar,button,dataId,date,esc,field,select,serviceLogo,submit,targets} from './ui.js';
import {settingsPayload,refreshLibraryPicker} from './settings.js';
import { spaceDialog, spacePayload } from './spaces.js';
import {leaveForPlex} from './plex.js';
import {bindSelection,directoryLogos} from './account-import.js';
import {libraryAccountGuide} from './guides.js';

const formats={book:tr('Livres numériques'),audio:tr('Livres audio'),manga:tr('Mangas'),bd:tr('Bandes dessinées')};
export const deliveryStatuses={offered:tr('À décider'),present:tr('Déjà présent'),queued:tr('En attente'),deferred:tr('Après synchronisation'),running:tr('Import en cours'),accepted:tr('Envoyé'),delivered:tr('Déposé'),confirmed:tr('Présence confirmée'),declined:tr('Non retenu'),failed:tr('Échec')};
const instance=/^(grimmory|bookorbit|kavita|komga|calibre|calibreserver|audiobookshelf|jellyfin|opds|lectivane|plex)-[a-f0-9]{12}$/;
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
const check=(k,label,value=false,other='')=>`<label class="check"><input name="${k}" type="checkbox" ${value?'checked':''} ${other}> ${esc(label)}</label>`;
const tag=(s,style='')=>`<span class="cmTag ${style}">${esc(s)}</span>`;
const info=(title,text,actions='')=>`<section class="cmIntro"><div> <h2>${esc(title)}</h2><p>${esc(text)}</p></div>${actions}</section>`;
const entry=(name,hint,actions,start='',status='')=>`<article class="cmEntry">${start}<div class="cmBody"><b>${esc(name)} ${status}</b><small>${esc(hint)}</small></div><div class="cmActions">${actions}</div></article>`;

export function followingView(state){
  const access=state.fileRequests?.length?localize`<section class="cmPage cmFollowing"><h2>Mes demandes d’accès</h2>
    <div class="cmRows">${state.fileRequests.map(r=>entry(r.title,r.label+' · '+(r.state==='allowed'?tr('Accès jusqu’au ')+date(r.expires):r.state==='pending'?tr('En attente'):tr('Accès refusé')),button('detail',tr('Voir la fiche'),'BookOpen','',dataId(r.book)+` data-format="${esc(r.format)}"`))).join('')}</div></section>`:'';
  if(!state.following?.length)return access;
  const labels={pending:tr('À valider'),waiting:tr('Source à choisir'),queued:tr('En attente'),running:tr('En cours'),failed:tr('En échec'),done:tr('Téléchargement terminé'),rejected:tr('Refusée'),cancelled:tr('Annulée'),canceled:tr('Annulée')};
  return access+`<section class="cmPage cmFollowing">${info(tr('Demandes suivies'),tr('Suivre une demande évite un second téléchargement. L’accès au fichier dépend du partage de la bibliothèque.'))}
    <div class="cmRows">${state.following.map(r=>entry(r.book.title,(r.book.author||tr('Auteur inconnu'))+' · '+(formats[r.category]||formats[r.format]),button('detail',tr('Voir la fiche'),'BookOpen','',dataId(r.book.id)+` data-format="${esc(r.format)}"`)+control('follow',tr('Ne plus suivre'),'X',r.id),'',tag(labels[r.status]||r.status))).join('')}</div></section>`;
}
export function hydrateCommunity(box,tab,previousSource){
  for(const item of box.querySelectorAll('.cmTabs button'))item.setAttribute('aria-current',item.dataset.id===tab?'page':'false');
  for(const n of box.querySelectorAll('[data-cm-number]'))n.textContent=Number(n.textContent).toLocaleString(uiLocale);
  for(const time of box.querySelectorAll('time[data-cm-date]'))time.textContent=date(Number(time.dataset.cmDate));
  for(const slot of box.querySelectorAll('[data-cm-logo]'))slot.outerHTML=serviceLogo(slot.dataset.cmLogo);
  const filter=box.querySelector('.cmReaderFilter');
  if(tab==='team')directoryLogos(box);
  if(filter){
    const readers=box.querySelectorAll('[data-reader-source]');
    if(previousSource && [...filter.options].some(o=>o.value===previousSource))filter.value=previousSource;
    filter.onchange=()=>{
      for(const row of readers)row.hidden=!!filter.value&&row.dataset.readerSource!==filter.value;
    };
    filter.onchange();
  }
  for(const el of box.querySelectorAll('[data-cm-unit]')){
    const format=n=>el.dataset.cmUnit==='bytes'?(bytes(n)||'0 '+tr('Mio')):n.toLocaleString(uiLocale);
    el.textContent=format(Number(el.dataset.used))+' / '+format(Number(el.dataset.limit));
  }
}
export function communityView(state,tab='all'){
  const pages=state.communityHTML;
  const action=tab==='all'?pages.newServer:tab==='team'?pages.newUser:'';
  const page=Object.hasOwn(pages,tab)?pages[tab]:pages.all;
  return `<section class="cmPage"><div class="pageHead"><h1>${pages.title}</h1>${action||''}</div>${pages.nav}${page}</section>`;
}

const form=(op,id,body,label=tr('Enregistrer'),extra='')=>`<form class="cmForm" data-form="cm-${op}" ${dataId(id)} ${extra}>${body}${submit(label,'Check')}</form>`;
export function accountPayload({accountRole,quota,directLibraryAdd,...data}) {
  const admin=accountRole==='manager';
  return {...data,admin,...(admin && quota!==undefined ? {managerQuota:Number(quota),...(directLibraryAdd?{directLibraryAdd:true}:{})} : {})};
}
function connectionForm(s,c,fields){
  const d=c.applications.find(a=>a.id===s.provider);
  return form('connection',s.id,`<div class="cmHost">${serviceLogo(s.provider)}
      <div><strong>${esc(d.name)}</strong><small class="cmAddress">${esc(s.url)}</small></div>
      ${control('test',tr('Tester la connexion'),'RefreshCw',s.id)}</div>
    ${libraryAccountGuide(s.provider,{community:true})}
    ${fields}`);
}

function connectionData(element,s){
  const data=settingsPayload(element);
  const {scope,customMinutes,...config}=data;
  if(config.syncMinutes==='custom') config.syncMinutes=scope==='off'?(s.config.syncMinutes??60):customMinutes;
  return {id:s.id,config:{...config,enabled:['catalog','ask','files'].includes(scope),askFiles:scope==='ask',
    shareFiles:scope==='files',public:data.public?s.url:'',allowLogin:!!data.allowLogin,
    shareMail:['ask','files'].includes(scope) && !!data.shareMail,syncNow:true}};
}
function receptionData(element,test=false){
  const fields=Object.fromEntries(new FormData(element)), paths={};
  for(const key of Object.keys(formats)){
    const index=fields['path_'+key];
    if(index && index!=='saved')paths[key]=element.paths?.[index];
  }
  return {id:element.dataset.id,revision:element.dataset.revision,fields,paths,test};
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

export async function finishPlexSetup(flow,state,{api,openDialog,modal}) {
  if(!flow.state || !state.community)throw new Error(tr('Autorisation Plex incomplète ou expirée. Recommencez la connexion.'));
  const result=await api('plex/finish',{state:flow.state});
  if (result.html) {
    openDialog(tr('Choisir les lecteurs à importer'),result.html,true);
    bindSelection(modal.querySelector('.accountSelection'),result.rows);
    return;
  }
  openDialog('Plex',form('plex-add',result.state,
    select('ref',tr('Serveur Plex'),Object.fromEntries(result.servers.map(s=>[s.ref,s.name])))+
    field('label',tr('Nom du serveur'),'text','','required minlength="2" maxlength="64"')+
    '<small>'+(state.user.role==='owner'?tr('Après l’ajout, choisissez les lecteurs autorisés sur ce serveur.'):tr('Le propriétaire de Lectivane doit autoriser ce serveur dans Communauté → Connexions des lecteurs → Plex.'))+'</small>'));
}

export async function communityClick(el,state,{api,openDialog,adminForm,mutate,navigate,modal}){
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
  const s=c.servers.find(x=>x.id===id);
  const a=c.admins.find(x=>x.id===Number(id));
  switch(action){
    case 'cm-plex-start':
    case 'cm-plex-readers': {
      leaveForPlex(await api('plex/start',action==='cm-plex-readers'?{directory:id}:{}),'/');
      return;
    }
    case 'cm-plex-invite': {
      const current=el.closest('form');
      const result=await api('plex/invite',{token:current.dataset.token});
      if(!current.isConnected || !modal.open)return;
      openDialog(tr('Invitation Plex'),`<div class="stack"><p>${tr('Transmettez ce lien en privé à une seule personne. Vérifiez ensuite sa réponse ici avant de l’importer.')}</p>
        <label class="field">${tr('Lien à usage unique · 24 h')}<input readonly autofocus value="${esc(location.origin+result.path)}"></label>
        ${control('copy-invite',tr('Copier le lien'),'Link2')}</div>`);
      return;
    }
    case 'cm-copy-invite': {
      const input=modal.querySelector('input[readonly]');
      input.select();
      try {await navigator.clipboard.writeText(input.value); el.textContent=tr('Lien copié');}
      catch {input.focus();input.select();el.textContent=tr('Copiez le lien sélectionné.');}
      return;
    }
    case 'cm-plex-remove':
      return openDialog('Plex',form('plex-remove',id,check('confirm',tr('Désactiver les lecteurs liés et fermer leurs sessions Lectivane'),false,'required'),tr('Retirer')));
    case 'cm-plex-approve':case 'cm-plex-accept':case 'cm-plex-reject':
      return mutate('plex/manage',{id,action:action.slice(8),request:el.dataset.ticket},tr('Modifications enregistrées'));
    case 'cm-tab':if(modal?.open)modal.close();return navigate('community',id==='plex'?'identities':id);
    case 'cm-grant':{
      const r=c.fileReviews.find(x=>x.id===Number(el.dataset.ticket)&&x.origin===id);
      const revoke=r.state==='allowed';
      return openDialog(r.title,form('grant',id,`<p>${esc(r.name)} · ${esc(r.label)} · ${esc(r.author)}</p>`+(revoke?localize('<p>Ce lecteur perdra son accès à cet exemplaire.</p>'):select('answer',tr('Accès à cet exemplaire'),{allowed:tr('Autoriser pendant 7 jours'),denied:tr('Refuser')},'allowed')),revoke?tr('Retirer l’accès'):tr('Confirmer'),`data-ticket="${r.id}"`));
    }
    case 'cm-new':
      return adminForm('space',tr('Bibliothèques'),true,null,{service:'',params:['new','all'],setup(f){
        for(const logo of f.querySelectorAll('[data-provider-logo]'))logo.outerHTML=serviceLogo(logo.dataset.providerLogo);
        changeServerProvider(f.querySelector('[name=provider]:checked'));
      }});
    case 'cm-local':case 'cm-access':case 'cm-reception':
      return spaceDialog(action,id||'all',state,adminForm);
    case 'cm-promote':case 'cm-demote': {
      const demote=action==='cm-demote';
      if(!owner || demote && (!a || a.id===c.owner))return;
      return adminForm('role',demote?tr('Repasser en lecteur'):tr('Nommer un administrateur'),false,null,{
        service:'',params:[demote?'demote':'promote',id||'all'],
        setup(f){if(demote) f.querySelector('.cmRoleUser').insertAdjacentHTML('afterbegin',avatar(a))},
      });
    }
    case 'cm-config':return adminForm(id,s.label,true,html=>connectionForm(s,c,html));
    case 'cm-receive':{
      if(!s?.approved || !s.receive || s.manager!==state.user.id)return;
      const {book,format,kind}=el.dataset;
      return adminForm('space',tr('Importer depuis Lectivane'),true,null,{service:'',params:['receive',id],setup(f){
        if(!book || !Object.hasOwn(formats,kind))return;
        f.dataset.book=book;
        f.dataset.format=format;
        f.elements.namedItem(kind)?.focus();
      }});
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
        const res=await api(paths?'community/receive':'community/connection',paths?receptionData(f,true):{...connectionData(f,s),test:true});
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
    default:return spaceDialog(action,id,state,adminForm);
  }
}
export async function communitySubmit(f,submitter,state,{mutate}){
  const {id,form:op}=f.dataset;
  const data=Object.fromEntries(new FormData(f));
  const send=(path,b,message=tr('Modifications enregistrées'))=>mutate('community/'+path,b,message);
  const space=spacePayload(f,data);
  if(space)return send(...space);
  switch(op){
    case 'cm-plex-add':return mutate('plex/manage',{action:'add',state:id,...data},state.user.role==='owner'?tr('Serveur Plex actif'):tr('Serveur proposé au propriétaire de Lectivane.'));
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
    case 'cm-receive':return send('receive',receptionData(f));
    case 'cm-review':return send('review',{request:id,action:data.decision,reason:data.reason,acknowledge:!!data.acknowledge});
    case 'cm-decision':return send('decision',{id,request:f.dataset.request,updated:f.dataset.updated,accept:data.answer==='accept'},tr('Décision enregistrée'));
  }
}
