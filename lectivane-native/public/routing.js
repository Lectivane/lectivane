import { localize, tr } from './locale.js';
import {button, dataId, routeFields} from './ui.js';
import {shelfFields, shelfValues} from './settings.js';

const types=['book','manga','bd','audio'];
const supportsPaths = (id,mode) => mode==='upload' && ['grimmory','bookorbit'].includes(id);

export function inventoryOptions(id,c) {
  if(!c?.enabled || !['grimmory','bookorbit','komga','kavita','jellyfin'].includes(id)) return '';
  return localize`<details class="shelfOptions"><summary>Classement des titres déjà en bibliothèque</summary>
    <small>À la prochaine synchronisation, Lectivane peut compléter un genre manquant à partir de la bibliothèque d’origine. Aucun fichier ne sera déplacé.</small>
    <label class="check"><input type="checkbox" name="detectShelves" ${c.detectShelves!==false?'checked':''}> Reconnaître les bibliothèques nommées « Mangas » ou « BD »</label>
    <div id="shelfFields">${shelfFields([],c.shelfTypes)}</div>
    ${button('inventoryChoices',tr('Afficher les bibliothèques du catalogue'),'RefreshCw','link',dataId(id))}
    <small data-inventory-result role="status"></small>
  </details>`;
}

export function classificationData(form) {
  const f=form.elements;
  return {enabled:f.autoClassify.checked,cbz:f.cbz.value,cbr:f.cbr.value};
}

function selectedPath(input) {
  if(!input || !/^\d+-\d*$/.test(input.value)) return {};
  const [libraryId,pathId]=input.value.split('-');
  return {libraryId,pathId,pathLabel:input.selectedOptions[0].textContent};
}

// Explicitly allow only non-secret fields in a simulation.
export function routePlan(form) {
  const f=form.elements;
  const formats=types.filter(k=>f[k]?.checked);
  const routes={};
  for(const k of types.slice(1)) {
    const pick=f[k+'Path'];
    if(!pick) continue;
    routes[k]=pick.value==='folder'?{mode:'folder',folder:f[k+'Folder'].value}
      :pick.value==='same'?{mode:'same'}:{mode:'library',...selectedPath(pick)};
  }
  return {enabled:f.enabled.checked,mode:f.mode.value,formats,routes,...selectedPath(f.pickPath)};
}

export function destinationData(form) {
  const f=form.elements;
  return {...routePlan(form),url:f.url?.value,username:f.username?.value,password:f.password?.value,template:f.template.value};
}

export function routingPayload(form) {
  const data=destinationData(form);
  const out=JSON.stringify(data)===form.initialDestination ? {keepDestination:true} : data;
  const classification=classificationData(form);
  if(JSON.stringify(classification)!==form.initialClassification) out.classification=classification;
  const detect=form.elements.detectShelves;
  if(detect && (detect.checked!==detect.defaultChecked || form.shelvesChanged)){
    const c=form.inventory;
    out.inventory={url:c.url,username:c.username,libraryId:c.libraryId,detectShelves:detect.checked};
    if(form.shelvesChanged) out.inventory.shelfTypes={...c.shelfTypes,...shelfValues(form)};
  }
  return out;
}

export function simulationData(form) {
  const f=form.elements;
  const data={user:f.user.value,source:f.source.value,filename:f.filename.value,genre:f.genre.value,
    category:f.autoClassify?.checked?'':f.category.value};
  if(form.dataset.form==='destination') data.draft={id:form.dataset.id,...routePlan(form),classification:classificationData(form)};
  return data;
}

export function invalidateSimulation(form) {
  form.simulation=(form.simulation||0)+1;
  form.querySelector('#routePreview')?.replaceChildren();
}

export function updateRouting(form) {
  const f=form.elements;
  const auto=f.autoClassify.checked;
  form.querySelector('[data-fallback]').hidden=!auto;
  if(!f.mode) return;
  form.querySelector('[data-manual-category]').hidden=auto;
  form.querySelector('[data-inactive]').hidden=f.enabled.checked;
  const paths=supportsPaths(form.dataset.id,f.mode.value);
  form.querySelector('[data-load-paths]').hidden=!paths;
  form.querySelector('[data-test-storage]').hidden=paths;
  form.querySelector('#folderSettings').hidden=f.mode.value!=='folder';
  const upload=form.querySelector('#uploadSettings');
  if(upload) upload.hidden=f.mode.value!=='upload';
  const usesDefault=types.slice(1).some(k=>f[k]?.checked && f[k+'Path'].value==='same');
  for(const row of form.querySelectorAll('.importRoute')){
    const kind=row.dataset.kind;
    const show=f[kind].checked || kind==='book' && usesDefault;
    row.querySelector('[data-place]').hidden=!show;
    row.querySelector('[data-off]').hidden=show;
    if(kind==='book') row.querySelector('[data-reference]').hidden=f.book.checked || !usesDefault;
    else row.querySelector('[data-subfolder]').hidden=f[kind+'Path'].value!=='folder';
  }
}

export function redrawRoutes(form,paths,reset=false) {
  const c=routePlan(form);
  if(c.mode!==form.previousMode && form.previousMode==='upload'){
    form.lastUpload={routes:c.routes,libraryId:c.libraryId,pathId:c.pathId,pathLabel:c.pathLabel};
  }
  if(c.mode==='upload' && form.previousMode==='folder' && form.lastUpload) Object.assign(c,form.lastUpload);
  form.previousMode=c.mode;
  if(reset){
    form.lastUpload=null;
    delete c.libraryId;
    for(const rule of Object.values(c.routes)) {
      if(rule.mode==='library') delete rule.libraryId;
    }
  }
  form.querySelector('#importRoutes').innerHTML=routeFields({...c,id:form.dataset.id,folder:form.importFolder},paths);
  invalidateSimulation(form);
  updateRouting(form);
}

export function initializeRouting(form,config,folder) {
  form.inventory=config;
  form.importFolder=folder;
  form.previousMode=form.elements.mode.value;
  form.initialDestination=JSON.stringify(destinationData(form));
  form.initialClassification=JSON.stringify(classificationData(form));
  form.oninput=()=>invalidateSimulation(form);
  updateRouting(form);
}
