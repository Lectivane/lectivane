import { tr } from './locale.js';
import { esc, icon } from './ui.js';

let active;
export function closeReading() {
  active?.();
}
export function readableCopy(item) {
  return item.params.format === 'book' && ['epub', 'txt', 'cbz', 'pdf', 'original'].includes(item.ext);
}

// Coalesce fast gestures. An older tab must never overwrite a newer revision.
// The settings are sent only when changed, separately from per-copy positions.
export function syncReading(params, saved, api, error) {
  let revision = saved.revision,
    lastLocation,
    settings,
    timer,
    inFlight,
    pending,
    stale = false;
  async function flush() {
    clearTimeout(timer);
    if (stale) return;
    if (inFlight) {
      await inFlight;
      return flush();
    }
    if (!pending) return;
    const snapshot = pending;
    pending = null;
    const next = JSON.stringify(snapshot.settings);
    const stationary = revision > 0 && snapshot.position.loc === lastLocation;
    const data = { ...params, revision, position: snapshot.position, progress: snapshot.progress,
      locator: stationary ? undefined : snapshot.locator, stationary };
    if (next !== settings) data.settings = snapshot.settings;
    inFlight = api('reading/save', data, undefined, true)
      .then((result) => {
        revision = result.revision;
        lastLocation = snapshot.position.loc;
        settings = next;
      })
      .catch((e) => {
        stale = [401, 403, 404, 409].includes(e.status);
        if (stale) pending = null;
        else pending ??= snapshot;
        error(stale ? e.message : tr('Lecture non enregistrée. Vérifiez la connexion.'));
      })
      .finally(() => {
        inFlight = null;
      });
    await inFlight;
  }
  function schedule(data) {
    if (stale) return;
    // Mounting, even on a new copy, only establishes the baseline. Opening a
    // second tab must not create a revision or overwrite a position from Kobo.
    if (settings === undefined) {
      settings = JSON.stringify(data.settings);
      lastLocation = data.position.loc;
      return;
    }
    pending = structuredClone(data);
    clearTimeout(timer);
    timer = setTimeout(flush, 550);
  }
  return { schedule, flush };
}

export async function openReading(item, { api, getState, report, afterClose, holdPage }) {
  const account = getState().user?.id;
  if (active || !account || !readableCopy(item)) return;
  const params = { ...item.params, account };
  const save = getState().shelfEnabled;
  const ctrl = new AbortController(),
    { signal } = ctrl;
  const dialog = document.createElement('dialog');
  dialog.className = 'readingDialog';
  dialog.setAttribute('aria-label', item.title);
  const container = document.createElement('div');
  container.style.height = '100%';
  dialog.append(container);
  const shadow = container.attachShadow({ mode: 'open' });
  shadow.innerHTML = `<link rel="stylesheet" href="/reading.css">
 <div role="status" style="height:100%;display:grid;place-content:center;justify-items:center;gap:15px;text-align:center;padding:20px;box-sizing:border-box">
 <strong>${esc(item.title)}</strong><span>${tr('Ouverture du livre…')}</span>
 <button type="button" style="padding:10px 24px;cursor:pointer">${tr('Annuler')}</button></div>
 <div id="lv14" class="lecture-locale" hidden><div class="lvbox" tabindex="-1"></div></div>`;
  const status = shadow.querySelector('[role=status]'),
    info = status.querySelector('span');
  const link = shadow.querySelector('link'),
    root = shadow.querySelector('#lv14'),
    el = root.firstElementChild;
  let book,
    sync,
    tell,
    closing = false;
  const problem = (message) => {
    if (closing) {
      report(new Error(message));
      return;
    }
    if (tell) tell(message);
    else info.textContent = message;
  };
  async function back() {
    if (closing) return;
    closing = true;
    ctrl.abort();
    if (!holdPage?.(dialog)) { dialog.close(); dialog.remove(); }
    try {
      await Promise.all([book?.dispose?.(), sync?.flush()]);
    } finally {
      active = null;
      if (account === getState().user?.id) afterClose?.();
    }
  }
  active = back;
  status.querySelector('button').onclick = back;
  dialog.addEventListener('cancel', (e) => {
    e.preventDefault();
    back();
  });
  window.addEventListener('popstate', back, { signal });
  const styles = new Promise((resolve, reject) => {
    link.onload = resolve;
    link.onerror = () => reject(new Error(tr('Impossible d’ouvrir le lecteur.')));
  });
  document.body.append(dialog);
  dialog.showModal();
  try {
    const [saved, { mountReader }, { readBook }] = await Promise.all([
      save ? api('reading/open', params, signal) : {},
      import('./reading-view.js'),
      import('./reading-file.js'),
      styles,
    ]);
    if (signal.aborted) return;
    book = await readBook(item, signal, (pc) => {
      const value = tr('Ouverture du livre…') + ' ' + pc + ' %';
      if (info.textContent !== value) info.textContent = value;
    });
    if (signal.aborted || account !== getState().user?.id) {
      await book.dispose?.();
      return;
    }
    if (save) sync = syncReading(params, saved, api, problem);
    status.hidden = true;
    status.style.display = 'none';
    root.hidden = false;
    tell = mountReader(el, book, saved, { signal, onBack: back, onSave: (data) => sync?.schedule(data) });
    el.focus({ preventScroll: true });
    if (!save) tell(tr('Étagère désactivée. Cette lecture ne sera pas enregistrée.'));
    document.addEventListener(
      'visibilitychange',
      () => {
        if (document.hidden) sync?.flush();
      },
      { signal },
    );
    window.addEventListener('pagehide', () => sync?.flush(), { signal });
    window.addEventListener('lectivane-pause', () => sync?.flush(), { signal });
    window.addEventListener('online', () => sync?.flush(), { signal });
  } catch (e) {
    if (signal.aborted) return;
    root.hidden = true;
    status.hidden = false;
    status.style.display = 'grid';
    info.textContent = e.message || tr('Impossible d’ouvrir le lecteur.');
    status.querySelector('button').textContent = tr('Fermer');
  }
}

