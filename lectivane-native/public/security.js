import {tr} from './locale.js';
import {esc,field,icon} from './ui.js';

const title=()=>tr('Double authentification');
const otpLabel=()=>tr('Code de l’application ou code de secours');
const keyLabel=()=>tr('Utiliser une clé d’accès');
const supportsKeys=()=>typeof PublicKeyCredential!=='undefined' &&
  !!PublicKeyCredential.parseCreationOptionsFromJSON && !!PublicKeyCredential.parseRequestOptionsFromJSON &&
  !!PublicKeyCredential.prototype.toJSON;
const action=(id,label,symbol='ShieldCheck',cls='')=>
  `<button type="button" class="btn ${cls}" data-factor="${esc(id)}">${icon(symbol,17)}${esc(label)}</button>`;

async function passkey(api,mode){
  if(!supportsKeys()) throw new Error(tr('Utilisez un navigateur récent pour les clés d’accès.'));
  const {options}=await api('security/'+mode,{});
  const create=mode==='register-key';
  try {
    const publicKey=create?PublicKeyCredential.parseCreationOptionsFromJSON(options.publicKey):
      PublicKeyCredential.parseRequestOptionsFromJSON(options.publicKey);
    const credential=await (create?navigator.credentials.create({publicKey}):navigator.credentials.get({publicKey}));
    return credential.toJSON();
  } catch {
    throw new Error(tr('Vérification de la clé annulée ou indisponible.'));
  }
}

