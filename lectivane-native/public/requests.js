import { localize, tr } from './locale.js';
import {
  button, bytes, cover, dataId, date, deliveryState, empty, esc, mailSizeWarning, norm,
  formatIcon, formatName, formatEdition, icon, pageTitle, segments, sourceLabel, statusLabel, targets, categoryName,
} from './ui.js';
import { languageNames } from './languages.js';

export function filterTorrentChoices(form) {
  const words=norm(form.querySelector('[data-file-filter]')?.value).split(' ');
  let found=false,checked=false;
  for(const item of form.querySelectorAll('.torrentChoice')){
    const name=norm(item.querySelector('span').textContent);
    item.hidden=!words.every(word=>name.includes(word));
    const input=item.querySelector('input');
    if(item.hidden) input.checked=false;
    found ||= !item.hidden;
    checked ||= input.checked;
  }
  form.querySelector('[data-no-files]').hidden=found;
  form.querySelector('[type=submit]').disabled=!checked || form.getAttribute('aria-busy')==='true';
}

function matches(r, queue, tab) {
  if (queue && ['pending','rejected'].includes(r.status)) return false;
  if (tab==='all') return true;
  if (queue && r.status==='done') {
    if (tab==='done') return true;
    if (tab==='active') return r.tabs?.includes('transferring');
  }
  return r.tabs?.includes(tab) ?? r.status===tab;
}

// Only known commands can produce buttons. The order and priority come
// from the same authorized request in both full and live updates.
const commands={
  reject:['reject',tr('Refuser'),'X'],
  cancel:['cancel',tr('Annuler'),'X'],
  cancelRequest:['cancel',tr('Annuler la demande'),'CircleMinus'],
  checkPack:['pickTorrent',tr('Vérifier les intégrales'),'Search'],
  search:['choose',tr('Rechercher le fichier'),'Search','primary'],
  examine:['choose',tr('Examiner'),'Search','primary'],
  recover:['recover',tr('Reprendre le suivi'),'Link2'],
  classify:['classify',tr('Classer'),'Folder','primary'],
  source:['choose',tr('Choisir la source'),'Search'],
  checkVolume:['pickTorrent',tr('Vérifier le tome'),'BookOpen','primary'],
  checkFiles:['pickTorrent',tr('Vérifier les intégrales'),'BookOpen'],
  retry:['retry',tr('Réessayer'),'RefreshCw'],
  reselect:['reselect',tr('Relancer la recherche'),'RefreshCw'],
  alternateSource:['choose',tr('Choisir la source'),'Download'],
  chooseSource:['choose',tr('Choisir la source'),'Download','primary'],
  complete:['complete',tr('Déjà obtenu'),'CircleCheck'],
  selectFile:['choose',tr('Choisir un fichier'),'Search','primary'],
  reclassify:['classify',tr('Modifier le classement'),'Folder'],
  replaceVolume:['pickTorrent',tr('Choisir le fichier du tome'),'Download','primary'],
  selectVolume:['pickTorrent',tr('Choisir le fichier du tome'),'Download'],
};

function actions(state, r, queue) {
  const recipient = state.user.admin ? state.users.find((u) => u.id === r.user_id) : state.mail;
  const main = [], extra = [];
  const action = (key, label, glyph, style = '') => button(key, label, glyph, style, dataId(r.id));
  const add = (html) => (main.length < 2 ? main : extra).push(html);
  const command = name => {
    if(name==='findVolume')return button('findVolume',tr('Rechercher la fiche'),'Search','primary',dataId(r.book.seriesId)+` data-number="${esc(r.book.seriesNumber)}" data-format="${r.format}"`);
    return Object.hasOwn(commands,name)?action(...commands[name]):'';
  };
  if(r.existingCopy && !r.menu?.priority){
    add(button('detail',tr('Voir le livre'),'BookOpen','',dataId(r.existingCopy.id)+` data-format="${r.format}"`));
    if(r.canCancel) extra.push(command('cancelRequest'));
  }else{
    for(const name of r.menu?.main||[]) add(command(name));
    for(const name of r.menu?.more||[]) if(name!=='reclassify'||!r.existingCopy) extra.push(command(name));
  }
  if (r.canDownload) add(localize`<a href="/api/requests/${r.id}/file" class="btn" download>${icon('Download', 17)} Récupérer</a>`);
  const offerImport=!!r.sendTargets?.length;
  if (offerImport && r.filename) add(action('sendFile',tr('Importer'),'ArrowUpRight'));
  if (r.canMail) {
    const mail = r.imports.find((i) => i.target === 'email');
    const warning=mailSizeWarning(r.bytes,state.mail.maxMB);
    if (warning && r.filename && recipient?.mailLink)
      add(action('emailBook',mail?.status==='linked'?tr('Renvoyer un lien'):tr('Envoyer un lien'),'Mail'));
    else if (warning)
      add(localize`<button class="btn" type="button" disabled aria-describedby="mailLimit-${r.id}">${icon('Mail',16)} Envoyer par mail</button>`);
    else add(action('emailBook', ['mailed','linked'].includes(mail?.status) ? tr('Renvoyer par mail') : tr('Envoyer par mail'), 'Mail'));
  }
  if (offerImport && !r.filename) add(action('sendFile',tr('Importer'),'ArrowUpRight'));
  if (r.status==='cancelled' && r.canDelete)
    add(action('deleteRequest', tr('Supprimer'), 'Trash2', 'removeRequest'));
  else if (!queue && r.canDelete)
    extra.push(action('deleteRequest', tr('Supprimer la demande'), 'Trash2', 'removeRequest'));
  if (!main.length && !extra.length) return '';

  const label = esc(tr('Autres actions pour « ') + r.book.title + ' » (' + formatName[r.format] + ')');
  return `<div class="taskControls">${main.join('')}
    ${extra.length ? localize`<details name="taskActions" class="taskMore">
      <summary title="Autres actions" aria-label="${label}">${icon('Ellipsis', 20)}</summary>
      <div class="taskOptions">${extra.join('')}</div>
    </details>` : ''}
  </div>`;
}

