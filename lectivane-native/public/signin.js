import { tr } from './locale.js';
import { signInStep } from './security.js';
const form = document.querySelector('form');
const withdrawal=/^#retrait=[0-9a-f]{64}$/.test(location.hash)?location.hash:'';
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
const choice = provider?.closest('details');
provider?.addEventListener('change',()=>{
  const field=document.querySelector('#username');
  field.placeholder=provider.value.split('-')[0]==='komga'?tr('Adresse e-mail Komga'):tr('Votre identifiant');
  field.maxLength=provider.value?254:50;
  field.minLength=provider.value?1:2;
  choice.querySelector('summary').textContent=provider.value==='auto'?tr('Choisir mon compte'):'Compte · '+provider.selectedOptions[0].textContent;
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
    const result = await response.json();
    if (!response.ok) {
      error.textContent = tr(result.error) || tr('Connexion impossible. Réessayez.');
      if (response.status === 401) {
        if (choice && data.loginProvider==='auto' && !provisional) {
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
  } catch {
    error.textContent = tr('Serveur inaccessible. Vérifiez votre connexion et réessayez.');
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

const plexPanel=document.querySelector('#plexPanel');
if (plexPanel && !form.hasAttribute('data-preview')) {
  const plexStep=document.querySelector('#plexStep');
  const message=document.querySelector('#plexMessage');
  const link=document.querySelector('#plexURL');
  let state;
  async function plex(action) {
    if (plexPanel.hasAttribute('aria-busy')) return;
    plexPanel.setAttribute('aria-busy','true');
    message.textContent='';
    const finish=action==='finish';
    try {
      const response=await fetch(finish?'/api/plex/finish':'/api/plex/start',{
        method:'POST',headers:{'Content-Type':'application/json','X-Lectivane':'1'},
        body:JSON.stringify(finish?{state}:{sessionOnly:!form.elements.remember?.checked,ask:action==='ask',source:document.querySelector('#plexSource').value})
      });
      const result=await response.json();
      plexStep.hidden=true;
      link.removeAttribute('href');
      if(!response.ok) {
        message.textContent=response.status===401?tr('Accès Plex refusé. Pour un premier accès, envoyez une demande au responsable.'):tr(result.error);
      }else if(!finish){
        state=result.state;
        link.href=result.url;
        plexStep.hidden=false;
        link.focus();
      }else if(result.requested) {
        message.textContent=tr('Demande envoyée. Reconnectez-vous avec Plex après validation.');
      }else if(result.mfa) {
        password.value='';
        history.replaceState(null,'','/connexion?mfa=1'+withdrawal);
        await signInStep('mfa',()=>location.replace('/'+withdrawal));
      }else location.replace('/'+withdrawal);
    }catch{message.textContent=tr('Connexion impossible. Réessayez.');}
    finally{plexPanel.removeAttribute('aria-busy');}
  }
  document.querySelector('#plex').onclick=()=>plex('login');
  document.querySelector('#plexAsk').onclick=()=>plex('ask');
  document.querySelector('#plexFinish').onclick=()=>plex('finish');
}
