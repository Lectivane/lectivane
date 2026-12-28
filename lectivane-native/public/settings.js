import { localize, tr } from './locale.js';
import { button, field, submit, select, esc, formatName } from './ui.js';
import { connectionGuide } from './guides.js';
import { completeLibraryURL } from './library-url.js';

export function acceptsLibraryLogin(value) {
  try {
    const url=new URL(completeLibraryURL(value));
    return url.protocol==='https:' || url.protocol==='http:' &&
      (['localhost','[::1]'].includes(url.hostname) || url.hostname.startsWith('127.') && /^127\.\d+\.\d+\.\d+$/.test(url.hostname));
  } catch { return false; }
}


// Keep an existing restriction even if a test cannot list that library.
export function libraryPicker(provider,current='',libraries) {
  const key=String(current??'');
  const label=tr('Bibliothèque à synchroniser');
  const rows=(libraries||[]).filter(l=>l.id!=null && l.name && String(l.id)!=='');
  const missing=key && !rows.some(l=>String(l.id)===key);
  const option=(value,text)=>`<option value="${esc(value)}"${key===value?' selected':''}>${esc(text)}</option>`;
  const choices=option('',tr('Toutes les bibliothèques accessibles'))+
    (missing?option(key,tr('Bibliothèque enregistrée')+' · '+key):'')+
    rows.map(l=>option(String(l.id),l.name)).join('');
  const hint=libraries===undefined?tr('Testez la connexion pour afficher les noms.'):
    missing?tr('Bibliothèque absente de la liste. Votre choix est conservé.'):tr('Aucune bibliothèque renvoyée. Vérifiez les droits du compte.');
  const manual=provider==='kavita' && libraries!==undefined && !rows.length;
  return `<div data-library-picker="${esc(provider)}">${manual?
    field('libraryId',tr('N° de bibliothèque (facultatif)'),'number',key,'min="1"'):
    `<label class="field">${label}<select name="libraryId">${choices}</select></label>`}
    ${rows.length && !missing?'':`<small>${hint}</small>`}</div>`;
}

export function refreshLibraryPicker(form,report) {
  const picker=form?.querySelector('[data-library-picker]');
  if (!picker) return;
  const provider=picker.dataset.libraryPicker;
  const rows=report && ((provider==='kavita'?report.shelves:report.libraries) || []);
  picker.outerHTML=libraryPicker(provider,form.elements.libraryId.value,rows);
}

export function updateReaderLogin(form) {
  const options=form?.querySelector('[data-login-options]');
  if (!options) return;
  const active=form.elements.allowLogin.checked;
  options.hidden=!active;
  form.querySelector('[data-login-off]').hidden=active;
  const input=form.elements.loginURL;
  if (!input) return;
  const server=form.elements.url?.value ?? options.dataset.server;
  const needsHTTPS=!!server.trim() && !acceptsLibraryLogin(server);
  input.disabled=!active;
  input.required=active && needsHTTPS;
  options.querySelector('[data-login-optional]').hidden=needsHTTPS;
  options.querySelector('[data-login-required]').hidden=!needsHTTPS;
  if(input.required && !input.value.trim()) input.closest('details').open=true;
}

const check = (key, label, yes) =>
  `<label class="check"><input type="checkbox" name="${key}" ${yes ? 'checked' : ''}> ${esc(label)}</label>`;
const controls = () =>
  `<div id="testResult" role="status"></div><div class="actions">${button('testConnection', tr('Tester la connexion'), 'Radio')}${submit(tr('Enregistrer'), 'Check')}</div>`;
const torrentClients = { qbittorrent: 'qBittorrent', transmission: 'Transmission' };

export function torrentForm(profiles) {
  const {client,enabled} = profiles;
  const other = client === 'transmission' ? 'qbittorrent' : 'transmission';
  const fields = id => connectionGuide(id==='transmission'?id:'torrent') + profiles[id];
  return localize`<form data-form="torrent">
    ${check('enabled', tr('Activer les téléchargements par torrent'), enabled)}
    ${select('client', tr('Client pour les nouveaux torrents'), torrentClients, client)}
    <small>Chaque client garde ses réglages. Les transferts en cours restent suivis dans leur client d’origine.</small>
    <div class="torrentFields" data-client-fields>${fields(client)}</div>
    <template>${fields(other)}</template>
    ${controls()}</form>`;
}

// Only the selected profile participates in FormData and validation. Moving the
// elements also preserves both unsaved drafts without copying password values.
export function changeTorrentClient(form) {
  const fields = form.querySelector('[data-client-fields]');
  const stored = form.querySelector('template').content;
  const previous = [...fields.childNodes];
  fields.replaceChildren(stored);
  stored.append(...previous);
  form.querySelector('#testResult').textContent = '';
}

export function shelfFields(list=[],saved={}) {
  const rows=list.length?list:Object.entries(saved).map(([id,item])=>({id,...item}));
  if(!rows.length) return localize('<small>Affichez les bibliothèques pour préciser leur type si besoin.</small>');
  return rows.map(({id,name,hint})=>{
    const auto=hint==='manga'?'Automatique · Manga':hint==='bd'?'Automatique · BD':tr('Automatique');
    const choice=saved[id]?.name===name?saved[id].kind:'auto';
    return `<div data-shelf-id="${esc(id)}" data-shelf-name="${esc(name)}">${select('shelf-'+id,name,{auto,book:tr('Livre numérique'),manga:tr('Manga'),bd:tr('Bande dessinée'),none:tr('Métadonnées seules')},choice)}</div>`;
  }).join('');
}
export function shelfValues(form) {
  return Object.fromEntries([...form.querySelectorAll('[data-shelf-id]')].map(row=>
    [row.dataset.shelfId,{name:row.dataset.shelfName,kind:row.querySelector('select').value}]));
}
export function settingsPayload(form) {
  const data = Object.fromEntries(new FormData(form));
  data.enabled = !!data.enabled;
  if (form.dataset.id === 'hardcover') data.series = !!data.series;
  if (form.dataset.id === 'prowlarr') data.distantResults = !!data.distantResults;
  if (form.elements.shareFiles) data.shareFiles = form.elements.shareFiles.checked;
  if (form.elements.detectShelves) data.detectShelves = form.elements.detectShelves.checked;
  if(form.elements.detectShelves && form.querySelector('[data-shelf-id]')) data.shelfTypes=shelfValues(form);
  if (form.elements.allowLogin) {
    data.allowLogin = form.elements.allowLogin.checked;
    if(data.allowLogin && (form.elements.scope?form.elements.scope.value==='off':!data.enabled)) data.accountsOnly=true;
    if(form.elements.onlyImported) data.onlyImported = data.onlyImported==='invited';
    if(data.loginURL!==undefined) {
      data.loginURL=data.loginURL.trim();
      if(data.loginURL && !/^[a-z][a-z0-9+.-]*:\/\//i.test(data.loginURL)) data.loginURL='https://'+data.loginURL.replace(/^\/\//,'');
    }
  }
  if (form.dataset.form === 'smtp') {
    data.formats = Object.keys(formatName).filter((k) => data[k]);
    if (data.security === 'relay') data.username = data.password = '';
  }
  if (form.dataset.form === 'oidc') data.autoCreate = !!data.autoCreate;
  if (form.dataset.form === 'torrent') {
    if (data.auth !== 'password') data.username = data.password = '';
    if (data.auth !== 'token') data.token = '';
  }
  return data;
}
