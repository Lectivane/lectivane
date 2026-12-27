import { localize, tr } from './locale.js';
import { directoryAdvice } from './guides.js';
import { catalogueOnly, button, dataId, esc, field, icon, norm, serviceLogo, submit, targets, usersView, loginAccessLabel } from './ui.js';

export function userDirectory(container, state) {
  const prior = container.querySelector('#directorySearch');
  const current = container.querySelector('#directorySource')?.value;
  const focused = prior && document.activeElement === prior;
  const pos = prior?.selectionStart;
  container.innerHTML = usersView(state);
  const search = container.querySelector('#directorySearch');
  const source = container.querySelector('#directorySource');
  search.value = prior?.value || '';
  if (current && [...source.options].some(o => o.value === current)) source.value = current;
  const cards = [...container.querySelectorAll('[data-user-source]')];
  function filter() {
    const term = norm(search.value);
    let count = 0;
    for (const card of cards) {
      card.hidden = (source.value !== 'all' && !card.dataset.userSource.split(' ').includes(source.value))
        || !norm(card.dataset.search).includes(term);
      if (!card.hidden) count++;
    }
    container.querySelector('#directoryCount').textContent = count + (count > 1 ? tr(' comptes') : tr(' compte'));
    container.querySelector('#emptyDirectory').hidden = count > 0;
  }
  search.oninput = source.onchange = filter;
  filter();
  if (focused) {
    search.focus({preventScroll:true});
    search.setSelectionRange(pos, pos);
  }
}

export function importSources(state) {
  const libraries = state.services.filter(s => s.id!=='email' && !catalogueOnly(s.id) && Object.hasOwn(targets, s.id) && (s.config.enabled||s.directoryServer));
  libraries.push(...(state.community?.servers||[]).filter(s=>s.directoryServer).map(s=>({...s,name:s.label})));
  return localize`<p>Choisissez un service pour consulter ses utilisateurs. Les profils locaux et ceux de chaque application restent séparés.</p>
    <div class="importSources">${libraries.map(s => `<button type="button" class="directorySource"
        data-action="${s.directoryServer ? 'loadReaders' : 'service'}" ${dataId(s.id)}>
        ${serviceLogo(s.id)}<span><b>${esc(s.name)}</b><small>${s.directoryServer ?
          loginAccessLabel(s.config.onlyImported) :
          tr('Configurer la connexion des lecteurs')}</small></span>${icon('ChevronRight', 18)}
      </button>`).join('')}</div>
    ${!libraries.length ? localize('<small>Connectez d’abord une bibliothèque dans Connexions.</small>') : ''}
    ${button('librariesForReaders', tr('Gérer les bibliothèques'), 'Settings2', 'link')}`;
}

export function credentialsForm(s) {
  const provider=s?.provider||s?.id;
  const note=directoryAdvice(provider);
  if (!s?.directoryServer || !note) throw new Error(tr('Activez la connexion des lecteurs dans la bibliothèque.'));
  return localize`<form data-form="previewReaders" ${dataId(s.id)} data-server="${esc(s.directoryServer)}" autocomplete="off">
    <div class="directorySource">${serviceLogo(s.id)}<span><b>${esc(s.name)}</b><small>${esc(s.directoryServer)}</small></span></div>
    <p>${esc(note)}</p>
    <div class="fieldGrid">
      ${field('username',provider==='komga'?tr('Adresse e-mail'):tr('Identifiant Web'),provider==='komga'?'email':'text','','autofocus required maxlength="254" autocomplete="off"')}
      ${field('password',tr('Mot de passe Web'),'password','','required maxlength="1024" autocomplete="off"')}
    </div>
    <small>${tr('Ce mot de passe sert uniquement à afficher la liste. Aucun compte n’est importé à cette étape.')}</small>
    ${selectionAdvice(s)}
    <div class="actions">${button('importReaders',tr('Retour'),'ArrowLeft')}${submit(tr('Afficher les utilisateurs'),'Users')}</div>
  </form>`;
}

const statuses = {
  linked:tr('Déjà présent'), inactive:tr('Inactif ou en attente'),
  namesake:tr('Homonyme · profil séparé'), new:tr('Nouveau lecteur'),
};
function selectionAdvice(s,linked=false) {
  const canLink=s.provider && s.id!==s.provider && !linked;
  return `<div class="directoryAdvice">${icon('Users',18)}<div>
    <strong>${tr('Qui choisir dans la liste ?')}</strong>
    <p>${tr('Cochez uniquement les personnes à ajouter. Un compte réservé à la synchronisation des livres n’a pas besoin de profil lecteur.')}</p>
    ${canLink?`<p>${tr('Si votre compte personnel apparaît, laissez-le décoché. Pour l’exclure des prochains imports, choisissez « Lier mon compte personnel » sur la carte de la bibliothèque.')}</p>`:''}
  </div></div>`;
}
export function selectionForm(s, data) {
  const available = data.entries.filter(row => row.key != null).length;
  return localize`<form data-form="confirmReaders" class="accountSelection" ${dataId(s.id)} data-token="${esc(data.token)}">
    <div class="directorySource">${serviceLogo(s.id)}<span><b>${esc(s.name)}</b><small>${available} ${available > 1 ? tr('comptes') : tr('compte')} à importer · Aperçu valable 5 minutes</small></span></div>
    <p>Les personnes cochées se connecteront avec leur compte ${esc(s.name)}. Elles auront le rôle Lecteur et leurs demandes seront à valider.</p>
    ${available?selectionAdvice(s,data.entries.some(row=>row.personal)):''}
    <small>Les mots de passe, les droits et les adresses de livraison restent séparés. Les profils existants sont conservés.${s.config.onlyImported ? '' : tr(' Tous les comptes de ce serveur peuvent se connecter, même sans import.')}</small>
    ${data.skipped ? localize`<small>${Number(data.skipped)} entrée(s) en double ou sans identifiant exploitable.</small>` : ''}
    ${data.entries.length ? localize`<input class="directorySearch" name="queryReaders" type="search" aria-label="Filtrer la liste" placeholder="Rechercher un utilisateur…" autocomplete="off">
      ${available ? localize('<label class="check"><input type="checkbox" name="allReaders"> Sélectionner les comptes visibles</label>') : ''}
      <div class="directoryRows">${data.entries.map(row => `<label class="directoryRow" data-login="${esc(row.login)}">
        <input type="checkbox" name="readerKey" ${row.key==null?'disabled':`value="${esc(row.key)}"`}>
        <b>${esc(row.login)}</b><small>${esc(row.personal?tr('Compte personnel lié'):statuses[row.status])}</small></label>`).join('')}
        <small hidden data-no-match>Aucun utilisateur trouvé.</small></div>` : localize('<p>Aucun utilisateur disponible.</p>')}
    <div class="directoryFooter">
      ${button('loadReaders',tr('Retour'),'ArrowLeft','',dataId(s.id))}
      <small role="status" data-amount></small>
      ${available ? localize('<button type="submit" class="btn primary" disabled>Importer la sélection</button>') : button('close',tr('Fermer'),'Check')}
    </div>
  </form>`;
}

export function bindSelection(form) {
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
