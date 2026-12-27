import {tr} from './locale.js';
import {bytes,categoryName,cover,dataId,esc,field,icon,select} from './ui.js';

const label=extensions=>extensions.map(e=>e.toUpperCase()).join(' · ');
const mainFormats=['epub','pdf','cbz','cbr'];
const extOf=file=>file.name.split('.').pop().toLowerCase();
const action=(id,text,glyph='',extra='')=>`<button type="button" class="btn ${extra}" data-deposit="${id}">${icon(glyph,16)}${esc(tr(text))}</button>`;

export function grantForm(person,access){
  const current=access.grants[person.id]||[];
  const formats=access.formats;
  const audio=new Set(['mp3','m4a','m4b','flac','ogg','opus','wav']);
  return `<form data-form="deposit-grant" ${dataId(person.id)}>
    <small>${tr('Cochez les formats que ce compte peut ajouter à Lectivane. Laissez tout décoché pour retirer ce droit. Les catégories bloquées restent interdites.')}</small>
    ${[formats.filter(ext=>!audio.has(ext)),formats.filter(ext=>audio.has(ext))].map((group,i)=>`<fieldset class="depositGrants"><legend>${i?tr('Livres audio'):tr('Livres, BD et mangas')}</legend>
      ${group.map(ext=>`<label class="check"><input type="checkbox" name="extension" value="${esc(ext)}" ${current.includes(ext)?'checked':''}> ${esc(ext.toUpperCase())}</label>`).join('')}</fieldset>`).join('')}
    ${current.length?`<small>${tr('Les dépôts en attente pour les formats retirés seront supprimés. Les livres publiés restent disponibles.')}</small>`:''}
    </form>`;
}

export function selectEdition(d,n){
  const c=d.choices?.[n];
  const book={...d.base};
  if(c)for(const k of ['title','author','description','year','language','genre','publisher','isbn','pages','seriesName','seriesNumber']){
    if(c[k])book[k]=c[k];
  }
  d.book=book;
  d.selected=n;
  d.picture=c?.cover||(d.embedded?'embedded':'');
  d.duplicate=null;
}
export function ready(d){
  return !!(d.kind && d.book.title?.trim() && d.book.author?.trim() && !d.duplicate);
}
function details(d,rights){
  const {book:b,choices=[],selected,ext}=d;
  const editions=Object.fromEntries((choices||[]).map((c,i)=>[i,[c.title,c.author,c.year,c.provider].filter(Boolean).join(' · ')]));
  const images={'':tr('Sans jaquette')};
  if(d.embedded)images.embedded=tr('Jaquette du fichier ou de l’ISBN');
  for(const c of choices||[])if(c.cover)images[c.cover]=[c.provider,c.title,c.year].filter(Boolean).join(' · ');
  const kinds=Object.fromEntries(rights[ext].map(k=>[k,categoryName[k]]));
  const line=(k,title,max)=>field(k,tr(title),'text',b[k],`maxlength="${max}"`);
  return `<div class="depEdit">
    ${choices?.length?`<div class="depFull">${select('edition',tr('Fiche proposée'),{'-1':tr('Informations du fichier'),...editions},String(selected))}</div>`:''}
    ${line('title','Titre',300)}${line('author','Auteur',250)}
    ${select('kind',tr('Catégorie'),{'':tr('Choisir une catégorie'),...kinds},d.kind)}
    ${line('isbn','ISBN',40)}
    <div class="depFull">${action('lookup','Rechercher la fiche','Search','link')}</div>
    ${line('seriesName','Série',180)}${line('seriesNumber','Tome',14)}
    ${line('publisher','Éditeur',120)}${line('year','Parution',4)}
    ${line('language','Langue',50)}${line('genre','Genre',80)}
    ${line('pages','Pages',9)}${select('picture',tr('Jaquette'),images,d.picture)}
    <label class="field depFull">${tr('Résumé')}<textarea name="description" rows="4" maxlength="2400">${esc(b.description)}</textarea></label>
    </div>`;
}
function itemHTML(d,rights){
  const b=d.book;
  const picture=d.picture==='embedded'?'/api/deposits/cover/'+d.token:d.picture;
  const c=d.choices?.[d.selected];
  const dup=d.duplicate;
  const status=c?[c.provider,c.rank===3?tr('Même ISBN'):c.rank===2?tr('Titre et auteur'):tr('À vérifier')].join(' · '):
    d.choices?.length?tr('Fiche à vérifier'):tr('Informations du fichier');
  return `<div class="depHead">
    <input type="checkbox" data-dep-select aria-label="${esc(tr('Sélectionner')+' '+d.name)}" ${d.checked?'checked':''} ${ready(d)?'':'disabled'}>
    <div class="depPic">${cover({...b,title:b.title||d.name,cover:picture})}</div>
    <div class="depInfo"><b>${esc(b.title||d.name)}</b><span>${esc([b.author,categoryName[d.kind],b.year].filter(Boolean).join(' · '))}</span>
      <small>${esc(d.name)} · ${bytes(d.bytes)}</small>
      <small class="depSource">${esc(status)}</small>
    </div>
    <div class="depActions">${action('edit',d.open?'Réduire':'Vérifier','Pencil')}
      <button type="button" data-deposit="remove" class="iconBtn" title="${esc(tr('Retirer ce dépôt'))}" aria-label="${esc(tr('Retirer ce dépôt'))}">${icon('Trash2',17)}</button></div>
    </div>
    ${d.open?details(d,rights):''}
    ${dup?`<div class="depWarning"><b>${tr('Doublon possible dans Lectivane')}</b><br>${esc([dup.title,dup.author,dup.year,dup.isbn,dup.ext.toUpperCase()].filter(Boolean).join(' · '))}
       <div class="actions">${action('remove','Ignorer ce fichier')}${action('also','Conserver aussi cette version','Plus')}</div></div>`:''}
    <small class="depMissing" ${ready(d)||dup?'hidden':''}>${tr('Complétez le titre, l’auteur et la catégorie.')}</small>
    ${d.error?`<small class="danger" role="alert">${esc(d.error)}</small>`:''}
    ${d.open&&!dup?`<div class="depFoot">${action('confirm','Confirmer et importer','Check','primary')}</div>`:''}`;
}

