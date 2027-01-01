import {tr} from './locale.js';
import {readReply} from './http-reply.js';
import {bytes,categoryName,cover,esc,icon} from './ui.js';

const extOf=file=>file.name.split('.').pop().toLowerCase();
const action=(id,text,glyph='',extra='')=>`<button type="button" class="btn ${extra}" data-deposit="${id}">${icon(glyph,16)}${esc(tr(text))}</button>`;

export function selectEdition(d,n){
  const c=d.choices?.[n];
  const book={...d.base};
  if(c)for(const k of ['title','author','description','year','language','genre','publisher','isbn','pages','seriesName','seriesNumber']){
    if(c[k])book[k]=c[k];
  }
  d.book=book;
  if(!d.kindChosen)d.kind=c?.mediaKind??d.baseKind??d.kind;
  d.selected=n;
  d.picture=c?.cover||(d.embedded?'embedded':'');
  d.duplicate=null;
}
export function ready(d){
  return !!(d.kind && d.book.title?.trim() && d.book.author?.trim() && !d.duplicate);
}
function editor(template,d,rights){
  const fragment=template.content.cloneNode(true);
  for(const field of fragment.querySelectorAll('input,textarea'))field.value=d.book[field.name]??'';
  const [edition,kind,picture]=['edition','kind','picture'].map(key=>fragment.querySelector('[name="'+key+'"]'));
  if(!d.choices?.length)edition.closest('.depFull').remove();
  if(d.embedded)picture.add(new Option(tr('Jaquette du fichier ou de l’ISBN'),'embedded'));
  const images=new Map();
  d.choices?.forEach((c,i)=>{
    edition.add(new Option([c.title,c.author,c.year,c.provider].filter(Boolean).join(' · '),String(i)));
    if(c.cover)images.set(c.cover,[c.provider,c.title,c.year].filter(Boolean).join(' · '));
  });
  for(const [url,label] of images)picture.add(new Option(label,url));
  for(const k of rights[d.ext])kind.add(new Option(categoryName[k],k));
  edition.value=String(d.selected??-1);
  kind.value=d.kind||'';
  picture.value=d.picture||'';
  return fragment;
}
function itemHTML(d){
  const b=d.book;
  const picture=d.picture==='embedded'?'/api/deposits/cover/'+d.token:d.picture;
  const c=d.choices?.[d.selected];
  const dup=d.duplicate;
  const status=c?[c.provider,c.rank===3?tr('Même ISBN'):c.rank===2?tr('Titre et auteur'):tr('À vérifier')].join(' · '):
    d.choices?.length?tr('Fiche à vérifier'):tr('Informations du fichier');
  return `<div class="depHead">
    <input type="checkbox" data-dep-select aria-label="${esc(tr('Sélectionner')+' '+d.name)}" ${d.checked?'checked':''} ${ready(d)?'':'disabled'}>
    <div class="depPic">${cover({...b,title:b.title||d.name,cover:picture},d.kind==='audio'?'audio':'book',d.kind||undefined)}</div>
    <div class="depInfo"><b>${esc(b.title||d.name)}</b><span>${esc([b.author,categoryName[d.kind],b.year].filter(Boolean).join(' · '))}</span>
      <small>${esc(d.name)} · ${bytes(d.bytes)}</small>
      <small class="depSource">${esc(status)}</small>
    </div>
    <div class="depActions">${action('edit',d.open?'Réduire':'Vérifier','Pencil')}
      <button type="button" data-deposit="remove" class="iconBtn" title="${esc(tr('Retirer ce dépôt'))}" aria-label="${esc(tr('Retirer ce dépôt'))}">${icon('Trash2',17)}</button></div>
    </div>
    ${dup?`<div class="depWarning"><b>${tr('Doublon possible dans Lectivane')}</b><br>${esc([dup.title,dup.author,dup.year,dup.isbn,dup.ext.toUpperCase()].filter(Boolean).join(' · '))}
       <div class="actions">${action('remove','Ignorer ce fichier')}${action('also','Conserver aussi cette version','Plus')}</div></div>`:''}
    <small class="depMissing" ${ready(d)||dup?'hidden':''}>${tr('Complétez le titre, l’auteur et la catégorie.')}</small>
    ${d.error?`<small class="danger" role="alert">${esc(d.error)}</small>`:''}
    ${d.open&&!dup?`<div class="depFoot">${action('confirm','Confirmer et importer','Check','primary')}</div>`:''}`;
}

