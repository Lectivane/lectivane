import { localize, tr } from './locale.js';
import { cover, icon, esc, button, formatName, formatIcon, formatEdition, norm, bytes, sourceLabel, audioLength } from './ui.js';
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

// Do not treat a partial author name or a title match as proof of the edition.
export function authorHint(book, file, detailed = false) {
  if (!book?.author || ['ISBN identique', 'Édition liée'].includes(file.match) || norm(book.author) === 'auteur inconnu') return '';
  const label = new Set(norm(file.title || file.name).split(' '));
  const parts = norm(book.author).split(' ').filter((word) => word.length > 1);
  if (!parts.length || parts.every((word) => label.has(word))) return '';
  const text = detailed
    ? localize`Le nom « ${esc(book.author)} » ne figure pas en entier dans ce résultat. Vérifiez l’auteur sur la couverture avant de continuer.`
    : tr('Auteur à vérifier');
  return `<span class="authorCaution${detailed ? ' detailed' : ''}">${icon('CircleAlert', 15)}<span>${text}</span></span>`;
}

export function distantDisclosure(rows, content, open = false) {
  if (!rows.length) return '';
  return localize`<details class="distantFiles" ${open?'open':''}>
    <summary>${icon('Search',16)} Afficher les résultats écartés <span class="matchCount">${rows.length}</span>${icon('ChevronDown',16)}</summary>
    <p>Le titre, l’auteur ou le tome diffère. Vérifiez le fichier avant de le choisir. Aucun téléchargement automatique.</p>
    <div class="distantList">${content}</div>
  </details>`;
}
export function distantCheck(file) {
  return file.distant || (file.review && file.direct) ? localize`<label class="check confirmDistant"><input type="checkbox" name="acknowledge" required>
    <span>J’ai vérifié le titre, l’auteur et le tome de ce fichier.${file.direct ? '' : tr(' Un administrateur devra valider la demande.')}</span></label>` : '';
}
export function fileLabel(file) {
  const { size, seeds, type, source, indexer, match, language } = file;
  const tags = [sourceLabel[source], indexer, languageNames[language], bytes(size),
    seeds != null ? seeds + (seeds === 1 ? ' source' : ' sources') : ''].filter(Boolean);
  return `<span class="releaseTags">
    ${type ? `<span class="fileExt">${esc(type)}</span>` : ''}
    ${match ? `<span class="matchReason ${['Titre et auteur', 'ISBN identique'].includes(match) ? 'strongMatch' : ''}">${esc(tr(match))}</span>` : ''}
    <span>${esc(tags.join(' · '))}</span>
    ${file.comparison?`<small class="matchEvidence">${esc(file.comparison)}${file.reliable?'':tr(' · Vérification requise')}</small>`:''}
  </span>`;
}

export function reviewFile(file, book, action) {
  return localize`${button('backToFiles', tr('Retour aux résultats'), 'ArrowLeft', 'link')}
    <div class="fileReview"><h3>Fichier sélectionné</h3>
      <strong>${esc(file.title || file.name)}</strong>
      ${fileLabel(file)}
    </div>
    ${authorHint(book, file, true)}
    ${file.enabled === false
      ? localize`<p class="notice">Configurez et activez le client ${esc(sourceLabel[file.source])} dans les connexions pour transférer ce fichier.</p>`
      : action}`;
}
