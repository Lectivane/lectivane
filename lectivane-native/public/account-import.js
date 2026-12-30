import { tr } from './locale.js';
import { esc, icon, norm, serviceLogo } from './ui.js';

// Keep the input node alive during live refreshes so a response cannot
// interrupt composition, reset selection or re-open the mobile keyboard.
export function userDirectory(container,page,query,filter) {
  const prior=container.querySelector('#directorySearch');
  const focus=container.contains(document.activeElement)?document.activeElement:null;
  const position=prior?.selectionStart;
  container.innerHTML=page.html;
  directoryLogos(container);
  const search=prior||container.querySelector('#directorySearch');
  if (prior)container.querySelector('#directorySearch').replaceWith(prior);
  search.value=query;
  search.dataset.page=page.page;
  const source=container.querySelector('#directorySource');
  function showSource() {
    const logo=source.selectedOptions[0]?.dataset.logo;
    container.querySelector('.directoryFilter > span').innerHTML=logo ? serviceLogo(logo) : icon('Library',18);
  }
  search.oninput=event=>{if(!event.isComposing)filter(0,160)};
  search.oncompositionend=()=>filter(0);
  source.onchange=()=>{showSource();filter(0)};
  showSource();
  const pager=container.querySelectorAll('.directoryPager button');
  for(const button of pager)button.onclick=()=>filter(page.page+Number(button.dataset.step));
  if(focus===prior && prior) {
    search.focus({preventScroll:true});
    search.setSelectionRange(position,position);
  } else if(focus?.id==='directorySource')source.focus({preventScroll:true});
  else if(focus?.dataset.step){
    const target=[...pager].find(b=>!b.disabled&&b.dataset.step===focus.dataset.step)||[...pager].find(b=>!b.disabled);
    (target||search).focus({preventScroll:true});
  }
}

export function directoryLogos(container) {
  for (const slot of container.querySelectorAll('[data-provider-logo]')) slot.outerHTML=serviceLogo(slot.dataset.providerLogo);
}

export function readerProfile(root) {
  const mode=root.querySelector('[name=importProfile]:checked')?.value;
  if(!mode)return;
  const kinds=Object.fromEntries([...root.querySelectorAll('.raKinds input')].map(el=>[el.dataset.kind,el.checked]));
  return {mode,kinds,remember:!!root.querySelector('[name=rememberProfile]')?.checked};
}

export async function openReaderGroup({api,modal,openDialog,refresh,report,toast}) {
  const response=await api('reader-group',{action:'list'});
  openDialog(tr('Gestion groupée'),response.html,true);
  const root=modal.querySelector('.raGroup');
  const find=s=>root.querySelector(s);
  const all=find('[name=groupAll]'), origin=find('[name=groupOrigin]'), query=find('[name=findReader]');
  const pick=find('[data-pick]'), preview=find('[data-preview]'), back=find('[data-back]'), next=find('[data-apply]');
  const status=find('[role=status]');
  const entries=response.entries;
  const origins=new Map(entries.map(row=>[row.origin,row.label]));
  for(const [key,name] of origins)origin.add(new Option(name,key));
  find('[data-members]').innerHTML=entries.map(row=>`<label><input type="checkbox" value="${row.id}">
    ${serviceLogo(row.provider)}<b>${esc(row.name)}</b><small>${esc(row.label)}</small></label>`).join('');
  const members=[...find('[data-members]').querySelectorAll('input')];
  const selected=()=>members.filter(el=>el.checked).map(el=>Number(el.value));
  let plan=null;
  function update(event) {
    let visible=0,checked=0;
    const term=norm(query.value);
    for (const [i,el] of members.entries()) {
      const row=entries[i];
      el.parentElement.hidden=!!(origin.value && origin.value!==row.origin) || !norm(row.name).includes(term);
      if(el.parentElement.hidden)continue;
      if(event?.target===all)el.checked=all.checked;
      visible++;
      if(el.checked)checked++;
    }
    all.disabled=!visible;
    all.checked=!!visible && visible===checked;
    all.indeterminate=checked>0 && checked<visible;
    const n=selected().length;
    status.textContent=n>500?tr('Maximum de 500 par import'):n+(n>1?tr(' sélectionnés'):tr(' sélectionné'));
    next.disabled=n===0 || n>500;
    next.textContent=tr('Vérifier');
  }
  root.oninput=update;
  back.onclick=()=>{
    plan=null;
    pick.hidden=false;
    back.hidden=preview.hidden=true;
    update();
    query.focus();
  };
  next.onclick=async()=>{
    const applying=!!plan;
    next.disabled=back.disabled=true;
    pick.inert=true;
    try {
      if(applying){
        await api('reader-group',{...plan,action:'apply'});
        if(root.isConnected)modal.close();
        await refresh();
        toast(tr('Autorisations enregistrées'));
        return;
      }
      const draft={action:'preview',users:selected(),profile:readerProfile(root),preserve:find('[name=preserve]').checked};
      const result=await api('reader-group',draft);
      if(!root.isConnected)return;
      plan={...draft,preview:result.preview};
      pick.hidden=true;
      back.hidden=preview.hidden=false;
      find('[data-diff]').innerHTML=result.entries.map(row=>`<div><b>${esc(row.name)}<small>${esc(row.label)}</small></b><span>${esc(row.before)}</span>
        ${icon('ArrowRight',16)}<strong>${esc(row.after)}${row.kept?'<small>'+esc(tr('Exception conservée'))+'</small>':''}</strong></div>`).join('');
      status.textContent=result.count+' '+(result.count>1?tr('modifications'):tr('modification'));
      next.textContent=tr('Appliquer les modifications');
      next.disabled=!result.count;
      find('h3').focus();
    }catch(error){
      if(root.isConnected){report(error);next.disabled=false}
    }finally{
      back.disabled=false;
      pick.inert=false;
    }
  };
  update();
}

export function selectionRows(entries) {
  return entries.map(([login,key,status])=>`<label class="directoryRow" data-login="${esc(login)}">
    <input type="checkbox" name="readerKey" ${key===''?'disabled':`value="${esc(key)}"`}>
    <b>${esc(login)}</b><small>${esc(status)}</small></label>`).join('');
}

export function bindSelection(form,entries) {
  directoryLogos(form);
  if(entries.length) form.querySelector('.directoryRows').insertAdjacentHTML('afterbegin',selectionRows(entries));
  const rows = [...form.querySelectorAll('.directoryRow')];
  const all = form.elements.allReaders;
  const query = form.elements.queryReaders;
  const confirm = form.querySelector('[type=submit]');
  function update(toggle) {
    let count = 0, visible = 0, selected = 0, shown = 0;
    const term = norm(query?.value);
    for (const row of rows) {
      const field = row.querySelector('input');
      row.hidden = !norm(row.dataset.login).includes(term);
      if (!row.hidden) {
        shown++;
        if (!field.disabled) {
          if (toggle) field.checked = all.checked;
          visible++;
          if (field.checked) selected++;
        }
      }
      if (field.checked && !field.disabled) count++;
    }
    if (all) {
      all.checked = visible > 0 && selected === visible;
      all.indeterminate = selected > 0 && selected < visible;
      all.disabled = visible === 0;
    }
    if (query) form.querySelector('[data-no-match]').hidden = shown > 0;
    if (confirm) {
      confirm.disabled = count < 1 || count > 500;
      form.querySelector('[data-amount]').textContent = count > 500 ? tr('Maximum de 500 par import') :
        count + (count > 1 ? tr(' sélectionnés') : tr(' sélectionné'));
    }
  }
  form.oninput = e => update(e.target === all);
  update(false);
}
