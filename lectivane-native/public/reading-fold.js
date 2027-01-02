// Projection d'une feuille enroulée. Le recto et la page découverte restent
// les vrais éléments du lecteur. Seuls le pli, l'ombre et le verso sont peints.
const clamp=(x,low,high)=>Math.min(high,Math.max(low,x));
const smooth=t=>t<=0 ? 0 : t>=1 ? 1 : t*t*(3-2*t);
const half=Math.PI/2;

// Repérer l'encre une fois à la prise de la feuille. Ne conserver ni image du
// livre entier, ni données après le geste. Au maximum deux faces en paysage.
function ink(view,rect,top) {
  const print=[], page=view.querySelector('.pages');
  for (const image of page.querySelectorAll('img,canvas')) {
    if (image.tagName==='IMG' && !image.naturalWidth || !image.width || !image.height) continue;
    const box=image.getBoundingClientRect();
    const w=image.naturalWidth||image.width, h=image.naturalHeight||image.height;
    const scale=Math.min(box.width/w,box.height/h);
    const fit=getComputedStyle(image).objectPosition;
    const offset=fit.startsWith('0%') ? 0 : fit.startsWith('100%') ? 1 : .5;
    print.push({image,x:box.left-rect.left+(box.width-w*scale)*offset,
      y:box.top-rect.top+top+(box.height-h*scale)/2,width:w*scale,height:h*scale});
  }
  const walker=document.createTreeWalker(page,NodeFilter.SHOW_TEXT);
  const range=document.createRange();
  for (let node;print.length<720 && (node=walker.nextNode());) {
    if (node.length>8192 || !node.parentElement.closest('.flow')) continue;
    const style=getComputedStyle(node.parentElement);
    const font=style.fontStyle+' '+style.fontWeight+' '+style.fontSize+' '+style.fontFamily;
    for (const match of node.data.matchAll(/\S+/gu)) {
      if (print.length>=720) break;
      range.setStart(node,match.index);
      range.setEnd(node,match.index+match[0].length);
      const box=range.getBoundingClientRect();
      if (box.width>0 && box.height<parseFloat(style.fontSize)*2)
        print.push({word:match[0],x:box.left-rect.left,y:box.top-rect.top+top+box.height*.52,
          font,color:style.color,width:box.width});
    }
  }
  return print;
}

// Une seule feuille inextensible. Dans le repère du pli, q mesure la
// distance au milieu de l'arc. La coordonnée parallèle reste inchangée.
// L'arc de longueur πr relie deux plans par un demi-cylindre tangent.
export function bend(w,h,anchor,distance,vertical) {
  const opening=distance/w, release=smooth(2-opening);
  const radius=w*.091*Math.tanh(opening*2.15)*release;
  const arc=half*radius;
  const requested=-vertical/Math.max(distance,.30*w)*release;
  // La reliure ne doit pas se soulever, même lors d'une traction en biais.
  const extent=requested>0 ? h-anchor : anchor;
  const limit=Math.max(0,(w-distance/2-arc)/(extent+.26*(distance+arc)||1));
  const tilt=Math.min(.52,limit);
  const slope=clamp(requested,-tilt,tilt);
  const c=1/Math.hypot(1,slope), s=slope*c, offset=distance/(2*c);
  const normal=(x,y)=>(x-w)*c+(y-anchor)*s+offset;

  function project(x,y) {
    const q=normal(x,y);
    if (q<=-arc) return {x,y,z:0};
    if (q>=arc) return {x:x-2*q*c,y:y-2*q*s,z:2*radius};
    const phi=half+q/radius;
    const shift=radius*(phi-Math.sin(phi));
    return {x:x-shift*c,y:y-shift*s,z:radius*(1-Math.cos(phi))};
  }

  // Suivre le vrai pourtour de la feuille. Les seules subdivisions sont
  // dans l'arc. Les deux faces partagent exactement les deux bouts du pli.
  const front=[], back=[];
  function vertex(x,y,q) {
    const p=project(x,y);
    if (q<=0) front.push(p);
    if (q>=0) back.push(p);
  }
  function edge(x,y,dx,dy) {
    const a=normal(x,y), b=normal(x+dx,y+dy);
    vertex(x,y,a);
    if (a===b || Math.min(a,b)>=arc || Math.max(a,b)<=-arc) return;
    const sign=b>a ? 1 : -1;
    for (let i=-12;i<=12;i++) {
      const q=sign*arc*i/12;
      const t=(q-a)/(b-a);
      if (t>0 && t<1) vertex(x+dx*t,y+dy*t,q);
    }
  }
  edge(0,0,w,0);
  edge(w,0,0,h);
  edge(w,h,-w,0);
  vertex(0,h,normal(0,h));
  return {front,back,project,normal,c,s,radius,anchor};
}

function outline(points) {
  const path=new Path2D();
  for (const p of points) path.lineTo(p.x,p.y);
  path.closePath();
  return path;
}

