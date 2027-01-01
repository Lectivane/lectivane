import {tr} from './locale.js';
import {readReply} from './http-reply.js';
import {icon} from './ui.js';

const title=()=>tr('Double authentification');
const otpLabel=()=>tr('Code de l’application ou code de secours');
const keyLabel=()=>tr('Utiliser une clé d’accès');
const supportsKeys=()=>typeof PublicKeyCredential!=='undefined' &&
  !!PublicKeyCredential.parseCreationOptionsFromJSON && !!PublicKeyCredential.parseRequestOptionsFromJSON &&
  !!PublicKeyCredential.prototype.toJSON;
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
  let state, current;
  const call=(op,payload={})=>api('security/'+op+'?view=panel&keys='+(supportsKeys()?1:0),payload);
  const close=()=>current?.remove();
  const active=()=>modal.open && current?.isConnected;
  function show(heading,html,fn){
    openDialog(heading,`<section class="factorBox stack">${html}<p class="factorError" role="alert"></p></section>`);
    const box=modal.querySelector('.factorBox');
    current=box;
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
    if(!active())return;
    if(!result.html)return home();
    show(tr('Codes de secours'),result.html,async(id,box)=>{
      if(id==='copy'){
        await navigator.clipboard.writeText([...box.querySelectorAll('.factorCodes code')].map(code=>code.textContent).join('\n'));
        box.querySelector('[data-factor=copy]').textContent=tr('Copié');
      }
    });
  }
  async function perform(id){
    if(!active())return;
    if(id==='totp'){
      const {html}=await call('totp-start');
      if(!active())return;
      show(tr('Application d’authentification'),html,
        async(_,box)=>done(await call('totp-save',{code:box.querySelector('input').value})));
    }else if(id==='register'){
      show(tr('Ajouter une clé d’accès'),state.register,async(_,box)=>{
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
    const message=remove?state.remove:id==='renew'?state.renew:state.add;
    show(title(),message+state.confirm,async(mode,box)=>{
      const proof=mode==='key'?{credential:await passkey(api,'unlock-key')}:Object.fromEntries(new FormData(box.querySelector('form')));
      if(!box.isConnected)return;
      await call('unlock',proof);
      if(box.isConnected) await perform(id);
    });
  }
  async function home(){
    state=await call('status');
    if(active()) show(title(),state.html,confirm);
  }
  show(title(),`<p role="status">${tr('Chargement…')}</p>`);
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
    const result=await readReply(response);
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
      button.innerHTML=icon('Passkey');
      button.append(keyLabel());
      button.addEventListener('click',()=>verify(true));form.prepend(button);button.focus();
    }else if(!info.totp)form.querySelector('.signHelp').textContent=tr('Utilisez l’adresse habituelle de votre clé ou un code de secours.');
  }catch{message.textContent=tr('Vérification expirée. Reconnectez-vous.');}
}
