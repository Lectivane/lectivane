import { localize, tr } from './locale.js';
import { esc, button, dataId, icon, key, norm, sameWork, date, coverSources, coverFrame, displayKind } from './ui.js';
import { inLanguage } from './languages.js';
import { matchesFormat } from './media.js';


const defaultSource = 'local';
const validHash = value => /^[a-f0-9]{64}$/.test(value);
export const backgroundURL = hash => validHash(hash) ? '/api/highlights/' + hash : '';
const themes = ['rives','brume','cimes'];
export function themeFor(book) {
  const genre=norm(book.genre);
  if (/policier|thriller|noir|mystere|crime|suspense|horreur|detective|enquete|polar/.test(genre)) return 'brume';
  if (/fantas|fiction scientifique|science fiction|aventure|mytholog|imaginaire|epique|manga/.test(genre)) return 'cimes';
  if (/romance|romantique|sentimental|historique|litterature|biograph|roman/.test(genre)) return 'rives';
  const seed=[...key(book)].reduce((h,c)=>(h*31+c.codePointAt(0))>>>0,0);
  return themes[seed%themes.length];
}
const themeURL = name => themes.includes(name) ? '/assets/'+name+'.webp' : '';
export const slideBackground = book => backgroundURL(book.hash) || themeURL(book.themeArt);
function chartJacket(book,source,filter='all',classification) {
  if (!['auto','trending','new','rated','sales','audio'].includes(source)) return;
  const audio=filter==='audio' || filter==='all' && (source==='audio' || book.preferred==='audio' || book.formats?.length===1 && book.formats[0]==='audio');
  const sources=coverSources(book,audio?'audio':'book');
  // Only URLs constructed by Lectivane's metadata proxy can become backgrounds.
  if (sources.catalogue) return {...sources,audio,kind:displayKind(book,audio?'audio':'book',classification)};
}
export function jacketArt(book,priority=false) {
  const {picture,fallback,audio}=book.jacket;
  const image=`<img alt="" src="${esc(picture)}" ${priority?'fetchpriority="high"':'loading="lazy"'} data-fallback="${esc(fallback)}">`;
  return `<span aria-hidden="true" class="jacketArt" data-theme="${themeFor(book)}" style="--jacket:url('${esc(picture)}')">
    ${coverFrame(audio?'audio':book.jacket.kind||displayKind(book,'book'),`<span class="cover">${image}</span>`)}</span>`;
}
export function jacketError(img) {
  const frame=img.closest('.jacketArt'), next=img.dataset.fallback;
  if (!frame) return;
  if(next){
    delete img.dataset.fallback;
    frame.style.setProperty('--jacket',"url('"+next+"')");
    img.src=next;
    return;
  }
  frame.style.setProperty('--jacket',"url('"+themeURL(frame.dataset.theme)+"')");
  frame.classList.add('landscape');
  frame.replaceChildren();
}
export function framing(art={}) {
  const percent=(n,f,min=0,max=100)=>Number.isInteger(n) && n>=min && n<=max?n:f;
  return `--art-x:${percent(art.focusX,70)}%;--art-y:${percent(art.focusY,50)}%;--art-light:${percent(art.brightness,100,50,120)}%`;
}

function matchedArt(book, groups) {
  for (const group of groups) {
    const art=group.find(b=>b.id===book.id) || group.find(b=>
      (!b.seriesNumber || !book.seriesNumber || String(b.seriesNumber)===String(book.seriesNumber)) && sameWork(b,book));
    if (art) return art;
  }
}

