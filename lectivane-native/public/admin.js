import { localeNames, localize, tr } from './locale.js';
import {button,serviceLogo,categoryName,dataId,esc,field,formatIcon,icon,pageTitle,select,sourceLabel,submit,targets,date} from './ui.js';

const step = (title, subtitle, glyph, action, id, alert=false) =>
  `<button type="button" class="adminStep ${alert?'attention':''}" data-action="${action}" ${dataId(id)}>
    <span>${icon(glyph,20)}</span><span><b>${esc(title)}</b><small>${esc(subtitle)}</small></span>${icon('ChevronRight',16)}</button>`;

export function pathSteps(s) {
  const active=s.services.filter(x=>x.config.enabled);
  const names=rows=>rows.map(x=>x.name).join(' · ') || tr('À configurer');
  const engines=active.filter(x=>['prowlarr','jackett','newznab','soulseek','webshare','gutenberg','librivox'].includes(x.id));
  const clients=active.filter(x=>['torrent','usenet','soulseek','webshare','irc'].includes(x.id));
  const libs=active.filter(x=>x.group==='Bibliothèques');
  const imports=s.destinations.filter(x=>x.enabled);
  return [
    [tr('Inventaire'),names(libs),'LibraryBig','libraries'],
    [tr('Fiches et jaquettes'),names(active.filter(x=>x.group==='Métadonnées')),'BookOpen','metadata'],
    [tr('Recherche de fichiers'),names(engines),'Search','sources'],
    [tr('Téléchargement'),clients.length?names(clients):tr('Client externe facultatif'),'Download','clients'],
    [tr('Classement et destinations'),imports.map(x=>targets[x.id]).join(' · ')||tr('Aucun import automatique'),'Folder','imports'],
    [tr('E-mail et liseuse'),s.mail.enabled?tr('Envoi activé'):tr('Envoi facultatif'),'Mail','access']
  ].map(([label,detail,glyph,tab])=>step(label,detail,glyph,'adminTab',tab)).join('');
}

export function overview(s) {
  const pending=s.requests.filter(r=>r.status==='pending').length;
  const failed=s.requests.filter(r=>r.status==='failed'||r.imports.some(i=>i.status==='failed')).length;
  const review=s.requests.filter(r=>r.status==='waiting'&&r.selection!=='searching').length;
  const issues=s.issues.filter(i=>i.status!=='resolved').length;
  const problems=s.services.filter(d=>d.config.enabled && d.problem && !d.syncing);
  const libraries=s.services.filter(d=>d.group==='Bibliothèques' && d.config.enabled);
  const next=libraries.filter(d=>d.nextSync).sort((a,b)=>a.nextSync-b.nextSync)[0];
  const alerts=[
    ...problems.map(d=>step(d.name,d.problem,'CircleAlert','service',d.id,true)),
    s.paused&&step(tr('Téléchargements en pause'),tr('Vérifier la file'),'Pause','scheduler','',true),
    failed&&step(tr('Échecs de transfert ou de livraison'),failed+tr(' à vérifier'),'CircleAlert','failedDeliveries','',true),
    pending&&step(tr('Demandes à valider'),pending+tr(' en attente'),'ClipboardList','adminQueue','pending'),
    review&&step(tr('Fichiers à choisir'),review+tr(' en attente'),'Search','adminQueue','waiting'),
    issues&&step(tr('Signalements ouverts'),issues+tr(' à traiter'),'CircleAlert','nav','issues')
  ].filter(Boolean);
  return pageTitle(tr('Administration'),button('simulate',tr('Simuler un parcours'),'ArrowRight','primary'))+
    localize`<div class="adminHome"><section class="adminSection"><h2>À traiter</h2>
      ${alerts.length?alerts.join(''):localize`<div class="adminClear">${icon('CircleCheck',20)} Aucune intervention en attente</div>`}
      <small>${next?tr('Prochain inventaire · ')+esc(next.name)+' · '+esc(date(next.nextSync)):libraries.length?tr('Aucun inventaire planifié pour le moment.'):tr('Aucune bibliothèque connectée.')}</small>
      </section><section class="adminSection"><h2>Serveur</h2>
      ${step(tr('Utilisateurs et droits'),s.users.filter(u=>u.enabled).length+tr(' comptes actifs'),'Users','nav','users')}
      ${step(tr('Connexions'),s.services.filter(d=>d.config.enabled).length+tr(' services activés'),'Link2','nav','services')}
      ${s.canSetInterfaceDefault?step(tr('Langue par défaut du serveur'),localeNames[s.defaultInterfaceLanguage || 'fr'],'Languages','interfaceDefault',''):''}
      ${s.discovery?step(tr('Accueil par défaut du serveur'),tr('À la une, rubriques et sources'),'LayoutGrid','defaultDiscovery',''):''}
      </section></div>
      <section class="adminSection adminPath"><h2>Du catalogue au lecteur</h2><p>Ouvrez une étape pour régler les services utilisés. La simulation vérifie vos choix sans transfert.</p>
      <div class="adminSteps">${pathSteps(s)}</div></section>`;
}

