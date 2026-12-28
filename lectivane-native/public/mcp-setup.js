import {tr} from './locale.js';
import {icon} from './ui.js';

const variable='LECTIVANE_MCP_TOKEN';

// All configuration examples and chat prompts are constructed without the key.
export function setupExample(client,origin){
  const url=origin+'/mcp';
  if(client==='codex')return '[mcp_servers.lectivane]\nurl = '+JSON.stringify(url)+'\nbearer_token_env_var = "'+variable+'"';
  if(client==='code')return JSON.stringify({mcpServers:{lectivane:{type:'http',url,headers:{Authorization:'Bearer ${'+variable+'}'}}}},null,2);
  return '';
}

function instructions(root,client){
  const {hostname,protocol,origin}=location;
  const local=['localhost','127.0.0.1','[::1]'].includes(hostname);
  const template=Array.from(root.querySelectorAll('template[data-client]')).find(t=>t.dataset.client===client);
  if(!template)return;
  const content=template.content.cloneNode(true);
  const notice=content.querySelector('[data-address-notice]');
  if(notice&&(local||protocol!=='https:')){
    notice.hidden=false;
    notice.textContent=local?tr('Cette adresse fonctionne uniquement sur cet ordinateur.'):tr('Utilisez HTTPS hors de cet ordinateur.');
  }
  content.querySelector(local||protocol!=='https:'?'[data-remote]':'[data-local]')?.remove();
  const code=content.querySelector('pre');
  if(code)code.textContent=setupExample(client,origin);
  root.querySelector('.guideHow').replaceChildren(content);
}

export function showConnector(settings,{modal,openDialog},key='',start){
  openDialog(tr('Assistant IA · MCP'),settings.panel,true);
  const root=modal.querySelector('.mcpSetup');
  root.querySelector('.guideAddress span').textContent=location.origin+'/mcp';
  instructions(root,'codex');
  const message=root.querySelector('.guideMessage');
  const secret=root.querySelector('[data-mcp-key] input');
  if(secret)secret.value=key;
  const mode=root.querySelector('[name=mode]');
  const reveal=root.querySelector('[data-reveal]');
  function mask(hidden){
    if(!secret)return;
    secret.type=hidden?'password':'text';
    reveal.setAttribute('aria-pressed',String(!hidden));
    reveal.setAttribute('aria-label',hidden?tr('Afficher la clé'):tr('Masquer la clé'));
    reveal.innerHTML=icon(hidden?'Eye':'EyeOff',18);
  }
  function step(index){
    root.querySelectorAll('[data-guide-pane]').forEach(p=>p.hidden=p.dataset.guidePane!==String(index));
    root.querySelectorAll('.guideSteps button').forEach(b=>b.setAttribute('aria-pressed',String(b.dataset.guideStep===String(index))));
    message.textContent='';
    modal.scrollTop=0;
    mask(true);
  }
  function describe(){
    root.querySelector('[data-guide-mode]').textContent=mode.value==='read'
      ?tr('L’assistant peut chercher des livres et répondre à vos questions.')
      :tr('L’assistant peut aussi proposer des corrections. Vous décidez lesquelles appliquer dans Lectivane.');
  }
  describe();
  mode.addEventListener('change',describe);
  root.querySelector('[name=guideClient]').addEventListener('change',e=>{
    instructions(root,e.target.value);
    mask(true);
  });
  step(start??(settings.enabled?1:0));
  root.addEventListener('click',async e=>{
    const button=e.target.closest('button');
    if(!button||button.disabled)return;
    if(button.dataset.guideStep!==undefined)return step(button.dataset.guideStep);
    if(button===reveal)return mask(secret.type==='text');
    if(!button.hasAttribute('data-guide-copy'))return;
    const source=button.closest('.guideCopy').firstElementChild;
    const value=source===secret?secret.value:source.textContent;
    message.textContent='';
    try{
      await navigator.clipboard.writeText(value);
      mask(true);
      const old=button.textContent;
      button.textContent=tr('Copié');
      button.disabled=true;
      setTimeout(()=>{button.textContent=old;button.disabled=false},1600);
    }catch{
      if(source===secret){
        secret.focus();secret.select();
        message.textContent=tr('Copie indisponible. Affichez la clé à l’abri des regards et copiez-la manuellement.');
      }else{
        const selection=window.getSelection();
        selection.selectAllChildren(source);
        message.textContent=tr('Copiez le texte sélectionné avec le raccourci de votre appareil.');
      }
      message.scrollIntoView({block:'nearest'});
    }
  });
}
