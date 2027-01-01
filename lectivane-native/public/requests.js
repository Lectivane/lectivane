import {bytes, cover, date, norm} from './ui.js';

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

// Only the selected tab and its current page cross the wire as HTML.
// A notification can target a request far beyond the first page.
export function taskQuery(route,tab,index,focus) {
  if(route!=='queue' && route!=='requests') return 'tasks=brief';
  return new URLSearchParams({tasks:route,filter:tab,page:index,...(focus?{focus}:{})}).toString();
}

export function paintTasks(box, requests) {
  const covers=new Map();
  for(const node of box.querySelectorAll('[data-task]')) covers.set(Number(node.dataset.task),node.querySelector('.thumb'));
  for(const r of requests) {
    const slot=covers.get(r.id);
    if(slot) slot.innerHTML=cover(r.book,r.format,r.category||undefined);
  }
  paintMeasurements(box);
}

export function paintMeasurements(box) {
  for(const el of box.querySelectorAll('[data-task-date]')) el.textContent=date(Number(el.dataset.taskDate));
  for(const el of box.querySelectorAll('[data-task-size]')) el.textContent=bytes(Number(el.dataset.taskSize));
}
