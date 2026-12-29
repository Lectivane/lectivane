import { localize, tr, uiLocale } from './locale.js';
import {
  esc, norm, icon, button, ib, dataId, pageTitle, serviceLogo, torrentLogoId, empty, date,
  targets, categoryName, loginAccessLabel,
} from './ui.js';
import { syncSummary } from './sync.js';
import { targetOverview } from './admin.js';

import { serviceDirectory as guide } from './guides.js';
const formats = (c) => (c.formats || []).map((id) => categoryName[id]).join(' · ');

function summary({ id, config, synced, inventory, group, help }) {
  if (group === 'Bibliothèques' && synced)
    return `${inventory.toLocaleString(uiLocale)} ${inventory > 1 ? tr('titres') : tr('titre')} · ${date(synced)}`;
  if (id === 'torrent' && config.enabled) {
    const auth = { token: tr('Clé API'), password: tr('Identifiants'), none: tr('Sans authentification') };
    const mode = { auto: tr('Récupération automatique'), api: tr('Récupération directe'), folder: tr('Dossier partagé') };
    return [config.client === 'transmission' ? 'Transmission' : 'qBittorrent', auth[config.auth], mode[config.retrieval || 'auto']].filter(Boolean).join(' · ');
  }
  return guide.purpose[id] || help;
}

function directory(s, tab) {
  const {purpose}=guide;
  const warning = s.requestTotals?.grimmoryWarning;
  if (tab === 'imports') return s.destinations.map((d) => ({
    id: d.id, name: targets[d.id], group: 'imports', on: d.enabled,
    problem: d.id === 'grimmory' && warning,
    detail: d.detail,
    action: 'destination', destination: d,
  }));
  const items = s.services.map((d) => {
    const group = d.sections[0];
    const dest = s.destinations.find((c) => c.id === d.id);
    const skipped = d.skipped ? d.skipped + (d.skipped > 1 ? tr(' notices sans titre ignorées') : tr(' notice sans titre ignorée')) : '';
    return {
      id: d.id, name: d.name, group, sections: d.sections, on: d.config.enabled, action: 'service',
      logo: d.id === 'torrent' ? torrentLogoId(d.config.client) : d.id,
      detail: summary(d), problem: (!d.syncing && d.problem) || (d.id === 'grimmory' && warning), note: skipped, sync: group === 'libraries',
      schedule: group === 'libraries' && d.config.enabled ? syncSummary(d) : '',
      syncing: d.syncing, dest, login: !!d.directoryServer, restricted: d.config.onlyImported,
    };
  });
  if(s.community) items.push({id:'plex',name:'Plex',group:'access',on:s.community.identities?.some(x=>x.approved),action:'cm-tab',detail:tr('Connexion des lecteurs uniquement')});
  items.push(
    { id: 'smtp', name: tr('Envoi par mail'), group: 'access', on: s.mail.enabled, action: 'smtp',
      detail: s.mail.enabled ? localize`SMTP · ${formats(s.mail)} · ${s.mail.maxMB} Mio max.` : purpose.smtp },
    { id: 'oidc', name: 'OpenID Connect', group: 'access', on: s.oidc.enabled, action: 'oidc', detail: purpose.oidc },
    { id: 'webhook', name: tr('Notifications'), group: 'access', on: !!(s.webhook.enabled || s.notificationEmail?.enabled), action: 'webhook',
      detail: [s.notificationEmail?.enabled && tr('E-mail'), s.webhook.enabled && tr('Webhook')].filter(Boolean).join(' · ') || tr('E-mail et webhook'), problem: s.webhook.problem || s.notificationEmail?.problem },
  );
  return items.filter(d => tab === 'all' || d.group === tab || d.sections?.includes(tab));
}

