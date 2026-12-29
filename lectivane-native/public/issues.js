import { localize, tr } from './locale.js';
import {
  button, cover, dataId, date, esc, formatIcon, formatName, icon,
  select, submit, targets,
} from './ui.js';

const reasons = {
  wrong: tr('Mauvais livre'),
  edition: tr('Mauvaise édition'),
  file: tr('Fichier illisible ou incomplet'),
  audio: tr('Problème de son ou de chapitres'),
  language: tr('Langue incorrecte'),
  missing: tr('Livre inaccessible ou manquant'),
  metadata: tr('Erreur sur la fiche ou la couverture'),
  other: tr('Autre problème'),
};
const source = (origin) => targets[origin] || (origin === 'local' ? 'Lectivane' : origin ? tr('Bibliothèque personnelle') : tr('Catalogue'));
const thumb = (book, format) => `<span class="issueCover">${cover(book, format)}</span>`;

export function issueOptions(state, b, format, copies) {
  // Prefer the actual edition from the library, even on a search result from a different provider.
  const editions = new Map();
  for (const { origin, book } of copies) {
    if (!editions.has(origin) || book.id === b.id) editions.set(origin, book.id);
  }
  if (!editions.size) editions.set('', b.id);
  return [...editions].map(([origin, id]) => ({
    origin, id,
    existing: state.issues.find(i => i.user_id === state.user.id && i.book.id === id &&
      i.origin === origin && i.format === format && i.status !== 'resolved'),
  }));
}

export function issueLink(state, book, format, copies) {
  if (!state.user) return '';
  const options = issueOptions(state, book, format, copies);
  const links = options.filter(o => o.existing).map(o =>
    button('issue', tr('Suivre le signalement') + (options.length > 1 ? ' · ' + source(o.origin) : ''),
      'History', 'link', dataId(o.existing.id)));
  if (options.some(o => !o.existing))
    links.push(button('reportIssue', tr('Signaler un problème'), 'CircleAlert', 'link',
      dataId(book.id) + ` data-format="${format}"`));
  return `<div class="issueLinks">${links.join('')}</div>`;
}

export function reportForm(state, book, format, copies) {
  const available = issueOptions(state, book, format, copies).filter(o => !o.existing);
  const choices = Object.fromEntries(available.map(o => [o.origin, source(o.origin)]));
  const categories = { ...reasons };
  if (format !== 'audio') delete categories.audio;
  return localize`<form data-form="reportIssue" ${dataId(book.id)} data-format="${format}">
    <div class="issueBook">${thumb(book, format)}
      <div><strong>${esc(book.title)}</strong><small>${esc(book.author)}</small>
        <small>${icon(formatIcon[format], 15)} ${formatName[format]}</small></div>
    </div>
    ${select('origin', tr('Exemplaire concerné'), choices, available[0]?.origin)}
    ${select('category', tr('Nature du problème'), { '': tr('Choisir un motif'), ...categories }, '', true)}
    <small data-edition-hint hidden>Indiquez le tome, l’année de l’édition attendue et, si possible, son éditeur ou son ISBN. Le responsable de cette bibliothèque pourra lire ce signalement.</small>
    <label class="field">Description<textarea name="message" rows="4" maxlength="2000" required
      placeholder="Que se passe-t-il ? Indiquez par exemple la page ou le chapitre."></textarea></label>
    <small>Seuls les administrateurs et vous pouvez lire cet échange.</small>
    ${submit(tr('Envoyer le signalement'), 'CircleAlert')}
  </form>`;
}

function localTimes(part) {
  for(const node of part.querySelectorAll('time[data-issue-time]')) node.textContent=date(Number(node.dataset.issueTime));
}
export function paintIssue(root,item) {
  root.querySelector('.issueCover').innerHTML=cover(item.book,item.format);
  root.querySelector('[data-issue-origin]').textContent=source(item.origin);
}

export function paintIssuePage(root,page) {
  const refocus=root.querySelector('.segments button:focus');
  root.innerHTML=page.html;
  localTimes(root);
  for (const [i,row] of root.querySelectorAll('.issueRow').entries()) paintIssue(row,page.rows[i]);
  if(refocus) root.querySelector('[aria-pressed=true]')?.focus({preventScroll:true});
}

// Keep the draft and keyboard focus while another person replies.
export function updateIssueView(form,item,result) {
  const panel=form.querySelector('#issueHistory');
  let list=panel.querySelector('.issueThread');
  if(!result.append || !list){
    list=document.createElement('ol');
    list.className='issueThread';
    panel.replaceChildren(list);
  }
  const fragment=document.createElement('template');
  fragment.innerHTML=result.history;
  localTimes(fragment.content);
  list.append(fragment.content);
  list.scrollTop=list.scrollHeight;
  if(form.controlsHTML!==result.controls){
    const controls=form.querySelector('.issueCommands');
    controls.innerHTML=result.controls;
    localTimes(controls);
    const archive=controls.querySelector('[data-action=archiveIssue]');
    if(archive)archive.setAttribute('aria-label',archive.textContent.trim()+' · '+form.querySelector('.issueBook strong').textContent);
    form.controlsHTML=result.controls;
  }
  form.threadCursor=result.cursor;
  form.threadCount=result.count;
  form.delegated=item.delegated;
  form.dataset.updated=result.updated;
}