const examples={
  book:['Roman.epub','Roman'], manga:['Volume 01.cbz','Manga'], bd:['Album.cbr','Bande dessinée'],
  audio:['Lecture.m4b',''], review:['Archive.cbz','']
};
function simulationFields(s,user,editing) {
  return localize`<div class="fieldGrid">${select('user',tr('Compte'),Object.fromEntries(s.users.map(u=>[u.id,u.name+(u.enabled?'':tr(' · désactivé'))])),String(user||s.user.id),true)}
      ${select('source',tr('Source'),sourceLabel,'torrent',true)}</div>
    <div class="simExamples" role="group" aria-label="Exemples">${Object.keys(examples).map(k=>button('simulateExample',k==='review'?tr('CBZ sans genre'):categoryName[k],formatIcon[k],'',dataId(k))).join('')}</div>
    <div class="fieldGrid">${field('filename',tr('Nom du fichier'),'text',examples.book[0],(editing?'':'required ')+'maxlength="300"')}
      ${field('genre',tr('Genre de la fiche'),'text','Roman','maxlength="100"')}</div>
    <div data-manual-category ${s.classification?.enabled?'hidden':''}>${select('category',tr('Type choisi par le lecteur'),{'':tr('Par défaut'),book:tr('Livre numérique'),bd:tr('Bande dessinée'),manga:tr('Manga')},'')}</div>
    ${editing?button('simulateDraft',tr('Simuler sans envoi'),'ArrowRight'):submit(tr('Simuler sans envoi'),'ArrowRight')}
    <div role="status" id="routePreview"></div>`;
}
export function simulationForm(s,user) {
  return localize`<form data-form="simulate" class="simulation">
    <p>Vérifiez les règles enregistrées pour une nouvelle demande. Aucun fichier ne sera téléchargé ou envoyé.</p>
    ${simulationFields(s,user,false)}</form>`;
}
export function draftSimulation(s) {
  return localize`<details class="simulation"><summary>Simuler avant d’enregistrer</summary>
    <small>Choisissez un exemple ou saisissez un nom de fichier. La simulation utilise vos modifications et les droits du compte, sans transfert.</small>
    ${simulationFields(s,s.user.id,true)}</details>`;
}
export function simulationExample(form,id) {
  if(!Object.hasOwn(examples,id)) return;
  [form.elements.filename.value,form.elements.genre.value]=examples[id];
  if(form.elements.category) form.elements.category.value='';
}


