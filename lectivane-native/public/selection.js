import { localize, tr } from './locale.js';
import { cover, icon, esc, formatName, formatIcon, formatEdition, bytes, audioLength } from './ui.js';
import { languageCode, languageNames } from './languages.js';

function reference(book, format, language, note) {
  const edition = formatEdition(book,format);
  const labels = [
    [tr('Éditeur'), edition.publisher],
    [tr('Parution'), edition.year],
    [tr('Langue'), languageNames[language] || languageNames[languageCode(edition.language)] || edition.language],
    ['ISBN', edition.isbn],
    [tr('Narration'), format === 'audio' && edition.narrator],
    [tr('Durée'), format === 'audio' && audioLength(edition.duration)],
  ].filter(([, value]) => value);
  return localize`<section class="reference" aria-label="Ouvrage recherché">
    <button class="referenceArt" type="button" data-action="zoomJacket" aria-label="Agrandir la couverture de ${esc(edition.title)}">
      ${cover(book, format)}<span class="magnify">${icon('Search', 16)}</span>
    </button>
    <div><small class="referenceFormat">${icon(formatIcon[format], 15)}${formatName[format]}</small>
      <h3>${esc(edition.title)}</h3><span class="referenceAuthor">${esc(edition.author)}</span>
      ${labels.length ? `<dl>${labels.map(([k, v]) => `<div><dt>${k}</dt><dd>${esc(v)}</dd></div>`).join('')}</dl>` : ''}
      ${note ? `<p>${esc(note)}</p>` : ''}
    </div>
    <dialog id="coverZoom" aria-label="Couverture de ${esc(edition.title)}">
      <button type="button" data-action="closeJacket" aria-label="Réduire la couverture">
        ${cover(book, format)}<span class="magnify">${icon('X', 20)}</span>
      </button>
    </dialog>
  </section>`;
}

export function sourceLayout(content, book, format, language, note) {
  return `<div class="sourceLayout${book ? ' withReference' : ''}">
    ${book ? reference(book, format, language, note) : ''}
    <div class="sourceWork"><div id="sourceSearch">${content}</div>
    <div id="sourceReview" hidden></div></div>
  </div>`;
}

export function authorHint(file) {
  if (!file.checkAuthor) return '';
  const text = localize`Le nom « ${esc(file.checkAuthor)} » ne figure pas en entier dans ce résultat. Vérifiez l’auteur sur la couverture avant de continuer.`;
  return `<span class="authorCaution detailed">${icon('CircleAlert', 15)}<span>${text}</span></span>`;
}

export function distantDisclosure(rows, content, open = false) {
  if (!rows.length) return '';
  return localize`<details class="distantFiles" ${open?'open':''}>
    <summary>${icon('Search',16)} Afficher les résultats écartés <span class="matchCount">${rows.length}</span>${icon('ChevronDown',16)}</summary>
    <p>Le titre, l’auteur ou le tome diffère. Vérifiez le fichier avant de le choisir. Aucun téléchargement automatique.</p>
    <div class="distantList">${content}</div>
  </details>`;
}
export function otherFormatsDisclosure(rows, content, open = false) {
  if (!rows.length) return '';
  return localize`<details class="distantFiles otherFormats" ${open?'open':''}>
    <summary>${icon('BookCopy',16)} Afficher les autres formats <span class="matchCount">${rows.length}</span>${icon('ChevronDown',16)}</summary>
    <p>Vérifiez le format et le contenu avant de choisir. Ces fichiers ne sont jamais sélectionnés automatiquement.</p>
    <div class="distantList">${content}</div>
  </details>`;
}
export function distantCheck(file) {
  if (file.otherFormat) return localize`<label class="check confirmDistant"><input type="checkbox" name="acknowledge" required>
    <span>J’ai vérifié le format et l’édition de ce fichier.${file.direct ? '' : tr(' Un administrateur devra valider la demande.')}</span></label>`;
  return file.requireAck ? localize`<label class="check confirmDistant"><input type="checkbox" name="acknowledge" required>
    <span>J’ai vérifié le titre, l’auteur et le tome de ce fichier.${file.direct ? '' : tr(' Un administrateur devra valider la demande.')}</span></label>` : '';
}
export function fileLabel(file) {
  const { size, seeds, type, source, indexer, match, lang } = file;
  const tags = [source, indexer, lang, bytes(size),
    seeds != null ? seeds + (seeds === 1 ? ' source' : ' sources') : ''].filter(Boolean);
  return `<span class="releaseTags">
    ${type ? `<span class="fileExt">${esc(type)}</span>` : ''}
    ${match ? `<span class="matchReason ${file.strongMatch ? 'strongMatch' : ''}">${esc(match)}</span>` : ''}
    <span>${esc(tags.join(' · '))}</span>
    ${file.comparison?`<small class="matchEvidence">${esc(file.comparison)}</small>`:''}
  </span>`;
}

export function reviewFile(view,file,mail,fallback) {
  const root=document.createElement('div');
  root.innerHTML=view.html;
  root.querySelector('.fileReview strong').textContent=file.title || file.name;
  root.querySelector('.fileReview').insertAdjacentHTML('beforeend',fileLabel(file));
  root.querySelector('[data-file-warning]').innerHTML=authorHint(file);
  const form=root.querySelector('form');
  if (!form) root.querySelector('[data-client]').textContent=file.source;
  else {
    if(form.elements.ticket) form.elements.ticket.setAttribute('value',file.ticket);
    if(form.elements.title) {
      form.elements.title.setAttribute('value',file.title||fallback);
      form.elements.author.setAttribute('value',file.author||'');
    }
    form.querySelector('[data-ack]').innerHTML=distantCheck(file);
    const delivery=form.querySelector('[data-delivery]');
    if(delivery)delivery.innerHTML=mail;
  }
  return root.innerHTML;
}
