import { localize, tr } from './locale.js';
import {button,serviceLogo,categoryName,dataId,esc,formatIcon,icon,targets} from './ui.js';

export function targetOverview(s, rows=s.destinations.filter(d=>d.enabled)) {
  const rules=s.classification||{};
  const fallback=k=>!rules[k]||rules[k]==='review'?tr('À vérifier'):categoryName[rules[k]];
  const summary=rules.enabled ? tr('Sans genre identifié · CBZ → ')+fallback('cbz')+' · CBR → '+fallback('cbr')+'.'
    : tr('Les lecteurs peuvent choisir le type de leur demande.');
  return localize`<section class="routingCard">
    <span class="routingIcon">${icon('Folder',22)}</span>
    <div><h3>Classement et destinations <span class="status ${rules.enabled?'done':''}">${rules.enabled?tr('Classement automatique'):tr('Classement manuel')}</span></h3>
    <p>${esc(summary)} Le classement est commun à tous les serveurs.</p></div>
    ${rows.length?button('simulate',tr('Simuler un parcours'),'ArrowRight'):button('classification',tr('Configurer le classement'),'Settings2')}
    </section>`+rows.map(d=>`<section class="targetOverview">
      <div><h3>${serviceLogo(d.id)} ${esc(targets[d.id])} <span class="status ${d.enabled?'done':''}">${d.enabled?tr('Import actif'):tr('Import désactivé')}</span></h3>
        ${button('destination',tr('Classement et destinations'),'Settings2','primary',dataId(d.id))}</div>
      ${d.problem?`<p class="danger">${esc(d.problem)}</p>`:''}
      ${d.kinds.map(k=>`<div><b>${icon(formatIcon[k],16)} ${categoryName[k]}</b><span>${d.paths[k]?`<button type="button" data-action="destination" ${dataId(d.id)}>${esc(d.paths[k])}</button>`:tr('Aucun import')}</span></div>`).join('')}
    </section>`).join('');
}
