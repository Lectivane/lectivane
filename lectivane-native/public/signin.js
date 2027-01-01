import { tr } from './locale.js';
import { readReply } from './http-reply.js';
import { signInStep } from './security.js';
import { leaveForPlex, returnFromPlex } from './plex.js';
const form = document.querySelector('form');
const plexReturn = form.hasAttribute('data-preview') ? null : returnFromPlex();
const linkHash = plexReturn?.withdrawal || location.hash;
const withdrawal=/^#retrait=[0-9a-f]{64}$/.test(linkHash)?linkHash:'';
if(withdrawal) {
  const intro=document.createElement('p');
  intro.textContent=tr('Connectez-vous avec le compte qui a reçu le lien pour télécharger votre livre.');
  form.prepend(intro);
}
const error = document.querySelector('#error');
const submit = form.querySelector('[type=submit]');
const oidc = document.querySelector('#oidc');
const password = document.querySelector('#password');
const provider = document.querySelector('#loginProvider');
const choice = document.querySelector('#loginMethods');
const defaultSummary = choice?.querySelector('summary').textContent;
provider?.addEventListener('change',()=>{
  const field=document.querySelector('#username');
  field.placeholder=provider.value.split('-')[0]==='komga'?tr('Adresse e-mail Komga'):tr('Votre identifiant');
  field.maxLength=provider.value?254:50;
  field.minLength=provider.value?1:2;
  choice.querySelector('summary').textContent=provider.value==='auto'?defaultSummary:'Compte · '+provider.selectedOptions[0].textContent;
  password.value='';
  password.focus();
});
const reveal = document.querySelector('.reveal');
const confirmation = document.querySelector('#confirm');
let provisional = '';
function choosePassword(token) {
  provisional = token;
  document.querySelector('h1').textContent = tr('Nouveau mot de passe');
  document.querySelector('.intro').textContent = tr('Choisissez votre mot de passe personnel. Vos sessions précédentes seront fermées.');
  document.querySelector('#username').readOnly = true;
  if (provider) provider.disabled = true;
  for (const element of [choice, oidc, document.querySelector("#plexPanel"), form.querySelector('.or'), form.querySelector('.loginOptions')]) {
    if (element) element.hidden = true;
  }
  if (password.type === 'text') reveal.click();
  password.value = '';
  password.minLength = 10;
  password.placeholder = tr('10 caractères minimum');
  password.autocomplete = 'new-password';
  document.querySelector('label[for="password"]').textContent = tr('Nouveau mot de passe');
  confirmation.disabled = false;
  document.querySelector('#confirmField').hidden = false;
  document.querySelector('#cancelReset').hidden = false;
  submit.textContent = tr('Enregistrer le mot de passe');
  password.focus();
}

reveal.addEventListener('click', () => {
  const show = password.type === 'password';
  password.type = show ? 'text' : 'password';
  reveal.setAttribute('aria-label', show ? tr('Masquer le mot de passe') : tr('Afficher le mot de passe'));
  reveal.querySelector('use').setAttribute('href', '/assets/icons.svg#' + (show ? 'EyeOff' : 'Eye'));
});

async function authenticate(singleSignOn) {
  if (form.hasAttribute('data-preview')) {
    error.textContent = tr('Aperçu de la page de connexion. Votre session reste ouverte.');
    return;
  }
  if (submit.disabled) return;
  if (provisional && password.value !== confirmation.value) {
    error.textContent = tr('Les mots de passe ne sont pas identiques.');
    confirmation.focus();
    return;
  }
  error.textContent = '';
  submit.disabled = true;
  if (oidc) oidc.disabled = true;
  form.setAttribute('aria-busy', 'true');
  try {
    const data = singleSignOn ? {} : Object.fromEntries(new FormData(form));
    if (!singleSignOn && form.elements.remember) {
      data.sessionOnly = !form.elements.remember.checked;
      delete data.remember;
    }
    if (provisional) data.token = provisional;
    const response = await fetch(provisional ? '/api/password/reset' : singleSignOn ? '/api/oidc/start' : form.action, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', 'X-Lectivane': '1' },
      body: JSON.stringify(data),
    });
    const result = await readReply(response);
    if (!response.ok) {
      error.textContent = tr(result.error) || tr('Connexion impossible. Réessayez.');
      if (response.status === 401) {
        if (provider && data.loginProvider==='auto' && !provisional) {
          error.textContent=tr('Connexion impossible. Vérifiez vos identifiants ou choisissez votre compte ci-dessous.');
          choice.open = true;
        }
        password.select();
      }
    } else if (result.mfa) {
      password.value='';
      history.replaceState(null, '', '/connexion?mfa=1'+withdrawal);
      await signInStep('mfa',()=>location.replace('/'+withdrawal));
    } else if (result.changeRequired) {
      choosePassword(data.password);
    } else if (provisional) {
      password.value = confirmation.value = provisional = '';
      location.replace('/connexion?password=changed'+withdrawal);
      return;
    } else if (singleSignOn) {
      if(withdrawal) {
        try { sessionStorage.setItem('lectivane-retrait',withdrawal.slice(9)); } catch { /* Stockage privé désactivé. La connexion doit rester possible. */ }
      }
      location.assign(result.url);
      return;
    } else {
      password.value = '';
      location.replace('/'+withdrawal);
      return;
    }
  } catch (e) {
    error.textContent = e.status ? e.message : tr('Serveur inaccessible. Vérifiez votre connexion et réessayez.');
  }
  form.removeAttribute('aria-busy');
  submit.disabled = false;
  if (oidc) oidc.disabled = false;
}
if (new URLSearchParams(location.search).get('password') === 'changed') {
  document.querySelector('.intro').textContent = tr('Mot de passe enregistré. Connectez-vous avec votre nouveau mot de passe.');
  history.replaceState(null, '', '/connexion');
}
form.addEventListener('submit', (event) => {
  event.preventDefault();
  authenticate(false);
});
oidc?.addEventListener('click', () => authenticate(true));
const forgot=document.querySelector('#forgot');
if(forgot&&!form.hasAttribute('data-preview')){
  const q=new URLSearchParams(location.search);
  const hash=new URLSearchParams(location.hash.slice(1));
  forgot.addEventListener('click',()=>{password.value='';signInStep('forgot')});
  if(q.has('reset')&&hash.has('reset')){
    history.replaceState(null,'','/connexion');
    document.querySelector('#username').value=hash.get('name')||'';
    choosePassword(hash.get('reset'));
  }else if(q.has('forgot'))signInStep('forgot');
  else if(q.has('mfa'))signInStep('mfa',()=>location.replace('/'+withdrawal));
}
form.addEventListener('input', () => { error.textContent = ''; });
window.addEventListener('pageshow', (event) => {
  if (event.persisted) location.reload();
});

