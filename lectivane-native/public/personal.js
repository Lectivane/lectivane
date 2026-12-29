import { tr, uiLocale } from './locale.js';
import { $, avatar, cover } from './ui.js';
const fmtDay = new Intl.DateTimeFormat(uiLocale, {
  weekday: 'long',
  day: 'numeric',
  month: 'long',
  year: 'numeric',
});
const fmtHour = new Intl.DateTimeFormat(uiLocale, { hour: '2-digit', minute: '2-digit' });

// The menu can outlive the activity update that refreshed these totals.
export function profileCounts(s) {
  return [s.favorites.length,s.requestTotals.mine,s.requestTotals.completed];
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
export function paintActivity(list,page) {
  list.innerHTML=page.html;
  let previous='';
  for(const row of list.querySelectorAll('[data-activity-time]')){
    const ts=Number(row.dataset.activityTime);
    const day=group(ts);
    if(day!==previous){
      const header=document.createElement('h3');
      header.className='activityDay';
      header.textContent=day;
      row.before(header);
      previous=day;
    }
    row.querySelector('.activityMeta small').textContent=fmtHour.format(ts);
    const slot=row.querySelector('[data-activity-cover]');
    if(slot)slot.parentElement.innerHTML=cover(page.covers[slot.dataset.activityCover]);
  }
}
