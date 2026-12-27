import { localize, tr } from './locale.js';
import {
  button, bytes, canSend, cover, dataId, date, deliveryState, empty, esc, mailSizeWarning, norm,
  formatIcon, formatName, formatEdition, icon, pageTitle, segments, sourceLabel, statusLabel, targets, permission, categoryName,
} from './ui.js';
import { languageNames } from './languages.js';
import { canMailLink } from './reader.js';

const inProgress = (r) => ['queued', 'running', 'waiting'].includes(r.status);
const verifying = (r) => r.imports.some(i=>['accepted','delivered'].includes(i.status));
const sending = (r) => r.imports.some(i=>['queued','running','deferred'].includes(i.status));
const deliveryFailed = (r) => r.imports.some(i=>i.status==='failed');
export function canKeepTorrentFile(state,r){
  if ((!state.user?.admin && !r?.managerReview) || !r || r.unassigned || r.filename || r.releasedAt || r.format!=='book' || r.category==='review' || sending(r)) return false;
  const own=r.managerReview && state.community?.resources?.find(g=>g.id===state.user.id && g.state==='active');
  const service=r.managerReview?{config:own?.torrent}:state.services?.find(s=>s.id==='torrent');
  if(!service?.config?.enabled) return false;
  const qb=service.config.client==='transmission'?service.alternative:service.config;
  if(!qb?.enabled || qb.retrieval==='folder') return false;
  return r.status==='done' ? r.external && r.tracked && r.source==='torrent' && r.torrentClient!=='transmission'
    : qb===service.config && (r.status==='pending'||r.status==='waiting'&&r.selection!=='searching'||r.status==='failed' && r.error?.startsWith('Torrent introuvable dans qBittorrent.')) &&
      !!(r.book.seriesNumber || /\b(?:tome|vol(?:ume)?|t)\.?\s*\d+/i.test(r.book.title));
}

const volume = name => Number(name.match(/\b(?:tome|vol(?:ume)?|t)\.?\s*0*(\d+)\b/i)?.[1]);
export function torrentChoiceForm(r,files){
  const keep=r.status==='done';
  const n=Number(r.book.seriesNumber)||volume(r.book.title);
  const title=norm(r.book.title.split(/\s*:\s*/).at(-1));
  const options=files.map(f=>{
    const same=volume(f.name)===n;
    const named=title.length>=4 && (' '+norm(f.name)+' ').includes(' '+title+' ');
    const rank=f.exact || named && same ? 3 : named ? 2 : same ? 1 : 0;
    const hint=rank===3?tr('Titre et numéro'):rank===2?tr('Vérifiez le numéro'):rank===1?tr('Vérifiez le titre'):'';
    return {...f,rank,hint};
  }).sort((a,b)=>b.rank-a.rank || a.name.localeCompare(b.name,'fr',{numeric:true}));
  return localize`<form data-form="keepTorrent" ${dataId(r.id)}>
    <div><strong>${esc(r.book.title)}</strong><small>${esc(r.book.author)}</small></div>
    <p>${keep?tr('Seul le fichier choisi sera conservé dans Lectivane. Vous pourrez ensuite relancer l’import.'):tr('Vérifiez le titre et le numéro avant de valider la demande. Les imports et l’envoi par mail suivront les réglages habituels.')} Le torrent restera intact.</p>
    ${files.length>5?localize('<label>Filtrer les fichiers<input type="search" data-file-filter autocomplete="off" placeholder="Titre ou numéro du tome" autofocus></label>'):''}
    <fieldset class="torrentChoices"><legend>${files.length} ${files.length>1 ? tr('fichiers') : tr('fichier')} dans qBittorrent</legend>
     ${options.map(f=>`<label class="torrentChoice"><input name="ref" value="${esc(f.ref)}" type="radio" required>
       <span>${esc(f.name)}<small>${esc([bytes(f.bytes),f.pack].filter(Boolean).join(' · '))}</small></span>
       ${f.hint?`<small class="${f.rank===3?'positive':''}">${f.hint}</small>`:''}</label>`).join('')}
     <small hidden data-no-files>Aucun fichier ne correspond au filtre.</small>
    </fieldset>
    <button type="submit" class="btn primary" disabled>${icon('Download',16)} ${keep?tr('Conserver dans Lectivane'):tr('Valider et récupérer ce tome')}</button>
    <small role="status"></small>
  </form>`;
}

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

