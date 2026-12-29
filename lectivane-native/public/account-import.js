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
