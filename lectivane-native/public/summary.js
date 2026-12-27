import { localize, tr, uiLocale } from './locale.js';
import { esc, icon, key } from './ui.js';
import { languageCode,languageNames } from './languages.js';

export function detailByline(book, owned) {
  const badge = owned
    ? localize`<span class="status done detailAvailability">${icon('Check',14)}En bibliothèque</span>`
    : '';
  const provider = book.provider==='Comic Vine' ? localize('<a href="https://comicvine.gamespot.com/" target="_blank" rel="noopener noreferrer">Comic Vine</a> · Langue à vérifier') : esc(book.provider);
  return `${badge}<small class="detailProvider">${provider}</small>`;
}

function existingSummary(b) {
  // Before 0.8.11 Open Library's first sentence was stored as a description.
  const value = b?.description?.trim();
  return value && !b.id?.startsWith('ol:') &&
    !/^(?:version\s+[\d.]+(?:\s*[-–—]\s*\d{4}-\d\d-\d\d.*)?|aucun résumé|aucune description(?: disponible)?|résumé non disponible|non renseigné|no description(?: available)?|n\/a|null)$/i.test(value);
}

export function localSummary(b, copies) {
  const lang = languageCode(b.language);
  const local = copies.map(({book}) => book).find(other =>
    existingSummary(other) && (other.id === b.id || (
      lang && languageCode(other.language) === lang && key(other) === key(b) &&
      (!other.seriesNumber || !b.seriesNumber || String(other.seriesNumber) === String(b.seriesNumber)) &&
      (!other.isbn || !b.isbn || other.isbn === b.isbn)
    )));
  const selected = local || b;
  return existingSummary(selected)
    ? { description: selected.description, source: selected.editionSource || selected.provider }
    : null;
}

export function summaryBody({description, source, expires, language, original, translated} = {}) {
  if (!description) {
    const retry = expires && new Date(expires).toLocaleString(uiLocale, {dateStyle:'short',timeStyle:'short'});
    return localize`<small class="summaryEmpty">${icon('Clock',15)}<span>Résumé indisponible${retry ?
      localize` · Nouvel essai à l’ouverture de la fiche après le ${esc(retry)}` : ''}</span></small>`;
  }
  const label=[translated?tr('Traduction automatique'):original?tr('Texte original'):'',languageNames[language],source].filter(Boolean).join(' · ');
  return localize`<div class="summaryHeader"><h3>Résumé</h3>${label ? `<small>${esc(label)}</small>` : ''}</div>
    <p id="synopsis" class="description"${languageNames[language]?` lang="${esc(language)}"`:''}>${esc(description)}</p>
    <button type="button" class="summaryToggle" aria-expanded="false" aria-controls="synopsis" hidden>Lire la suite ${icon('ChevronDown', 15)}</button>`;
}

// A fast path for clearly French prose. The server checks uncertain cases
// against all supported languages, independently from the edition language.
export function frenchProse(text) {
  const words = new Set(String(text||'').toLowerCase().match(/\p{L}+/gu)||[]);
  const score = list => list.split(' ').filter(w=>words.has(w)).length;
  return score('le les des du une aux est dans sur qui avec pour elle mais lui ses leur cette son sont au par pas')>=4 &&
    score('the of he she his her who for from with and this that was')<3;
}

export function showSummary(box, summary, book, api, preference, authenticated=true) {
  const task = new AbortController();
  const active=()=>box.isConnected && !task.signal.aborted;
  let observer;
  async function translation(original) {
    if (!original.original || !original.language || original.language==='fr' || !globalThis.Translator?.availability) return;
    const options={sourceLanguage:original.language,targetLanguage:'fr'};
    try {
      const state=await Translator.availability(options);
      if (!active() || state==='unavailable') return;
      const action=document.createElement('button');
      action.type='button';
      action.className='btn link translateSummary';
      action.textContent=tr('Traduire en français');
      if(state!=='available') action.title=tr('Le navigateur peut télécharger un module de traduction sur cet appareil.');
      action.onclick=async()=>{
        let translator;
        try {
          action.disabled=true;
          action.textContent=tr('Préparation de la traduction…');
          translator=await Translator.create({...options,signal:task.signal,monitor(m){
            m.addEventListener('downloadprogress',e=>{action.textContent=tr('Module de traduction · ')+Math.round(e.loaded*100)+' %';});
          }});
          action.textContent=tr('Traduction…');
          const description=await translator.translate(original.description,{signal:task.signal});
          if (!active()) return;
          display({description,source:original.source,language:'fr',translated:true});
          action.textContent=tr('Voir le texte original');
          action.disabled=false;
          action.onclick=()=>display(original);
          box.append(action);
        } catch {
          action.textContent=tr('Traduction indisponible · Réessayer');
          action.disabled=false;
        } finally {translator?.destroy();}
      };
      box.append(action);
    } catch { /* Device policy may disallow browser translation. */ }
  }
  function display(result) {
    if (!active()) return;
    observer?.disconnect();
    box.classList.remove('expanded');
    box.innerHTML = summaryBody(result);
    const text = box.querySelector('.description');
    if (!text) return;
    const toggle = box.querySelector('button');
    function measure() {
      if (box.isConnected && !box.classList.contains('expanded')) toggle.hidden = text.scrollHeight <= text.clientHeight + 1;
    }
    toggle.onclick = () => {
      const open = box.classList.toggle('expanded');
      toggle.setAttribute('aria-expanded', String(open));
      toggle.innerHTML = (open ? tr('Réduire ') : tr('Lire la suite ')) + icon('ChevronDown', 15);
      if (!open) {
        measure();
        if (box.getBoundingClientRect().top < 0) box.scrollIntoView({block:'nearest'});
      }
    };
    measure();
    if (typeof ResizeObserver !== 'undefined') {
      observer = new ResizeObserver(measure);
      observer.observe(text);
    }
    document.fonts?.ready.then(measure);
    if (result.original) {
      const note=document.createElement('small');
      note.className='summaryEmpty';
      note.textContent=tr('Aucun résumé en français confirmé pour le moment.');
      box.append(note);
      translation(result);
    }
  }
  const wantFrench=preference==='fr' && !frenchProse(summary?.description);
  if (!authenticated || book.provisional || !book.id?.includes(':') || (summary && !wantFrench)) {
    display(summary);
  } else {
    const fallback=summary?{...summary,original:wantFrench}:{};
    if (summary) display(summary);
    else box.replaceChildren();
    box.insertAdjacentHTML('beforeend',localize`<small class="summaryEmpty">${icon('Search',15)} Recherche du résumé${wantFrench?tr(' en français'):''}…</small>`);
    api('books/summary?' + new URLSearchParams({id:book.id}), undefined, task.signal)
      .then(result=>display(result.description || !summary ? result : fallback))
      .catch(() => display(fallback));
  }
  return () => { task.abort(); observer?.disconnect(); };
}
