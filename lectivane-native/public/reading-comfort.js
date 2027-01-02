import { tr } from './locale.js';
import { icon } from './ui.js';

const key='lv.confort';
let choices={volume:false,awake:false,edgeLight:true,leftHand:false,pageCurl:true};
try {
  const saved=JSON.parse(localStorage.getItem(key));
  for (const name of Object.keys(choices)) if (typeof saved?.[name]==='boolean') choices[name]=saved[name];
} catch { /* Les réglages de la session restent utilisables. */ }

const labels = {
  returnTo: tr('Revenir au passage précédent'),
  pageCurl: tr('Effet de page tournée'),
  comfort: tr('Confort de lecture'),
  reducedMotion: tr('La réduction des animations de l’appareil suspend cet effet.'),
  turnTip: tr('Touchez un bord ou faites glisser la page. Pour annuler, ramenez le doigt au point de départ.'),
  edgeLight: tr('Régler la luminosité sur le bord gauche'),
  leftHand: tr('Avancer en touchant le bord gauche'),
  light: tr('Luminosité'),
  letters: tr('Taille du texte'),
  storage: tr('Enregistrement local impossible.'),
  readerTip: tr('Pincez pour ajuster le texte. En mode pages, glissez verticalement à gauche pour régler la lumière.'),
  albumTip: tr('Pincez ou touchez deux fois pour zoomer sur une planche. En mode page simple, glissez au-delà du bord pour passer à la suivante.'),
};
let current = null, platform;
let t = name => labels[name];

// Optional integration for platforms with native volume and screen controls.
// Gestures never require a native bridge or a network call.
export function configureComfort({ translate, update }) {
  t = translate;
  platform = update;
}

function phone() {
  platform?.(current, choices);
}

export function exitImmersion() {
  if (!current?.immersive()) return false;
  current.toggle();
  return true;
}

export function attachComfort({view,signal,ready,turn,notify,brightness,light,resize,canSlide,immersive,toggle}) {
  const reader=current={ready,turn,immersive,toggle,paper:()=>{
    const surface=view.closest('.read');
    if (!surface || surface.classList.contains('fixed')) return '000000';
    const rgb=getComputedStyle(surface).backgroundColor.match(/^rgb\((\d+), (\d+), (\d+)\)$/);
    return rgb ? rgb.slice(1).map(n=>Number(n).toString(16).padStart(2,'0')).join('') : '000000';
  }};
  signal.addEventListener('abort',()=>{ if (reader===current) { current=null; phone(); } },{once:true});
  queueMicrotask(phone);
  let move, ignore=0;
  const gap=touches=>Math.hypot(touches[1].clientX-touches[0].clientX,touches[1].clientY-touches[0].clientY);
  function interrupt() {
    if (move?.used && !move.start) light(move.base, false);
    move = null;
  }
  view.addEventListener('touchstart',e=>{
    interrupt();
    if (!ready()) return;
    if (resize && e.touches.length===2) {
      const start=gap(e.touches);
      if (start>30) move={start,base:resize()};
    } else if (e.touches.length===1 && choices.edgeLight && canSlide()) {
      const a=e.touches[0], box=view.getBoundingClientRect();
      if (a.clientX-box.left<Math.min(46,box.width*.12))
        move={x:a.clientX,y:a.clientY,base:brightness(),height:box.height};
    }
  },{signal,passive:true});
  view.addEventListener('touchmove',e=>{
    if (!move || !ready()) { interrupt(); return; }
    if (move.start && e.touches.length===2) {
      const delta=gap(e.touches)-move.start;
      if (Math.abs(delta)<12 && !move.used) return;
      move.value=Math.max(14,Math.min(30,move.base+Math.round(delta/18)));
      notify(t('letters')+' · '+move.value+' px');
    } else if (!move.start && e.touches.length===1) {
      const dx=e.touches[0].clientX-move.x,dy=move.y-e.touches[0].clientY;
      if (!move.used && Math.abs(dx)>12 && Math.abs(dx)>Math.abs(dy)) { move=null; return; }
      if (!move.used && Math.abs(dy)<16) return;
      move.value=Math.round(Math.max(32,Math.min(100,move.base+dy*100/Math.max(1,move.height))));
      light(move.value,false);
      notify(t('light')+' · '+move.value+' %');
    } else { interrupt(); return; }
    move.used=true;
    if (e.cancelable) e.preventDefault();
  },{signal,passive:false});
  view.addEventListener('touchend',e=>{
    if (move?.used) {
      e.stopImmediatePropagation();
      if (move.start) resize(move.value);
      else light(move.value,true);
      ignore=performance.now()+450;
    }
    move=null;
  },{signal,capture:true,passive:true});
  view.addEventListener('touchcancel', interrupt, {signal,passive:true});
  window.addEventListener('blur', interrupt, {signal});
  window.addEventListener('lectivane-pause', interrupt, {signal});
  view.addEventListener('click',e=>{
    if (performance.now()<ignore) { e.preventDefault(); e.stopImmediatePropagation(); }
  },{signal,capture:true});
  return {menu:panel=>comfortMenu(panel,notify,!!resize),phone,pageCurl:()=>choices.pageCurl,reverse:()=>!!resize && choices.leftHand};
}

