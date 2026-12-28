import { tr } from './locale.js';
import { esc, icon } from './ui.js';

export let serviceDirectory;
let libraryAccounts = {}, guides = {}, imports = {};

// A refresh without a version clears the previous session's help.
export function setConnectionGuides(data) {
  serviceDirectory = data?.directory;
  libraryAccounts = data?.libraries ?? {};
  guides = data?.services ?? {};
  imports = data?.imports ?? {};
}

function link(url, label) {
  if (!url?.startsWith('https://')) return esc(label);
  return `<a href="${esc(url)}" target="_blank" rel="noopener noreferrer">${esc(label)}${icon('ExternalLink', 13)}</a>`;
}

export function directoryAdvice(provider) {
  return Object.hasOwn(libraryAccounts,provider) ? libraryAccounts[provider].directory : undefined;
}

export function libraryAccountGuide(provider,{community=false,open=false}={}) {
  if(!Object.hasOwn(libraryAccounts,provider))return '';
  const a=libraryAccounts[provider];
  const row=(title,body)=>`<div><dt>${esc(title)}</dt><dd>${esc(body)}</dd></div>`;
  const sharing=community
    ?tr('Pour partager avec tous les lecteurs autorisés, choisissez « Télécharger directement ». Avec « Télécharger sur demande », chaque accès doit être approuvé.')
    :tr('Pour partager avec tous les lecteurs autorisés, cochez « Autoriser les lecteurs à récupérer les fichiers ».');
  return `<details class="connectionGuide libraryAccountGuide" data-library-guide="${esc(provider)}" ${open?'open':''}>
    <summary>${icon('ShieldCheck',18)}<span>${provider==='lectivane'?tr('Clé de partage'):tr('Compte dédié conseillé')} · ${esc(a.name)}<small>${esc(a.summary)}</small></span></summary>
    <dl>
      ${row(tr('Catalogue'),a.catalogue)}
      ${row(tr('Accès à saisir'),a.credentials)}
      ${row(tr('Téléchargement'),a.files)}
      ${a.directory?row(tr('Dans Lectivane'),sharing):''}
      ${a.receive?row(tr('Recevoir des livres'),a.receive):''}
      ${a.directory?row(tr('Importer les lecteurs'),a.directory+' '+tr('Cochez uniquement les personnes à ajouter. Un compte réservé à la synchronisation des livres n’a pas besoin de profil lecteur.')):
        row(tr('Limites'),tr('Ce connecteur ne propose ni copie vers le serveur, ni import de lecteurs.'))}
    </dl>
    ${link(a.docs,tr('Documentation')+' · '+a.name)}
  </details>`;
}

function renderPart({ text, tag, url }) {
  if (url) return link(url, text);
  if (tag === 'code') return `<code>${esc(text)}</code>`;
  if (tag === 'b') return `<b>${esc(text)}</b>`;
  return esc(text);
}

export function connectionGuide(id, importing = false) {
  if (!importing && Object.hasOwn(libraryAccounts,id)) return libraryAccountGuide(id);
  const entries = importing ? imports : guides;
  const guide = Object.hasOwn(entries,id) && entries[id];
  if (!guide) return '';
  return `<details class="connectionGuide" ${guide.open ? 'open' : ''}>
    <summary>${icon('CircleHelp', 17)}${esc(guide.title)}</summary>
    <ol>${guide.steps.map(step => `<li>${step.map(renderPart).join('')}</li>`).join('')}</ol>
  </details>`;
}
