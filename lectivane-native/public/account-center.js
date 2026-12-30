import {tr} from './locale.js';
import {accountRole, avatar, esc, icon, policyPayload,
  serviceLogo, sourceLabel, updatePolicy} from './ui.js';

const categories = {book:tr('Livre'), audio:tr('Livre audio'), manga:tr('Manga'), bd:tr('BD')};
const modes = {request:tr('À valider'), auto:tr('Automatique'), deny:tr('Bloqué')};
const names = {
  access: [tr('Accès aux livres'),'LibraryBig'],
  home: [tr('Vue d’ensemble'),'LayoutGrid'], profile: [tr('Compte et rôle'),'UserRound'],
  requests: [tr('Demandes'),'BookOpen'], deposit: [tr('Dépôt dans Lectivane'),'BookPlus'],
  libraries: [tr('Bibliothèques'),'Library'], admin: [tr('Administration'),'ShieldCheck'],
  test: [tr('Tester les droits'),'ListChecks'], review: [tr('Vérifier les modifications'),'ListChecks'],
  discard: [tr('Abandonner les modifications ?'),'CircleAlert'],
};
const labels = {
  sharing:tr('Bibliothèques partagées'), mode:tr('Téléchargement par torrent'),
  sharedBook:tr('Livres numériques'), sharedAudio:tr('Livres audio'), sharedManga:tr('Mangas'), sharedBd:tr('Bandes dessinées'),
  ...categories, ...sourceLabel, enabled:tr('Compte actif'), shelf:tr('Étagère personnelle'),
  language:tr('Langue à privilégier'), daily:tr('Demandes sur 24 h'), delivery:tr('Copies autorisées'),
  distantResults:tr('Résultats écartés'), quota:tr('Nombre maximal de serveurs'),
  directLibraryAdd:tr('Ajout direct de bibliothèques'), localIssues:tr('Signalements des comptes locaux'),
  address:tr('Adresse e-mail personnelle'), device:tr('Adresse de la liseuse (facultative)'), automatic:tr('Envoi automatique'),
};
const formats = exts => exts?.length ? exts.join(', ').toUpperCase() : tr('Aucun format autorisé');
const link = (key,label=names[key][0]) => `<button type="button" class="btn link" data-open="${key}">${esc(label)} ${icon('ArrowRight',16)}</button>`;

export function accountContext(s,id,summary=s.activeAccount) {
  const c=s.community;
  const scoped=s.user.role==='manager';
  if (!scoped && !s.user.admin) return;
  const u=!scoped && summary?.id===id ? summary : (scoped?c?.readers:s.users)?.find(user=>user.id===id);
  if (!u) return;
  const self=id===s.user.id;
  const admin=!scoped && !self && c?.admins?.find(a=>a.id===id);
  const grant=!scoped && !self && !!s.deposits?.grants;
  const libraries=admin ? c.servers.filter(lib=>lib.manager===id && lib.provider!=='plex') : [];
  const sections=['home','profile'];
  if(!admin && !self && !u.oidcManaged && !u.directoryRole)sections.push('access');
  sections.push('requests');
  if (grant) sections.push('deposit');
  if (admin) sections.push('libraries','admin');
  const role=accountRole(u);
  return {s,u,id,scoped,self,admin,grant,libraries,sections,role};
}

function canReceive(s,lib) {
  return lib.approved && s.community.applications.some(app=>app.id===lib.provider && app.imports);
}

// Keep unedited server values intact, including older automatic permissions
// temporarily displayed as requests while downloading is centralised.
export function accountDiff(ctx,base,draft) {
  const changes=[], payload={user:ctx.id};
  for (const [section,values] of Object.entries(draft)) {
    for (const [key,value] of Object.entries(values)) {
      if (value===base[section][key]) continue;
      changes.push({section,key,from:base[section][key],to:value});
      switch (section) {
        case 'enabled': payload.enabled=value; break;
        case 'policy': (payload.policy??={})[key]=value; break;
        case 'extensions': payload.extensions=Object.keys(values).filter(k=>values[k]); break;
        case 'libraries': {
          const lib=ctx.libraries.find(x=>x.id===key);
          (payload.libraries??=[]).push({id:key,revision:lib.revision,receive:value});
          break;
        }
        default: payload[section]=values;
      }
    }
  }
  return {changes,payload};
}