export function securityPanel({modal,openDialog,api}){
  let state;
  const call=(op,payload={})=>api('security/'+op,payload);
  const close=()=>{modal.querySelector('.factorBox')?.remove();};
  function show(heading,html,fn){
    openDialog(heading,`<section class="factorBox stack">${html}<p class="factorError" role="alert"></p></section>`);
    const box=modal.querySelector('.factorBox');
    let busy=false;
    const run=async id=>{
      if(busy)return;
      busy=true;
      const message=box.querySelector('.factorError');
      message.textContent='';
      const buttons=[...box.querySelectorAll('button')];
      buttons.forEach(b=>b.disabled=true);
      try{
        if(id==='back') await home();
        else await fn(id,box);
      }catch(e){message.textContent=e.message;}
      finally{busy=false;buttons.forEach(b=>b.disabled=false);}
    };
    box.addEventListener('click',e=>{
      const btn=e.target.closest('button[data-factor]');
      if(btn){ e.stopPropagation();run(btn.dataset.factor); }
    });
    box.querySelector('form')?.addEventListener('submit',e=>{e.preventDefault();e.stopPropagation();run('submit')});
    box.querySelector('input:not([readonly])')?.focus();
  }
  async function done(result){
    if(!modal.open)return;
    if(!result.recovery)return home();
    show(tr('Codes de secours'),`<p>${tr('Conservez ces codes dans un endroit sûr. Chaque code fonctionne une seule fois. Cette liste ne sera plus affichée.')}</p>
      <div class="factorCodes">${result.recovery.map(c=>`<code>${esc(c)}</code>`).join('')}</div>
      ${action('copy',tr('Copier les codes'),'Copy') }${action('back',tr('J’ai conservé mes codes'),'Check','primary')}`,async(id,box)=>{
      if(id==='copy'){
        await navigator.clipboard.writeText(result.recovery.join('\n'));
        box.querySelector('[data-factor=copy]').textContent=tr('Copié');
      }
    });
  }
  const submit=label=>`<button type="submit" class="btn primary">${esc(label)}</button>`;
  async function perform(id){
    if(!modal.open)return;
    if(id==='totp'){
      const {secret}=await call('totp-start');
      if(!modal.open)return;
      show(tr('Application d’authentification'),`<p>${tr('Scannez ce QR code dans votre application, puis saisissez le code à six chiffres.')}</p>
        <img class="factorQR" src="/api/security/qr" alt="QR code">
        <details><summary>${tr('Saisie manuelle')}</summary><code>${esc(secret)}</code></details>
        <form>${field('code',tr('Code à six chiffres'),'text','','inputmode="numeric" pattern="[0-9]{6}" autocomplete="one-time-code" required')}
        ${submit(tr('Activer'))}</form>${action('back',tr('Annuler'),'X')}`,
        async(_,box)=>done(await call('totp-save',{code:box.querySelector('input').value})));
    }else if(id==='register'){
      show(tr('Ajouter une clé d’accès'),`<form>${field('label',tr('Nom de la clé'),'text','',
        `maxlength="64" required pattern=".*\\S.*" autocomplete="off" placeholder="${esc(tr('Ex. PC du bureau · Windows Hello'))}" aria-describedby="passkeyHint"`)}
        <small id="passkeyHint">${tr('Ce nom vous aide à reconnaître votre appareil. Vous confirmerez ensuite sur celui-ci.')}</small>
        ${submit(tr('Enregistrer la clé'))}</form>${action('back',tr('Annuler'),'X')}`,async(_,box)=>{
        const credential=await passkey(api,'register-key');
        if(box.isConnected) await done(await call('save-key',{label:box.querySelector('input').value,credential}));
      });
    }else{
      const payload=id.startsWith('key:')?{key:id.slice(4)}:{};
      await done(await call(payload.key?'remove-key':id,payload));
    }
  }
  function confirm(id){
    const remove=id==='remove-totp'||id.startsWith('key:');
    const last=remove&&Number(state.totp)+state.keys.length===1;
    const message=last?tr('Retirer cette méthode désactivera la double authentification et invalidera vos codes de secours.'):
      remove?tr('Confirmez le retrait de cette méthode.'):id==='renew'?tr('Les anciens codes de secours ne fonctionneront plus.'):
      tr('Confirmez votre identité pour ajouter cette méthode.');
    const check=state.active?field('code',state.totp?otpLabel():tr('Code de secours'),'text','','autocomplete="one-time-code" maxlength="24" required'):
      state.external?'':field('password',tr('Mot de passe actuel'),'password','','autocomplete="current-password" required');
    show(title(),`<p>${message} ${tr('Les autres sessions seront fermées.')}</p>
      ${state.passkey&&supportsKeys()?action('key',keyLabel(),'KeyRound'):''}
      <form>${check}${submit(tr('Confirmer'))}</form>${action('back',tr('Annuler'),'X')}`,async(mode,box)=>{
      const proof=mode==='key'?{credential:await passkey(api,'unlock-key')}:Object.fromEntries(new FormData(box.querySelector('form')));
      if(!box.isConnected)return;
      await call('unlock',proof);
      if(box.isConnected) await perform(id);
    });
  }
  async function home(){
    state=await call('status');
    const compatible=state.web&&supportsKeys();
    const local=location.hostname==='127.0.0.1';
    show(title(),`<p>${state.active?tr('Après votre connexion, confirmez votre identité avec une méthode ou un code de secours.'):tr('Ajoutez une deuxième vérification à la connexion de votre compte Lectivane.')}</p>
      <h3>${tr('Application d’authentification')}</h3>
      ${state.totp?action('remove-totp',tr('Retirer l’application'),'X'):action('totp',tr('Configurer les codes à six chiffres'))}
      <h3>${tr('Clés d’accès')}</h3>
      ${state.keys.map(k=>`<div class="factorKey"><div><strong>${esc(k.label)}</strong><small>${esc(k.rp)}</small></div>${action('key:'+k.id,tr('Retirer'),'X','compact')}</div>`).join('')}
      ${compatible?(state.keys.length<5?action('register',tr('Ajouter une clé d’accès'),'KeyRound'):''):
        `<small>${tr('Utilisez un navigateur récent et le domaine HTTPS configuré dans Lectivane ou localhost sur ce PC.')}
        ${local?`<a href="http://localhost:${esc(location.port)}/connexion">localhost:${esc(location.port)}</a>`:''}</small>`}
      ${state.active?`<h3>${tr('Codes de secours')} · ${state.codes}</h3>${action('renew',tr('Renouveler les codes'),'RefreshCw')}`:''}`,confirm);
  }
  modal.addEventListener('close',close,{once:true});
  return home();
}

