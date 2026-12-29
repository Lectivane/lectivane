import { tr } from './locale.js';
import { targets } from './ui.js';
import { originLabel, libraryLogo } from './holdings.js';
import { inLanguage } from './languages.js';
import { matchesFormat, displayKind } from './media.js';
import { catalogueKey } from './catalogue-search.js';

const defaultsFor = state => state.discovery.defaults?.find(r=>r.id==='recent')?.libraries || [];
const label = (state, id) => originLabel(id,state.serverManagers);
export function recentCaption(state, row) {
  const ids = row.libraries ?? defaultsFor(state);
  return ids.length ? ids.map(id=>label(state,id)).join(', ') : tr('Toutes les bibliothèques');
}

// The inventory is already ordered by first insertion, newest first. Filter
// holdings before grouping so excluding one copy never hides a selected one.
export function recentBooks(state,row,format,limit) {
  if (!state.user || !row?.visible) return [];
  const selected = row.libraries ?? defaultsFor(state);
  const allowed = new Set(selected.length ? selected : state.discovery.recentOrigins);
  const seen = new Set(), result = [];
  for (const {origin,book,format:chosen} of state.library) {
    if (!allowed.has(origin) || (origin!=='local' && (!Object.hasOwn(targets,origin) || origin==='email'))) continue;
    if (origin==='local' && !state.localCopies?.[chosen+':'+book.id]) continue;
    if (!matchesFormat(book,format,state.classification,chosen)) continue;
    if (!inLanguage(book,state.discovery.language)?.formats.includes(chosen)) continue;
    const key = catalogueKey(book)+'|'+displayKind(book,chosen,state.classification);
    if (seen.has(key)) continue;
    seen.add(key);
    result.push({book,chosen});
    if (result.length>limit) break;
  }
  return result;
}

export function prepareRecent(form,state) {
  const inherit=form.querySelector('[data-recent] option[value=""]');
  if (inherit) inherit.textContent+=recentCaption(state,{});
  for(const input of form.querySelectorAll('[data-origin]')){
    input.nextElementSibling.textContent=label(state,input.value);
    input.insertAdjacentHTML('afterend',libraryLogo(input.value));
  }
}

export function recentPreference(row) {
  const mode=row.querySelector('[data-recent]')?.value;
  if (!mode) return {};
  if (mode==='all') return {libraries:[]};
  const libraries=[...row.querySelectorAll('[data-origin]:checked')].map(input=>input.value);
  if (!libraries.length) throw new Error(tr('Choisissez au moins une bibliothèque pour les derniers ajouts.'));
  return {libraries};
}