function actions(d) {
  const hint = (name) => `aria-label="${esc(name + ' · ' + d.name)}" ${dataId(d.id)}`;
  let html = '';
  if (d.id === 'smtp')
    html += ib('nav', tr('Gérer les destinataires'), 'Users', 'serviceIcon', dataId('users')) +
      button('mailTemplate', tr('Modèle du mail'), 'Pencil');
  if (d.sync && d.on) html += ib('sync', tr('Synchroniser ') + d.name, 'RefreshCw', 'serviceIcon syncService',
    dataId(d.id) + (d.syncing ? ' disabled aria-busy="true"' : ''));
  if (d.dest) html += button('destination', d.dest.enabled ? tr('Import actif') : tr('Import'), 'ArrowDownToLine',
    d.dest.enabled ? 'importOn' : '', hint(tr('Classement et destinations')));
  const label = d.action === 'destination' ? tr('Classement et destinations') : tr('Configurer');
  return html + button(d.action, label, 'Settings2', 'serviceConfig', hint(label));
}

function libraryAccess(d) {
  if (!d.login) return '';
  return `<small>${icon('Users',14)}Connexion · ${loginAccessLabel(d.restricted)}</small>`;
}

function serviceCard(d) {
  const issue = d.on && d.problem;
  return `<article class="connector ${issue ? 'hasIssue' : ''}" aria-label="${esc(d.name)}">
    <div class="connectorName">${serviceLogo(d.logo || d.id)}
      <div><h3>${esc(d.name)}</h3><span>${esc(d.id === 'torrent' && d.on ? guide.purpose.torrent : guide.roles[d.group])}</span></div>
    </div>
    <div class="connectorInfo">${d.schedule || esc(d.detail)}${libraryAccess(d)}
      ${d.on && d.note ? `<small>${icon('Info', 14)}${esc(d.note)}</small>` : ''}
      ${issue ? `<small class="danger">${icon('CircleAlert', 15)}${esc(issue)}</small>` : ''}
    </div>
    <div class="connectorActions">${actions(d)}</div>
  </article>`;
}

function section(title, rows, type) {
  if (!rows.length) return '';
  return `<section class="connectorSection ${type}">
    <h2>${esc(title)} <span>${rows.length}</span></h2>
    <div class="connectorList">${rows.map(serviceCard).join('')}</div>
  </section>`;
}

function shortcuts(s, tab, match) {
  const links=guide.links.filter(x=>x.tabs.includes(tab) &&
    (!['coverCache','mcp'].includes(x.action) || s[x.action])).map(x=>{
    if(x.action==='mcp')return {...x,info:s.mcp.pending?tr('Propositions à valider')+' · '+s.mcp.pending:s.mcp.enabled?tr('Activé'):tr('Désactivé')};
    if(x.action==='importReaders')return {...x,terms:x.terms+s.services.filter(d=>d.directoryServer).map(d=>d.name).join(' ')};
    if(x.action==='serviceTab')return {...x,terms:guide.keywords.imports};
    if(x.action==='smtp')return {...x,terms:x.terms+' '+guide.keywords.smtp};
    return x;
  }).filter(x=>match([x.name,x.info,x.terms]));
  if (!links.length) return '';
  if (tab!=='all') return links.map(x=>button(x.action,x.name,x.glyph,'link')).join('');
  return localize`<div class="connectionTasks" role="group" aria-label="Raccourcis">${links.map(x=>
    `<button type="button" data-action="${x.action}" ${x.id?dataId(x.id):''}>
      ${icon(x.glyph,21)}<span><b>${esc(x.name)}</b><small>${esc(x.info)}</small></span>${icon('ChevronRight',16)}
    </button>`).join('')}</div>`;
}

