import { localize, tr, uiLocale } from './locale.js';
import { button, ib, icon, dataId, esc, select, submit, date } from './ui.js';
import { languages, languageNames, inLanguage } from './languages.js';
import { matchesFormat, transportFormat } from './media.js';
import { highlightSettings, highlightPreferences } from './highlights.js';
import { recentBooks, recentCaption, recentPicker, recentPreference } from './recent.js';

const labels = {
  recent: [tr('Derniers ajouts')],
  trending: [tr('Tendances du moment'), tr('Open Library · tendances du jour')],
  new: [tr('Dernières nouveautés'), tr('Parutions récentes des classements Apple Books France')],
  rated: [tr('Les mieux notés'), tr('Open Library · au moins 100 avis')],
  audio: [tr('Livres audio populaires'), tr('Apple Books France · classement audio')],
  sales: [tr('Meilleures ventes en France'), tr('Apple Books France · livres numériques payants')],
  personal: [tr('Selon vos favoris'), tr('Auteurs et genres de vos favoris')],
  requested: [tr('Les plus demandés'), tr('Demandes des lecteurs sur les 30 derniers jours')],
  local: [tr('Sélection Lectivane'), tr('Les classiques et les coups de cœur du catalogue intégré')],
};
const counts = [3, 6, 12, 18, 24];
const providers = { hardcover: 'Hardcover', applebooks: 'Apple Books France', openlibrary: 'Open Library', lectivane: 'Lectivane', mangadex:'MangaDex', jikan:'Jikan', anilist:'AniList' };
const feedLabels = { hcTrending: tr('Tendances'), hcRated: tr('Notes'), hcNew: tr('Nouveautés'), hcAudio: tr('Audio'),
  trending: tr('Tendances'), rated: tr('Notes'), sales: tr('Ventes'), audio: tr('Audio'), illustrated:tr('BD et mangas'), mdTop:tr('Mangas suivis'), jkTop:tr('Mangas populaires'), alTop:tr('Mangas en tendance') };
const guestKey = 'discoveryLayout';
export function guestLanguage() {
  const lang = localStorage.getItem('readingLanguage');
  return lang && Object.hasOwn(languages, lang) ? lang : 'any';
}
export function localPreferences({ layout, language }) {
  if (language) localStorage.setItem('readingLanguage', language);
  if (layout === null) localStorage.removeItem(guestKey);
  else if (layout) localStorage.setItem(guestKey, JSON.stringify(layout));
}
function layoutFor(state, defaults = false) {
  const d = state.discovery;
  if (defaults) return d.defaults;
  if (!state.user) {
    try {
      const layout = JSON.parse(localStorage.getItem(guestKey));
      const ids = new Set(d.defaults.map((r) => r.id));
      if (
        Array.isArray(layout) &&
        layout.length === ids.size &&
        layout.every((r) => ids.delete(r.id) && counts.includes(r.count)) &&
        layout.some((r) => r.visible)
      )
        return layout;
    } catch {
      /* An obsolete browser preference falls back to the current server layout. */
    }
  }
  return d.layout;
}
function sources(d, id) {
  return (d.sources[id]?.feeds || []).map((key) => d.status[key]).filter(Boolean);
}
function missing(state, id) {
  const d = state.discovery;
  if (['personal', 'requested'].includes(id) && !state.user) {
    return [
      id === 'personal'
        ? tr('Connectez-vous pour découvrir des titres proches de vos favoris.')
        : tr('Connectez-vous pour voir les demandes de la communauté.'),
      button('login', tr('Se connecter'), 'LogIn', 'link'),
    ];
  }
  if (id === 'personal' && !state.favorites.length)
    return [tr('Ajoutez des livres à vos favoris avec le marque-page pour obtenir des recommandations.')];
  if (id === 'requested' && !d.rows.requested.length && d.language === 'any')
    return [tr('Les premières demandes apparaîtront ici.')];
  const status = sources(d, id);
  if (d.sources[id]?.used === '' || (status.length && status.every((s) => !s.active)))
    return [
      tr('Activez une source compatible depuis les connexions.'),
      state.user?.admin ? button('nav', tr('Connexions'), 'Link2', 'link', dataId('services')) : '',
    ];
  if (d.loading) return [tr('Actualisation en cours…')];
  if (status.some((s) => s.failed)) return [tr('Classement indisponible. Lectivane réessaiera automatiquement.')];
  if (id === 'personal' && d.language === 'any')
    return [tr('Aucune correspondance pour ces favoris. Essayez d’ajouter d’autres auteurs.')];
  return [
    tr('Aucune édition pour les filtres choisis.'),
    button('filters', tr('Modifier les filtres'), 'SlidersHorizontal', 'link'),
  ];
}
const emptyRow = (info, action = '') =>
  `<div class="discoveryEmpty">${icon('Info', 17)}<span>${esc(info)}</span>${action}</div>`;