async function sendFile(file){
  const res=await fetch('/api/deposits/upload',{method:'POST',headers:{'X-Lectivane':'1','X-File-Name':encodeURIComponent(file.name),'Content-Type':'application/octet-stream'},body:file});
  const data=await readReply(res);
  if(!res.ok||!data.token)throw new Error(tr(data.error||'Échec du dépôt.'));
  return data;
}

export function showDeposits({rights,maxBytes,drafts},{api,modal,refresh}){
  const extensions=Object.keys(rights);
  const root=modal.querySelector('.deposits');
  const get=sel=>root.querySelector(sel);
  const body=get('.depWork'),progress=get('.depProgress'),picker=get('input[type=file]'),drop=get('.depDrop'),list=get('.depList');
  get('[data-dep-limit]').textContent=bytes(maxBytes);
  const template=get('template[data-editor]');
  const data=new Map();
  const active=()=>root.isConnected&&modal.open;
  const rows=()=>[...data.values()];
  function update(){
    const valid=rows().filter(ready),count=valid.filter(d=>d.checked).length;
    get('.depBar').hidden=!data.size;
    for(const d of rows()){
      const confirm=d.el.querySelector('[data-deposit=confirm]');
      if(confirm)confirm.disabled=!ready(d);
    }
    const all=get('[data-dep-all]');
    all.checked=count>0&&count===valid.length;
    all.indeterminate=count>0&&count<valid.length;
    all.disabled=!valid.length;
    const btn=get('[data-deposit=batch]');
    btn.textContent=tr('Importer la sélection')+' ('+count+')';
    btn.disabled=!count;
  }
  function draw(d){
    if(!d.el){
      d.el=document.createElement('article');
      d.el.dataset.token=d.token;
      list.append(d.el);
      data.set(d.token,d);
    }
    if(!ready(d))d.checked=false;
    d.el.innerHTML=itemHTML(d);
    if(d.open)d.el.querySelector('.depHead').after(editor(template,d,rights));
    d.el.classList.toggle('editing',!!d.open);
    update();
  }
  function insert(d){
    d.picture=d.embedded?'embedded':d.choices?.[d.selected]?.cover||'';
    draw(d);
  }
  function forget(d){d.el.remove();data.delete(d.token);update()}
  async function busy(fn){
    if(body.disabled)return;
    body.disabled=true;
    try{await fn()}
    catch(e){if(active())get('.depErrors').textContent=e.message}
    finally{body.disabled=false;progress.textContent='';update()}
  }
  async function addFiles(files){
    const inputs=[...files];
    if(!inputs.length)return;
    await busy(async()=>{
      get('.depErrors').replaceChildren();get('.depResult').textContent='';
      let ok=0;
      for(const [i,file] of inputs.entries()){
        if(!active())break;
        progress.textContent=tr('Analyse du fichier')+' '+(i+1)+' / '+inputs.length+' · '+file.name;
        try{
          if(!extensions.includes(extOf(file)))throw new Error(tr('Format non autorisé.'));
          if(file.size>maxBytes)throw new Error(tr('Le fichier dépasse la limite de dépôt du serveur.'));
          const d=await sendFile(file);
          if(active()){insert(d);ok++}
        }catch(e){
          const line=document.createElement('small');line.textContent=file.name+' · '+e.message;get('.depErrors').append(line);
        }
      }
      get('.depResult').textContent=tr('Fiches à vérifier')+' · '+ok+' / '+inputs.length;
    });
  }
  async function publish(items,also=false){
    get('.depErrors').replaceChildren();
    let done=0,pending=false;
    for(const [i,d] of items.entries()){
      if(!active())break;
      progress.textContent=tr('Import en cours')+' · '+(i+1)+' / '+items.length;
      try{
        const result=await api('deposits/confirm',{token:d.token,book:d.book,kind:d.kind,cover:d.picture,also:also?d.duplicate.reference:''});
        if(result.duplicate){d.duplicate=result.duplicate;d.error='';d.open=false;draw(d)}
        else{forget(d);done++;pending||=result.pending}
      }catch(e){d.error=e.message;d.checked=false;d.open=true;draw(d)}
    }
    get('.depResult').textContent=tr('Livres ajoutés à Lectivane')+' · '+done+' / '+items.length+(pending?' · '+tr('Distribution en attente'):'');
    if(done)await refresh();
    if(active()){
      const target=get('.depWarning,.danger')||get('.depResult');
      target?.scrollIntoView({block:'nearest'});
    }
  }
  picker.onchange=()=>{addFiles(picker.files);picker.value=''};
  drop.ondragover=e=>{e.preventDefault();drop.classList.add('over')};
  drop.ondragleave=()=>drop.classList.remove('over');
  drop.ondrop=e=>{e.preventDefault();drop.classList.remove('over');addFiles(e.dataTransfer.files)};
  root.oninput=e=>{
    const f=e.target;
    if(f.matches('[data-dep-all]')){
      for(const d of rows()){
        d.checked=ready(d)&&f.checked;
        d.el.querySelector('[data-dep-select]').checked=d.checked;
      }
    }else{
      const d=data.get(f.closest('article')?.dataset.token);
      if(!d)return;
      if(f.matches('[data-dep-select]'))d.checked=f.checked;
      else if(f.name){
        d.duplicate=null;d.error='';d.checked=false;
        if(f.name==='edition'){selectEdition(d,Number(f.value));draw(d)}
        else if(f.name==='picture'||f.name==='kind'){
          if(f.name==='kind')d.kindChosen=!!f.value;
          d[f.name]=f.value;draw(d);
        }
        else{
          d.book[f.name]=f.value;
          if(f.name==='isbn'&&d.picture&&f.value!==d.base.isbn){
            d.picture='';
            d.el.querySelector('[name=picture]').value='';
            d.el.querySelector('.depPic').innerHTML=cover({...d.book,cover:''},d.kind==='audio'?'audio':'book',d.kind||undefined);
          }
          const cb=d.el.querySelector('[data-dep-select]');
          cb.checked=false;cb.disabled=!ready(d);
          d.el.querySelector('.depMissing').hidden=ready(d);
          d.el.querySelector('.depWarning')?.remove();
          if(f.name==='title')d.el.querySelector('.depInfo b').textContent=f.value;
          if(f.name==='author'||f.name==='year')d.el.querySelector('.depInfo span').textContent=[d.book.author,categoryName[d.kind],d.book.year].filter(Boolean).join(' · ');
          d.el.querySelector('.danger')?.remove();
        }
      }
    }
    update();
  };
  root.onclick=e=>{
    const btn=e.target.closest('[data-deposit]');
    if(!btn||body.disabled)return;
    const a=btn.dataset.deposit;
    if(a==='browse')return picker.click();
    const d=data.get(btn.closest('article')?.dataset.token);
    if(a==='edit'){
      d.open=!d.open;draw(d);
      d.el.querySelector('[data-deposit=edit]').focus({preventScroll:true});
      if(d.open)d.el.scrollIntoView({block:'start'});
      return;
    }
    busy(async()=>{
      if(a==='batch')return publish(rows().filter(x=>x.checked&&ready(x)));
      if(a==='remove'){await api('deposits/discard',{token:d.token});forget(d)}
      if(a==='lookup'){
        progress.textContent=tr('Recherche en cours…');
        const res=await api('deposits/lookup',{token:d.token,book:d.book});
        d.choices=res.choices;d.selected=res.selected;d.base={...d.book};
        if(res.selected>=0)d.book=res.book;
        d.embedded=res.embedded;d.picture=d.embedded?'embedded':d.choices?.[d.selected]?.cover||'';
        d.duplicate=null;d.checked=false;
        d.error=d.choices?.length?'':tr('Aucune fiche correspondante. Vous pouvez compléter les champs.');
        draw(d);
      }
      if(a==='also'||a==='confirm'&&ready(d))await publish([d],a==='also');
    });
  };
  for(const d of drafts)insert(d);
  update();
}
