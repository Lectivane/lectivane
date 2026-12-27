import { localize, tr } from './locale.js';
import { esc, button, dataId, icon, key, norm, sameWork, submit, select, field, date } from './ui.js';
import { inLanguage } from './languages.js';
import { matchesFormat } from './media.js';

export const sources = {
  auto: tr('Automatique · tendances, nouveautés et classiques'),
  local: tr('Illustrations Lectivane'),
  gallery: tr('Uniquement les livres que je choisis'),
  trending: tr('Tendances du moment'),
  new: tr('Dernières nouveautés'),
  rated: tr('Les mieux notés'),
  sales: tr('Meilleures ventes en France'),
  audio: tr('Livres audio populaires'),
  requested: tr('Les plus demandés'),
  personal: tr('Selon les favoris du lecteur'),
  feed: tr('Liste fournie par un autre site'),
};

const defaultSource = 'local';
const validHash = value => /^[a-f0-9]{64}$/.test(value);
export const backgroundURL = hash => validHash(hash) ? '/api/highlights/' + hash : '';
const themes = {rives:tr('Les rives au crépuscule'), brume:tr('Paris sous la pluie'), cimes:tr('La citadelle des cimes')};
export function themeFor(book) {
  const genre=norm(book.genre);
  if (/policier|thriller|noir|mystere|crime|suspense|horreur|detective|enquete|polar/.test(genre)) return 'brume';
  if (/fantas|fiction scientifique|science fiction|aventure|mytholog|imaginaire|epique|manga/.test(genre)) return 'cimes';
  if (/romance|romantique|sentimental|historique|litterature|biograph|roman/.test(genre)) return 'rives';
  const seed=[...key(book)].reduce((h,c)=>(h*31+c.codePointAt(0))>>>0,0);
  return Object.keys(themes)[seed%3];
}
const themeURL = name => Object.hasOwn(themes,name) ? '/assets/'+name+'.webp' : '';
export const slideBackground = book => backgroundURL(book.hash) || themeURL(book.themeArt);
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
        illustration:original ? candidate.illustration : undefined, hash:art?.hash,
        focusX:art?.focusX,focusY:art?.focusY,brightness:art?.brightness,
        autoCredit:online && art===online ? online.credit : undefined, themeArt:original || art ? undefined : themeFor(book)});
    }
    return list;
  }
  // Keep the daily choices stable across queue refreshes.
  let picked;
  if (source==='auto') {
    const day=Math.floor(Date.now()/86400000);
    const sample=(row,n)=>{
      if (row.length<=n) return row;
      const i=day%row.length;
      return [...row.slice(i),...row.slice(0,i)].slice(0,n);
    };
    const fresh=['trending','new','sales','audio'].flatMap(id=>sample(eligible(fromRow(id)),2));
    picked=fresh.length ? eligible([...fresh,...sample(eligible(builtIn,true),3)]) : [];
  } else picked=eligible(choices,source==='local');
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
const providers={local:tr('Illustrations Lectivane'),applebooks:'Apple Books France',hardcover:'Hardcover',openlibrary:'Open Library',home:tr('Rubriques de l’accueil'),gallery:tr('Mes fonds personnalisés'),feed:tr('Liste externe')};
const charts={applebooks:['sales','new','audio','trending'],hardcover:['trending','new','rated','audio'],openlibrary:['trending','rated'],home:['auto','trending','new','rated','audio','sales','requested','personal']};
export const chartFields=(provider,source)=>(charts[provider] ?
  select('highlightSource',provider==='home'?tr('Rubrique'):tr('Classement'),Object.fromEntries(charts[provider].map(id=>[id,sources[id]])),source):'');
const countOptions=Object.fromEntries(Array.from({length:24},(_,i)=>[i+1,(i+1)+(i?tr(' titres'):tr(' titre'))]));
const titleArt=b=>slideBackground(b)||(/^[a-z]+$/.test(b.illustration||'')
  ? '/assets/'+b.illustration+'.webp'+(['alice','dorian'].includes(b.illustration)?'?v=3':'') : themeURL(themeFor(b)));