export function discoveryView(state, format, switcher, card, expanded, recentLimit=24) {
  const d = {...state.discovery,rows:{...state.discovery.rows},sources:{...state.discovery.sources}};
  const illustrated=['manga','bd'].includes(format);
  if(illustrated) {
    for (const [id,chart] of Object.entries(d.special?.[format]||{})) {
      d.rows[id]=chart.rows;
      d.sources[id]={...chart,used:'chart'};
    }
  }
  const books = new Map(d.books.map((b) => [b.id, b]));
  const configured = layoutFor(state);
  const recent = configured.find(row=>row.id==='recent');
  const recentCount = expanded.has('recent') ? Math.max(recentLimit, (recent?.count||0)+24) : recent?.count;
  const additions = recentBooks(state,recent,format,recentCount);
  const layout = configured.filter((row) => {
    if (row.id==='recent') return additions.length>0;
    if (!row.visible || (row.id === 'sales' && format === 'audio') || (row.id === 'audio' && transportFormat(format) === 'book')) return false;
    const info = d.sources[row.id];
    if (illustrated && row.id==='trending') return true;
    if (!info || row.id === 'personal') return true;
    if (!info.used) return false;
    if (format !== 'all' && d.rows[row.id].length) {
      return d.rows[row.id].some((item) => matchesFormat(books.get(item.id),format,state.classification,item.format));
    }
    return true;
  });
  const controls = `<div class="discoveryTools">${switcher}${ib('discovery', tr('Personnaliser la découverte'), 'SlidersHorizontal', 'frame')}</div>`;
  const notes = [];
  if (d.language !== 'any')
    notes.push(button('filters', languageNames[d.language] + tr(' uniquement'), 'Languages', 'link'));
  const external = Object.values(d.status);
  if (external.every((s) => !s.active || !s.refreshed)) {
    layout.splice(layout[0]?.id==='recent'?1:0,0,{ id: 'local', count: 6 });
    const items = state.catalogue.map((b) => inLanguage(b, d.language)).filter(Boolean);
    items.forEach((b) => books.set(b.id, b));
  }
  if (d.loading) notes.push(localize`<small>${icon('RefreshCw', 14)} Actualisation en cours…</small>`);
  if (!layout.length)
    return (
      localize`<div class="sectionHead"><h2>Découvrir</h2>${controls}</div>` +
      emptyRow(
        tr('Aucune rubrique active pour ce format.'),
        button('discovery', tr('Personnaliser'), 'Settings', 'link')
      )
    );
  const sections = layout.map(({ id, count }, index) => {
    const entries =
      id === 'local'
        ? [...books.keys()].filter((k) => state.catalogue.some((b) => b.id === k)).map((id) => ({ id }))
        : d.rows[id];
    const list = id==='recent' ? additions : entries
      .map((row) => ({ book: books.get(row.id), chosen: row.format,category:row.category }))
      .filter(
        ({ book, chosen,category }) =>
          category && id==='requested' ? format==='all'||category===format : matchesFormat(book,format,state.classification,chosen)
      );
    const [label, caption] = labels[id];
    const info = d.sources[id];
    const source = id==='recent' ? recentCaption(state,recent) : illustrated && id==='trending' && !list.length ? (format==='bd'?tr('Classements de bandes dessinées'):tr('Classements de mangas')) : info?.label || caption;
    const stale = sources(d, id).filter((s) => s.active && s.failed && s.refreshed);
    const description =
      source +
      (info?.fallback ? tr(' · source de remplacement') : '') +
      (stale.length
        ? tr(' · dernière sélection conservée le ') + date(Math.min(...stale.map((s) => s.refreshed)))
        : '');
    const open = expanded.has(id);
    const toggle =
      list.length > count && (id!=='recent'||open)
        ? button(
            'expandSection',
            open ? tr('Réduire') : tr('Voir tout'),
            'ChevronDown',
            'link reverse expandSection',
            dataId(id) +
              ` aria-expanded="${open}" aria-controls="titles-${id}" aria-label="${open ? tr('Réduire') : tr('Voir tout')} · ${label}"`
          )
        : '';
    const rows = list.length
      ? `<div class="grid" id="titles-${id}">${list
          .slice(0, id==='recent' ? recentCount : open ? list.length : count)
          .map(({ book, chosen }) => {
            const meta =
              id === 'rated'
                ? `<span class="rankNote">${icon('Star', 14)} ${esc(String(book.rating).replace('.', ','))} / 5</span>`
                : id === 'new'
                  ? `<span class="rankNote">${new Date(book.published + 'T12:00:00Z').toLocaleDateString(uiLocale, { year: 'numeric', month: 'short', day: 'numeric', timeZone: 'UTC' })}</span>`
                  : '';
            return card(book, chosen, meta);
          })
          .join('')}</div>`
      : id==='requested' && state.user
        ? emptyRow(localize`Aucune demande ${({manga:tr('de manga'),bd:tr('de BD'),audio:tr('de livre audio'),book:tr('de livre numérique')})[format]||''} pour ces filtres ces 30 derniers jours sur ce serveur.`)
        : illustrated && id==='trending' && !d.loading ? emptyRow(tr('Aucun classement disponible pour ce format et cette langue. Vérifiez les sources actives ou changez de filtre.'),button('filters',tr('Modifier les filtres'),'SlidersHorizontal','link'))
        : emptyRow(...missing({...state,discovery:d}, id));
    return `<section class="discoveryRow" aria-labelledby="heading-${id}">
      <div class="sectionHead">
        <div><div class="line"><h2 id="heading-${id}">${label}</h2>${toggle}</div><small>${esc(description)}</small></div>
        ${index === 0 ? controls : ''}
      </div>${rows}
      ${id==='recent' && list.length>recentCount ? `<div class="recentMore">${button('recentMore',tr('Voir plus de titres'),'ChevronDown','link',dataId(recentCount)+' aria-controls="titles-recent"')}</div>` : ''}
    </section>`;
  });
  return (
    (notes.length ? `<div class="line discoveryNotes">${notes.join('')}</div>` : '') +
    sections.join('') +
    `<div class="actions discoveryEnd">${button('all', tr('Tous les livres'), 'LibraryBig')}${button('discovery', tr('Personnaliser'), 'Settings2')}</div>`
  );
}