function snapshot(root,ctx) {
  const form=name=>root.querySelector('[data-form="'+name+'"]');
  const policy=policyPayload(Object.fromEntries(new FormData(form('policy'))));
  const result={policy};
  const sharing=root.querySelector('[name=sharing]:checked');
  if(sharing) {
    policy.sharing=sharing.value;
    for(const el of root.querySelectorAll('.raKinds input')) policy[el.name]=el.checked;
  }
  const route=root.querySelector('[data-torrent-route]')?.dataset;
  if(route)result.torrentAccess={mode:root.querySelector('[name=readerTorrent]:checked').value,manager:Number(route.torrentRoute),revision:Number(route.revision)};
  const enabled=root.querySelector('[name=enabled]');
  if (enabled) result.enabled={enabled:enabled.checked};
  const grant=form('deposit-grant');
  if (grant) result.extensions=Object.fromEntries([...grant.elements].filter(x=>x.name==='extension').map(x=>[x.value,x.checked]));
  const admin=form('account-admin')?.elements;
  if (admin) result.administration={quota:Number(admin.quota.value),directLibraryAdd:admin.directLibraryAdd.checked,localIssues:admin.localIssues.checked};
  const mail=form('recipient')?.elements;
  if (mail) result.recipient={address:mail.address.value.trim(),device:mail.device.value.trim(),automatic:mail.automatic.checked};
  result.libraries={};
  for (const lib of ctx.libraries) {
    const input=root.querySelector('[name="receive-'+lib.id+'"]');
    if (input) result.libraries[lib.id]=input.checked;
  }
  return result;
}

function overview(ctx,d) {
  const {libraries,role,admin}=ctx;
  const {policy:p}=d;
  const blocked=Object.keys(categories).filter(k=>p[k]==='deny').map(k=>categories[k]);
  const permitted=Object.keys(categories).filter(k=>p[k]!=='deny').map(k=>categories[k]);
  const info={
    access:p.sharing==='catalog'?tr('Consultation seule'):tr('Selon la bibliothèque'),
    profile:[role,p.shelf?tr('Étagère activée'):tr('Étagère désactivée')].join(' · '),
    requests:[permitted.join(', '),blocked.length?tr('Bloqué')+' · '+blocked.join(', '):''].filter(Boolean).join('   /   '),
    deposit:formats(Object.keys(d.extensions||{}).filter(k=>d.extensions[k])),
    libraries:libraries.map(lib=>lib.label+' · '+(!lib.approved?tr('En attente de validation'):!canReceive(ctx.s,lib)?tr('Import indisponible'):d.libraries[lib.id]?tr('Copie autorisée'):tr('Copie non autorisée'))).join(' / ')||tr('Aucune bibliothèque connectée'),
    admin:admin?[(d.administration?.directLibraryAdd??admin.directLibraryAdd)?tr('Ajout direct'):tr('Validation du propriétaire'),
      tr('Connexions utilisées')+' · '+admin.used+' / '+(d.administration?.quota??admin.quota)].join(' · '):'',
  };
  return info;
}

