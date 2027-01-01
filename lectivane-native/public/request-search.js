import {tr} from './locale.js';
import {cover,esc,icon,categoryName,bookKind,formatEdition,submit,select,permission} from './ui.js';
import {catalogueRank,catalogueISBN,localSearch} from './catalogue-search.js';
import {languageCode,languageNames,inLanguage} from './languages.js';

// Keep distinct editions and volumes, even when the main catalogue groups a work.
export function requestEditions(books,q,lang,state){
  const found=new Map(),requestedISBN=catalogueISBN(q);
  for(const book of books){
    if(!book?.id || !book.title || !book.formats?.length)continue;
    for(const format of inLanguage(book,lang)?.formats || []){
      const kind=bookKind(format,book,state.classification);
      if(permission(state.policy?.rules,kind)==='deny')continue;
      const ed=formatEdition(book,format);
      const isbn=catalogueISBN(ed.isbn);
      if(requestedISBN && isbn!==requestedISBN)continue;
      const key=JSON.stringify([kind,format,ed.seriesNumber||'',isbn||book.id]);
      const rank=catalogueRank(ed,q);
      const quality=Number(!!ed.cover)+Number(!!ed.year)+Number(!!ed.publisher);
      const old=found.get(key);
      if(!old || rank<old.rank || (rank===old.rank && quality>old.quality))
        found.set(key,{book,format,kind,rank,quality});
    }
  }
  return [...found.values()].sort((a,b)=>a.rank-b.rank || b.quality-a.quality || a.book.id.localeCompare(b.book.id));
}

export function editionSummary(book,format,kind){
  const ed=formatEdition(book,format);
  const volume=ed.seriesNumber && !/\b(?:tome|vol(?:ume)?|t)\.?\s*\d+/i.test(ed.title) ? tr('Tome')+' '+ed.seriesNumber : '';
  const meta=[categoryName[kind],volume,ed.publisher,ed.year,languageNames[languageCode(ed.language)]||ed.language].filter(Boolean);
  const source=[book.provider,ed.isbn && 'ISBN '+ed.isbn].filter(Boolean);
  return `<span class="rqCover">${cover(book,format,kind)}</span><span class="rqMeta">
    <strong>${esc(ed.title)}</strong><span>${esc(ed.author)}</span>
    <small>${esc(meta.join(' · '))}</small><small>${esc(source.join(' · '))}</small></span>`;
}

