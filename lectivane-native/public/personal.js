import { localeNames, localize, tr, uiLocale } from './locale.js';
import { issueStatus } from './issues.js';
import { addressFields } from './reader.js';
import { roleName } from './community.js';
import {
  $,
  esc,
  icon,
  avatar,
  portraits,
  hasPhoto,
  button,
  field,
  select,
  submit,
  formatName,
  printNames,
  permission,
  modeSummary,
  cover,
  formatIcon,
  statusLabel,
  dataId,
  segments,
  deliveryState,
} from './ui.js';
import { languageSelect } from './discovery.js';
const palettes = {
  sunset: tr('Soleil couchant'),
  ocean: tr('Océan'),
  forest: tr('Forêt'),
  violet: tr('Lavande'),
  berry: tr('Framboise'),
};
const fmtDay = new Intl.DateTimeFormat(uiLocale, {
  weekday: 'long',
  day: 'numeric',
  month: 'long',
  year: 'numeric',
});
const fmtHour = new Intl.DateTimeFormat(uiLocale, { hour: '2-digit', minute: '2-digit' });

export function profileHead(s) {
  const p = s.profile || {},
    u = s.user;
  return localize`<div class="identityCard">${avatar({ ...u, ...p })}<div><h3>${esc(p.displayName || u.name)}</h3>
 <small>${roleName(u)}${p.displayName ? ' · ' + esc(u.name) : ''}</small></div></div>
 <div class="profileStats"><span><b>${s.favorites.length}</b>Favoris</span><span><b>${s.requests.filter((r) => r.user_id === u.id).length}</b>Demandes</span>
 <span><b>${s.requests.filter((r) => r.user_id === u.id && r.status === 'done').length}</b>Terminées</span></div>
 <small>${esc(modeSummary(s.policy.rules))}</small>`;
}
export function accountRemovalReason(s) {
  const u = s.user;
  if (u.libraryProvider || u.oidcManaged || u.proxy)
    return tr('Ce compte est géré par votre administrateur. Contactez-le pour demander le retrait de votre accès à Lectivane.');
  if (u.role === 'owner') return tr('Le compte propriétaire est lié à cette instance. Il ne peut pas être supprimé depuis le profil.');
  if (u.oidcSession) return tr('Pour supprimer votre compte local, reconnectez-vous avec votre mot de passe Lectivane.');
  if (u.admin && !s.users?.some(v => v.id !== u.id && v.enabled && v.admin && !v.libraryProvider && !v.oidcManaged))
    return tr('Vous êtes le dernier administrateur local actif. Ajoutez un autre administrateur avant de supprimer votre compte.');
  return '';
}

export function accountRemoval(s) {
  const reason = accountRemovalReason(s);
  return `<div class="accountRemoval">${reason ? `<small>${esc(reason)}</small>` : button('closeAccount',tr('Supprimer mon compte'),'Trash2','ghost danger')}</div>`;
}

export function removalForm(s) {
  if (accountRemovalReason(s)) return accountRemoval(s);
  return localize`<form data-form="deleteAccount" class="stack">
    <p>La suppression du compte <strong>${esc(s.user.name)}</strong> est définitive. Toutes vos sessions seront fermées.</p>
    <p>Vos adresses, favoris, lectures et alertes seront effacés. Les demandes en attente seront annulées. Les livres partagés resteront accessibles. Les demandes et signalements conservés ne porteront plus votre nom.</p>
    ${s.user.role==='manager' ? localize('<p>Les connexions seront retirées et les lecteurs importés perdront leur accès. Les fichiers distants resteront en place.</p>') : ''}
    ${field('current',tr('Mot de passe actuel'),'password','','autocomplete="current-password" maxlength="256" required')}
    <label class="check"><input type="checkbox" name="confirm" required> Je confirme la suppression définitive de mon compte.</label>
    <button class="btn" type="submit">${icon('Trash2',18)} Supprimer définitivement</button>
    ${button('profile',tr('Annuler'))}
  </form>`;
}