// Encre très discrète au dos. Un seul miroir orthogonal conserve la taille
// des lettres et des illustrations. Le masque du verso limite l'impression.
function reverse(ctx,print,w,dir,{project,normal,c,s,anchor},scale) {
  const grip=project(w,anchor);
  const k=scale*dir, origin=dir>0 ? 0 : ctx.canvas.width;
  ctx.save();
  ctx.setTransform(scale*(1-2*c*c),-k*2*c*s,-k*2*s*c,scale*(1-2*s*s),
    origin+k*grip.x,scale*grip.y);
  ctx.textBaseline='middle';
  let font,color;
  for (const item of print) {
    const {x,y,width,height,image}=item;
    const u=dir>0 ? x-w : x;
    if (image) {
      if (!image.width || !image.height) continue;
      ctx.globalAlpha=.065;
      ctx.drawImage(image,u,y-anchor,width,height);
    } else {
      if (normal(dir>0 ? x+width : w-x,y)<0) continue;
      if (font!==item.font) ctx.font=font=item.font;
      if (color!==item.color) ctx.fillStyle=color=item.color;
      ctx.globalAlpha=.046;
      ctx.fillText(item.word,u,y-anchor);
    }
  }
  ctx.restore();
}

// Papier mat. La teinte s'assombrit doucement vers la courbure. L'autre
// page reçoit uniquement l'ombre diffuse de la silhouette.
function shade(ctx,{back,c,s,radius},dark) {
  if (radius<.1 || !back.length) return;
  const {x,y}=back[0], span=radius*1.65;
  const shadow=ctx.createLinearGradient(x,y,x-span*c,y-span*s);
  shadow.addColorStop(0,dark?'#07081183':'#31241735');
  shadow.addColorStop(.28,dark?'#0708114a':'#3124171b');
  shadow.addColorStop(.68,dark?'#07081112':'#31241706');
  shadow.addColorStop(1,dark?'#07081100':'#31241700');
  return shadow;
}

export function paper(view,rect,dir,y,preview) {
  const w=rect.width, album=view.classList.contains('board');
  const top=album?0:view.offsetTop, h=rect.height+top+(album?0:7);
  const anchor=clamp(y+top,0,h);
  const layer=document.createElement('div'), below=document.createElement('div');
  const page=document.createElement('div'), canvas=document.createElement('canvas');
  const ctx=canvas.getContext('2d');
  if (!ctx || !w || !h || w>4096 || h>4096) return null;
  const scale=Math.min(devicePixelRatio||1,2,Math.sqrt(1500000/(w*h)));
  canvas.width=Math.floor(w*scale);
  canvas.height=Math.floor(h*scale);
  // Ne pas produire un éclat de papier blanc sur une planche assombrie.
  if (album) {
    const light=view.querySelector('.pages').style.filter;
    if (light!=='brightness(100%)') canvas.style.filter=light;
  }
  layer.className='pageFold';
  layer.inert=true;
  layer.setAttribute('aria-hidden','true');
  layer.style.top=-top+'px';
  layer.style.height=h+'px';
  layer.style.visibility='hidden';
  below.className='underPage';
  page.className='nextPage';
  page.style.top=top+'px';
  page.style.height=rect.height+'px';
  below.append(page);
  layer.append(below,canvas);
  const print=ink(view,rect,top);
  const color=album?'#efe9db':getComputedStyle(view.parentElement).backgroundColor;
  const dark=!album && parseInt(color.match(/\d+/)?.[0],10)<115;
  // Le gris très sombre garde le bord visible sur les fonds noirs.
  const stock=dark ? (color==='rgb(0, 0, 0)'?'#151619':'#30343e') : color;
  view.append(layer);
  const cleanup=preview(dir,page);
  if (!cleanup) { layer.remove(); canvas.width=0; return null; }
  function draw(distance,dy) {
    if (distance<1) { layer.style.visibility='hidden'; return; }
    layer.style.visibility='visible';
    const model=bend(w,h,anchor,distance,dy);
    const {front,back,radius}=model;
    const edge=dir>0 ? w : 0;
    const points=front.map(({x,y})=>(dir>0 ? x : w-x).toFixed(2)+'px '+y.toFixed(2)+'px');
    below.style.clipPath='polygon('+edge+'px 0,'+points.join(',')+','+edge+'px 100%)';
    ctx.setTransform(scale*dir,0,0,scale,dir>0 ? 0 : canvas.width,0);
    ctx.clearRect(-1,-1,w+2,h+2);
    if (back.length<3) return;
    const path=outline(back);
    ctx.save();
    ctx.shadowColor='rgba(22,16,10,.27)';
    ctx.shadowOffsetX=dir*radius*.045*scale;
    ctx.shadowOffsetY=radius*.09*scale;
    ctx.shadowBlur=Math.min(42,radius*.65*scale);
    ctx.fillStyle=stock;
    ctx.fill(path);
    ctx.restore();
    ctx.save();
    ctx.clip(path);
    const wash=shade(ctx,model,dark);
    if (wash) { ctx.fillStyle=wash; ctx.fillRect(0,0,w,h); }
    reverse(ctx,print,w,dir,model,scale);
    ctx.restore();
  }
  return {draw,dispose() {
    cleanup();
    layer.remove();
    canvas.width=canvas.height=0;
  }};
}
