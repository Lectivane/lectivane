import { localize, tr, uiLocale } from './locale.js';
import { issueStatus } from './issues.js';
import { roleName } from './community.js';
import {
  $,
  esc,
  icon,
  avatar,
  button,
  formatName,
  modeSummary,
  cover,
  formatIcon,
  statusLabel,
  dataId,
  segments,
  deliveryState,
} from './ui.js';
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
export function accountRemoval({accountRemoval:access}) {
  if (!access) return '';
  const content = access.allowed ? button('closeAccount',tr('Supprimer mon compte'),'Trash2','ghost danger')
    : `<small>${esc(tr(access.reason))}</small>`;
  return `<div class="accountRemoval">${content}</div>`;
}

const photos=new WeakMap();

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
  picker.querySelector('.portraitGrid small').textContent=picker.querySelector('[name=portrait]:checked').getAttribute('aria-label');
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
function lastUpdate(r) {
  return r.imports?.[r.latestImport]?.updated ?? r.updated;
}
export function unread(s) {
  return (s.requestActivity?.unread||0) + (s.inboxActivity?.unread||0);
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
    ...d, receipt:true, status:d.status==='offered'?'pending':d.status
  }));
  const confirmations = (s.confirmations || []).map(r=>({...r, confirmation:true, status:'pending'}));
  const list = s.requests.concat(receipts,confirmations,(s.issues || []).filter(i=>!i.purgeAt).map(i => ({ ...i, issue: true })))
    .sort((a, b) => lastUpdate(b) - lastUpdate(a) || (b.id||0) - (a.id||0));
  const seen = s.profile?.seen || 0;
  const match = list.filter(
    (r) =>
      filter === 'all' ||
      (filter === 'unread' && lastUpdate(r) > seen) ||
      (filter === 'pending' && r.status === 'pending') ||
      (filter === 'problems' && (r.status === 'failed' || r.tabs?.includes('failed') || r.catalogueWarning))
  );
  let previous = '',
    html = '';
  for (const r of match.slice(0, limit)) {
    const ts = lastUpdate(r),
      day = group(ts),
      latest = r.imports?.[r.latestImport],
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
    if(r.confirmation) {
      const glyph={all:'Library',identities:'Users',resources:'Settings2',deliveries:'ShieldCheck'}[r.tab];
      html+=`<button type="button" class="activityRow confirmationRow ${ts>seen?'unseen':''}" data-action="${r.library?'cm-access':'cm-tab'}" ${dataId(r.library||r.tab)}>
        <span class="activityCover">${icon(glyph,20)}</span><span class="activityText"><strong>${esc(r.title)}</strong><small>${esc(r.label)}</small></span>
        <span class="activityMeta"><span class="status pending">${tr('À valider')}</span><small>${fmtHour.format(ts)}</small></span>${icon('ChevronRight',16)}</button>`;
      continue;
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
    ${r.catalogueWarning ? localize('<small class="danger">Catalogue à vérifier</small>') : ''}</span>
    <span class="activityMeta">${r.issue ? issueStatus(r) : `<span class="status ${esc(recent?.tone || r.status)}">${esc(label)}</span>`}<small>${fmtHour.format(ts)}</small></span>${icon('ChevronRight', 16)}</button>`;
  }
  const count = unread(s);
  return `<div class="noticeShortcut">${button('readAll',tr('Tout marquer comme lu'),'CheckCheck','link',count?'':'disabled')}${button('noticeSettings',tr('Mes notifications'),'Settings2')}</div>
 <div class="activityTools">${segments('activityFilter', { all: tr('Tout'), unread: tr('Non lues') + (count ? ' · ' + count : ''), pending: tr('À valider'), problems: tr('Échecs') }, filter)}</div>
 ${html || localize('<p class="activityEmpty">Aucune activité dans cette catégorie.</p>')}
 ${match.length > limit ? button('moreActivity', tr('Afficher la suite'), 'ChevronDown', 'link') : ''}
 <div class="activityFoot">${button('nav', tr('Voir les demandes'), 'ClipboardList', '', dataId('requests'))}</div>`;
}
