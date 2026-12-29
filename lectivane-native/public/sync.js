import { tr, uiLocale } from './locale.js';
import { date, esc, icon } from './ui.js';

function syncHelp(value) {
  if (value === 'custom') return tr('De 5 minutes à 7 jours (10 080 minutes).');
  if (value === '0') return tr('Vous gardez le bouton de synchronisation et les vérifications après import.');
  return tr('Le délai commence à la fin de chaque synchronisation. Les imports sont vérifiés séparément.');
}

export function changeSyncInterval(input) {
  const custom = input.value === 'custom';
  const form = input.form;
  form.querySelector('[data-interval]').hidden = !custom;
  form.elements.customMinutes.disabled = !custom;
  form.querySelector('[data-sync-help]').textContent = syncHelp(input.value);
  if (custom) form.elements.customMinutes.focus();
}

const timestamp = (ms) =>
  `<time datetime="${new Date(ms).toISOString()}">${esc(date(ms))}</time>`;

export function syncSummary(s) {
  const count = s.synced ? s.inventory.toLocaleString(uiLocale) + ' ' + tr(s.inventory > 1 ? 'titres' : 'titre') : '';
  const next = s.due == null ? esc(s.next) : s.due > Date.now()
    ? esc(s.next)+' · '+timestamp(s.due) : tr('Synchronisation imminente');
  return `<div class="syncSchedule">
    <strong>${esc([count, s.interval].filter(Boolean).join(' · '))}</strong>
    <small>${icon('History', 14)}<span>${s.synced ? tr('Dernière synchro réussie · ') + timestamp(s.synced) : tr('Aucune synchronisation réussie')}</span></small>
    <small class="syncNext">${icon(s.busy ? 'RefreshCw' : 'Calendar', 14)}<span>${next}</span></small>
    ${s.failedAt ? `<small>${icon('History',14)}<span>${s.busy?tr('Échec précédent'):tr('Dernier échec')} · ${timestamp(s.failedAt)}</span></small>` : ''}
  </div>`;
}