export async function signInStep(mode,onSuccess){
  const main=document.querySelector('main');
  const original=main.querySelector('form');
  original.hidden=true;
  main.classList.add('alternate');
  const form=document.createElement('form');
  form.className='alternate';
  form.method='post';
  const heading=main.querySelector('h1'),intro=main.querySelector('.intro');
  const welcome = [...heading.childNodes], description = intro.textContent;
  const recovery=mode==='forgot';
  heading.textContent=recovery?tr('Mot de passe oublié ?'):title();
  intro.textContent=recovery?tr('Saisissez votre identifiant ou votre adresse e-mail personnelle.'):tr('Confirmez votre identité pour continuer.');
  form.innerHTML=`<div class="field"><label for="proof">${recovery?tr('Identifiant ou e-mail'):otpLabel()}</label>
    <div class="control">${icon(recovery?'Mail':'ShieldCheck')}<input id="proof" autocomplete="${recovery?'username':'one-time-code'}" maxlength="${recovery?254:24}" required></div></div>
    <p class="signError" role="alert"></p><button class="primary" type="submit">${recovery?tr('Recevoir les instructions'):tr('Vérifier')}</button>
    <p class="signHelp">${recovery?tr('Pour un compte de bibliothèque ou OpenID Connect, utilisez la récupération du fournisseur habituel.'):tr('Un code de secours peut remplacer une méthode indisponible.')}</p>
    <a class="back" href="/connexion">${icon('ArrowLeft')}${tr('Retour à la connexion')}</a>`;
  main.querySelector('.alternate')?.remove();
  main.append(form);
  const proof=form.querySelector('input'),message=form.querySelector('.signError');
  if(recovery)proof.value=original.querySelector('#username').value;
  proof.focus();
  async function request(url,body){
    const response=await fetch('/api/'+url,{method:'POST',headers:{'Content-Type':'application/json','X-Lectivane':'1'},body:JSON.stringify(body)});
    const result=await response.json();
    if(!response.ok)throw new Error(tr(result.error)||tr('Connexion impossible.'));
    return result;
  }
  let busy=false;
  form.querySelector('.back').addEventListener('click', event => {
    event.preventDefault();
    if(busy || original.getAttribute('aria-busy')==='true')return;
    proof.value='';
    form.remove();
    main.classList.remove('alternate');
    heading.replaceChildren(...welcome);
    intro.textContent=description;
    original.hidden=false;
    history.replaceState(null,'','/connexion'+location.hash);
    original.querySelector('#'+(recovery?'username':'password')).focus();
  });
  async function verify(key){
    if(busy)return;
    busy=true;message.textContent='';
    const buttons=[...form.querySelectorAll('button')];
    buttons.forEach(b=>b.disabled=true);
    try{
      if(recovery){
        await request('password/forgot',{name:proof.value});
        intro.textContent=tr('Si un compte local correspond, vous recevrez un code par e-mail. Utilisez-le comme mot de passe dans les 20 minutes. Vérifiez aussi vos courriers indésirables.');
        form.querySelector('.field').remove();form.querySelector('button').remove();form.querySelector('a').focus();
      }else{
        await request('security/login-finish',key?{credential:await passkey(request,'login-key')}:{code:proof.value});
        onSuccess();
      }
    }catch(e){message.textContent=e.message;proof.select();}
    finally{busy=false;buttons.forEach(b=>b.disabled=false);}
  }
  form.addEventListener('submit',e=>{e.preventDefault();verify(false);});
  if(!recovery)try{
    const info=await request('security/login-info',{});
    if(!form.isConnected)return;
    if(!info.totp)form.querySelector('label').textContent=tr('Code de secours');
    if(info.passkey&&supportsKeys()){
      const button=document.createElement('button');button.type='button';button.id='keyLogin';button.className='primary';
      button.textContent=keyLabel();button.addEventListener('click',()=>verify(true));form.prepend(button);button.focus();
    }else if(!info.totp)form.querySelector('.signHelp').textContent=tr('Utilisez l’adresse habituelle de votre clé ou un code de secours.');
  }catch{message.textContent=tr('Vérification expirée. Reconnectez-vous.');}
}