const reasons={audio:tr('format audio'),genre:tr('genre de la fiche'),label:tr('nom du fichier'),cbz:tr('règle CBZ'),cbr:tr('règle CBR'),default:tr('règle par défaut'),archive:tr('archive sans genre'),conflict:tr('indices contradictoires'),manual:tr('choix manuel ou par défaut')};
export function previewResult(result,user,editing=false) {
  const {kind,reason,mode,daily,used,issues,targets:routes,skipped,mail,personal,device}=result;
  const blocked=issues.length>0;
  const status=mode==='deny'?tr('Format bloqué'):kind==='review'?tr('Type à confirmer par un administrateur'):mode==='auto'?tr('Automatique si le fichier est fiable'):tr('Validation par un administrateur');
  return localize`<section class="simResult"><h3>${icon(formatIcon[kind],18)} ${esc(categoryName[kind])} · ${esc(reasons[reason])}</h3>
    <p>${esc(status)}${daily?' · '+used+' / '+daily+tr(' demandes en 24 h'):''}</p>
    ${issues.map(msg=>`<p class="danger">${esc(msg)}</p>`).join('')}
    ${mode==='deny'||kind==='review'?'':`<h4>${blocked?tr('Destinations prévues si le blocage est levé'):tr('Après téléchargement')}</h4>
    ${routes.map(d=>`<p><b>${esc(d.label||targets[d.id])}</b> → ${esc(d.path)}${d.approval?tr(' · sur accord'):d.sync?'':tr(' · inventaire désactivé')}</p>`).join('')||localize('<p>Aucun import automatique.</p>')}
    ${skipped.map(v=>`<small>${esc(v)}</small>`).join('')}
    <p>${mail?tr('E-mail précoché'):personal?tr('E-mail sur demande'):tr('E-mail indisponible')}${device?tr(' · Liseuse configurée'):''}</p>`}
    <small>Simulation locale. La présence du titre, la langue, les droits sur le serveur distant, la taille et la compatibilité du fichier restent à vérifier.</small>
    ${editing?'':`<div class="simExamples">${button('policy',tr('Autorisations'),'ShieldCheck','link',dataId(user))}${button('adminTab',tr('Imports'),'Folder','link',dataId('imports'))}</div>`}
    </section>`;
}

export function targetOverview(s, rows=s.destinations.filter(d=>d.enabled)) {
  const rules=s.classification||{};
  const fallback=k=>!rules[k]||rules[k]==='review'?tr('À vérifier'):categoryName[rules[k]];
  const summary=rules.enabled ? tr('Sans genre identifié · CBZ → ')+fallback('cbz')+' · CBR → '+fallback('cbr')+'.'
    : tr('Les lecteurs peuvent choisir le type de leur demande.');
  const destination=(d,k)=>{
    if(!d.formats?.includes(k)) return tr('Aucun import');
    const r=d.routes?.[k]||{};
    if(r.mode==='folder') return r.folder;
    if(r.mode==='library') return r.pathLabel || (r.libraryId?tr('Bibliothèque ')+r.libraryId:tr('Destination à choisir'));
    return (d.mode==='folder'?d.folder:d.pathLabel) || tr('Par défaut');
  };
  return localize`<section class="routingCard">
    <span class="routingIcon">${icon('Folder',22)}</span>
    <div><h3>Classement et destinations <span class="status ${rules.enabled?'done':''}">${rules.enabled?tr('Classement automatique'):tr('Classement manuel')}</span></h3>
    <p>${esc(summary)} Le classement est commun à tous les serveurs.</p></div>
    ${rows.length?button('simulate',tr('Simuler un parcours'),'ArrowRight'):button('classification',tr('Configurer le classement'),'Settings2')}
    </section>`+rows.map(d=>`<section class="targetOverview">
      <div><h3>${serviceLogo(d.id)} ${esc(targets[d.id])} <span class="status ${d.enabled?'done':''}">${d.enabled?tr('Import actif'):tr('Import désactivé')}</span></h3>
        ${button('destination',tr('Classement et destinations'),'Settings2','primary',dataId(d.id))}</div>
      ${d.problem?`<p class="danger">${esc(d.problem)}</p>`:''}
      ${['book','manga','bd','audio'].filter(k=>d.id==='audiobookshelf'?k==='audio':k!=='audio'||!['kavita','komga'].includes(d.id)).map(k=>`<div><b>${icon(formatIcon[k],16)} ${categoryName[k]}</b><span>${d.formats?.includes(k)?`<button type="button" data-action="destination" ${dataId(d.id)}>${esc(destination(d,k))}</button>`:tr('Aucun import')}</span></div>`).join('')}
    </section>`).join('');
}
