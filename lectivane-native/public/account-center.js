import {tr} from './locale.js';
import {accountRole, avatar, button, dataId, esc, icon, policyPayload,
  select, serviceLogo, sourceLabel, updatePolicy} from './ui.js';

const categories = {book:tr('Livre'), audio:tr('Livre audio'), manga:tr('Manga'), bd:tr('BD')};
const modes = {request:tr('À valider'), auto:tr('Automatique'), deny:tr('Bloqué')};
const names = {
  home: [tr('Vue d’ensemble'),'LayoutGrid'], profile: [tr('Compte et rôle'),'UserRound'],
  requests: [tr('Demandes'),'BookOpen'], deposit: [tr('Dépôt dans Lectivane'),'BookPlus'],
  libraries: [tr('Bibliothèques'),'Library'], admin: [tr('Administration'),'ShieldCheck'],
  test: [tr('Tester les droits'),'ListChecks'], review: [tr('Vérifier les modifications'),'ListChecks'],
  discard: [tr('Abandonner les modifications ?'),'CircleAlert'],
};
const labels = {
  ...categories, ...sourceLabel, enabled:tr('Compte actif'), shelf:tr('Étagère personnelle'),
  language:tr('Langue à privilégier'), daily:tr('Demandes sur 24 h'), delivery:tr('Copies autorisées'),
  distantResults:tr('Résultats écartés'), quota:tr('Nombre maximal de serveurs'),
  directLibraryAdd:tr('Ajout direct de bibliothèques'), localIssues:tr('Signalements des comptes locaux'),
  address:tr('Adresse e-mail personnelle'), device:tr('Adresse de la liseuse (facultative)'), automatic:tr('Envoi automatique'),
};
const formats = exts => exts?.length ? exts.join(', ').toUpperCase() : tr('Aucun format autorisé');
const link = (key,label=names[key][0]) => `<button type="button" class="btn link" data-open="${key}">${esc(label)} ${icon('ArrowRight',16)}</button>`;

export function accountContext(s,id) {
  const c=s.community;
  const scoped=s.user.role==='manager';
  if (!scoped && !s.user.admin) return;
  const u=(scoped?c?.readers:s.users)?.find(user=>user.id===id);
  if (!u) return;
  const self=id===s.user.id;
  const admin=!scoped && !self && c?.admins?.find(a=>a.id===id);
  const grant=!scoped && !self && !!s.deposits?.grants;
  const libraries=admin ? c.servers.filter(lib=>lib.manager===id && lib.provider!=='plex') : [];
  const sections=['home','profile','requests'];
  if (grant) sections.push('deposit');
  if (admin) sections.push('libraries','admin');
  const role=accountRole(u);
  return {s,u,id,scoped,self,admin,grant,libraries,sections,role};
}

function canReceive(s,lib) {
  return lib.approved && s.community.applications.some(app=>app.id===lib.provider && app.imports);
}