// The illustrated catalogue pairs each classic with its own immutable artwork.
// Only dynamic selections use gallery, feed or Openverse backgrounds.
export function highlights(state, books, language, format) {
  if (state.highlights?.enabled===false) return {slides:[],fallback:false};
  const {source=defaultSource, items=[],provider,ranked,localIds,count=5,captions} = state.highlights || {};
  const builtIn = state.catalogue.filter(b=>b.illustration);
  const gallery = items.filter(b=>b.origin==='gallery' && validHash(b.hash));
  const feed = items.filter(b=>b.origin==='feed' && validHash(b.hash));
  const automatic = source!=='local' && state.highlights?.autoArt ? (state.highlights.automatic || []).filter(b=>validHash(b.hash)) : [];
  const fromRow = id => (state.discovery?.rows?.[id] || []).map(item=>books.get(item.id)).filter(Boolean);
  const local=localIds?.length ? localIds.map(id=>builtIn.find(b=>b.id===id)).filter(Boolean) : builtIn;
  const choices = provider ? ranked||[] : source==='local' ? local : source==='feed' ? feed : source==='gallery' ? gallery : fromRow(source);
  function eligible(candidates, originals=false) {
    const list=[], seen = new Set();
    for (const candidate of candidates) {
      const book=inLanguage(candidate,language);
      if (!matchesFormat(book,format,state.classification)) continue;
      const label = key(book)+'|'+(book.seriesNumber||'');
      if (seen.has(label)) continue;
      const original=originals || (source==='auto' && builtIn.some(b=>b.id===book.id));
      const online=automatic.find(i=>i.id===book.id);
      const art=original ? undefined : matchedArt(book,[gallery,feed]) || online;
      seen.add(label);
      list.push({...book, caption:original ? undefined : captions?.find(c=>c.id===book.id),
        jacket:original || art ? undefined : chartJacket(book,source,format,state.classification),
        illustration:original ? candidate.illustration : undefined, hash:art?.hash,
        focusX:art?.focusX,focusY:art?.focusY,brightness:art?.brightness,
        autoCredit:online && art===online ? online.credit : undefined, themeArt:original || art ? undefined : themeFor(book)});
    }
    return list;
  }
  // The server selects the same rotation for the carousel and artwork lookup.
  const daily=state.highlights?.rotation?.[format] || [];
  const picked=source==='auto'
    ? eligible(daily.map(id=>builtIn.find(b=>b.id===id) || books.get(id)).filter(Boolean))
    : eligible(choices,source==='local');
  const fallback=!provider && !picked.length && source!=='local';
  return { slides: (fallback ? eligible(builtIn,true) : picked).slice(0,count), fallback };
}

// Use fixed pages. A sliding window used to pin the active dot in the middle.
export function slideIndicators(ids,artwork,at) {
  const total=ids.length;
  if(total<2) return '';
  const pages=Math.ceil(total/5), page=Math.floor(at*pages/total);
  const start=Math.ceil(page*total/pages),end=Math.ceil((page+1)*total/pages);
  return localize`<div class="dots" role="group" aria-label="Choisir un titre à la une">
    ${ids.slice(start,end).map((id,i)=>{
      const book=artwork.get(id),title=esc(book.caption?.title||book.title),pos=i+start;
      return localize`<button aria-label="${pos+1} sur ${total} · ${title}" title="${title}" data-action="slide" data-id="${pos}" aria-pressed="${pos===at}"></button>`;
    }).join('')}
    ${total>5?`<span class="slideCount" aria-hidden="true">${at+1} / ${total}</span>`:''}</div>`;
}

export function artworkChoices(books,query='',featured=[],limit=12) {
  const parts=norm(query).split(' ').filter(Boolean);
  const list=[];
  for (const book of parts.length ? books.values() : featured) {
    if (!book.title || book.provisional || list.some(x=>x.id===book.id)) continue;
    const text=norm([book.title,book.author,book.isbn].join(' '));
    if (!parts.every(word=>text.includes(word))) continue;
    list.push(book);
    if(list.length===limit) break;
  }
  if (!list.length) return localize('<small>Aucun titre disponible ici. Recherchez le livre depuis l’accueil et ouvrez sa fiche.</small>');
  return list.map(book=>{
    const url=titleArt(book);
    return `<button type="button" class="artRow" data-action="editArt" ${dataId(book.id)}>
      <img alt="" src="${url}" loading="lazy"><span><b>${esc(book.title)}</b><small>${esc([book.author,book.provider].filter(Boolean).join(' · '))}</small></span>${icon('ChevronRight',16)}</button>`;
  }).join('');
}