export function personalForm(s) {
  const p = s.profile;
  const different = p.displayName && p.displayName !== s.user.name;
  const choices={book:printNames.book,audio:formatName.audio,manga:printNames.manga,bd:printNames.bd};
  const allowed=Object.fromEntries(Object.entries(choices).filter(([id])=>permission(s.policy?.rules,id)!=='deny'));
  return localize`<form data-form="profile">
 <div class="identityCard" id="identityPreview">${avatar({ ...s.user, ...p })}<div><h3>${esc(p.displayName || s.user.name)}</h3><small>${p.canRename ? esc(tr('Identifiant de connexion')) + ' · <b>' + esc(s.user.name) + '</b>' : tr('Aperçu de votre profil')}</small></div></div>
 ${avatarPicker(p)}
 ${field('displayName', tr('Nom affiché'), 'text', p.displayName, 'maxlength="48" autocomplete="nickname" placeholder="' + esc(s.user.name) + '"')}
 <small>${tr('Par défaut, modifier ce nom ne change pas votre identifiant de connexion.')}</small>
 ${p.canRename ? `<div class="profileLogin" ${different ? '' : 'hidden'}>
   <label class="check"><input name="useDisplayForLogin" type="checkbox"> ${tr('Utiliser aussi ce nom pour me connecter')}</label>
   <div data-login-confirm hidden>
     <small>${tr('Votre ancien identifiant sera remplacé et vos autres sessions seront fermées.')}</small>
     ${field('current', tr('Mot de passe actuel'), 'password', '', 'required disabled maxlength="256" autocomplete="current-password"')}
   </div>
 </div>` : ''}
  ${select('interfaceLanguage',tr('Langue de l’interface'),{'': tr('Suivre la langue du serveur')+' · '+localeNames[s.defaultInterfaceLanguage || 'fr'], ...localeNames},p.interfaceLanguage || '')}
 <div class="profileDelivery">
   <h3>${icon('Mail',18)} Recevoir mes livres par mail</h3>
   ${addressFields(s.mail)}
   <label class="check"><input name="automatic" type="checkbox" ${s.mail?.automatic?'checked':''} ${s.mail?.address||s.mail?.device?'':'disabled'}> Précocher l’envoi par mail pour mes nouvelles demandes</label>
   <small>${s.mail?.enabled ? tr('Vous pourrez modifier ce choix à chaque demande. Laissez le champ vide pour retirer votre adresse.') : tr('Vous pouvez enregistrer votre adresse dès maintenant. L’administrateur doit encore activer l’envoi par mail.')}</small>
 </div>
 <div class="fieldGrid">${select('theme', tr('Apparence'), { device: tr('Suivre le système'), light: tr('Clair'), dark: tr('Sombre') }, p.theme)}
 ${select('format', tr('Format à l’ouverture'), { all: tr('Tous les formats'), ...allowed }, Object.hasOwn(allowed,p.format)?p.format:'all')}</div>
 <small>${Object.keys(allowed).length?tr('Choisissez le filtre utilisé à l’ouverture de la découverte et des recherches. Seuls les formats que vous pouvez demander sont proposés.'):tr('Votre compte peut consulter le catalogue. Les demandes sont désactivées pour tous les formats.')}</small>
 ${languageSelect(s.discovery?.language || 'any')}
 <small>La langue s’applique aux recherches et à la découverte. Tous les livres de votre bibliothèque restent consultables.</small>
 ${submit(tr('Enregistrer mon profil'), 'Check')}</form>`;
}
const photos=new WeakMap();
function avatarPicker(p) {
  const classic=Object.hasOwn(portraits,p.avatar);
  const saved=hasPhoto(p.avatar)?p.avatar:'';
  const active=saved?'photo':classic?'classic':'initials';
  const modes={initials:tr('Initiales'),classic:tr('Portraits'),photo:tr('Ma photo')};
  const hide=mode=>active===mode?'':'hidden disabled';
  return `<fieldset class="avatarPicker" data-saved="${saved}">
    <legend>${tr('Avatar')}</legend>
    <div class="avatarModes">${Object.entries(modes).map(([v,name])=>`<label><input type="radio" name="avatarMode" value="${v}" ${active===v?'checked':''}><span>${esc(name)}</span></label>`).join('')}</div>
    <fieldset class="palette" data-mode="initials" ${hide('initials')}><legend>${tr('Couleur de l’avatar')}</legend>
      ${Object.entries(palettes).map(([v,name])=>`<label class="tone-${v}" title="${esc(name)}"><input type="radio" name="color" aria-label="${esc(name)}" value="${v}" ${(p.color||'sunset')===v?'checked':''}><span>${icon('Check',18)}</span></label>`).join('')}
    </fieldset>
    <fieldset class="portraitGrid" data-mode="classic" ${hide('classic')}><legend>${tr('Choisir un personnage')}</legend>
      ${Object.entries(portraits).map(([v,name])=>`<label title="${esc(name)}"><input type="radio" name="portrait" value="${v}" aria-label="${esc(name)}" ${(classic?p.avatar:'alice')===v?'checked':''}>${avatar({avatar:v})}</label>`).join('')}
      <small aria-live="polite">${esc(portraits[classic?p.avatar:'alice'])}</small>
    </fieldset>
    <fieldset class="avatarUpload" data-mode="photo" ${hide('photo')}>
      <legend>${tr('Photo de profil')}</legend>
      <input type="file" accept="image/jpeg,image/png,image/webp" aria-label="${tr('Choisir une photo')}" aria-describedby="photoHint" ${saved?'':'required'}>
      <small id="photoHint">${tr('JPEG, PNG ou WebP, 8 Mo maximum. Seule la vignette recadrée au centre est enregistrée. Elle est visible par les personnes qui gèrent votre compte.')}</small>
      <small role="status"></small>
    </fieldset>
    ${saved?`<small data-remove-photo hidden>${tr('Enregistrer ce choix supprimera votre photo de profil.')}</small>`:''}
  </fieldset>`;
}