export function openRequestSearch({modal,openDialog,query,getState,lang,api,owned,pending,details,confirm,manual}){
  const state=getState();
  const types=Object.fromEntries(['book','audio','manga','bd'].filter(k=>permission(state.policy?.rules,k)!=='deny').map(k=>[k,categoryName[k]]));
  const filter=Object.keys(types).length>1 ? select('kind',tr('Type de livre'),{all:tr('Tous les formats'),...types},'all') : '';
  openDialog(tr('Nouvelle demande'),`<section class="rqFind">
    <form class="rqSearch" role="search">
      <label class="field">${tr('Rechercher un livre')}<input type="search" name="q" value="${esc(query)}" placeholder="${esc(tr('Rechercher un titre, un auteur, un ISBN…'))}" required minlength="2" maxlength="140" autocomplete="off" autofocus></label>
      ${submit(tr('Rechercher'),'Search')}
    </form>
    <div class="rqTools"><small>${tr('Toutes les sources actives')}${languageNames[lang]?' · '+languageNames[lang]:''}</small>
      <button type="button" class="btn link" data-manual>${tr('Livre non trouvé ?')}</button></div>
    <div class="rqFeedback"><small role="status"></small>${filter}</div>
    <div class="rqList"></div></section>
    <section class="rqChoice" hidden></section>`,true);
  const find=modal.querySelector('.rqFind'),choice=modal.querySelector('.rqChoice');
  const form=find.querySelector('form'),input=form.elements.q,list=find.querySelector('.rqList');
  const status=find.querySelector('[role=status]'),filterBox=find.querySelector('select');
  const fallback=find.querySelector('[data-manual]');
  let rows=[],shown=[],limit=10,controller,last,warning='';
  const clear=()=>{
    controller?.abort();
    rows=[];shown=[];warning='';limit=10;
    list.replaceChildren();
    status.textContent='';
    if(filterBox)filterBox.closest('label').hidden=true;
  };
  const draw=()=>{
    const type=filterBox?.value || 'all';
    shown=rows.filter(row=>type==='all'||row.kind===type);
    if(filterBox)filterBox.closest('label').hidden=!rows.length;
    status.textContent=[shown.length?tr('Éditions trouvées')+' · '+shown.length:tr('Aucune fiche trouvée.'),warning].filter(Boolean).join(' · ');
    list.innerHTML=shown.slice(0,limit).map(({book,format,kind},i)=>{
      const label=owned(book,format)?tr('En bibliothèque'):pending(book,format)?tr('Déjà demandé'):tr('Choisir cette édition');
      return `<button type="button" class="rqRow" data-edition="${i}">${editionSummary(book,format,kind)}
        <span class="rqNext">${esc(label)} ${icon('ChevronRight',16)}</span></button>`;
    }).join('')+(shown.length>limit?`<button type="button" class="btn" data-more>${tr('Voir plus de titres')}</button>`:'');
  };
  form.onsubmit=async event=>{
    event.preventDefault();
    event.stopPropagation();
    clear();
    const q=input.value.trim();
    if([...q].length<2){input.focus();return}
    if(filterBox)filterBox.value='all';
    controller=new AbortController();
    const {signal}=controller;
    const matches=localSearch(q);
    const local=[...state.catalogue,...(state.discovery?.books||[]),...state.library.map(x=>x.book)].filter(matches);
    status.textContent=tr('Recherche en cours…');
    let remote=[];
    try {
      // Omitting provider asks the server to query every eligible metadata source.
      const result=await api('search?'+new URLSearchParams({q,format:'all',category:'all',lang}),undefined,signal);
      if(signal.aborted)return;
      remote=result.books||[];
      if(result.errors?.length)warning=tr('Sources indisponibles ·')+' '+result.errors.join(', ');
    }catch(error){
      if(signal.aborted)return;
      warning=error.message;
    }
    if(!find.isConnected || !modal.open || getState().user?.id!==state.user.id)return;
    controller=undefined;
    rows=requestEditions([...remote,...local],q,lang,getState());
    draw();
  };
  function showChoice(content,trigger){
    controller?.abort();
    last=trigger;
    find.hidden=true;
    choice.innerHTML=`<button type="button" class="btn link" data-back>${icon('ArrowLeft',16)} ${tr('Retour à la recherche')}</button>${content}`;
    choice.hidden=false;
    modal.scrollTop=0;
    choice.querySelector('[data-back]').onclick=()=>{
      choice.replaceChildren();
      choice.hidden=true;
      find.hidden=false;
      modal.querySelector('#formError').textContent='';
      last.focus();
    };
    choice.querySelector('[autofocus], [data-back]')?.focus();
  }
  fallback.onclick=()=>{
    if(controller)clear();
    showChoice(manual(input.value.trim()),fallback);
    choice.querySelector('[name=title]').focus();
  };
  list.onclick=event=>{
    const target=event.target.closest('button');
    if(!target)return;
    if(target.hasAttribute('data-more')){
      limit+=10;
      draw();
      list.querySelector('[data-edition="'+(limit-10)+'"]')?.focus();
      return;
    }
    const {book,format}=shown[Number(target.dataset.edition)];
    if(owned(book,format)||pending(book,format))return details(book,format);
    showChoice(confirm(book,format),target);
  };
  input.oninput=clear;
  if(filterBox)filterBox.onchange=()=>{limit=10;draw()};
  clear();
  return ()=>controller?.abort();
}