export const requestCounts = (requests) => ({
  requests: requests.filter((r) => r.status === 'pending').length,
  queue: requests.filter(inProgress).length,
});

function matches(r, queue, tab) {
  if (queue && ['pending', 'rejected'].includes(r.status)) return false;
  if(tab==='waiting')return r.status==='waiting'&&r.selection!=='searching';
  if (!queue && r.status==='done') {
    if (tab==='active') return verifying(r) || sending(r);
    if (tab==='done') return !verifying(r) && !sending(r) && !deliveryFailed(r);
  }
  if (tab === 'all' || r.status === tab) return true;
  if (tab === 'accepted') return inProgress(r) || ['done', 'failed'].includes(r.status);
  if (tab === 'failed') return deliveryFailed(r);
  if (tab === 'active') return inProgress(r) || sending(r);
  return false;
}

// Keep the main decisions visible. All other commands retain the same
// permission checks and existing confirmation dialogs.
function actions(state, r, queue) {
  const { admin, id } = state.user;
  const recipient = admin ? state.users.find((u) => u.id === r.user_id) : state.mail;
  const pending = r.status === 'pending';
  const failed = r.status === 'failed';
  const waiting = r.status === 'waiting' || failed;
  const cancel = (r.status === 'waiting' && r.selection && r.user_id === id) ||
    (admin && (waiting || r.status === 'queued' ||
      (r.status === 'running' && ['web', 'webshare', 'irc'].includes(r.source))));
  const main = [], extra = [];
  const action = (key, label, glyph, style = '') => button(key, label, glyph, style, dataId(r.id));
  const add = (html) => (main.length < 2 ? main : extra).push(html);
  const kind=r.category||r.format;
  const mode=permission((admin ? recipient : state.policy)?.rules,kind);
  const classify=admin && r.format==='book' && (pending || waiting || r.status==='done' && (r.filename||r.external)) &&
    !r.imports.some(i=>!['failed','oversize'].includes(i.status));

  if(r.unassigned && pending){
    if(admin || r.managerReview) add(action('reject',tr('Refuser'),'X'));
    if(r.user_id===id) add(action('cancel',tr('Annuler'),'X'));
  }else if(r.managerReview && (pending||waiting)){
    if(canKeepTorrentFile(state,r)) add(action('pickTorrent',tr('Vérifier les intégrales'),'Search'));
    add(action('choose',r.proposal?tr('Examiner'):tr('Rechercher le fichier'),'Search','primary'));
    if(pending) extra.push(action('reject',tr('Refuser'),'X'));
    if(failed) extra.push(action('recover',tr('Reprendre le suivi'),'Link2'));
    if(waiting) extra.push(action('cancel',tr('Annuler la demande'),'CircleMinus'));
  }else if (r.existingCopy) {
    add(button('detail',tr('Voir le livre'),'BookOpen','',dataId(r.existingCopy.id)+` data-format="${r.format}"`));
    if (cancel || pending) extra.push(action('cancel',tr('Annuler la demande'),'CircleMinus'));
  } else if (classify && kind==='review') {
    if (pending) add(action('reject',tr('Refuser'),'X'));
    add(action('classify',tr('Classer'),'Folder','primary'));
    if (cancel) extra.push(action('cancel',tr('Annuler la demande'),'CircleMinus'));
  } else if (admin && r.book.provisional && (pending||waiting) && r.book.seriesId) {
    add(button('findVolume',tr('Rechercher la fiche'),'Search','primary',dataId(r.book.seriesId)+` data-number="${esc(r.book.seriesNumber)}" data-format="${r.format}"`));
    if(pending) extra.push(action('reject',tr('Refuser'),'X'));
    if(cancel) extra.push(action('cancel',tr('Annuler la demande'),'CircleMinus'));
    extra.push(action('choose',tr('Choisir la source'),'Search'));
  } else if (pending && admin) {
    if(canKeepTorrentFile(state,r)) add(action('pickTorrent',tr('Vérifier les intégrales'),'Search'));
    add(action('choose', r.proposal?tr('Examiner'):tr('Rechercher le fichier'), 'Search', 'primary'));
    (main.length<2?main:extra).push(action('reject', tr('Refuser'), 'X'));
  } else if (waiting && admin) {
    if (canKeepTorrentFile(state,r)) add(action('pickTorrent',r.packReview?tr('Vérifier le tome'):tr('Vérifier les intégrales'),'BookOpen',r.packReview?'primary':''));
    if (failed && r.source === 'torrent' && (r.torrentClient !== 'transmission' || r.tracked)) {
      add(action('recover', tr('Reprendre le suivi'), 'Link2'));
      extra.push(action('retry', tr('Réessayer'), 'RefreshCw'));
    } else if (failed) add(action('retry', tr('Réessayer'), 'RefreshCw'));
    if ((!state.community?.owner || r.user_id===id) && !r.book.provisional && r.selection === 'review' && mode === 'auto')
      (failed ? extra : main).push(action('reselect', tr('Relancer la recherche'), 'RefreshCw'));
    add(action('choose', tr('Choisir la source'), 'Download', r.packReview?'':'primary'));
    extra.push(action('complete', tr('Déjà obtenu'), 'CircleCheck'));
    if (cancel) extra.push(action('cancel', tr('Annuler la demande'), 'CircleMinus'));
  } else if (cancel || pending) {
    if (r.canChoose) add(action('choose',tr('Choisir un fichier'),'Search','primary'));
    add(action('cancel', tr('Annuler'), 'X'));
  }

  if(classify && kind!=='review' && !r.existingCopy) extra.push(action('classify',tr('Modifier le classement'),'Folder'));
  const blocked = mode==='deny' || kind==='review';
  if(!blocked && r.status==='done' && canKeepTorrentFile(state,r)) add(action('pickTorrent',tr('Choisir le fichier du tome'),'Download',deliveryFailed(r)?'primary':''));
  if (r.filename && (admin || r.user_id===id&&!blocked)) add(localize`<a href="/api/requests/${r.id}/file" class="btn" download>${icon('Download', 17)} Récupérer</a>`);
  if (!blocked && (admin||r.user_id===id) && (r.filename || r.external)) {
    const offerImport=admin && state.destinations.some(c=>canSend(c,r));
    if(offerImport && r.filename) add(action('sendFile',tr('Importer'),'ArrowUpRight'));
    const mail = r.imports.find((i) => i.target === 'email');
    if (state.mail.enabled && (recipient?.address || r.format==='book' && recipient?.device) && state.mail.formats.includes(r.format) &&
        !['queued', 'running'].includes(mail?.status))
      {
        const warning=mailSizeWarning(r.bytes,state.mail.maxMB);
        if (warning && r.filename && canMailLink(state.mail,recipient))
          add(action('emailBook',mail?.status==='linked'?tr('Renvoyer un lien'):tr('Envoyer un lien'),'Mail'));
        else if (warning)
          add(localize`<button class="btn" type="button" disabled aria-describedby="mailLimit-${r.id}">${icon('Mail',16)} Envoyer par mail</button>`);
        else add(action('emailBook', ['mailed','linked'].includes(mail?.status) ? tr('Renvoyer par mail') : tr('Envoyer par mail'), 'Mail'));
      }
    if (offerImport && !r.filename)
      add(action('sendFile', tr('Importer'), 'ArrowUpRight'));
  }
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
      const grim=item.target==='grimmory';
      const size=grim && /HTTP 413/.test(item.error);
      const help=admin && grim && (size || /HTTP 404/.test(item.error));
      const error=size && !item.error.includes('Mio') ? tr('Fichier trop volumineux (HTTP 413). Vérifiez la limite de Grimmory et du relais web ou utilisez une adresse d’import directe.')
        :grim && item.error==='HTTP 404' ? tr('Adresse de Grimmory introuvable (HTTP 404). Vérifiez la connexion avant de relancer l’import.')
        :r.filename && r.external && /Plusieurs livres|taille ou le nombre de fichiers/.test(item.error)
        ? tr('Le fichier est maintenant dans Lectivane. Relancez la livraison.') : item.error;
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
      !(email?.status==='linked' && r.filename && canMailLink(mail,recipient))) {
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

export function nextStep(r,state) {
  if(r.existingCopy) return tr('Déjà disponible · Ouvrez la fiche pour retrouver le tome.');
  if(r.status==='pending') return tr('En attente de validation par un administrateur.');
  if(r.status==='waiting') {
    if(r.packReview) return tr('Intégrale déjà téléchargée · Édition à vérifier avant de récupérer le tome.');
    if(r.selection==='searching') return state.paused?tr('File en pause · Un administrateur peut la réactiver.'):tr('Lectivane recherche une édition compatible.');
    return r.canChoose?tr('Vous pouvez examiner les fichiers proposés.'):tr('Un administrateur doit choisir le fichier.');
  }
  if(r.status==='queued') return state.paused?tr('En pause · Reprise par un administrateur.'):tr('Le transfert démarrera dès qu’une place se libérera.');
  if(r.status==='running') return tr('Téléchargement en cours · Lectivane suit le transfert.');
  if(r.status==='failed') return tr('Un administrateur doit vérifier le transfert avant de le relancer.');
  if(r.releasedAt && !r.filename) return tr('Copie locale retirée après vérification en bibliothèque.');
  if(r.status==='done' && deliveryFailed(r)) return r.filename?tr('Copie disponible dans Lectivane · Vérifiez la livraison en échec.'):
    tr('Transfert terminé · Vérifiez la livraison en échec.');
  if(r.status==='done'&&!r.imports.length) return r.filename?tr('Copie disponible dans Lectivane.'):r.external?tr('Transfert terminé chez le client de téléchargement.'):tr('Demande marquée comme obtenue.');
  return '';
}

// A completed transfer and a confirmed copy in a catalogue are distinct.
function progressSteps(r) {
  const done=r.status==='done';
  if (r.existingCopy || ['cancelled','rejected'].includes(r.status) || done && !r.filename && !r.external && !r.imports.length) return '';
  const steps=[[tr('Demande'),r.status!=='pending'],[tr('Transfert'),done]];
  const libraries=r.imports.filter(i=>i.target!=='email'&&i.status!=='declined');
  if(libraries.length)steps.push([tr('Bibliothèque'),libraries.every(i=>['present','confirmed'].includes(i.status))]);
  const mail=r.imports.find(i=>i.target==='email');
  if(mail?.status!=='oversize' && (mail||r.mailWanted&&!done))steps.push(['E-mail',['mailed','linked'].includes(mail?.status)]);
  const current=steps.findIndex(([,complete])=>!complete);
  return localize`<ol class="requestSteps" aria-label="Suivi de la demande">${steps.map(([label,complete],i)=>{
    return `<li ${complete?'class="passed"':i===current?'aria-current="step"':''}>${complete?icon('CircleCheck',14):''}${label}</li>`;
  }).join('')}</ol>`;
}

function requestCard(state, r, queue) {
  const book = r.book;
  const edition=formatEdition(book,r.format);
  const reference=[edition.publisher,edition.year,edition.isbn && 'ISBN '+edition.isbn].filter(Boolean).join(' · ');
  const { badges, notices } = deliveries(r,state);
  const unassigned=r.unassigned && r.status==='pending';
  const step = unassigned?tr('La demande est enregistrée. Aucun service de téléchargement n’est actif pour ce compte.'):nextStep(r,state);
  const detail = `data-action="detail" ${dataId(book.id)} data-format="${r.format}"`;
  const status = unassigned ? tr('En attente de prise en charge') : r.selection === 'searching'
    ? (state.paused ? tr('Recherche en pause') : tr('Recherche automatique'))
    : r.status==='done' && deliveryFailed(r) ? tr('Livraison en échec')
    : r.status==='done' && verifying(r) ? tr('Présence à confirmer')
    : r.status==='done' && r.imports.some(i=>i.status==='deferred') ? tr('Import en attente')
    : r.status==='done' && sending(r) ? tr('Livraison en cours')
    : statusLabel[r.status];
  const tone=r.status!=='done' ? r.status : deliveryFailed(r)?'failed':verifying(r)||sending(r)?'waiting':'done';
  const info = [edition.author, languageNames[r.language], (state.user.admin || r.managerReview) && r.name, date(r.created)].filter(Boolean);
  const mailRequested = r.mailWanted && !r.imports.some((i) => i.target === 'email') &&
    ['pending', 'waiting', 'queued', 'running'].includes(r.status);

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
        ${mailRequested ? localize`<p>${icon('Mail', 14)} Envoi par mail demandé</p>` : ''}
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
  const counts = queue ? {} : { pending: requestCounts(state.requests).requests };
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