export async function preparePhoto(input,user) {
  const form=input.form, file=input.files[0], status=input.parentElement.querySelector('[role=status]');
  photos.delete(form);
  input.setCustomValidity('');
  status.textContent='';
  preview(form,user);
  if (!file) return;
  const current=()=>form.isConnected && input.files[0]===file;
  const error=tr('Choisissez une image JPEG, PNG ou WebP valide de 8 Mo maximum.');
  input.setCustomValidity(tr('Préparation de la photo…'));
  let bitmap;
  try {
    if (!['image/jpeg','image/webp','image/png'].includes(file.type) || file.size>8*1024*1024) throw Error();
    bitmap=await createImageBitmap(file);
    if (!current()) return;
    const canvas=document.createElement('canvas'), ctx=canvas.getContext('2d');
    canvas.width=canvas.height=192;
    const size=Math.min(bitmap.width,bitmap.height);
    ctx.fillStyle='#fff';
    ctx.fillRect(0,0,192,192);
    ctx.imageSmoothingQuality='high';
    ctx.drawImage(bitmap,(bitmap.width-size)/2,(bitmap.height-size)/2,size,size,0,0,192,192);
    photos.set(form,canvas);
    input.setCustomValidity('');
    status.textContent=tr('Aperçu mis à jour. Enregistrez le profil pour conserver cette photo.');
  } catch {
    if (!current()) return;
    input.setCustomValidity(error);
    status.textContent=error;
  } finally {
    bitmap?.close();
    if (current()) preview(form,user);
  }
}

export function profilePayload(form,{avatarMode,portrait,...data}) {
  const canvas=photos.get(form);
  data.color=form.elements.color.value;
  if (avatarMode==='initials') data.avatarChoice='';
  if (avatarMode==='classic') data.avatarChoice=portrait;
  if (avatarMode==='photo' && canvas) {
    data.avatarChoice='photo';
    data.photo=canvas.toDataURL('image/jpeg',.9).split(',')[1];
  }
  return data;
}

