import { paper } from './reading-fold.js';

// Une rotation complète du bord parcourt deux largeurs. La courbe cubique
// reprend la vitesse du doigt (px/ms) et arrive à plat, sans dépassement.
export function glide(width,travel,velocity,{retreat=0,tap=0}={}) {
  const back=velocity<-.42 && retreat>Math.min(32,.08*width) && travel<width*.68;
  const accepted=tap>0 || !back && (travel>=Math.min(96,width*.22) || travel>=32 && velocity>.45);
  const end=accepted ? 2*width : 0;
  const span=end-travel;
  const speed=Math.max(0,velocity*Math.sign(span));
  const duration=tap || (accepted ?
    Math.max(165,310-72*travel/width-Math.min(95,55*speed)) :
    Math.max(85,Math.min(230,110+170*travel/width)-40*speed));
  const slope=Math.min(2.6,speed*duration/Math.max(1,Math.abs(span)));
  function distance(ms) {
    if (ms>=duration) return end;
    const t=Math.max(0,ms/duration);
    return travel+span*(t*t*(3-2*t)+slope*t*(1-t)*(1-t));
  }
  return {accepted,duration,distance};
}

// Un même geste pour le texte, les pages PDF et les planches. La page voisine
// ne déplace jamais le curseur du livre. Seul turn() valide le changement.
export function attachTurn({view,signal,ready,preview,turn,started,enabled}) {
  const reduced=matchMedia('(prefers-reduced-motion: reduce)');
  const animate=()=>enabled() && !reduced.matches;
  let drag, frame=0, swallow=false;

  function clear() {
    cancelAnimationFrame(frame);
    frame=0;
    const before=drag;
    drag=null;
    before?.sheet?.dispose();
  }
  function finish() {
    const d=drag;
    if (!d?.accepted || signal.aborted || !ready()) { clear(); return; }
    // Laisser paint reprendre la planche ou le canevas PDF déjà décodé.
    cancelAnimationFrame(frame);
    frame=0;
    drag=null;
    try { turn(d.dir); }
    finally { d.sheet?.dispose(); }
  }
  function start(point,time) {
    finish();
    swallow=false;
    if (!point || !ready() || signal.aborted) return;
    const rect=view.getBoundingClientRect();
    if (rect.width<48 || rect.height<48) return;
    drag={rect,x:point.clientX,y:point.clientY,lastX:point.clientX,
      time,dir:0,dx:0,dy:0,peak:0,speed:0};
  }
  function update(point,event) {
    const d=drag;
    if (!d || d.ending || !point) return;
    if (!ready()) { clear(); return; }
    const dx=d.x-point.clientX, dy=point.clientY-d.y;
    if (!d.dir) {
      if (Math.max(Math.abs(dx),Math.abs(dy))<10) return;
      if (Math.abs(dx)<1.25*Math.abs(dy)) { clear(); return; }
      d.dir=dx>0 ? 1 : -1;
      swallow=true;
      started?.();
      if (animate()) {
        d.sheet=paper(view,d.rect,d.dir,d.y-d.rect.top,preview);
      }
    }
    if (event.cancelable) event.preventDefault();
    if (point.clientX===d.lastX && dy===d.dy) return;
    if (point.clientX!==d.lastX) {
      // L'horodatage du contact reste pertinent si le décodage a ralenti
      // la livraison d'un événement. Lisser le bruit, pas une inversion.
      const dt=Math.max(4,event.timeStamp-d.time);
      const sample=(d.lastX-point.clientX)*d.dir/dt;
      const weight=d.speed*sample>0 ? Math.exp(-dt/24) : 0;
      d.speed=d.speed*weight+sample*(1-weight);
      d.time=event.timeStamp;
      d.lastX=point.clientX;
    }
    d.dx=Math.min(d.rect.width,Math.max(0,dx*d.dir));
    d.peak=Math.max(d.peak,d.dx);
    d.dy=dy;
    if (d.sheet && !frame) frame=requestAnimationFrame(()=>{
      frame=0;
      // Garder le décalage initial entre le doigt et le bord, sans rattrapage.
      if (drag===d) d.sheet.draw(d.dx,d.dy);
    });
  }
  function release(point,e) {
    if (!drag || drag.ending) return;
    if (point) update(point,e);
    const d=drag;
    if (!d?.dir) { clear(); return; }
    const fresh=Math.min(1,Math.max(0,(105-(e.timeStamp-d.time))/64));
    settle(d,glide(d.rect.width,d.dx,d.speed*fresh,{retreat:d.peak-d.dx}));
  }
  function settle(d,plan) {
    d.accepted=plan.accepted && !d.pending;
    cancelAnimationFrame(frame);
    d.ending=true;
    if (!d.sheet || !animate() || (!d.dx && !plan.accepted)) {
      if (!d.pending) finish();
      return;
    }
    const startTime=performance.now();
    function advance(now) {
      if (drag!==d) return;
      const ms=Math.max(0,now-startTime), t=ms/plan.duration;
      if (t>=1) {
        if (!d.pending) finish();
        return;
      }
      const tilt=(1-t)*(1-t)*(1+2*t);
      d.sheet.draw(plan.distance(ms),d.dy*tilt);
      frame=requestAnimationFrame(advance);
    }
    frame=requestAnimationFrame(advance);
  }
  // Un appui part du bord et de la hauteur visée. Aucun délai supplémentaire
  // pour les commandes, la réduction des animations ou la fin du livre.
  function tap(dir,clientY,doubleTapMs=0) {
    finish();
    if (signal.aborted || !ready()) return;
    const rect=view.getBoundingClientRect();
    const y=clientY-rect.top;
    const sheet=!animate() || rect.width<48 || rect.height<48 ? null :
      paper(view,rect,dir,y,preview);
    const d=drag={dir,dx:0,dy:(.5*rect.height-y)*.16,sheet,pending:doubleTapMs>0};
    settle(d,glide(rect.width,0,0,{tap:doubleTapMs||225}));
    // Dans un album, superposer le mouvement au délai de reconnaissance
    // du double appui. Seul l'appelant confirme l'appui simple à son terme.
    if (d.pending) return ()=>{
      if (d!==drag) return;
      d.accepted=true;
      finish();
    };
  }
  view.addEventListener('touchstart',e=>{
    if (e.touches.length===1) start(e.touches[0],e.timeStamp);
    else clear();
  },{signal,passive:true});
  view.addEventListener('touchmove',e=>{
    if (e.touches.length!==1) clear();
    else update(e.touches[0],e);
  },{signal,passive:false});
  view.addEventListener('touchend',e=>release(e.changedTouches[0],e),{signal,passive:false});
  view.addEventListener('touchcancel',clear,{signal});
  view.addEventListener('click',e=>{
    if (!swallow || !e.detail) return;
    swallow=false;
    e.preventDefault();
    e.stopImmediatePropagation();
  },{signal,capture:true});
  // Les deux voies sont exclusives. La souris reste disponible pour la
  // sélection du texte, sauf si l'on saisit une feuille par le bord.
  view.addEventListener('pointerdown',e=>{
    if (e.pointerType==='touch' || e.button!==0 || e.target.closest('mark')) return;
    swallow=false;
    const rect=view.getBoundingClientRect();
    if (Math.min(e.clientX-rect.left,rect.right-e.clientX)>rect.width*.23) return;
    start(e,e.timeStamp);
    if (!drag) return;
    drag.pointer=e.pointerId;
    view.setPointerCapture(e.pointerId);
    e.preventDefault();
  },{signal});
  view.addEventListener('pointermove',e=>{ if (drag?.pointer===e.pointerId) update(e,e); },{signal});
  view.addEventListener('pointerup',e=>{ if (drag?.pointer===e.pointerId) release(e,e); },{signal});
  view.addEventListener('pointercancel',e=>{ if (drag?.pointer===e.pointerId) clear(); },{signal});
  view.addEventListener('lostpointercapture',e=>{
    if (drag?.pointer===e.pointerId && !drag.ending) clear();
  },{signal});
  window.addEventListener('lectivane-pause',finish,{signal});
  window.addEventListener('blur',finish,{signal});
  document.addEventListener('visibilitychange',()=>{ if (document.hidden) finish(); },{signal});
  document.addEventListener('selectionchange',()=>{ if (drag && !ready()) clear(); },{signal});
  window.addEventListener('resize',clear,{signal});
  reduced.addEventListener('change',()=>{
    if (!reduced.matches || !drag?.sheet) return;
    if (drag.ending && !drag.pending) { finish(); return; }
    // Garder le geste si le système désactive les animations en cours de route.
    cancelAnimationFrame(frame);
    frame=0;
    drag.sheet.dispose();
    drag.sheet=null;
  },{signal});
  signal.addEventListener('abort',clear,{once:true});
  return {cancel:clear,tap};
}