function notice(text, kind, command = '') {
  const glyph = kind === 'waiting' ? 'Clock' : kind === 'reason' ? 'Info' : 'CircleAlert';
  return `<div class="taskNotice ${kind}">${icon(glyph, 17)}<span>${esc(text)}</span>${command}</div>`;
}

function deliveries(r, {user:{admin}, inventories, mail, users}) {
  const badges = [], notices = [];
  const recipient = admin ? users.find(u=>u.id===r.user_id) : mail;
  const email=r.imports.find(i=>i.target==='email');
  const oversized = mail?.enabled && mail.formats.includes(r.format) && mailSizeWarning(r.bytes,mail.maxMB);
  for (const item of r.imports) {
    if(item.target==='email' && item.status==='oversize') continue;
    const { label, hint, tone } = deliveryState(item);
    const sync=inventories?.[item.target];
    const attributes=dataId(r.id)+` data-target="${esc(item.target)}"`;
    if(item.status==='deferred'){
      const when=sync?.nextSync?tr(' Prochaine vérification le ')+date(sync.nextSync)+'.':'';
      notices.push(notice(label+tr('. Lectivane vérifiera si le titre est déjà présent avant de l’envoyer.')+when,'waiting',
        admin&&!item.target.includes('-')?button('cancelDeferred',tr('Annuler la reprise'),'X','',attributes):''));
      continue;
    }
    if (tone === 'failed') {
      const help=admin && item.importHelp;
      const error=item.problem==='tooLarge' ? tr('Fichier trop volumineux (HTTP 413). Vérifiez la limite de Grimmory et du relais web ou utilisez une adresse d’import directe.')
        :item.problem==='notFound' ? tr('Adresse de Grimmory introuvable (HTTP 404). Vérifiez la connexion avant de relancer l’import.')
        :item.problem==='retryLocal' ? tr('Le fichier est maintenant dans Lectivane. Relancez la livraison.') : item.error;
      const retry=admin && !item.target.includes('-') && r.filename && sync?.failed && item.target!=='email';
      notices.push(notice(label + (error ? ' · ' + error : ''), 'error',
        help ? button('destination',tr('Réglages d’import'),'Settings2','',dataId('grimmory')+' data-import-help="1"') :
        retry ? button('deferImport',tr('Réessayer après synchronisation'),'Clock','',attributes) : ''));
      continue;
    }
    const glyph = tone === 'done' ? 'CircleCheck' : 'Clock';
    badges.push(`<span class="importState ${esc(tone)}"${hint ? ` title="${esc(hint)}"` : ''}>${icon(glyph, 15)}${esc(label)}</span>`);
    if (item.status === 'accepted' || item.status === 'delivered') {
      const rescan = admin && item.target === 'grimmory' && item.status === 'accepted';
      const next=sync?.syncing?tr('Synchronisation en cours'):sync?.nextSync?tr('Prochaine vérification prévue le ')+date(sync.nextSync):tr('Un administrateur peut vérifier le catalogue');
      const text = (item.warning || tr('Présence à confirmer dans le catalogue ') + (targets[item.target] || tr('de la bibliothèque')))+
        ' · '+(sync?.failed?tr('Dernier inventaire en échec · '):'')+next+tr('. Le fichier ne sera pas renvoyé.');
      notices.push(notice(text, item.warning ? 'error' : 'waiting',
        rescan ? button('scanGrimmory', tr('Actualiser Grimmory'), 'RefreshCw', '', dataId(r.id)) : ''));
    }
  }
  if (email?.status==='oversize' || oversized && (recipient?.address || r.format==='book' && recipient?.device) &&
      r.status==='done' && (r.filename || r.external) && !['queued','running'].includes(email?.status) &&
      !(email?.status==='linked' && r.filename && recipient?.mailLink)) {
    const info=oversized ? localize`${bytes(r.bytes)} · Pièce jointe limitée à ${mail.maxMB} Mio` : tr('Pièce jointe trop grande');
    const label=email?.status==='oversize'?tr('Mail non envoyé · '):'';
    badges.push(`<small class="mailLimit" id="mailLimit-${r.id}">${icon('Mail',15)}${esc(label+info)}</small>`);
  }
  if (r.error || r.reason) notices.push(notice(r.reason || r.error, r.reason ? 'reason' : 'error'));
  return {
    badges: badges.length ? `<div class="deliveries">${badges.join('')}</div>` : '',
    notices: notices.join(''),
  };
}