export function preview(form, user) {
  if (form.elements.automatic) {
    form.elements.automatic.disabled = !form.elements.address.value.trim() && !form.elements.device?.value.trim();
  }
  const preview = $('#identityPreview');
  if (!preview) return;
  const displayName = form.elements.displayName.value.trim();
  const link = form.elements.useDisplayForLogin;
  if (link) {
    const hide = !displayName || displayName === user.name;
    link.closest('.profileLogin').hidden = hide;
    if (hide) link.checked = false;
    form.querySelector('[data-login-confirm]').hidden = !link.checked;
    form.elements.current.disabled = !link.checked;
    if (!link.checked) form.elements.current.value = '';
  }
  preview.querySelector('h3').textContent = displayName || user.name;
  const picker=form.querySelector('.avatarPicker');
  const mode=form.elements.avatarMode.value;
  for (const group of picker.querySelectorAll('[data-mode]')) group.disabled=group.hidden=group.dataset.mode!==mode;
  const remove=picker.querySelector('[data-remove-photo]');
  if (remove) remove.hidden=mode==='photo';
  const portrait=form.elements.portrait.value;
  picker.querySelector('.portraitGrid small').textContent=portraits[portrait];
  preview.querySelector('.avatar').outerHTML = avatar({
    ...user,
    displayName,
    avatar:mode==='classic'?portrait:mode==='photo'?picker.dataset.saved:'',
    color: form.elements.color.value,
  });
  if (mode==='photo' && photos.has(form)) {
    const el=preview.querySelector('.avatar');
    el.className='avatar avatarImage';
    el.replaceChildren(photos.get(form));
  }
}
export function lastUpdate(r) {
  return Math.max(r.updated, ...(r.imports || []).map((i) => i.updated || 0));
}
export function unread(s) {
  const seen = s.profile?.seen || 0;
  return s.requests.filter((r) => lastUpdate(r) > seen).length +
    (s.community?.deliveries || []).filter(d=>d.notify && d.updated>seen).length +
    (s.issues || []).filter((i) => !i.purgeAt && i.updated > seen).length;
}
function group(ts) {
  const d = new Date(ts),
    today = new Date(),
    yesterday = new Date();
  yesterday.setDate(today.getDate() - 1);
  if (d.toDateString() === today.toDateString()) return tr('Aujourd’hui');
  if (d.toDateString() === yesterday.toDateString()) return tr('Hier');
  return fmtDay.format(d);
}
export function activityView(s, filter, limit) {
  const receipts = (s.community?.deliveries||[]).filter(d=>d.notify).map(d=>({
    ...d, receipt:true, imports:[], status:d.status==='offered'?'pending':d.status
  }));
  const list = s.requests.concat(receipts,(s.issues || []).filter(i=>!i.purgeAt).map(i => ({ ...i, issue: true, imports: [] })))
    .sort((a, b) => lastUpdate(b) - lastUpdate(a) || b.id - a.id);
  const seen = s.profile?.seen || 0;
  const match = list.filter(
    (r) =>
      filter === 'all' ||
      (filter === 'unread' && lastUpdate(r) > seen) ||
      (filter === 'pending' && r.status === 'pending') ||
      (filter === 'problems' && (r.status === 'failed' || r.imports.some((i) => i.status === 'failed' || i.warning)))
  );
  let previous = '',
    html = '';
  for (const r of match.slice(0, limit)) {
    const ts = lastUpdate(r),
      day = group(ts),
      latest = r.imports.find((i) => i.updated === ts),
      recent = latest && deliveryState(latest);
    const label = recent
      ? recent.label
      : r.selection === 'searching'
        ? tr('Recherche en cours')
        : statusLabel[r.status];
    if (previous !== day) {
      html += `<h3 class="activityDay">${esc(day)}</h3>`;
      previous = day;
    }
    if(r.receipt) {
      const decide=r.status==='pending'||r.status==='failed';
      const action=decide?'cm-decide':'import-history';
      const state=r.status==='pending'?tr('À décider'):r.status==='failed'?tr('Échec'):r.status==='confirmed'?tr('Présence confirmée'):tr('Transmis');
      html+=`<button type="button" class="activityRow ${ts>seen?'unseen':''}" data-action="${action}" ${dataId(decide?r.target:'imports')} data-request="${r.request}">
        <span class="activityCover">${r.book?cover(r.book,r.format):icon('ArrowDownToLine',18)}</span><span class="activityText"><strong>${esc(r.title)}</strong><small>${tr('Import')} · ${esc(r.label)}</small></span>
        <span class="activityMeta">${state}<small>${fmtHour.format(ts)}</small></span>${icon('ChevronRight',16)}</button>`;
      continue;
    }
    html += `<button type="button" class="activityRow ${ts > seen ? 'unseen' : ''}" data-action="${r.issue ? 'issue' : 'activityItem'}" ${dataId(r.id)}>
    <span class="activityCover">${cover(r.book, r.format)}</span>
    <span class="activityText"><strong>${esc(r.book.title)}</strong><small>${r.issue ? 'Signalement · ' : ''}${icon(formatIcon[r.format], 14)} ${formatName[r.format]}${s.user.admin ? ' · ' + esc(r.name) : ''}</small>
    ${r.reason || r.error ? `<small class="danger">${esc(r.reason || r.error)}</small>` : ''}
    ${r.imports.some((i) => i.warning) ? localize('<small class="danger">Catalogue à vérifier</small>') : ''}</span>
    <span class="activityMeta">${r.issue ? issueStatus(r) : `<span class="status ${esc(recent?.tone || r.status)}">${esc(label)}</span>`}<small>${fmtHour.format(ts)}</small></span>${icon('ChevronRight', 16)}</button>`;
  }
  const count = unread(s);
  return `<div class="activityTools">${segments('activityFilter', { all: tr('Tout'), unread: tr('Non lues') + (count ? ' · ' + count : ''), pending: tr('À valider'), problems: tr('Échecs') }, filter)}</div>
 ${html || localize('<p class="activityEmpty">Aucune activité dans cette catégorie.</p>')}
 ${match.length > limit ? button('moreActivity', tr('Afficher la suite'), 'ChevronDown', 'link') : ''}
 <div class="activityFoot">${count ? button('readAll', tr('Tout marquer comme lu'), 'CheckCheck', 'link') : ''}${button('nav', tr('Voir les demandes'), 'ClipboardList', '', dataId('requests'))}</div>`;
}