export const languageSelect = (lang) => select('language', tr('Langue des éditions'), languages, lang);
export const languageHelp =
  localize('<small>Choisissez une langue pour ne voir que les éditions et les fichiers identifiés dans cette langue, traductions comprises. Les résultats sans langue connue sont écartés. Le nom du fichier peut servir d’indice.</small>');
export function sourceStatus(state) {
  const { status, loading } = state.discovery;
  return localize`<div class="line"><b>Actualisation quotidienne</b>${state.user?.admin ? button('refreshDiscovery', loading ? tr('En cours…') : tr('Actualiser'), 'RefreshCw', 'link', loading ? 'disabled' : '') : ''}</div>
    ${Object.entries(status).filter(([, s]) => s.active).sort(([a],[b]) => a.localeCompare(b))
      .map(
        ([id, s]) =>
          `<div class="line"><span>${esc(providers[s.provider])} · ${esc(feedLabels[id])}</span><small>${(s.failed ? tr('Échec · ') : '') + (s.refreshed ? date(s.refreshed) : loading ? tr('En cours…') : tr('En attente'))}</small></div>`
      )
      .join('')}`;
}

function sourcePicker(state, defaults, id, source) {
  const d = state.discovery;
  const choices = d.sources[id]?.choices || [];
  if (!state.user || choices.length < 2) {
    const name = id === 'requested' ? tr('Demandes des lecteurs') : choices.length === 1 ? providers[choices[0].source] : '';
    return name ? `<small class="fixedSource">${icon('Lock',13)} ${esc(name)}${choices.length && !d.sources[id]?.used ? tr(' · désactivé') : ''}</small>` : '';
  }
  const server = d.defaults.find((row) => row.id === id)?.source;
  const serverName = providers[server] || tr('Automatique');
  const selected = source || (defaults ? 'auto' : '');
  const options = choices.map((c) => {
    const active = c.feeds.some((f) => f === 'local' || d.status[f]?.active);
    return `<option value="${esc(c.source)}" ${selected === c.source ? 'selected' : ''} ${active ? '' : 'disabled'}>${esc(providers[c.source])}${active ? '' : tr(' · désactivé')}</option>`;
  }).join('');
  return localize`<label class="sectionSource"><span>Source</span>
     <select data-source aria-label="Source · ${labels[id][0]}">
       ${defaults ? '' : `<option value="" ${!selected ? 'selected' : ''}>Serveur · ${esc(serverName)}</option>`}
       <option value="auto" ${selected === 'auto' ? 'selected' : ''}>Automatique</option>${options}
     </select>
   </label>`;
}