export const highlightHelp = enabled => enabled ?
  tr('Vous choisissez la source pour tous les comptes. Par défaut, le carrousel présente les classiques illustrés de Lectivane.') :
  tr('Le carrousel sera masqué pour tout le monde. Vos fonds et vos réglages sont conservés.');
export function chartFields(form,source) {
  const f=form.elements;
  const template=form.querySelector('template[data-chart="'+f.highlightProvider.value+'"]');
  form.querySelector('#chartFields').replaceChildren(...(template?[template.content.cloneNode(true)]:[]));
  if(source && f.highlightSource && [...f.highlightSource.options].some(o=>o.value===source)) f.highlightSource.value=source;
}
export function prepareHighlights(form) {
  const f=form.elements;
  form.querySelector('#highlightHelp').textContent=highlightHelp(f.showHighlights.checked);
  chartFields(form,form.querySelector('.featureSettings').dataset.source);
  const retry=form.querySelector('[data-retry]');
  if(retry && Number(retry.dataset.retry)>Date.now()){
    retry.hidden=false;
    retry.append(date(Number(retry.dataset.retry))+'.');
  }
  const refreshed=form.querySelector('[data-refreshed]');
  if(refreshed) refreshed.textContent=date(Number(refreshed.dataset.refreshed));
}
const titleArt=b=>slideBackground(b)||(/^[a-z]+$/.test(b.illustration||'')
  ? '/assets/'+b.illustration+'.webp'+(['alice','dorian'].includes(b.illustration)?'?v=3':'') : themeURL(themeFor(b)));
