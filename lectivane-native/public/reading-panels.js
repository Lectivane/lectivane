// En page simple agrandie, le doigt parcourt d'abord la planche. La planche
// voisine commence au dernier pixel imprimé, même si les formats diffèrent.
const clamp=(x,lo,hi)=>Math.max(lo,Math.min(x,hi));
const distance=touches=>Math.hypot(touches[1].clientX-touches[0].clientX,touches[1].clientY-touches[0].clientY);

export function attachPanels({view,pages,signal,enabled,zoom,setZoom,neighbour,preview,discard,step,cancelTap}) {
  const reduced=matchMedia('(prefers-reduced-motion: reduce)');
  let current, adjacent, drag, pinch, frame=0, motion=0, promoted, blockClick=false;
  // Une seule feuille supplémentaire. Le décodeur est celui de la liseuse,
  // avec sa file bornée et sa gestion des erreurs.
  function drop() {
    if (adjacent) discard(adjacent.el);
    adjacent=null;
  }
  function stop() {
    cancelAnimationFrame(frame);
    frame=0;
    motion=0;
    drag=pinch=null;
    pages.style.removeProperty('transform');
    drop();
  }
  function size(el) {
    const canvas=el.querySelector('canvas'), w=el.offsetWidth,h=el.offsetHeight;
    const k=canvas.width && canvas.height && el.querySelector('small').hidden ?
      Math.min(w/canvas.width,h/canvas.height) : 0;
    const width=k?Math.round(canvas.width*k):w, height=k?Math.round(canvas.height*k):h;
    return {width,height,left:(w-width)/2,top:(h-height)/2};
  }
  function place(el,x,y) {
    el.style.transform='translate3d('+x+'px,'+y+'px,0)';
  }
  function layout() {
    if (!current) return;
    const c=current, {w,h,box}=c;
    const left=(w-box.width)/2-c.x;
    const top=(h-box.height)/2-c.y;
    place(c.el,left-box.left+motion,top-box.top);
    if (!adjacent) return;
    const other=adjacent.box;
    const edge=adjacent.dir>0?left+box.width:left-other.width;
    const maxY=Math.max(0,(other.height-h)/2);
    const y=(h-other.height)/2-c.fy*maxY;
    place(adjacent.el,edge-other.left+motion,y-other.top);
  }
  function measure() {
    const c=current;
    if (!c) return;
    c.box=size(c.el);
    c.mx=Math.max(0,(c.box.width-c.w)/2);
    c.my=Math.max(0,(c.box.height-c.h)/2);
    c.x=c.mx*c.fx;
    c.y=c.my*c.fy;
    if (adjacent) adjacent.box=size(adjacent.el);
    layout();
  }
  function drawn(el) {
    if (el===current?.el || el===adjacent?.el) measure();
  }
  function mount(active,index,rtl) {
    const last=current;
    stop();
    current=null;
    view.classList.toggle('joined',active);
    if (!active) return;
    let el=pages.querySelector('.comicpage');
    if (!el) return;
    const same=last?.index===index;
    let fx=same?last.fx:rtl?1:-1;
    if (promoted && promoted.index===index) {
      fx=-promoted.dir;
      const ready=promoted.el;
      ready.removeAttribute('aria-hidden');
      el.replaceWith(ready);
      el=ready;
    }
    const leaf=el.parentElement;
    leaf.scrollTop=leaf.scrollLeft=0;
    // Au passage du bord, conserver aussi la hauteur de la case sous le doigt.
    const fy=same || promoted?.index===index ? last.fy : 0;
    current={el,index,w:leaf.clientWidth,h:leaf.clientHeight,fx,fy};
    measure();
  }
  function prepare(dir) {
    if (adjacent?.dir===dir) return;
    drop();
    const index=neighbour(dir);
    const el=preview(index);
    if (!el) return;
    el.setAttribute('aria-hidden','true');
    adjacent={dir,index,el,box:size(el)};
  }
  function render() {
    frame=0;
    layout();
  }
  function settle(commit) {
    const c=current, next=adjacent;
    drag=null;
    if (!c) return;
    cancelAnimationFrame(frame);
    frame=0;
    const from=motion, start=performance.now();
    const to=commit ? -next.dir*(c.w+Math.min(0,(next.box.width-c.w)/2)) : 0;
    const finish=()=>{
      frame=motion=0;
      if (!commit) { drop(); layout(); return; }
      // La position n'est enregistrée qu'au franchissement validé.
      promoted=next;
      adjacent=null;
      try { step(next.dir); }
      finally { promoted=null; }
    };
    if (reduced.matches || Math.abs(to-from)<1) { finish(); return; }
    const duration=clamp(Math.abs(to-from)*.55,95,205);
    const tick=now=>{
      if (current!==c) return;
      const t=clamp((now-start)/duration,0,1);
      if (t===1) { finish(); return; }
      motion=to+(from-to)*(1-t)**3;
      layout();
      frame=requestAnimationFrame(tick);
    };
    frame=requestAnimationFrame(tick);
  }
  function cancel() {
    stop();
    layout();
  }
  // The zoomed page is clipped by the viewport. Keep it pannable with
  // a mouse or trackpad as well as a finger, even at the edge of a page.
  function pan(x, y) {
    const c = current;
    c.x = clamp(x, -c.mx, c.mx);
    c.y = clamp(y, -c.my, c.my);
    if (c.mx) c.fx = c.x / c.mx;
    if (c.my) c.fy = c.y / c.my;
    if (!frame) frame = requestAnimationFrame(render);
  }
  view.addEventListener('wheel', e => {
    if (!current || !enabled() || e.ctrlKey || e.metaKey) return;
    if (e.cancelable) e.preventDefault();
    cancel();
    const unit = e.deltaMode === 1 ? 16 : e.deltaMode === 2 ? current.h : 1;
    const x = e.shiftKey && !e.deltaX ? e.deltaY : e.deltaX;
    pan(current.x + x * unit, current.y + (e.shiftKey ? 0 : e.deltaY * unit));
  }, { signal, passive: false });
  view.addEventListener('pointerdown', e => {
    if (e.pointerType === 'touch' || e.button !== 0 || !current || !enabled()) return;
    e.preventDefault();
    cancel();
    blockClick = false;
    drag = { pointer: e.pointerId, x: e.clientX, y: e.clientY, panX: current.x, panY: current.y };
    view.setPointerCapture(e.pointerId);
  }, { signal });
  view.addEventListener('pointermove', e => {
    if (!current || drag?.pointer !== e.pointerId) return;
    const dx = drag.x - e.clientX, dy = drag.y - e.clientY;
    if (!blockClick && Math.hypot(dx, dy) < 5) return;
    cancelTap();
    blockClick = true;
    pan(drag.panX + dx, drag.panY + dy);
  }, { signal });
  for (const event of ['pointerup', 'pointercancel', 'lostpointercapture']) {
    view.addEventListener(event, e => {
      if (drag?.pointer === e.pointerId) drag = null;
    }, { signal });
  }
  view.addEventListener('touchstart',e=>{
    if (!enabled()) return;
    cancel();
    if (e.touches.length===2) {
      cancelTap();
      const start=distance(e.touches);
      if (start>20) pinch={start,base:zoom(),value:zoom()};
      blockClick=true;
      return;
    }
    blockClick=false;
    if (e.touches.length!==1 || !current) return;
    const a=e.touches[0];
    drag={x:a.clientX,y:a.clientY,panX:current.x,panY:current.y};
  },{signal,passive:true});
  view.addEventListener('touchmove',e=>{
    if (!enabled()) { cancel(); return; }
    if (pinch && e.touches.length===2) {
      if (e.cancelable) e.preventDefault();
      pinch.value=clamp(pinch.base*distance(e.touches)/pinch.start,100,250);
      pages.style.transform='scale('+pinch.value/pinch.base+')';
      return;
    }
    const c=current;
    if (!c || !drag || e.touches.length!==1) return;
    const dx=drag.x-e.touches[0].clientX, dy=drag.y-e.touches[0].clientY;
    if (!blockClick && Math.max(Math.abs(dx),Math.abs(dy))<6) return;
    cancelTap();
    blockClick=true;
    if (e.cancelable) e.preventDefault();
    pan(drag.panX + dx, drag.panY + dy);
    const extra=Math.abs(dx)>Math.abs(dy)*1.1 ? drag.panX+dx-c.x : 0;
    if (extra) prepare(Math.sign(extra));
    else if (adjacent && Math.sign(dx)!==adjacent.dir) drop();
    // Amorcer la lecture avant la jonction, jamais les deux côtés à la fois.
    if (!adjacent && Math.abs(dx)>12 && Math.abs(dx)>Math.abs(dy) &&
        (c.mx-c.x*Math.sign(dx))<c.w*.35) prepare(Math.sign(dx));
    motion=adjacent ? clamp(-extra,-c.w,c.w) : 0;
  },{signal,passive:false});
  view.addEventListener('touchend',e=>{
    if (pinch) {
      const value=clamp(5*Math.round(pinch.value/5),100,250);
      cancel();
      if (value!==zoom() && enabled()) setZoom(value);
      return;
    }
    if (!drag) return;
    if (e.touches.length || !enabled()) { cancel(); return; }
    if (blockClick && e.cancelable) e.preventDefault();
    settle(!!adjacent && Math.abs(motion)>=Math.min(58,current.w*.15));
  },{signal,passive:false});
  view.addEventListener('click',e=>{
    if (!blockClick || !e.detail) return;
    blockClick=false;
    e.preventDefault();
    e.stopImmediatePropagation();
  },{signal,capture:true});
  for (const [target,event] of [[view,'touchcancel'],[window,'blur'],[window,'resize'],[window,'lectivane-pause']])
    target.addEventListener(event,cancel,{signal});
  signal.addEventListener('abort',()=>{stop();current=null;},{once:true});
  return {mount,drawn};
}
