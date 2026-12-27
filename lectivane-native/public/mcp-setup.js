import {tr,localize} from './locale.js';
import {esc,button,icon,submit,select} from './ui.js';

const variable='LECTIVANE_MCP_TOKEN';

// All configuration examples and chat prompts are constructed without the key.
export function setupExample(client,origin){
  const url=origin+'/mcp';
  if(client==='codex')return '[mcp_servers.lectivane]\nurl = '+JSON.stringify(url)+'\nbearer_token_env_var = "'+variable+'"';
  if(client==='code')return JSON.stringify({mcpServers:{lectivane:{type:'http',url,headers:{Authorization:'Bearer ${'+variable+'}'}}}},null,2);
  return '';
}

export function sampleRequest(proposals){
  return proposals
    ?tr('Utilise uniquement le connecteur Lectivane. Parcours le catalogue partagé page par page avec search_library. Ignore les fiches marquées skipReview. Vérifie les éditions avec find_metadata. Propose les corrections justifiées avec propose_metadata_batch, un motif et un indice sur 100. Laisse-moi les valider. Si tu dois t’arrêter, indique le prochain offset.')
    :tr('Utilise le connecteur Lectivane pour chercher « Dune » dans ma bibliothèque. Indique les titres, les auteurs et les années trouvés, sans proposer de modification.');
}

function copyButton(label){
  return `<button type="button" class="btn compact" data-guide-copy>${esc(label)}</button>`;
}

function copyBox(value,label,code=false){
  return `<div class="guideCopy${code?' guideCode':''}">${code?`<pre tabindex="0">${esc(value)}</pre>`:`<span>${esc(value)}</span>`}${copyButton(label)}</div>`;
}

function external(url,label){
  return `<a class="guideLink" target="_blank" rel="noopener noreferrer" href="${url}">${esc(label)} ${icon('ExternalLink',15)}</a>`;
}

function instructions(origin,client){
  const {hostname,protocol}=new URL(origin);
  const local=['localhost','127.0.0.1','[::1]'].includes(hostname);
  const notice=local?tr('Cette adresse fonctionne uniquement sur cet ordinateur.'):protocol==='https:'?'':tr('Utilisez HTTPS hors de cet ordinateur.');
  const env=localize`<p>Sur le PC de l’assistant, créez la variable d’environnement ci-dessous et donnez-lui la clé comme valeur. Redémarrez ensuite l’assistant.</p>
    ${copyBox(variable,tr('Copier le nom'))}
    <details><summary>Où la créer sous Windows ?</summary><p>Dans Démarrer, recherchez « Modifier les variables d’environnement pour votre compte ». Dans les variables utilisateur, cliquez sur « Nouvelle », renseignez le nom et collez la clé dans « Valeur ».</p></details>`;
  const code=copyBox(setupExample(client,origin),tr('Copier la configuration'),true);
  const clients={
    codex:()=>localize`<p>Dans les paramètres de Codex, ouvrez « Serveurs MCP » puis « Ajouter un serveur ». Nommez-le Lectivane, choisissez Streamable HTTP et collez l’adresse MCP.</p>
      <p>Dans le champ du nom de la variable du jeton Bearer, saisissez uniquement le nom ci-dessous. Enregistrez.</p>
      ${env}
      <details><summary>Configuration par fichier · config.toml</summary><p>Vous pouvez aussi ajouter ce bloc à ~/.codex/config.toml si le serveur n’est pas encore configuré.</p>${code}</details>
      ${external('https://developers.openai.com/codex/mcp/','Codex · MCP')}`,
    code:()=>localize`<p>Dans un projet de confiance, ajoutez ce serveur au fichier .mcp.json en conservant les autres serveurs.</p>
      ${code}${env}<p>Dans Claude Code, vérifiez la connexion avec /mcp.</p>
      ${external('https://code.claude.com/docs/en/mcp','Claude Code · MCP')}`,
    web:()=>localize`<p>Claude en ligne se connecte depuis les serveurs d’Anthropic. Il lui faut une adresse HTTPS accessible depuis Internet.</p>
      ${local||protocol!=='https:'?localize`<p class="guideNotice">Cette adresse ne convient pas à Claude en ligne. Sur ce PC, choisissez Claude Code ou utilisez l’analyse locale de Lectivane.</p>`:localize`<p>Dans Paramètres → Connecteurs, ajoutez un connecteur personnalisé. Indiquez l’adresse MCP. Si votre compte le permet, choisissez « Clé API » et « Authorization: Bearer », puis collez la clé seule.</p>`}
      ${external('https://support.claude.com/en/articles/11175166-getting-started-with-custom-connectors-using-remote-mcp','Claude · MCP')}`,
    other:()=>localize`<p>Dans un client compatible MCP, ajoutez un serveur Streamable HTTP avec l’adresse ci-dessus. Choisissez l’authentification Bearer et collez la clé seule dans le champ du jeton.</p>
      <small>Si le client demande un en-tête HTTP, utilisez Authorization et mettez le mot Bearer suivi d’une espace puis de la clé. Lectivane ne propose pas OAuth.</small>`
  };
  return (notice&&client!=='web'?`<small class="guideNotice">${esc(notice)}</small>`:'')+clients[client]();
}