export function comfortMenu(panel,notify,text=true) {
  const group=document.createElement('details');
  group.className='comfort';
  const title=document.createElement('summary');
  title.textContent=t('comfort');
  group.append(title);
  for (const name of ['pageCurl',...(platform?['volume','awake']:[]),'edgeLight',...(text?['leftHand']:[])]) {
    const label=document.createElement('label');
    const input=document.createElement('input');
    input.type='checkbox';
    input.checked=choices[name];
    input.dataset.comfort=name;
    input.onchange=()=>{
      choices[name]=input.checked;
      try { localStorage.setItem(key,JSON.stringify(choices)); } catch { notify(t('storage')); }
      phone();
    };
    label.append(input,t(name));
    group.append(label);
    if (name==='pageCurl') {
      const note=document.createElement('p');
      note.className='reducedMotion';
      note.textContent=t('reducedMotion');
      group.append(note);
    }
  }
  const note=document.createElement('p');
  note.textContent=t('turnTip')+' '+t(text?'readerTip':'albumTip');
  group.append(note);
  const themes=panel.querySelector('.themes');
  if (themes) themes.after(group);
  else panel.append(group);
}

// Le curseur donne une destination provisoire. Seule la validation peut déplacer le livre.
// Le retour garde le repère du texte, même si la pagination change entre les deux gestes.
export function attachSeek({slider,signal,position,locate,describe,jump}) {
  const meter=slider.parentElement;
  const panel=document.createElement('div'), head=document.createElement('strong');
  const chapter=document.createElement('span'), fragment=document.createElement('span');
  panel.className='seekPreview';
  fragment.className='extract';
  panel.hidden=true;
  panel.setAttribute('aria-hidden','true');
  panel.append(head,chapter,fragment);
  meter.after(panel);
  const undo=document.createElement('button');
  undo.type='button';
  undo.className='seekBack';
  undo.innerHTML='<span>'+icon('RotateCcw',17)+'<b></b></span>';
  undo.hidden=true;
  meter.prepend(undo);
  let current, snapshot, previous, destination, cancelled=false, release;
  function refresh() {
    // Une commande externe (volume, redimensionnement) a priorité sur un aperçu en cours.
    if (snapshot) { cancelled=true; finish(); }
    current={value:slider.value,fill:slider.style.getPropertyValue('--pc'),
      label:slider.getAttribute('aria-valuetext') || ''};
    if (previous===undefined) return;
    if (position()!==destination) {
      undo.hidden=true;
      previous=undefined;
      return;
    }
    const {name,page}=describe(previous);
    undo.querySelector('b').textContent=page;
    undo.title=t('returnTo')+' · '+name+' '+page;
    undo.setAttribute('aria-label',undo.title);
    undo.hidden=false;
  }
  function finish() {
    clearTimeout(release);
    panel.hidden=true;
    snapshot=null;
  }
  function reset() {
    slider.value=snapshot.value;
    slider.style.setProperty('--pc',snapshot.fill);
    slider.setAttribute('aria-valuetext',snapshot.label);
  }
  function cancel() {
    if (!snapshot) return;
    cancelled=true;
    reset();
    finish();
  }
  function begin() {
    cancelled=false;
    snapshot=current;
  }
  slider.addEventListener('pointerdown',begin,{signal});
  slider.addEventListener('keydown',e=>{
    if (e.key==='Escape' && snapshot) { e.preventDefault(); cancel(); }
    else if (!snapshot) cancelled=false;
  },{signal});
  slider.addEventListener('input',()=>{
    if (!current) return;
    if (cancelled) { slider.value=current.value; return; }
    if (!snapshot) begin();
    const loc=locate(slider.valueAsNumber);
    const {name,page,total,progress,title,sample}=describe(loc);
    const label=name+' '+page+' / '+total+' · '+progress+' %';
    head.textContent=label;
    chapter.textContent=title || '';
    fragment.textContent=sample || '';
    slider.setAttribute('aria-valuetext',label+(title?' · '+title:''));
    slider.style.setProperty('--pc',100*(slider.valueAsNumber-slider.min)/Math.max(1,slider.max-slider.min)+'%');
    panel.hidden=false;
  },{signal});
  slider.addEventListener('change',()=>{
    if (!snapshot || cancelled) return;
    const loc=locate(slider.valueAsNumber);
    if (slider.value===snapshot.value || loc===position()) {
      reset();
      finish();
      return;
    }
    previous=position();
    destination=loc;
    finish();
    jump(loc);
    refresh();
  },{signal});
  // Le navigateur peut ne pas émettre change si le doigt revient exactement au départ.
  window.addEventListener('pointerup',()=>{ if (snapshot) release=setTimeout(cancel,0); },{signal,capture:true});
  slider.addEventListener('pointercancel',cancel,{signal});
  slider.addEventListener('blur',cancel,{signal});
  window.addEventListener('lectivane-pause',cancel,{signal});
  window.addEventListener('resize',cancel,{signal});
  document.addEventListener('visibilitychange',()=>{if (document.hidden) cancel();},{signal});
  signal.addEventListener('abort',finish,{once:true});
  undo.addEventListener('click',()=>{
    if (previous===undefined || position()!==destination) return;
    const loc=previous;
    previous=undefined;
    undo.hidden=true;
    slider.focus({preventScroll:true});
    jump(loc);
  },{signal});
  return {refresh, cancelPreview() {
    if (!snapshot) return false;
    cancel();
    return true;
  }};
}