function review(root,ctx,changes) {
  const value=(key,v)=>{
    if(key==='sharing')return v==='catalog'?tr('Consultation seule'):tr('Selon la bibliothèque');
    if(key==='mode')return v==='auto'?tr('Automatique si le livre correspond'):v==='deny'?tr('Désactivé'):tr('À valider');
    if (typeof v==='boolean') return v?tr('Oui'):tr('Non');
    if (Object.hasOwn(categories,key)) return modes[v];
    if (Object.hasOwn(sourceLabel,key)) return v==='deny'?tr('Bloqué'):tr('Autorisée');
    if (key==='daily' && !Number(v)) return tr('Illimité');
    const choices=root.querySelector('select[name="'+key+'"]')?.options;
    return [...(choices||[])].find(opt=>opt.value===v)?.textContent || v || tr('Non renseigné');
  };
  const rows=changes.map(({section,key,from,to})=>{
    const title=section==='libraries'?tr('Copier les livres dans {nom}').replace('{nom}',()=>ctx.libraries.find(x=>x.id===key).label):
      section==='extensions'?tr('Dépôt de livres')+' · '+key.toUpperCase():labels[key];
    return `<div><strong>${esc(title)}</strong><span>${esc(value(key,from))}</span>${icon('ArrowRight',16)}<b>${esc(value(key,to))}</b></div>`;
  });
  const warning=message=>`<p class="acWarning">${icon('CircleAlert',17)}${message}</p>`;
  if (changes.some(c=>c.key==='enabled' && !c.to))
    rows.push(warning(ctx.admin?tr('Ses sessions et celles de ses lecteurs importés seront fermées. Les imports et les téléchargements privés seront bloqués.'):tr('La suspension fermera toutes les sessions du lecteur. Son historique sera conservé.')));
  if (changes.some(c=>c.section==='extensions' && !c.to))
    rows.push(warning(tr('Les dépôts en attente pour les formats retirés seront supprimés. Les livres publiés restent disponibles.')));
  if (changes.some(c=>c.section==='libraries' && !c.to))
    rows.push(warning(tr('Si vous retirez cette autorisation, les réglages de copie seront effacés et les imports en attente annulés. Les livres déjà copiés resteront en place.')));
  return rows.join('');
}

export function previewRight(d,scenario,depositKinds={}) {
  if (d.enabled?.enabled===false) return [false,tr('Compte désactivé'),'profile'];
  if (scenario.startsWith('shared-')) {
    const kind=scenario.slice(7);
    if(d.policy[kind]==='deny')return [false,tr('Catégorie bloquée'),'requests'];
    const allowed=d.policy.sharing!=='catalog' && d.policy['shared'+kind[0].toUpperCase()+kind.slice(1)]!==false;
    return [allowed,allowed?tr('Selon la bibliothèque'):tr('Consultation seule'),'access'];
  }
  if (scenario.startsWith('torrent-')) {
    if(d.policy[scenario.slice(8)]==='deny')return [false,tr('Catégorie bloquée'),'requests'];
    const mode=d.torrentAccess?.mode;
    return [mode!=='deny',mode==='deny'?tr('Aucun torrent pour ce lecteur.'):mode==='auto'?
      tr('Une seule édition fiable peut démarrer dans les limites du groupe. En cas de doute, vous validez.'):tr('Vous choisissez le fichier pour chaque demande.'),'requests'];
  }
  if (scenario==='shelf') return [d.policy.shelf,d.policy.shelf?tr('Étagère activée'):tr('Étagère désactivée'),'profile'];
  if (scenario.startsWith('lib-')) {
    const enabled=d.libraries[scenario.slice(4)];
    return [enabled,enabled?tr('Copie autorisée'):tr('Copie non autorisée'),'libraries'];
  }
  if (scenario.startsWith('ext-')) {
    const ext=scenario.slice(4);
    if (!d.extensions?.[ext]) return [false,tr('Format non autorisé'),'deposit'];
    const types=depositKinds[ext] || [];
    const allowed=types.filter(k=>d.policy[k]!=='deny').map(k=>categories[k]);
    return [!!allowed.length,allowed.join(', ')||tr('Toutes les catégories compatibles sont bloquées.'),allowed.length?'deposit':'requests'];
  }
  const mode=d.policy[scenario];
  return [mode!=='deny',modes[mode],'requests'];
}