const hints = {
  pending:tr('En attente de validation par un administrateur.'),
  unassigned:tr('La demande est enregistrée. Aucun service de téléchargement n’est actif pour ce compte.'),
  pack:tr('Intégrale déjà téléchargée · Édition à vérifier avant de récupérer le tome.'),
  searching:tr('Lectivane recherche une édition compatible.'),
  choose:tr('Vous pouvez examiner les fichiers proposés.'),
  waiting:tr('Un administrateur doit choisir le fichier.'),
  queued:tr('Le transfert démarrera dès qu’une place se libérera.'),
  running:tr('Téléchargement en cours · Lectivane suit le transfert.'),
  failed:tr('Un administrateur doit vérifier le transfert avant de le relancer.'),
  local:tr('Copie disponible dans Lectivane.'),
  external:tr('Transfert terminé chez le client de téléchargement.'),
  obtained:tr('Demande marquée comme obtenue.'),
};
const phaseLabels = {
  unassigned:tr('En attente de prise en charge'),
  deliveryFailed:tr('Livraison en échec'),
  verifying:tr('Présence à confirmer'),
  deferred:tr('Import en attente'),
  sending:tr('Livraison en cours'),
};
function nextStep(r,paused) {
  if (paused && r.phase==='searching') return tr('File en pause · Un administrateur peut la réactiver.');
  if (paused && r.status==='queued') return tr('En pause · Reprise par un administrateur.');
  if (r.releasedAt && !r.filename) return tr('Copie locale retirée après vérification en bibliothèque.');
  if (r.phase==='deliveryFailed') return r.filename?tr('Copie disponible dans Lectivane · Vérifiez la livraison en échec.'):
    tr('Transfert terminé · Vérifiez la livraison en échec.');
  return hints[r.phase||r.status] || '';
}

const stepLabels={request:tr('Demande'),transfer:tr('Transfert'),library:tr('Bibliothèque'),mail:'E-mail'};
function progressSteps(r) {
  if (r.existingCopy || !r.steps) return '';
  const steps=Object.entries(stepLabels).filter(([id])=>id in r.steps).map(([id,label])=>[label,r.steps[id]]);
  const current=steps.findIndex(([,complete])=>!complete);
  return localize`<ol class="requestSteps" aria-label="Suivi de la demande">${steps.map(([label,complete],i)=>{
    return `<li ${complete?'class="passed"':i===current?'aria-current="step"':''}>${complete?icon('CircleCheck',14):''}${label}</li>`;
  }).join('')}</ol>`;
}