const editorActions=b=>`<div class="featureActions">${button('editArt',tr('Modifier'),'','link',dataId(b.id)+' aria-label="Modifier · '+esc(b.title)+'"')}${button('searchArtBook',tr('Chercher un fond'),'Search','link',dataId(b.id)+' aria-label="Chercher un fond · '+esc(b.title)+'"')}</div>`;
export function featuredSelection(slides,local=false,ids=[]) {
  return `<div class="${local?'localSelection':'rankedSelection'}">${slides.map((b,i)=>{
    const text=`<span class="featureCaption"><strong>${esc(b.caption?.title||b.title)}</strong><small>${esc(b.caption?.author||b.author)}${b.autoCredit?' · Openverse':''}</small></span>`;
    const picture=`<img src="${titleArt(b)}" style="${framing(b)}" loading="lazy" alt="">`;
    return local ? `<div class="featureTile"><label>${picture}<input type="checkbox" name="localBook" value="${esc(b.id)}" ${ids.includes(b.id)?'checked':''}>${text}</label></div>` :
      `<div class="featureRow"><span class="rankPosition">${i+1}</span>${picture}${text}${editorActions(b)}</div>`;
  }).join('')}</div>`;
}
export function highlightSettings(config={},catalogue=[]) {
  const enabled=config.enabled!==false;
  const source=config.source??defaultSource;
  const provider=config.provider||(['local','gallery','feed'].includes(source)?source:'home');
  const local=catalogue.filter(b=>b.illustration);
  const ids=(config.localIds?.length?config.localIds:local.map(b=>b.id)).slice(0,config.count||5);
  return localize`<section class="featureSettings">
    <div class="accessSetting">
      <label for="showHighlights">
        <span><span class="accessHeading">${icon('Sparkles',18)}<strong>À la une</strong></span>
          <small id="highlightHelp">${highlightHelp(enabled)}</small>
        </span>
        <input type="checkbox" role="switch" id="showHighlights" name="showHighlights" aria-label="Afficher À la une" aria-describedby="highlightHelp" aria-controls="highlightOptions" ${enabled?'checked':''}>
      </label>
    </div>
    <fieldset id="highlightOptions" ${enabled?'':'disabled hidden'}>
    <details class="featureDisclosure" open>
      <summary>Source et fonds <span id="currentSource">${esc(providers[provider])}</span></summary>
    <div class="featureBody">
      <div class="featureFields">
        ${select('highlightProvider',tr('Source des titres'),providers,provider)}
        ${select('highlightCount',tr('Maximum à afficher'),countOptions,String(config.count||5))}
        <div id="chartFields">${chartFields(provider,source)}</div>
        <div id="renewal" hidden>${select('highlightMode',tr('Actualisation'),{daily:tr('Chaque jour'),manual:tr('À ma demande')},config.mode||'daily')}</div>
      </div>
      <input type="hidden" name="localSelection" value="${esc(JSON.stringify(ids))}">
      <input type="hidden" name="updateChart" value="">
      <div class="featureStatus"><span id="rankStatus" role="status"></span>${button('refreshRanking',tr('Actualiser'),'RefreshCw','compact','hidden')}</div>
      <small id="sourceHint"></small>
      <div id="artChoices">${provider==='local'?featuredSelection(local,true,ids):''}</div>
      <div id="autoArtwork" ${['local','feed','gallery','personal','requested'].includes(source)?'hidden':''}>
        <label class="check"><input type="checkbox" name="autoArt" ${config.autoArt?'checked':''}> Rechercher un fond sur Openverse pour chaque titre</label>
        <small>Lectivane recherche un panorama avec le titre et l’auteur. Sans résultat, un paysage neutre est utilisé. Vos fonds manuels restent prioritaires.</small>
        ${config.openverseRetry>Date.now()?localize`<small role="status">Quota Openverse atteint. Prochain essai à partir du ${date(config.openverseRetry)}.</small>`:''}
      </div>
      <div id="artGallery" ${provider==='local'?'hidden':''}>${provider==='local'?'':galleryList(config)}</div>
    <details id="artAdvanced" ${provider==='local'?'hidden':source==='feed'?'open':''}><summary>Options avancées · fonds et flux externes</summary>
      <h4>Google Images</h4>
      ${field('serpKey',tr('Clé SerpApi (facultative)'),'password','','autocomplete="new-password" maxlength="160" placeholder="'+(config.googleImages?tr('Clé enregistrée · vide pour conserver'):tr('Coller la clé ici'))+'"')}
      <small>Pour Google Images, copiez votre clé depuis <a href="https://serpapi.com/manage-api-key" target="_blank" rel="noopener noreferrer">SerpApi</a>. Chaque recherche utilise votre quota. Wikimedia Commons fonctionne sans clé.</small>
      ${config.googleImages?localize('<label class="check"><input type="checkbox" name="clearKey"> Supprimer la clé enregistrée</label>'):''}
      <h4>Liste de livres d’un autre site</h4>
      <small>Laissez cette adresse vide si vous n’avez pas de serveur qui fournit des livres avec leurs illustrations.</small>
      ${field('highlightURL',tr('Adresse du flux JSON'),'url',config.url||'','autocomplete="off" placeholder="https://exemple.fr/selection.json" maxlength="1000"')}
      <details><summary>Exemple de flux</summary><pre>${esc(JSON.stringify({items:[{title:tr('Moby Dick'),author:tr('Herman Melville'),language:'fr',format:'book',background:'fonds/ocean.webp',textless:true}]},null,2))}</pre>
      <small>De 1 à 12 titres avec des panoramas sans texte hébergés sur le même serveur. Actualisation quotidienne.</small></details>
      ${highlightStatus(config)}
    </details>

    </div>
    </details>
    </fieldset>
  </section>`;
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
  const provider=charts[pick] && pick!=='home'?pick:'';
  const source=fields.highlightSource?.value||pick;
  return {
    enabled:true, ...(source==='local'?{}:{autoArt:!!fields.autoArt?.checked}),provider,source,count:Number(fields.highlightCount.value),
    mode:provider?fields.highlightMode.value:'daily',renew:!!fields.updateChart.value,
    ...(source==='local'?{localIds:JSON.parse(fields.localSelection.value)}:{}),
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
  const max=cfg.count;
  const status=form.querySelector('#rankStatus');
  const controls=form.querySelector('[data-action="refreshRanking"]');
  controls.hidden=form.querySelector('#renewal').hidden=!online;
  controls.disabled=!!form.waiting;
  form.querySelector('#chartFields').hidden=!charts[p];
  form.querySelector('#currentSource').textContent=providers[p];
  form.querySelector('#autoArtwork').hidden=['local','feed','gallery','personal','requested'].includes(cfg.source);
  form.querySelector('#artAdvanced').hidden=local;
  form.querySelector('#artGallery').hidden=local;
  const preview={...state,highlights:{...state.highlights,...cfg,ranked:ranking.ranked||[]}};
  if (local) {
    preview.highlights.localIds=[];
    preview.highlights.count=24;
  }
  const {slides,fallback}=highlights(preview,books,local?'any':language,'all');
  for (const b of slides) if (!books.has(b.id)) books.set(b.id,b);
  const ids=(cfg.localIds||[]).slice(0,max);
  if(local) f.localSelection.value=JSON.stringify(ids);
  const n=local?ids.length:slides.length;
  const hint=form.querySelector('#sourceHint');
  const selected=n===1?tr('1 titre sélectionné'):n+tr(' titres sélectionnés');
  status.textContent=local?selected+tr(' sur ')+max:online && form.waiting?tr('Chargement du classement…'):
    ranking.rankProblem && online?ranking.rankProblem:
    online && !n?tr('Aucun titre compatible avec la langue actuelle.'):
    selected+(online && ranking.rankedAt?' · '+date(ranking.rankedAt):'');
  hint.textContent=local?tr('Chaque classique conserve son illustration d’origine.')+' '+(n>=max?tr('Décochez un titre pour le remplacer ou augmentez le maximum.'):tr('Cochez les classiques à afficher sur l’accueil.')) :
    online?(cfg.mode==='manual'?(cfg.renew?tr('Nouveau classement prêt. Enregistrez pour le publier.'):tr('Le classement restera identique jusqu’à votre prochaine actualisation et son enregistrement.')):tr('Les premiers titres de ce classement sont repris chaque jour. Les textes et les fonds sont retrouvés si le livre revient.')) :
    p==='gallery'?tr('Ajoutez des titres depuis la fiche d’un livre avec « Fond à la une ».') :
    p==='feed'?tr('Indiquez l’adresse de la liste dans les options avancées.'):tr('Les titres suivent vos rubriques de découverte.');
  if(fallback) hint.textContent+=tr(' En attendant, les illustrations Lectivane sont utilisées.');
  const container=form.querySelector('#artChoices');
  const focused=container.contains(document.activeElement)?document.activeElement.value:null;
  container.innerHTML=featuredSelection(slides,local,ids);
  if (local) for(const box of container.querySelectorAll('input')){
    box.disabled=!box.checked && n>=max;
    if(box.value===focused) box.focus({preventScroll:true});
  }
  form.querySelector('#artGallery').innerHTML=local || p==='gallery'?'':galleryList(state.highlights);
}
export function highlightStatus(config) {
  if (!config?.url || ['local','gallery'].includes(config.source)) return '';
  const count = (config.items||[]).filter(i=>i.origin==='feed').length;
  return localize`<div class="line"><span>À la une · ${count} fond(s)</span><small>${config.loading ? tr('En cours…') : config.refreshed ? date(config.refreshed) : tr('En attente')}</small></div>
    ${config.problem?`<small class="danger">${esc(config.problem)}</small>`:''}`;
}
export function artworkForm(book,config) {
  const caption=config?.captions?.find(c=>c.id===book.id)||{};
  const art=config?.items?.find(i=>i.origin==='gallery' && i.id===book.id);
  const feed=matchedArt(book,[(config?.items||[]).filter(i=>i.origin==='feed')]);
  const online=config?.autoArt && config.automatic?.find(i=>i.id===book.id);
  const current=backgroundURL(art?.hash || feed?.hash || online?.hash);
  const range=(name,label,value,min=0,max=100)=>`<label class="field">${label}<input type="range" min="${min}" max="${max}" name="${name}" value="${Number(value)}"></label>`;
  const query=(book.title.split(/\s+[-–—]\s+|:\s+/)[0]+' '+(book.author==='Auteur inconnu'?'':book.author||'')).trim().slice(0,180);
  return localize`<form data-form="uploadArt" ${dataId(book.id)}>
    <div class="artPreview" style="${framing(art)}">
      <img src="${current||themeURL(themeFor(book))}" data-current="${current}" alt="">
      <canvas hidden></canvas><div><small>${icon('Sparkles',14)} À LA UNE</small>
      <b>${esc(caption.title||book.title)}</b><span>${esc(caption.author||book.author)}</span></div>
    </div>
    <label class="check"><input type="checkbox" name="mobile"> Aperçu sur téléphone</label>
    ${!art && !feed && online && /^https:\/\//.test(online.page)?localize`<small>Fond automatique · <a href="${esc(online.page)}" target="_blank" rel="noopener noreferrer">Openverse · ${esc(online.credit)}</a></small>`:''}
    <details class="artCopy"><summary>Texte à afficher à la une</summary>
      <small>Laissez les champs vides pour utiliser la fiche d’origine. Ces textes sont visibles par tous sur l’accueil.</small>
      ${field('artTitle',tr('Titre'),'text',caption.title,'maxlength="160" placeholder="'+esc(book.title)+'"')}
      ${field('artAuthor',tr('Auteur'),'text',caption.author,'maxlength="100" placeholder="'+esc(book.author)+'"')}
      <label class="field">Accroche<textarea name="artDescription" rows="3" maxlength="500" placeholder="${esc(book.description?.slice(0,120)||tr('Courte présentation du livre'))}">${esc(caption.description)}</textarea></label>
    </details>
    <div class="artRanges">${range('focusX','Gauche / droite',art?.focusX??70)}${range('focusY','Haut / bas',art?.focusY??50)}${range('brightness',tr('Luminosité'),art?.brightness??100,50,120)}</div>
    <small>Le cadrage s’applique quand une partie de l’image dépasse le cadre.</small>
    ${select('panorama',tr('Illustration'),{...(current?{current:tr('Fond actuel')}:{}),...themes},current?'current':themeFor(book))}
    <details class="artWeb" data-google="${!!config?.googleImages}"><summary>${icon('Search',16)} Chercher une image sur le Web</summary>
      <div class="artFields">
        ${select('artProvider',tr('Source'),{openverse:tr('Openverse · sans clé'),commons:tr('Wikimedia Commons · sans clé'),google:'Google Images'},'openverse')}
        <div class="artKeyHint" hidden>
          <strong>Activer Google Images dans Lectivane</strong>
          <small>SerpApi est un service indépendant qui fournit les résultats de Google Images. Ajoutez votre <a href="https://serpapi.com/manage-api-key" target="_blank" rel="noopener noreferrer">clé SerpApi</a> dans Accueil par défaut du serveur → À la une → Source et fonds → Options avancées.</small>
          ${button('useOpenverse',tr('Chercher sans clé avec Openverse'),'Search','link')}
        </div>
        ${field('artQuery',tr('Mots-clés'),'search',query,'maxlength="180" autocomplete="off"')}
        <small>Essayez un lieu ou une scène du livre. Seuls les mots-clés sont transmis à la source. Vérifiez la licence sur le site d’origine avant de publier.</small>
        <div class="actions">${button('findArtwork',tr('Afficher les images'),'Search','primary')}
        <a class="artSearch" href="https://www.google.com/search?tbm=isch&amp;q=${encodeURIComponent(query)}" target="_blank" rel="noopener noreferrer">Google Images dans un autre onglet ${icon('ExternalLink',14)}</a></div>
        <small class="artStatus" role="status"></small>
        <section class="artViewer" aria-label="Visionneuse de fonds" hidden>
          <div class="artStage">
            <canvas role="img" aria-label="Image sélectionnée"></canvas>
            <button type="button" data-action="stepArt" data-step="-1" aria-label="Image précédente">${icon('ChevronLeft')}</button>
            <button type="button" data-action="stepArt" data-step="1" aria-label="Image suivante">${icon('ChevronRight')}</button>
            <span class="artIndex" aria-live="polite"></span>
          </div>
          <div class="artCaption"><a target="_blank" rel="noopener noreferrer"></a>
            ${button('frameArt',tr('Ajuster ce fond'),'SlidersHorizontal','primary')}</div>
        </section>
        <div class="artResults"></div>
      </div>
    </details>
    <label class="field">Ou importer un fond panoramique<input type="file" name="picture" accept="image/jpeg,image/png,image/webp"></label>
    <small>JPEG, PNG ou WebP · 3 Mio maximum. Idéalement 2 000 × 650 px avec le sujet à droite.</small>
    <label class="check"><input type="checkbox" name="textless"><span>Enregistrer ce fond. Je peux utiliser cette image sans texte, distincte de la couverture, sur l’accueil.</span></label>
    <small>Ce fond sera utilisé quand le livre est à la une. Pour gérer le carrousel, ouvrez Paramètres → Accueil par défaut du serveur → À la une.</small>
    ${submit(tr('Enregistrer les modifications'),'Check')}
    ${art?button('removeArt',tr('Retirer le fond personnalisé'),'Trash2','link',dataId(book.id)):''}
  </form>`;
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
    preview.querySelector('canvas').hidden=true;
    const img=preview.querySelector('img');
    img.src=themeURL(form.elements.panorama.value)||img.dataset.current;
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
