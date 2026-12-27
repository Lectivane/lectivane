import { tr, uiLocale } from './locale.js';
import { button, bytes, esc, field, icon, submit } from './ui.js';

const size = n => bytes(n) || '0 o';
const number = n => n.toLocaleString(uiLocale);
const stat = (name, value) => `<div><dt>${esc(name)}</dt><dd>${esc(value)}</dd></div>`;
const scope = () => tr('Seules les jaquettes des sources de métadonnées sont concernées. Vos livres, leurs fiches et les bibliothèques connectées restent intacts.');

export function cachePanel(s) {
  return `<section class="coverCache">
    <p>${tr('Quand un lecteur affiche une jaquette, Lectivane la conserve sur le serveur pour tous les lecteurs.')}</p>
    <dl>${stat(tr('Jaquettes'), number(s.count))}${stat(tr('Images en cache'),size(s.bytes))}${stat(tr('Limite'),size(s.limit))}</dl>
    <form data-form="coverRetention">
      ${field('days',tr('Durée maximale de conservation (jours)'), 'number', s.days, 'min="1" max="365" required aria-describedby="cacheDuration"')}
      <small id="cacheDuration">${tr('De 1 à 365 jours, 30 par défaut. Réduire la durée retire les images trop anciennes. Quand le cache est plein, les images consultées le moins récemment sont retirées en premier.')}</small>
      ${submit(tr('Enregistrer la durée'),'Check')}
    </form>
    <div class="cacheManual">
      <h3>${tr('Nettoyage manuel')}</h3>
      <p>${scope()}</p>
      ${s.count ? button('coverPreview',tr('Voir le gain estimé'),'HardDrive') : `<small role="status">${tr('Aucune jaquette à nettoyer.')}</small>`}
    </div>
  </section>`;
}

export function cachePreview(s) {
  return `<section class="coverCache">
    <dl>${stat(tr('Jaquettes à retirer'), number(s.count))}${stat(tr('Gain estimé'),size(s.bytes))}</dl>
    <p>${scope()}</p>
    <small>${tr('Le gain réel dépend de la taille du fichier de cache. Chaque jaquette sera récupérée à son prochain affichage.')}</small>
    <form data-form="coverClear">
      <input type="hidden" name="through" value="${esc(s.through)}">
      <div class="cacheActions">${button('coverCache',tr('Annuler'),'','','autofocus') }${s.count?submit(tr('Vider le cache'),'Trash2'):''}</div>
    </form>
  </section>`;
}

export function cacheResult({ before, after, removed, freed }) {
  return `<section class="coverCache">
    <h3 role="status">${icon('Check')} ${tr('Nettoyage terminé')}</h3>
    <dl>${stat(tr('Jaquettes retirées'),number(removed))}${stat(tr('Espace libéré sur disque'),size(freed))}</dl>
    <table><thead><tr><th></th><th scope="col">${tr('Avant')}</th><th scope="col">${tr('Après')}</th></tr></thead>
    <tbody><tr><th scope="row">${tr('Jaquettes')}</th><td>${number(before.count)}</td><td>${number(after.count)}</td></tr>
    <tr><th scope="row">${tr('Fichier de cache')}</th><td>${size(before.disk)}</td><td>${size(after.disk)}</td></tr></tbody></table>
    <small>${tr('Le fichier conserve sa structure même lorsque le cache est vide.')}</small>
    <div class="cacheActions">${button('close',tr('Fermer'),'Check','primary','autofocus')}</div>
  </section>`;
}