// The mobile reader resolves permissions and position again when the button is used.
function resumeReference(account, row) {
  const params = row.params;
  if (!Number.isSafeInteger(account) || account < 1 || !params || !readableCopy(row)) return '';
  const { origin, id, ref, format } = params;
  if (![origin, id, ref].every(value => typeof value === 'string' && value.trim())) return '';
  return ' data-lectivane-reading="' + esc(JSON.stringify({ account, origin, id, ref, format })) + '"';
}

export async function renderReadings(section, ctx) {
  const response = await ctx.api('reading/recent');
  if (!section.isConnected || response.account !== ctx.getState().user?.id) return;
  const reload = () => {
    if (section.isConnected) renderReadings(section, ctx).catch(ctx.report);
  };
  section.innerHTML = response.items.length
    ? response.items
        .map(
          (row, i) => `
 <article class="readingItem">
 <div><strong>${esc(row.title)}</strong><small>${esc(row.author)}${row.ext === 'original' ? '' : ' · ' + esc(row.ext.toUpperCase())}</small>
 <div><progress max="100" value="${row.progress}" aria-label="${tr('Progression')}"></progress> ${row.progress} %</div></div>
 <div class="actions">
 <button class="btn primary" type="button" data-continue="${i}"${resumeReference(response.account, row)}>${icon('BookOpen', 16)} ${tr('Reprendre')}</button>
 <button class="btn" type="button" data-forget="${i}">${icon('Trash2', 16)} ${tr('Oublier cette lecture')}</button>
 </div></article>`,
        )
        .join('')
    : `<p>${tr('Ouvrez une fiche et choisissez « Lire » pour retrouver votre progression ici.')}</p>`;
  section.onclick = async (event) => {
    const btn = event.target.closest('button');
    if (!btn || response.account !== ctx.getState().user?.id) return;
    const { continue: start, forget } = btn.dataset;
    if (start !== undefined) return openReading(response.items[start], { ...ctx, afterClose: reload });
    if (forget === undefined) return;
    const row = response.items[forget];
    if (
      !window.confirm(
        row.title +
          '\n\n' +
          tr('Effacer la progression, les signets et les notes de cette lecture ? Le livre sera conservé.'),
      )
    )
      return;
    try {
      btn.disabled = true;
      await ctx.api('reading/remove', { ...row.params, account: response.account, revision: row.revision });
      reload();
    } catch (e) {
      btn.disabled = false;
      ctx.report(e);
    }
  };
}