export function openAccountCenter(state,id,initial,fields,{api,openDialog,modal,refresh,toast,report}) {
  const ctx=accountContext(state,id,fields.account);
  if (!ctx || !!ctx.u.requestOnly!==fields.requestOnly ||
      !!ctx.admin!==!!fields.administration || ctx.grant!==!!fields.deposit) {
    modal.close();
    return refresh();
  }
  if(fields.libraryRows) ctx.libraries=fields.libraryRows;
  const {u,role}=ctx;
  openDialog(u.libraryLogin||u.name,fields.html,true);
  modal.classList.add('accountCenter');
  const root=modal.querySelector('.acBody');
  for(const slot of root.querySelectorAll('[data-provider-logo]')) slot.outerHTML=serviceLogo(slot.dataset.providerLogo);
  const find=s=>modal.querySelector(s);
  const title=find('#modalHeading');
  title.insertAdjacentHTML('beforebegin',avatar(u));
  title.insertAdjacentHTML('afterend',`<button type="button" class="btn acTest" data-open="test">${icon('ListChecks',18)}${names.test[0]}</button>`);
  const identity=document.createElement('div');
  identity.className='acIdentity';
  title.replaceWith(identity);
  identity.append(title);
  const source=root.querySelector('.acInfo .accountSource').cloneNode(true);
  source.querySelector('small').remove();
  identity.insertAdjacentHTML('beforeend',`<small><span>${esc(role)}</span><span class="acStatus"></span></small>`);
  identity.querySelector('.acStatus').before(source);
  const form=find('[data-form=policy]');
  form.id='acPolicy';
  if(find('[data-torrent-route]')) form.querySelector('.fileSources').hidden=true;
  updatePolicy(form);
  const shelf=form.elements.shelf;
  shelf.setAttribute('form',form.id);
  const label=shelf.closest('label');
  find('[data-shelf]').append(label,label.nextElementSibling);
  const base=snapshot(root,ctx);
  const controller=new AbortController();
  const on=(el,event,fn)=>el.addEventListener(event,fn,{signal:controller.signal});
  const next=find('[data-next]'), cancel=find('[data-cancel]'), status=find('.acBar span');
  let active='', back='home', dirty=false, busy=false;
  const current=()=>accountDiff(ctx,base,snapshot(root,ctx));
  function update() {
    const draft=snapshot(root,ctx);
    const {changes}=accountDiff(ctx,base,draft);
    const n=changes.length;
    dirty=n>0;
    const enabled=draft.enabled?.enabled??!!u.enabled;
    const badge=find('.acStatus');
    badge.textContent=enabled?tr('Actif'):tr('Désactivé');
    badge.classList.toggle('on',enabled);
    if (active==='home') {
      const info=overview(ctx,draft);
      for(const row of root.querySelectorAll('.acRow')) row.querySelector('small').textContent=info[row.dataset.open];
    }
    if (active==='review') find('.acDiff').innerHTML=review(root,ctx,changes);
    if (active==='test') {
      const scenario=find('[name=scenario]').value;
      const [ok,msg,pane]=previewRight(draft,scenario,fields.depositKinds);
      const table=find('.raPreview');
      if(table){
        table.hidden=!scenario.startsWith('shared-');
        if(!table.hidden)for(const row of table.children){
          const label=row.querySelector('strong'), detail=row.querySelector('small');
          label.dataset.original??=label.textContent;
          detail.dataset.original??=detail.textContent;
          row.classList.toggle('restricted',!ok);
          label.textContent=ok?label.dataset.original:tr('Fiches seules');
          detail.textContent=ok?detail.dataset.original:msg;
        }
      }
      find('.acResult').innerHTML=`<b>${icon(ok?'CircleCheck':'Lock',18)}${ok?tr('Autorisé'):tr('Bloqué')}</b>
        <p>${esc(msg)}</p>${link(pane)}`;
      find('.acResult').classList.toggle('allowed',ok);
      if(scenario.startsWith('torrent-')){
        const note=document.createElement('small');
        note.textContent=(ok?tr('Si le tome est incertain, la demande attend votre validation.')+' ':'')+tr('Aucune recherche réelle dans Prowlarr.');
        find('.acResult p').after(note);
      }
    }
    for (const action of root.querySelectorAll('.acSeparate button')) action.disabled=dirty;
    for (const text of root.querySelectorAll('.acSeparate small')) text.hidden=!dirty;
    status.textContent=n?n+' '+(n>1?tr('modifications'):tr('modification')):tr('Aucune modification');
    status.classList.toggle('dirty',dirty);
    cancel.hidden=!dirty;
    cancel.textContent=['discard','review'].includes(active)?tr('Retour'):tr('Annuler');
    next.textContent=active==='discard'?tr('Abandonner'):active==='review'?tr('Appliquer les modifications'):
      dirty?tr('Vérifier')+' ('+n+')':tr('Fermer');
    next.classList.toggle('primary',dirty);
  }
  function show(key,focus=true) {
    if (busy) return;
    if (!find('[data-pane="'+key+'"]')) key='home';
    if (!['review','discard'].includes(active)) back=active||'home';
    if(key==='test' && active==='access')find('[name=scenario]').value='shared-book';
    if(key==='test' && active==='requests' && find('[data-torrent-route]'))find('[name=scenario]').value='torrent-book';
    active=key;
    for (const pane of root.querySelectorAll('[data-pane]')) pane.hidden=pane.dataset.pane!==key;
    for (const b of modal.querySelectorAll('.acNav button,.acTest')) {
      if (b.dataset.open===key) b.setAttribute('aria-current','page');
      else b.removeAttribute('aria-current');
    }
    find('.acNav [aria-current]')?.scrollIntoView({block:'nearest',inline:'nearest'});
    update();
    find('.acMain').scrollTop=0;
    find('#formError').textContent='';
    if (focus) find('[data-pane="'+key+'"] h3').focus({preventScroll:true});
  }
  function close() {
    if (busy) return;
    if (!dirty) return modal.close();
    show(active==='discard'?back:'discard');
  }
  function reviewChanges() {
    if (!dirty || busy) return;
    const invalid=root.querySelector('input:invalid,select:invalid');
    if (invalid) {
      show(invalid.closest('[data-pane]').dataset.pane);
      if (invalid.closest('details')) invalid.closest('details').open=true;
      invalid.reportValidity();
      return;
    }
    show('review');
  }
  async function apply() {
    if (busy || !dirty || active!=='review') return;
    const {payload}=current();
    busy=true;
    modal.setAttribute('aria-busy','true');
    next.disabled=cancel.disabled=true;
    try {
      await api('account-rights',payload);
      // Keep the editor busy until the updated rights have reached the list.
      try {
        await refresh();
      } finally {
        if (!controller.signal.aborted) modal.close();
      }
      toast(tr('Autorisations enregistrées'));
    } catch (e) {
      report(e);
    } finally {
      busy=false;
      if (!controller.signal.aborted) {
        modal.removeAttribute('aria-busy');
        next.disabled=cancel.disabled=false;
      }
    }
  }
  modal.account={
    id,close,
    passwordTarget() {
      const address=root.querySelector('[data-form="recipient"] [name="address"]');
      if(!address || ctx.scoped || ctx.self || u.privateMail) return;
      return {...u,address:address.defaultValue};
    },
    checkAccess(s) {
      const fresh=accountContext(s,id);
      if (!fresh || fresh.scoped!==ctx.scoped || fresh.role!==role || fresh.u.privateMail!==u.privateMail || fresh.u.roleAction!==u.roleAction || fresh.u.requestOnly!==u.requestOnly)
        modal.close();
    },
    dispose() {
      controller.abort();
      modal.removeAttribute('aria-busy');
      delete modal.account;
    },
  };
  on(modal,'cancel',e=>{ e.preventDefault(); close(); });
  on(modal,'click',e=>{
    const b=e.target.closest('[data-open]');
    if (b) show(b.dataset.open);
  });
  on(root,'submit',e=>{ e.preventDefault(); e.stopPropagation(); reviewChanges(); });
  on(root,'input',update);
  on(root,'change',update);
  on(cancel,'click',()=>{
    if (['review','discard'].includes(active)) return show(back);
    for (const f of root.querySelectorAll('form')) f.reset();
    for (const el of root.querySelectorAll('input:not([form])')) if (!el.form) el.checked=el.defaultChecked;
    updatePolicy(form);
    show(active);
  });
  on(next,'click',()=>{
    if (busy) return;
    if (!dirty || active==='discard') return modal.close();
    if (active==='review') return apply();
    reviewChanges();
  });
  show(initial,false);
  find('.acNav [aria-current]')?.focus({preventScroll:true});
}