const stepButton=(step,label)=>`<button type="button" class="btn primary" data-guide-step="${step}">${esc(label)} ${icon('ChevronRight',18)}</button>`;

export function setupPanel({enabled,proposals,online,offline},origin,created=false){
  const access=proposals?tr('Consultation et propositions à valider'):tr('Consultation seule');
  const lookup=offline?'':`<label class="check"><input type="checkbox" name="online" ${online?'checked':''}>${tr('Autoriser la recherche en ligne par livre')}</label>
    <small>${tr('Sur demande, Lectivane transmet aux catalogues publics activés l’ISBN ou, à défaut, le titre et l’auteur. Sans cette option, le connecteur utilise les données en cache.')}</small>`;
  const sample=tr('Avec Lectivane, trouve trois livres sans jaquette avec search_library et le filtre missing=cover. Ignore les notices skipReview. Consulte book_details pour chacun.')+
    (online&&!offline?' '+tr('Si nécessaire, utilise lookup_metadata pour consulter les sources actives.'):'')+
    ' '+tr('Indique le titre, le tome, l’éditeur, l’année et les sources. Signale les incertitudes.')+
    (proposals?' '+tr('Propose une jaquette avec propose_metadata uniquement si l’ISBN et l’édition concordent. Donne le motif et un indice de confiance sur 100.')+' '+tr('Si le livre n’a pas d’ISBN, utilise uniquement illustrationRef pour soumettre une illustration à vérifier, sans ajouter d’ISBN.') :'');
  return localize`<div class="mcpSetup">
    <div class="guideTop">
      <span class="guideStatus ${enabled?'active':''}">${icon(enabled?'ShieldCheck':'Link2',17)} ${esc(enabled?access:tr('Désactivé'))}</span>
      ${button('openAnalysis',tr('Analyse locale'),'Sparkles','compact link')}
    </div>
    <p>Le connecteur MCP permet à un assistant de consulter le catalogue partagé. L’analyse locale de Lectivane fonctionne aussi sans connecteur.</p>
    <div class="guideSteps">${[tr('Accès'),tr('Connexion'),tr('Essai')].map((s,i)=>`<button type="button" data-guide-step="${i}" ${!enabled&&i?'disabled':''}><b>${i+1}</b> ${esc(s)}</button>`).join('')}</div>
    <section data-guide-pane="0">
      ${enabled&&lookup?`<form data-form="mcp-lookup">${lookup}<button type="submit" class="btn compact">${tr('Enregistrer sans changer la clé')}</button></form>`:''}
      <form data-form="mcp-access">
        <label class="field">Accès de l’assistant<select name="mode">
          <option value="read">Consultation seule</option><option value="propose" ${proposals?'selected':''}>Consultation et propositions à valider</option>
        </select></label>
        <p data-guide-mode></p>
        ${enabled?'':lookup}
        <small>Une IA en ligne peut recevoir les métadonnées consultées. Les fichiers, les comptes et les bibliothèques connectées restent protégés.</small>
        ${enabled?localize`<label class="check"><input type="checkbox" required>Je comprends que la nouvelle clé remplacera immédiatement l’ancienne.</label>`:''}
        <div class="actions">${submit(enabled?tr('Remplacer la clé'):tr('Activer et créer une clé'),'KeyRound')}
        ${enabled?stepButton(1,tr('Garder ma clé')):''}</div>
      </form>
      ${enabled?localize`<details><summary>Désactiver et révoquer</summary><p>L’assistant perdra son accès. Les corrections déjà enregistrées seront conservées.</p>${button('mcp-off',tr('Désactiver et révoquer'),'X','compact')}</details>`:''}
    </section>
    <section data-guide-pane="1" hidden>
      ${created?localize`<div class="guideSecret" data-mcp-key>
        <strong>${icon('KeyRound',18)} ${tr('Clé créée')}</strong>
        <p>Copiez-la maintenant. Après fermeture, elle ne sera plus visible. Gardez-la hors des conversations et des captures d’écran.</p>
        <div class="guideCopy"><input type="password" readonly autocomplete="off" spellcheck="false" aria-label="Clé du connecteur MCP">
          <button type="button" class="iconBtn" data-reveal aria-label="Afficher la clé" aria-pressed="false">${icon('Eye',18)}</button>
          ${copyButton(tr('Copier la clé'))}</div></div>`:
        localize`<small>Vous avez déjà une clé. Si vous l’avez perdue, remplacez-la dans « Accès ».</small>`}
      ${select('guideClient',tr('Quel assistant utilisez-vous ?'),{codex:'Codex',code:'Claude Code',web:tr('Claude en ligne'),other:tr('Autre client MCP ou IA locale')},'codex')}
      <div class="guideAddress"><strong>Adresse MCP</strong>${copyBox(origin+'/mcp',tr('Copier l’adresse'))}</div>
      <div class="guideHow">${instructions(origin,'codex')}</div>
      <div class="actions">${stepButton(2,tr('Essayer dans mon assistant'))}</div>
    </section>
    <section data-guide-pane="2" hidden>
      <h3>Tester la connexion</h3>
      <p>Dans une nouvelle conversation, collez uniquement la demande ci-dessous. L’adresse et la clé restent dans les réglages de l’assistant.</p>
      ${copyBox(sampleRequest(false),tr('Copier la demande'))}
      <small>Si l’assistant utilise search_library et répond, la connexion fonctionne même si le livre est absent.</small>
      <details><summary>${tr('Trouver des jaquettes et compléter les fiches')}</summary>
      ${copyBox(sample,tr('Copier la demande'))}
      <small>${tr('Pour rechercher un autre champ, remplacez cover par author, isbn, year, genre, publisher, language, pages ou description.')}</small></details>
      ${proposals?localize`<h3>Analyser le catalogue partagé</h3>${copyBox(sampleRequest(true),tr('Copier la demande'))}<p>Retrouvez les propositions dans Bibliothèque → Vérification du catalogue → À valider.</p>`:localize`<p>Pour recevoir des corrections dans Lectivane, choisissez « Consultation et propositions à valider » dans « Accès » et remplacez la clé.</p>`}
      <details><summary>La connexion ne fonctionne pas ?</summary>
      <p>Vérifiez que Lectivane est démarré et que l’adresse se termine par /mcp. En cas d’erreur 401, vérifiez la clé et redémarrez l’assistant.</p></details>
    </section>
    <div class="guideMessage" role="status"></div>
  </div>`;
}

export function showConnector(settings,{modal,openDialog},key='',start){
  const origin=location.origin;
  openDialog(tr('Assistant IA · MCP'),setupPanel(settings,origin,!!key),true);
  const root=modal.querySelector('.mcpSetup');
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
    root.querySelector('.guideHow').innerHTML=instructions(origin,e.target.value);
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