function requestCard(state, r, queue) {
  const book = r.book;
  const copy = state.requestCopies?.[r.format+':'+book.id];
  if (copy && ['waiting','pending','failed'].includes(r.status)) r = {...r, existingCopy:copy};
  const edition=formatEdition(book,r.format);
  const reference=[edition.publisher,edition.year,edition.isbn && 'ISBN '+edition.isbn].filter(Boolean).join(' · ');
  const { badges, notices } = deliveries(r,state);
  const step = nextStep(r,state.paused);
  const detail = `data-action="detail" ${dataId(book.id)} data-format="${r.format}"`;
  const status = r.phase==='searching' ? (state.paused ? tr('Recherche en pause') : tr('Recherche automatique'))
    : phaseLabels[r.phase] || statusLabel[r.status];
  const tone=r.phase==='deliveryFailed'?'failed':r.status==='done' && phaseLabels[r.phase]?'waiting':r.status;
  const info = [edition.author, languageNames[r.language], (state.user.admin || r.managerReview) && r.name, date(r.created)].filter(Boolean);

  return `<article class="row task" data-task="${r.id}" tabindex="-1">
    <div class="taskMain">
      <button class="thumb" ${detail} aria-label="Fiche de ${esc(edition.title)}">${cover(book, r.format)}</button>
      <div class="taskInfo">
        <div class="line"><span class="status ${esc(tone)}">${esc(status)}</span>
          <small>${icon(formatIcon[r.category||r.format], 14)} ${categoryName[r.category||r.format]}${r.source ? ' · ' + ({ transmission: 'Transmission', qbittorrent: 'qBittorrent' }[r.torrentClient] || sourceLabel[r.source]) : ''}</small>
        </div>
        <button class="booklink" ${detail}>${esc(edition.title)}</button>
        <p>${esc(info.join(' · '))}</p>
        ${reference && !queue && (r.status==='pending'||r.status==='waiting') ? `<small>${esc(reference)}</small>` : ''}
        ${!state.user.admin?progressSteps(r):''}
        ${step && r.category!=='review' && !r.existingCopy?`<p class="stepInfo">${esc(step)}</p>`:''}
        ${r.category==='review' && !['cancelled','rejected'].includes(r.status)?localize('<p>Un administrateur doit confirmer le type de livre avant de poursuivre.</p>'):''}
        ${r.note ? `<p>« ${esc(r.note)} »</p>` : ''}
        ${r.mailRequested ? localize`<p>${icon('Mail', 14)} Envoi par mail demandé</p>` : ''}
        ${r.proposal ? localize`<p>Fichier proposé · ${esc(r.proposal)}</p>` : ''}
        ${r.chosenLabel ? localize`<p>Fichier choisi · ${esc(r.chosenLabel)}</p>` : ''}
        ${r.existingCopy ? localize`<p><span class="status done">${icon('CircleCheck',15)} Déjà en bibliothèque · ${esc(r.existingCopy.title)}</span></p>` : r.selectionLabel && !r.packReview ? `<p>${r.selection === 'selected' ? tr('Sélection automatique · ') : ''}${esc(r.selectionLabel)}</p>` : ''}
        ${r.status === 'running' ? localize`<div class="line"><progress aria-label="Progression" max="100" ${r.progress ? `value="${r.progress}"` : ''}></progress><small>${r.progress ? r.progress + ' %' : ''} ${bytes(r.bytes)}</small></div>` : ''}
      </div>
      ${badges}
      ${actions(state, r, queue)}
    </div>
    ${notices}
  </article>`;
}

export function requestsView(state, queue, tab) {
  const admin = state.user.admin;
  const controls = !admin
    ? {all:tr('Toutes'),pending:tr('À valider'),active:tr('En cours'),failed:tr('Échecs'),done:tr('Terminées'),rejected:tr('Refusées'),cancelled:tr('Annulées')}
    : queue
    ? { all: tr('Tous'), active: tr('En cours'), failed: tr('Échecs'), done: tr('Terminés'), cancelled:tr('Annulés') }
    : { all: tr('Toutes'), pending: tr('À valider'), waiting:tr('Fichier à choisir'), accepted: tr('Approuvées'), rejected: tr('Refusées'), cancelled: tr('Annulées') };
  const counts = queue ? {} : { pending: state.requestTotals?.pending };
  const list = state.requests.filter((r) => matches(r, queue, tab));
  const header = pageTitle(
    queue ? tr('Téléchargements') : admin ? tr('Demandes') : tr('Mes demandes'),
    queue
      ? localize`<div class="actions"><span class="live"><i></i> En direct</span>${admin ? button('scheduler', tr('Réglages de la file'), 'SlidersHorizontal') : ''}</div>`
      : button('manual', tr('Nouvelle demande'), 'Plus', 'primary')
  );
  return header +
    (queue && state.paused
      ? localize`<p class="notice">${icon('Pause', 14)} Les nouveaux transferts sont en pause. Le suivi et les imports continuent.</p>` : '') +
    segments('tab', controls, tab, {}, counts) +
    (list.length
      ? `<div class="rows taskList">${list.map((r) => requestCard(state, r, queue)).join('')}</div>`
      : empty(queue ? 'Download' : 'ClipboardList', queue ? tr('La file est vide') : tr('Aucune demande'),
          tab !== 'all' ? tr('Aucun élément pour ce filtre.') : queue
            ? tr('Les demandes approuvées apparaîtront ici.')
            : tr('Recherchez un titre puis ouvrez sa fiche pour le demander.'),
          button('nav', tr('Découvrir'), 'Compass', '', dataId('home'))));
}
