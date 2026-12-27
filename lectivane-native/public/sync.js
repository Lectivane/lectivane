import { localize, tr, uiLocale } from './locale.js';
import { date, esc, icon, select } from './ui.js';

const intervals = {
  0: tr('Manuellement'),
  15: tr('Toutes les 15 minutes'),
  30: tr('Toutes les 30 minutes'),
  60: tr('Toutes les heures'),
  120: tr('Toutes les 2 heures'),
  360: tr('Toutes les 6 heures'),
  720: tr('Toutes les 12 heures'),
  1440: tr('Tous les jours'),
  10080: tr('Toutes les semaines'),
  custom: tr('Personnaliser…'),
};

export function syncFields(config) {
  const minutes = config.syncMinutes ?? 60;
  const custom = !Object.hasOwn(intervals, minutes);
  const selected = custom ? 'custom' : String(minutes);
  return localize`<div class="syncPreferences">
    ${select('syncMinutes', tr('Fréquence de synchronisation'), intervals, selected)}
    <label class="field" data-interval ${custom ? '' : 'hidden'}>Intervalle en minutes
      <input type="number" inputmode="numeric" name="customMinutes" min="5" max="10080" step="1"
        value="${custom ? esc(minutes) : 60}" required ${custom ? '' : 'disabled'}>
    </label>
    <small data-sync-help>${syncHelp(selected)}</small>
  </div>`;
}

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
  const minutes = s.config.syncMinutes ?? 60;
  const interval = intervals[minutes] ?? localize`Toutes les ${minutes.toLocaleString(uiLocale)} minutes`;
  const count = s.synced ? s.inventory.toLocaleString(uiLocale) + (s.inventory > 1 ? tr(' titres') : tr(' titre')) : '';
  let next;
  if (s.syncing) next = s.problem ? tr('Nouvelle tentative en cours…') : tr('Synchronisation en cours…');
  else if (!minutes) next = tr('Synchronisation manuelle');
  else if (s.syncOffline) next = tr('Planification suspendue · mode hors ligne');
  else if (!s.nextSync || s.nextSync <= Date.now()) next = tr('Synchronisation imminente');
  else next = (s.problem ? tr('Prochaine tentative') : tr('Prochaine synchro')) + ' · ' + timestamp(s.nextSync);
  return `<div class="syncSchedule">
    <strong>${esc([count, minutes ? interval : ''].filter(Boolean).join(' · '))}</strong>
    <small>${icon('History', 14)}<span>${s.synced ? tr('Dernière synchro réussie · ') + timestamp(s.synced) : tr('Aucune synchronisation réussie')}</span></small>
    <small class="syncNext">${icon(s.syncing ? 'RefreshCw' : 'Calendar', 14)}<span>${next}</span></small>
    ${s.problem && s.failedAt ? `<small>${icon('History',14)}<span>${s.syncing?tr('Échec précédent'):tr('Dernier échec')} · ${timestamp(s.failedAt)}</span></small>` : ''}
  </div>`;
}