const illustrations = [...document.querySelectorAll('[data-file]')];
let index = illustrations.findIndex((item) => !item.hidden);
let change = 0;
for (const button of document.querySelectorAll('[data-step]')) {
  button.addEventListener('click', async () => {
    const turn = ++change;
    index = (index + Number(button.dataset.step) + illustrations.length) % illustrations.length;
    const next = illustrations[index];
    const image = new Image();
    image.src = '/assets/' + next.dataset.file + '.webp' + (['alice', 'dorian'].includes(next.dataset.file) ? '?v=3' : '');
    try {
      await image.decode();
    } catch {
      return;
    }
    if (turn !== change) return;
    for (const item of illustrations) item.hidden = item !== next;
    document.body.dataset.art = next.dataset.file;
  });
}

const plexPanel = document.querySelector('#plexPanel');
if (plexPanel && !form.hasAttribute('data-preview')) {
  const message = document.querySelector('#plexMessage');
  const button = document.querySelector('#plex');
  const shortcut = document.querySelector('#plexShortcut');
  const invite = /^#plex-invite=[0-9a-f]{64}$/.test(location.hash) ? location.hash.slice(13) : '';
  if (invite) {
    history.replaceState(null, '', '/connexion');
    document.querySelector('#plexHint').hidden = false;
  }
  try { shortcut.checked = localStorage.getItem('lectivane-plex-shortcut') === '1'; }
  catch { shortcut.disabled = true; }
  shortcut.addEventListener('change', () => {
    try {
      if (shortcut.checked) localStorage.setItem('lectivane-plex-shortcut', '1');
      else localStorage.removeItem('lectivane-plex-shortcut');
    } catch { shortcut.checked = false; }
  });
  choice.open = !!(shortcut.checked || invite || plexReturn || location.search === '?mode=plex');
  async function plex(finish) {
    if (button.disabled || submit.disabled) return;
    button.disabled = submit.disabled = true;
    if (oidc) oidc.disabled = true;
    message.textContent = tr('Connexion à Plex…');
    password.value = '';
    try {
      const response = await fetch(finish ? '/api/plex/finish' : '/api/plex/start', {
        method: 'POST', headers: {'Content-Type': 'application/json', 'X-Lectivane': '1'},
        body: JSON.stringify(finish ? {state: plexReturn.state} : {sessionOnly: !form.elements.remember?.checked, invite})
      });
      const result = await readReply(response);
      if (!response.ok) {
        message.textContent = response.status === 401 ? tr('Ce compte Plex ne donne pas accès à Lectivane. Contactez votre administrateur.') :
          response.status === 403 ? tr('Autorisation Plex incomplète ou expirée. Recommencez la connexion.') : tr(result.error);
      } else if (!finish) {
        leaveForPlex(result, '/connexion', withdrawal);
      } else if (result.requested) {
        message.textContent = tr('Votre réponse a été transmise. Reconnectez-vous avec Plex après confirmation du responsable.');
      } else if (result.mfa) {
        history.replaceState(null, '', '/connexion?mfa=1'+withdrawal);
        await signInStep('mfa', () => location.replace('/'+withdrawal));
      } else location.replace('/'+withdrawal);
    } catch (e) {
      message.textContent = e instanceof TypeError ? tr('Connexion impossible. Réessayez.') : e.message;
    } finally {
      button.disabled = submit.disabled = false;
      if (oidc) oidc.disabled = false;
    }
  }
  button.addEventListener('click', () => plex(false));
  if (plexReturn?.state) plex(true);
  else if (plexReturn) message.textContent = tr('Autorisation Plex incomplète ou expirée. Recommencez la connexion.');
  else if (invite) button.focus();
} else if (plexReturn || location.hash.startsWith('#plex-invite=')) {
  history.replaceState(null, '', '/connexion');
  error.textContent = tr('Ce compte Plex ne donne pas accès à Lectivane. Contactez votre administrateur.');
}
