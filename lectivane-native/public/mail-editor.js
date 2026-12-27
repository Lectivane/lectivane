import { localize, tr } from './locale.js';
import { esc, field, icon, button, submit, select, formatName } from './ui.js';

export function mailEditor({values}) {
  const tokens = ['lecteur','titre','auteur','format'].map((key) =>
    `<button type="button" data-variable="{${key}}" aria-label="Insérer ${key}">{${key}}</button>`).join('');
  return localize`<form data-form="mailTemplate">
    <div class="mailColumns">
      <div class="mailFields">
        ${field('subject',tr('Objet du mail'),'text',values.subject,'maxlength="160" required')}
        <label class="field">Message<textarea name="body" rows="6" maxlength="900">${esc(values.body)}</textarea></label>
        <label class="field">Signature<textarea name="signature" rows="2" maxlength="160">${esc(values.signature)}</textarea></label>
        <div class="mailTokens"><strong>Insérer une information</strong>
          <div>${tokens}</div><small>Placez le curseur dans un champ, puis choisissez une information. Elle sera remplacée pour chaque envoi.</small>
        </div>
      </div>
      <div class="mailProof">
        <div class="proofTools"><strong>${icon('Eye',18)}Aperçu</strong>${select('media','',formatName,'book')}</div>
        <div class="proofSubject"></div>
        <div class="mailPaper" role="region" aria-label="Aperçu du mail Lectivane"></div>
        <small role="status">Exemple fictif, aucun mail envoyé.</small>
      </div>
    </div>
    <div class="actions">${button('restoreMail',tr('Réinitialiser'),'RotateCcw')}${submit(tr('Enregistrer le modèle'),'Check')}</div>
  </form>`;
}

// Render the same tables as the mail, isolated from the application's type
// and spacing rules. An inert template keeps a single responsive viewport.
function showMail(root, html) {
  const fragment = document.createElement('template');
  fragment.innerHTML = html;
  for (const element of fragment.content.querySelectorAll('*')) {
    if (['META','TITLE'].includes(element.tagName)) {
      element.remove();
      continue;
    }
    if (!/^(TABLE|TBODY|TR|TD|H1|H2|P|DIV|BR|IMG)$/.test(element.tagName))
      throw new Error(tr('Modèle de mail non reconnu.'));
    const src = element.getAttribute('src');
    for (const key of element.getAttributeNames())
      if (!/^(style|role|width|height|cellpadding|cellspacing|align|valign|bgcolor)$/.test(key))
        element.removeAttribute(key);
    if (element.tagName==='IMG') {
      if (src!=='cid:mark@lectivane') throw new Error(tr('Illustration inconnue dans le mail.'));
      element.src='/assets/mark.svg';
      element.alt='';
    }
  }
  root.replaceChildren(fragment.content);
}

export function previewEditor(form,api) {
  const proof = form.querySelector('.mailPaper').attachShadow({mode:'closed'});
  const status = form.querySelector('[role=status]');
  form.elements.media.setAttribute('aria-label',tr('Format de l’aperçu'));
  let field = form.elements.body;
  let timer, controller;
  function refresh(delay = 240) {
    clearTimeout(timer);
    controller?.abort();
    const {signal} = controller = new AbortController();
    timer = setTimeout(async () => {
      if (!form.isConnected || !form.closest('dialog[open]')) return;
      const values = Object.fromEntries(new FormData(form));
      try {
        const sample = await api('smtp/preview', values, signal);
        if (!form.isConnected || signal.aborted) return;
        form.querySelector('.proofSubject').textContent = sample.subject;
        showMail(proof, sample.html);
        status.textContent = tr('Exemple fictif, aucun mail envoyé.');
        status.classList.remove('danger');
      } catch (e) {
        if (signal.aborted) return;
        status.textContent = e.message;
        status.classList.add('danger');
      }
    }, delay);
  }
  form.addEventListener('focusin', ({target}) => {
    if (target.matches('input,textarea')) field = target;
  });
  form.addEventListener('click', ({target}) => {
    const value = target.dataset.variable;
    if (!value) return;
    if (field.value.length + value.length - (field.selectionEnd - field.selectionStart) > field.maxLength) return;
    field.setRangeText(value, field.selectionStart, field.selectionEnd, 'end');
    field.focus();
    refresh();
  });
  form.addEventListener('input', () => refresh());
  refresh(0);
}