// Keep the classification action reachable even when the query matches no service name.
export function connectionBody(s, tab, query = '', expanded = false) {
  const {roles,hints,purpose,keywords,categories}=guide;
  const term = norm(query);
  const search = term.split(' ');
  const match = fields => {
    const text = norm(fields.join(' '));
    return search.every(word => text.includes(word));
  };
  const filtered = directory(s, tab).filter((d) => {
    return match([d.id, d.name, roles[d.group], d.detail, purpose[d.id], keywords[d.id],
      keywords[d.group], d.dest ? keywords.imports : '', d.problem]);
  });
  const imports = tab === 'imports';
  const links = shortcuts(s,tab,match);
  const intro = tab==='all' || term ? links :
    `<div class="connectionHint"><span>${esc(hints[tab])}</span>${links}</div>`;
  const showRules = imports && match([tr('Classer automatiquement'),keywords.imports,tr('type genre archives')]);
  if (!filtered.length && !links && !showRules)
    return empty('SearchX', tr('Aucun service correspondant'), tr('Essayez un autre nom ou élargissez la sélection.'),
      button('clearConnectors', tr('Afficher tous les services'), 'RotateCcw'));
  const issues = filtered.filter((d) => d.on && d.problem);
  const on = filtered.filter((d) => d.on && !d.problem);
  const off = filtered.filter((d) => !d.on);
  const failed = s.requestTotals?.deliveryFailures;
  const notice = tab === 'all' && !term && failed
    ? localize`<div class="connectorNotice">${icon('CircleAlert', 18)}
        <span>${failed} ${failed > 1 ? tr('demandes') : tr('demande')} avec un échec d’envoi ou d’import</span>
        ${button('failedDeliveries', tr('Voir les échecs'), 'ArrowRight', 'link')}</div>` : '';
  if (imports) {
    const main=[...issues,...on];
    if(!main.length && off.length){
      const preferred=off.find(d=>s.services.some(v=>v.id===d.id && v.config.enabled)) || off.find(d=>d.id==='grimmory') || off[0];
      main.push(...off.splice(off.indexOf(preferred),1));
    }
    const cards=main.map(d=>({...d.destination,problem:d.problem}));
    const others=section(tr('Autres destinations'),off,'availableServices');
    return intro + targetOverview(s,cards) + (off.length&&!term?localize`<details class="otherServices" ${expanded?'open':''}><summary>Ajouter une destination (${off.length}) ${icon('ChevronDown',18)}</summary>${others}</details>`:others);
  }
  const available = tab === 'all' && !term && off.length
    ? localize`<details class="otherServices" ${expanded || !on.length && !issues.length ? 'open' : ''}>
        <summary>Autres services disponibles (${off.length}) ${icon('ChevronDown',18)}</summary>
        ${categories.map(({id,title})=>section(title,off.filter(d=>d.group===id),'availableServices')).join('')}
       </details>`
    : section(tr('Services disponibles'), off, 'availableServices');
  return intro + notice + section(tr('À vérifier'), issues, 'issues') +
    section(tr('Services actifs'), on, 'activeServices') +
    available;
}

export function connectionsView(container, s, tab) {
  // Retain the local filter and focus when the server pushes new activity.
  const current = container.querySelector('#serviceQuery');
  const query = current?.value || '';
  const expanded = !!container.querySelector('.otherServices[open]');
  const focus = current && document.activeElement === current;
  const cursor = focus ? [current.selectionStart, current.selectionEnd] : null;
  const tabs = guide.categories.map(({id,title:label,glyph}) =>
    `<button type="button" data-action="serviceTab" ${dataId(id)} aria-pressed="${id === tab}">${icon(glyph, 17)}${esc(label)}</button>`).join('');
  const search = localize`<label class="serviceSearch">${icon('Search',18)}<input type="search" autocomplete="off" id="serviceQuery" value="${esc(query)}" placeholder="Service ou action…" aria-label="Filtrer les services et actions"></label>`;
  container.innerHTML = localize`<div class="connections">
    ${pageTitle(tr('Connexions'), search)}
    <div class="serviceNav" role="group" aria-label="Catégories de connexions">${tabs}</div>
    <div id="serviceResults">${connectionBody(s, tab, query, expanded)}</div>
    </div>`;
  const input = container.querySelector('#serviceQuery');
  input.addEventListener('input', () => {
    container.querySelector('#serviceResults').innerHTML = connectionBody(s, tab, input.value);
  });
  if (focus) {
    input.focus({ preventScroll: true });
    input.setSelectionRange(...cursor);
  }
}