async function sendFile(file){
  const res=await fetch('/api/deposits/upload',{method:'POST',headers:{'X-Lectivane':'1','X-File-Name':encodeURIComponent(file.name),'Content-Type':'application/octet-stream'},body:file});
  const data=await res.json().catch(()=>({}));
  if(!res.ok||!data.token)throw new Error(tr(data.error||'Échec du dépôt.'));
  return data;
}

export async function showDeposits(state,{api,modal,openDialog,refresh}){
  const {rights,maxBytes,offline}=state.deposits;
  const extensions=[...new Set([...mainFormats,...Object.keys(rights)])].filter(ext=>rights[ext]?.length);
  openDialog(tr('Importer dans Lectivane'),`<section class="deposits">
    <fieldset class="depWork" disabled>
    <div class="depDrop">
      ${icon('BookPlus',30)}
      <div><b>${tr('Glissez vos livres ici')}</b><small>${esc(label(extensions))} · ${bytes(maxBytes)} ${tr('par fichier')}</small></div>
      ${action('browse','Choisir des fichiers','Plus','primary')}
      <input type="file" accept="${extensions.map(e=>'.'+e).join(',')}" hidden multiple>
    </div>
    <small>${offline?tr('Mode hors ligne. Seules les métadonnées intégrées et les fiches en cache sont utilisées.'):tr('Les sources actives peuvent recevoir le titre, l’auteur ou l’ISBN pour retrouver la fiche.')} ${tr('Sans confirmation, les fichiers sont supprimés après 24 h. Une fois confirmés, ils rejoignent Lectivane et peuvent être transmis aux bibliothèques selon leurs réglages.')}</small>
    <div class="depResult" role="status"></div>
    <div class="depErrors" role="alert"></div>
    <div class="depList"></div>
    <div class="depBar" hidden><label class="check"><input type="checkbox" data-dep-all> ${tr('Tout sélectionner')}</label>
    ${action('batch','Importer la sélection','Check','primary')}</div>
    </fieldset>
    <div class="depProgress" role="status"></div>
  </section>`,true);
  const root=modal.querySelector('.deposits');
  const get=sel=>root.querySelector(sel);
  const body=get('.depWork'),progress=get('.depProgress'),picker=get('input[type=file]'),drop=get('.depDrop'),list=get('.depList');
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
    d.el.innerHTML=itemHTML(d,rights);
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
        else if(f.name==='picture'||f.name==='kind'){d[f.name]=f.value;draw(d)}
        else{
          d.book[f.name]=f.value;
          if(f.name==='isbn'&&d.picture&&f.value!==d.base.isbn){
            d.picture='';
            d.el.querySelector('[name=picture]').value='';
            d.el.querySelector('.depPic').innerHTML=cover({...d.book,cover:''});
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
  progress.textContent=tr('Chargement…');
  let drafts;
  try{drafts=await api('deposits')}
  catch(e){if(active()){get('.depErrors').textContent=e.message;progress.textContent=''}return}
  if(!active())return;
  for(const d of drafts)insert(d);
  progress.textContent='';body.disabled=false;update();
}