const editorActions=b=>`<div class="featureActions">${button('editArt',tr('Modifier'),'','link',dataId(b.id)+' aria-label="Modifier · '+esc(b.title)+'"')}${button('searchArtBook',tr('Chercher un fond'),'Search','link',dataId(b.id)+' aria-label="Chercher un fond · '+esc(b.title)+'"')}</div>`;
export function featuredSelection(slides,local=false,ids=[]) {
  return `<div class="${local?'localSelection':'rankedSelection'}">${slides.map((b,i)=>{
    const text=`<span class="featureCaption"><strong>${esc(b.caption?.title||b.title)}</strong><small>${esc(b.caption?.author||b.author)}${b.autoCredit?' · Openverse':''}</small></span>`;
    const picture=b.jacket ? jacketArt(b) : `<img src="${titleArt(b)}" style="${framing(b)}" loading="lazy" alt="">`;
    const position=ids.indexOf(b.id)+1;
    return local ? `<div class="featureTile"><label>${picture}<input type="checkbox" name="localBook" value="${esc(b.id)}" ${position?'checked':''}>${position?`<span class="featureNumber">${position}</span>`:''}${text}</label></div>` :
      `<div class="featureRow"><span class="rankPosition">${i+1}</span>${picture}${text}${editorActions(b)}</div>`;
  }).join('')}</div>`;
}
export function galleryList(config={}) {
  const gallery=(config.items||[]).filter(b=>b.origin==='gallery');
  if(!gallery.length) return '';
  return localize`<details><summary>Fonds enregistrés (${gallery.length})</summary>
    <div class="artList">${artworkChoices(new Map(),'',gallery,Infinity)}</div></details>`;
}
export function highlightPreferences(fields) {
  if (!fields.showHighlights.checked) return {enabled:false};
  const pick=fields.highlightProvider.value;
  const provider=fields.highlightSource && pick!=='home'?pick:'';
  const source=fields.highlightSource?.value||pick;
  return {
    enabled:true, provider,source,
    mode:provider?fields.highlightMode.value:'daily',renew:!!fields.updateChart.value,
    ...(source==='local'?{localIds:JSON.parse(fields.localSelection.value),shuffleLocal:fields.shuffleLocal.checked}:
      {autoArt:!!fields.autoArt?.checked,count:Number(fields.highlightCount.value)}),
    url:fields.highlightURL.value.trim(),serpKey:source==='local'?'':fields.serpKey.value,clearKey:source!=='local' && !!fields.clearKey?.checked,
  };
}
// The settings preview is independent from the reader's current format tab.
export function renderSelection(form,state,books,language) {
  const f=form.elements, p=f.highlightProvider.value;
  const cfg=highlightPreferences(f);
  if (!cfg.enabled) return;
  const local=p==='local', online=!!cfg.provider;
  const ranking=form.ranking||state.highlights||{};
  f.highlightCount.closest('label').hidden=local;
  form.querySelector('#localOrder').hidden=!local;
  const status=form.querySelector('#rankStatus');
  const controls=form.querySelector('[data-action="refreshRanking"]');
  controls.hidden=form.querySelector('#renewal').hidden=!online;
  controls.disabled=!!form.waiting;
  form.querySelector('#chartFields').hidden=!f.highlightSource;
  form.querySelector('#currentSource').textContent=f.highlightProvider.selectedOptions[0].textContent;
  form.querySelector('#autoArtwork').hidden=['local','feed','gallery','personal','requested'].includes(cfg.source);
  form.querySelector('#artAdvanced').hidden=local;
  form.querySelector('#artGallery').hidden=local;
  const preview={...state,highlights:{...state.highlights,...cfg,ranked:ranking.ranked||[]}};
  if (local) {
    preview.highlights.localIds=[];
    preview.highlights.count=state.catalogue.length;
  }
  const {slides,fallback}=highlights(preview,books,local?'any':language,'all');
  form.previewSlides=slides;
  for (const b of slides) if (!books.has(b.id)) books.set(b.id,b);
  const ids=cfg.localIds||[];
  const n=local?ids.length:slides.length;
  const hint=form.querySelector('#sourceHint');
  const selected=n===1?tr('1 titre sélectionné'):n+tr(' titres sélectionnés');
  status.textContent=local?(n===1?tr('1 titre à afficher'):n+tr(' titres à afficher')):online && form.waiting?tr('Chargement du classement…'):
    ranking.rankProblem && online?ranking.rankProblem:
    online && !n?tr('Aucun titre compatible avec la langue actuelle.'):
    selected+(online && ranking.rankedAt?' · '+date(ranking.rankedAt):'');
  hint.textContent=local?(!n?tr('Choisissez au moins un classique de Lectivane.'):cfg.shuffleLocal?
    tr('Les titres sont mélangés à chaque ouverture de l’accueil. Votre sélection reste numérotée.'):
    tr('Les titres s’affichent dans l’ordre de sélection. Décochez puis recochez un titre pour le placer à la fin.')) :
    online?(cfg.mode==='manual'?(cfg.renew?tr('Nouveau classement prêt. Enregistrez pour le publier.'):tr('Le classement restera identique jusqu’à votre prochaine actualisation et son enregistrement.')):tr('Les premiers titres de ce classement sont repris chaque jour. Les textes et les fonds sont retrouvés si le livre revient.')) :
    p==='gallery'?tr('Ajoutez des titres depuis la fiche d’un livre avec « Fond à la une ».') :
    p==='feed'?tr('Indiquez l’adresse de la liste dans les options avancées.'):tr('Les titres suivent vos rubriques de découverte.');
  if(fallback) hint.textContent+=tr(' En attendant, les illustrations Lectivane sont utilisées.');
  const container=form.querySelector('#artChoices');
  const focused=container.contains(document.activeElement)?document.activeElement.value:null;
  container.innerHTML=featuredSelection(slides,local,ids);
  if (local) for(const box of container.querySelectorAll('input')){
    if(!n) box.setCustomValidity(hint.textContent);
    if(box.value===focused) box.focus({preventScroll:true});
  }
  form.querySelector('#artGallery').innerHTML=local || p==='gallery'?'':galleryList(state.highlights);
}
export function prepareArtwork(form,book,config,hash) {
  const slide=form.draft?.form.previewSlides.find(s=>s.id===book.id);
  const feed=matchedArt(book,[(config?.items||[]).filter(i=>i.origin==='feed')]);
  const online=config?.autoArt && config.automatic?.find(i=>i.id===book.id);
  const current=backgroundURL(hash || (slide ? slide.hash : feed?.hash || online?.hash));
  const jacket=slide ? slide.jacket : chartJacket(book,config?.source);
  const img=form.querySelector('.artPreview img');
  img.dataset.current=current;
  if(!current){
    form.elements.panorama.options[0].remove();
    if(jacket){
      form.elements.panorama.add(new Option(tr('Couleurs fondues'),'jacket',true,true),0);
      img.parentElement.insertAdjacentHTML('beforeend',jacketArt({...book,jacket}));
    }else form.elements.panorama.value=themeFor(book);
  }
  showPanorama(form);
  if(!hash && !feed && online && current===backgroundURL(online.hash) && /^https:\/\//.test(online.page)){
    const credit=form.querySelector('[data-credit]');
    const link=credit.querySelector('a');
    link.href=online.page;
    link.textContent='Openverse · '+online.credit;
    credit.hidden=false;
  }
  updateArtwork(form,'artQuery');
}
function showPanorama(form){
  const preview=form.querySelector('.artPreview'), img=preview.querySelector(':scope > img');
  const value=form.elements.panorama.value, automatic=value==='jacket';
  const jacket=preview.querySelector('.jacketArt');
  if(jacket) jacket.hidden=!automatic;
  preview.classList.toggle('blended',automatic);
  img.hidden=automatic || value==='custom';
  if(!img.hidden) img.src=themeURL(value)||img.dataset.current;
  form.querySelector('.artRanges').hidden=automatic;
  form.elements.textless.closest('label').hidden=automatic;
}
const position = form => Object.fromEntries(['focusX','focusY','brightness'].map(k=>[k, Number(form.elements[k].value)]));
export function updateArtwork(form,field) {
  const preview=form.querySelector('.artPreview');
  for(const [name,selector] of [['artTitle','b'],['artAuthor','span']]) {
    const input=form.elements[name];
    preview.querySelector(selector).textContent=input.value.trim()||input.placeholder;
  }
  preview.setAttribute('style',framing(position(form)));
  preview.classList.toggle('artMobile',form.elements.mobile.checked);
  if (field==='panorama') {
    clearArtwork(form);
    form.elements.picture.value='';
  }
  if(field==='artQuery'||field==='artProvider'){
    form.querySelector('.artSearch').href='https://www.google.com/search?tbm=isch&q='+encodeURIComponent(form.elements.artQuery.value);
    const needsKey=form.elements.artProvider.value==='google'&&form.querySelector('.artWeb').dataset.google!=='true';
    form.querySelector('.artKeyHint').hidden=!needsKey;
    form.querySelector('[data-action="findArtwork"]').hidden=needsKey;
    resetViewer(form);
    searches.delete(form);
    form.querySelector('.artStatus').textContent='';
    form.querySelector('.artResults').replaceChildren();
  }
}
const searches=new WeakMap(), pictures=new WeakMap(), selections=new WeakMap();
function resetViewer(form) {
  selections.get(form)?.abort();
  selections.delete(form);
  const viewer=form.querySelector('.artViewer');
  viewer.hidden=true;
  delete viewer.dataset.token;
}
export function clearArtwork(form) {
  resetViewer(form);
  pictures.delete(form);
  form.elements.panorama.querySelector('option[value="custom"]')?.remove();
  form.querySelector('.artPreview canvas').hidden=true;
  showPanorama(form);
  form.querySelector('.artStatus').textContent='';
  form.elements.textless.checked=false;
  for (const btn of form.querySelectorAll('[data-action="pickArtwork"]')) btn.setAttribute('aria-pressed','false');
}
export function artResults(items) {
  return items.filter(item=>validHash(item.token)&&/^https:\/\//i.test(item.page)).map(item=>localize`<div>
    <button type="button" aria-pressed="false" class="artPick" data-action="pickArtwork" data-token="${item.token}" title="${esc(item.title)}" aria-label="Essayer ce fond · ${esc(item.title)}">
      <img alt="" loading="lazy" src="/api/art/preview?token=${item.token}"><span>${esc(item.width)} × ${esc(item.height)}</span>
    </button>
    <a target="_blank" rel="noopener noreferrer" href="${esc(item.page)}" title="${esc(item.title)}">${esc(item.source)} ${icon('ExternalLink',12)}</a>
    </div>`).join('');
}
export async function searchArtwork(form,api) {
  resetViewer(form);
  const q=form.elements.artQuery.value.trim(), provider=form.elements.artProvider.value;
  if(provider==='google'&&form.querySelector('.artWeb').dataset.google!=='true') return;
  const status=form.querySelector('.artStatus'), grid=form.querySelector('.artResults');
  const attempt={};
  searches.set(form,attempt);
  grid.replaceChildren();
  if(q.length<2) {status.textContent=tr('Précisez les mots-clés de la recherche.'); return;}
  status.textContent=tr('Recherche de panoramas…');
  try {
    const {items}=await api('art/search',{q,provider});
    if (searches.get(form)!==attempt) return;
    grid.innerHTML=artResults(items);
    status.textContent=grid.children.length ? tr('Cliquez sur une image pour la placer en fond. Vous pourrez la modifier avant de publier.') : tr('Aucun panorama compatible. Essayez un lieu, un paysage ou un titre plus court.');
    if(grid.children.length) status.scrollIntoView({block:'nearest'});
  } catch(err) {
    if (searches.get(form)===attempt) status.textContent=err.message;
  }
}
export function stepArtwork(form, step) {
  const choices=[...form.querySelectorAll('.artPick')];
  if (!choices.length) return;
  const active=form.querySelector('.artViewer').dataset.token;
  const index=choices.findIndex(el=>el.dataset.token===active);
  const next=index<0 ? (step<0?choices.length-1:0) : (index+step+choices.length)%choices.length;
  return selectArtwork(form,choices[next].dataset.token);
}
export async function selectArtwork(form,token) {
  if(!validHash(token)) return;
  const status=form.querySelector('.artStatus'), input=form.elements.picture;
  const viewer=form.querySelector('.artViewer'), choices=[...form.querySelectorAll('.artPick')];
  const index=choices.findIndex(el=>el.dataset.token===token);
  if (index<0) return;
  selections.get(form)?.abort();
  const attempt=new AbortController();
  selections.set(form,attempt);
  viewer.dataset.token=token;
  viewer.setAttribute('aria-busy','true');
  viewer.querySelector('[data-action="frameArt"]').disabled=true;
  status.textContent=tr('Chargement du fond…');
  try {
    const res=await fetch('/api/art/preview?token='+token+'&full=1',{redirect:'error',signal:attempt.signal});
    if(!res.ok) throw new Error(tr('Image expirée ou indisponible. Essayez un autre fond ou relancez la recherche.'));
    const blob=await res.blob();
    if(selections.get(form)!==attempt || !form.isConnected) return;
    if (!await previewArtwork(input,blob,attempt)) return;
    const chosen=choices[index], source=chosen.nextElementSibling;
    const link=viewer.querySelector('a');
    link.href=source.href;
    link.textContent=source.textContent.trim()+' ↗ · '+chosen.title;
    link.title=chosen.title;
    const canvas=viewer.querySelector('canvas'), preview=form.querySelector('.artPreview canvas');
    canvas.width=preview.width;
    canvas.height=preview.height;
    canvas.getContext('2d').drawImage(preview,0,0);
    canvas.setAttribute('aria-label',chosen.title || tr('Image sélectionnée'));
    const fallback=chosen.querySelector('small');
    if(fallback) {
      const thumb=document.createElement('canvas');
      thumb.width=300;
      thumb.height=Math.round(300*preview.height/preview.width);
      thumb.getContext('2d').drawImage(preview,0,0,thumb.width,thumb.height);
      fallback.replaceWith(thumb);
    }
    viewer.querySelector('.artIndex').textContent=(index+1)+' / '+choices.length+' · '+chosen.querySelector('span').textContent;
    for (const nav of viewer.querySelectorAll('[data-action="stepArt"]')) nav.hidden=choices.length<2;
    viewer.hidden=false;
    for (const btn of form.querySelectorAll('[data-action="pickArtwork"]')) btn.setAttribute('aria-pressed',String(btn.dataset.token===token));
    const rail=form.querySelector('.artResults');
    rail.scrollLeft=chosen.offsetLeft-rail.offsetLeft-(rail.clientWidth-chosen.offsetWidth)/2;
    status.textContent=tr('Fond appliqué à l’aperçu. Vérifiez la source et enregistrez pour le publier.');
    viewer.scrollIntoView({block:'center'});
  } catch(err) {
    if(selections.get(form)===attempt) {
      status.textContent=err.message;
      viewer.dataset.token=choices.find(el=>el.getAttribute('aria-pressed')==='true')?.dataset.token || '';
    }
  } finally {
    if(selections.get(form)===attempt) {
      viewer.setAttribute('aria-busy','false');
      viewer.querySelector('[data-action="frameArt"]').disabled=false;
      selections.delete(form);
    }
  }
}
export async function artworkPayload(form,id) {
  if(selections.has(form)) throw new Error(tr('Attendez la fin du chargement du fond.'));
  const fields=form.elements;
  const img=form.querySelector('.artPreview img');
  const path=themeURL(fields.panorama.value)||img.dataset.current;
  let file=pictures.get(form)||fields.picture.files[0];
  const caption={title:fields.artTitle.value.trim(),author:fields.artAuthor.value.trim(),description:fields.artDescription.value.trim()};
  if(!file && fields.panorama.value==='jacket') return {id,caption,textOnly:true};
  if (!fields.textless.checked) {
    if(file || !fields.panorama.selectedOptions[0].defaultSelected ||
       ['focusX','focusY','brightness'].some(k=>fields[k].value!==fields[k].defaultValue))
      throw new Error(tr('Confirmez que vous pouvez utiliser le fond choisi.'));
    return {id,caption,textOnly:true};
  }
  if(!file && !(fields.panorama.value==='current' && form.querySelector('[data-action="removeArt"]'))) {
    if(!/^\/(?:assets\/[a-z]+\.webp|api\/highlights\/[0-9a-f]{64})$/.test(path)) throw new Error(tr('Choisissez un fond.'));
    const res=await fetch(path,{redirect:'error'});
    if (!res.ok) throw new Error(tr('Ce fond est inaccessible.'));
    file=await res.blob();
  }
  return {id,caption,...position(form),picture:file?await pictureData(file):undefined,textless:true};
}
export async function previewArtwork(input,webFile,attempt) {
  const form=input.form, canvas=form.querySelector('.artPreview canvas'), file=webFile||input.files[0];
  if (!webFile) canvas.hidden=true;
  if (!file) return;
  if (file.size>3*1024*1024) {input.value='';throw new Error(tr('Choisissez une image de 3 Mio maximum.'));}
  const image=await createImageBitmap(file);
  try {
    if (!form.isConnected || (webFile ? selections.get(form)!==attempt : (pictures.get(form)||input.files[0])!==file)) return;
    if (image.width<960||image.height<360||image.width<1.6*image.height||image.width*image.height>16000000) {
      if(!webFile) {input.value='';pictures.delete(form);}
      throw new Error(tr('Choisissez un panorama de 960 × 360 px minimum, au moins 1,6 fois plus large que haut.'));
    }
    canvas.width=1000;
    canvas.height=Math.round(1000*image.height/image.width);
    canvas.getContext('2d').drawImage(image,0,0,canvas.width,canvas.height);
    if(webFile){
      input.value='';
      form.elements.textless.checked=false;
      pictures.set(form,webFile);
    }
    const presets=form.elements.panorama;
    presets.querySelector('option[value="custom"]')?.remove();
    const custom=new Option(webFile?tr('Image choisie sur le Web'):tr('Image importée'),'custom',false,true);
    custom.disabled=true;
    presets.add(custom,0);
    presets.value='custom';
    showPanorama(form);
    canvas.hidden=false;
    return true;
  } finally {image.close();}
}
export function pictureData(file) {
  return new Promise((resolve,reject)=>{
    if (!file || file.size>3*1024*1024) return reject(new Error(tr('Choisissez une image de 3 Mio maximum.')));
    const reader=new FileReader();
    reader.onload=()=>resolve(reader.result.split(',')[1]);
    reader.onerror=()=>reject(new Error(tr('Fichier illisible.')));
    reader.readAsDataURL(file);
  });
}
