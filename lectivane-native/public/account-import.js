import { tr } from './locale.js';
import { esc, icon, norm, serviceLogo, usersView } from './ui.js';

export function userDirectory(container, state) {
  const prior = container.querySelector('#directorySearch');
  const previous = container.querySelector('#directorySource');
  const current = previous?.value;
  const filterFocused = previous && document.activeElement === previous;
  const focused = prior && document.activeElement === prior;
  const pos = prior?.selectionStart;
  container.innerHTML = usersView(state);
  const search = container.querySelector('#directorySearch');
  const source = container.querySelector('#directorySource');
  search.value = prior?.value || '';
  if (current && [...source.options].some(o => o.value === current)) source.value = current;
  const cards = [...container.querySelectorAll('[data-user-source]')].map(card=>({
    card, sources:card.dataset.userSource.split(' '), text:norm(card.dataset.search)
  }));
  const mark = container.querySelector('.directoryFilter > span');
  function showSource() {
    const logo = state.directoryOrigins?.find(item=>item.key===source.value)?.logo;
    mark.innerHTML = logo ? serviceLogo(logo) : icon('Library',18);
    filter();
  }
  function filter() {
    const term = norm(search.value);
    let count = 0;
    for (const {card,sources,text} of cards) {
      card.hidden = (source.value !== 'all' && !sources.includes(source.value)) || !text.includes(term);
      if (!card.hidden) count++;
    }
    container.querySelector('#directoryCount').textContent = count + (count > 1 ? tr(' comptes') : tr(' compte'));
    container.querySelector('#emptyDirectory').hidden = count > 0;
  }
  search.oninput = filter;
  source.onchange = showSource;
  showSource();
  if (filterFocused) source.focus({preventScroll:true});
  if (focused) {
    search.focus({preventScroll:true});
    search.setSelectionRange(pos, pos);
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