export function discoveryForm(state, defaults) {
  const d = state.discovery;
  const rows = layoutFor(state, defaults);
  return localize`<form data-form="discovery" data-scope="${defaults ? 'defaults' : 'preferences'}">
    ${
      defaults
        ? localize`<div class="accessSetting">
             <div class="accessHeading">${icon('Lock', 18)}<strong>Accès au site</strong>
               <a href="/connexion?apercu=1" target="_blank" rel="noopener">Aperçu ${icon('ExternalLink', 14)}</a>
             </div>
             <label><span>Exiger une connexion
               <small id="accessHelp">Seuls les lecteurs connectés pourront voir l’accueil et effectuer des recherches.</small>
             </span><input type="checkbox" role="switch" name="requireLogin" aria-label="Exiger une connexion" aria-describedby="accessHelp" ${state.requireLogin ? 'checked' : ''}></label>
           </div>${highlightSettings(state.highlights,state.catalogue)}`
        : `<div class="languageField">${languageSelect(d.language)}${languageHelp}</div>`
    }
    ${defaults ? localize`<div class="languageField">${select('summaryLanguage',tr('Langue des résumés'),
      {fr:tr('Français en priorité'),edition:tr('Langue de l’édition')},state.summaryLanguage||'fr')}
      <small>Sur les fiches, Lectivane cherche une présentation en français dans les sources actives. Si elle manque, le texte d’origine reste disponible. La langue des livres et les téléchargements ne changent pas.</small></div>` : ''}
    <div><h3>Rubriques de l’accueil</h3>
    <small>${!state.user ? tr('Réglages conservés sur ce navigateur. Choisissez les rubriques, leur ordre et le nombre de titres.') : tr('Choisissez une source par rubrique ou laissez Lectivane choisir parmi les sources actives. Si une source est indisponible, une autre prend le relais dans la langue choisie. Les rubriques sans source active sont masquées.')}</small></div>
    <div class="layoutRows">${rows
      .map(
        ({ id, visible, count, source, libraries }) => `<div class="layoutRow" data-section="${id}">
      <label class="check"><input type="checkbox" ${visible ? 'checked' : ''}><span>${labels[id][0]}</span></label>
      <select aria-label="Titres · ${labels[id][0]}">${counts.map((n) => localize`<option value="${n}" ${n === count ? 'selected' : ''}>${n} titres</option>`).join('')}</select>
      ${ib('moveUp', 'Monter · ' + labels[id][0], 'ChevronDown', 'moveUp')}
      ${ib('moveDown', 'Descendre · ' + labels[id][0], 'ChevronDown', 'moveDown')}
      ${id==='recent'?recentPicker(state,defaults,libraries):sourcePicker(state, defaults, id, source)}
    </div>`
      )
      .join('')}</div>
    <div class="actions discoverySave">${button('resetDiscovery', tr('Réinitialiser'), 'RotateCcw')}${submit(defaults ? tr('Enregistrer par défaut') : tr('Enregistrer'), 'Check')}</div>
    <div class="feedStatus" id="feedStatus">${sourceStatus(state)}</div>
  </form>`;
}
export function moveRow(button, up) {
  const row = button.closest('.layoutRow');
  const next = up ? row.previousElementSibling : row.nextElementSibling;
  if (!next) return;
  if (up) next.before(row);
  else next.after(row);
  const control = row.querySelector(
    (up ? row.previousElementSibling : !row.nextElementSibling) ? '.moveUp' : '.moveDown'
  );
  control.disabled = false;
  control.focus({ preventScroll: true });
  row.scrollIntoView({ block: 'nearest' });
}
export function formPreferences(form, state) {
  const layout = [...form.querySelectorAll('.layoutRow')].map((row) => ({
    id: row.dataset.section,
    visible: row.querySelector('input').checked,
    count: Number(row.querySelector('select').value),
    ...(row.querySelector('[data-source]')?.value ? { source: row.querySelector('[data-source]').value } : {}),
    ...(row.dataset.section==='recent'?recentPreference(row):{}),
  }));
  if (!layout.some((r) => r.visible)) throw new Error(tr('Gardez au moins une rubrique visible.'));
  const language = form.elements.language?.value;
  if (language && JSON.stringify(layout) === JSON.stringify(layoutFor(state))) return { language };
  if (form.dataset.scope === 'defaults') return { layout, requireLogin: form.elements.requireLogin.checked,
    highlights:highlightPreferences(form.elements), summaryLanguage:form.elements.summaryLanguage.value };
  return { layout, ...(language ? { language } : {}) };
}