function panes(ctx,fields) {
  const {s,id,sections,scoped,grant}=ctx;
  const body={
    profile:()=>fields.profile, requests:()=>fields.html,
    deposit:()=>fields.deposit, libraries:()=>fields.libraries, admin:()=>fields.administration,
  };
  const scenarios=Object.fromEntries(Object.entries(categories).map(([k,label])=>[k,tr('Demande')+' · '+label]));
  scenarios.shelf=labels.shelf;
  for (const lib of ctx.libraries) {
    if (canReceive(s,lib))
      scenarios['lib-'+lib.id]=tr('Copier les livres dans {nom}').replace('{nom}',()=>lib.label);
  }
  if (grant) for (const ext of s.deposits.formats) scenarios['ext-'+ext]=tr('Dépôt de livres')+' · '+ext.toUpperCase();
  const nav=sections.map(k=>`<button type="button" data-open="${k}" aria-controls="ac-${k}">${icon(names[k][1],18)}${names[k][0]}</button>`).join('');
  return `<div class="acBody"><nav class="acNav" aria-label="${tr('Gestion du compte')}">${nav}</nav>
    <div class="acMain">
      ${sections.map(k=>`<section id="ac-${k}" data-pane="${k}" hidden>
        <h3 tabindex="-1">${names[k][0]}</h3>${k==='home'?'<div class="acRows"></div>':body[k]()}</section>`).join('')}
      <section data-pane="test" hidden><h3 tabindex="-1">${names.test[0]}</h3>
        <small>${tr('Aperçu des réglages en cours. Les quotas et la disponibilité des sources restent à vérifier. Aucun transfert ne sera lancé.')}</small>
        ${select('scenario',tr('Action à tester'),scenarios,'book')}
        <div class="acResult" role="status"></div>
        ${scoped?'':`<div class="acSeparate">${button('simulate',tr('Simuler un parcours'),'ArrowRight','',dataId(id))}<small hidden>${tr('Enregistrez ou annulez vos modifications avant de continuer.')}</small></div>`}
      </section>
      <section data-pane="review" hidden><h3 tabindex="-1">${names.review[0]}</h3><div class="acDiff"></div></section>
      <section data-pane="discard" hidden><h3 tabindex="-1">${names.discard[0]}</h3>
        <p>${tr('Les modifications de toutes les rubriques seront perdues.')}</p></section>
    </div></div>
    <footer class="acBar"><span role="status"></span>
      <button type="button" class="btn" data-cancel></button><button type="button" class="btn primary" data-next></button></footer>`;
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
  const {sections,libraries,role,admin}=ctx;
  const {policy:p}=d;
  const blocked=Object.keys(categories).filter(k=>p[k]==='deny').map(k=>categories[k]);
  const permitted=Object.keys(categories).filter(k=>p[k]!=='deny').map(k=>categories[k]);
  const info={
    profile:[role,p.shelf?tr('Étagère activée'):tr('Étagère désactivée')].join(' · '),
    requests:[permitted.join(', '),blocked.length?tr('Bloqué')+' · '+blocked.join(', '):''].filter(Boolean).join('   /   '),
    deposit:formats(Object.keys(d.extensions||{}).filter(k=>d.extensions[k])),
    libraries:libraries.map(lib=>lib.label+' · '+(!lib.approved?tr('En attente de validation'):!canReceive(ctx.s,lib)?tr('Import indisponible'):d.libraries[lib.id]?tr('Copie autorisée'):tr('Copie non autorisée'))).join(' / ')||tr('Aucune bibliothèque connectée'),
    admin:admin?[(d.administration?.directLibraryAdd??admin.directLibraryAdd)?tr('Ajout direct'):tr('Validation du propriétaire'),
      tr('Connexions utilisées')+' · '+admin.used+' / '+(d.administration?.quota??admin.quota)].join(' · '):'',
  };
  return sections.slice(1).map(k=>`<button type="button" class="acRow" data-open="${k}">
    <span class="acMark">${icon(names[k][1],19)}</span><span>${names[k][0]}<small>${esc(info[k])}</small></span>${icon('ChevronRight',17)}</button>`).join('');
}

function review(root,ctx,changes) {
  const value=(key,v)=>{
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

export function previewRight(d,scenario) {
  if (d.enabled?.enabled===false) return [false,tr('Compte désactivé'),'profile'];
  if (scenario==='shelf') return [d.policy.shelf,d.policy.shelf?tr('Étagère activée'):tr('Étagère désactivée'),'profile'];
  if (scenario.startsWith('lib-')) {
    const enabled=d.libraries[scenario.slice(4)];
    return [enabled,enabled?tr('Copie autorisée'):tr('Copie non autorisée'),'libraries'];
  }
  if (scenario.startsWith('ext-')) {
    const ext=scenario.slice(4);
    if (!d.extensions?.[ext]) return [false,tr('Format non autorisé'),'deposit'];
    const types=['cbz','cbr'].includes(ext)?['bd','manga']:
      ['mp3','m4a','m4b','flac','ogg','opus','wav'].includes(ext)?['audio']:['book','bd','manga'];
    const allowed=types.filter(k=>d.policy[k]!=='deny').map(k=>categories[k]);
    return [!!allowed.length,allowed.join(', ')||tr('Toutes les catégories compatibles sont bloquées.'),allowed.length?'deposit':'requests'];
  }
  const mode=d.policy[scenario];
  return [mode!=='deny',modes[mode],'requests'];
}

export function openAccountCenter(state,id,initial,fields,{api,openDialog,modal,refresh,toast,report}) {
  const ctx=accountContext(state,id);
  if (!ctx || !!ctx.u.requestOnly!==fields.requestOnly ||
      !!ctx.admin!==!!fields.administration || ctx.grant!==!!fields.deposit) {
    modal.close();
    return refresh();
  }
  if(fields.libraryRows) ctx.libraries=fields.libraryRows;
  const {u,role}=ctx;
  openDialog(u.libraryLogin||u.name,panes(ctx,fields),true);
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
    if (active==='home') find('.acRows').innerHTML=overview(ctx,draft);
    if (active==='review') find('.acDiff').innerHTML=review(root,ctx,changes);
    if (active==='test') {
      const [ok,msg,pane]=previewRight(draft,find('[name=scenario]').value);
      find('.acResult').innerHTML=`<b>${icon(ok?'CircleCheck':'Lock',18)}${ok?tr('Autorisé'):tr('Bloqué')}</b>
        <p>${esc(msg)}</p>${link(pane)}`;
      find('.acResult').classList.toggle('allowed',ok);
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
    close,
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
