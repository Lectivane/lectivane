import { tr, uiLocale } from './locale.js';
import { avatar, bytes, serviceLogo } from './ui.js';

const mib=1024**2;
const amount=n=>n?bytes(n):'0 '+tr('Mio');
const pretty=n=>Number(n).toLocaleString(uiLocale);
const sizeHint=n=>n>=1024?(n%256?'≈ ':'= ')+(n/1024).toLocaleString(uiLocale,{maximumFractionDigits:2})+' '+tr('Gio'):'';
function prepareResourceForm(f,admin) {
  for(const slot of f.querySelectorAll('[data-provider-logo]')) slot.outerHTML=serviceLogo(slot.dataset.providerLogo);
  const identity=f.querySelector('.cmCapOwner');
  if(identity && admin) identity.insertAdjacentHTML('afterbegin',avatar(admin));
  for (const label of f.querySelectorAll('[data-maximum]')) {
    const field=f.elements[label.dataset.maximum];
    const max=Number(field.max), size=field.name.endsWith('MB');
    label.textContent=size && max>=1024 && max%1024===0 ? amount(max*mib)
      : pretty(max)+' '+(size?tr('Mio'):tr('demandes'));
  }
  updateServicesForm(f);
}
export function updateServicesForm(f) {
  f?.querySelectorAll('output[data-size]').forEach(o=>{
    o.textContent=sizeHint(f.elements[o.dataset.size].valueAsNumber);
  });
  if(f?.dataset.form!=='cm-resource')return;
  const e=f.elements, transmission=e.client.value==='transmission';
  if(transmission){e.auth.value='password';e.retrieval.value='folder'}
  e.auth.options[1].disabled=transmission;
  e.retrieval.options[0].disabled=transmission;
  const token=e.auth.value==='token';
  for(const [key,visible] of Object.entries({credentials:!token,token,mount:e.retrieval.value==='folder'})){
    const group=f.querySelector('[data-'+key+']');
    group.hidden=!visible;
    group.querySelectorAll('input').forEach(input=>input.disabled=!visible);
  }
}
export function spaceDialog(op,id,state,adminForm) {
  return adminForm('space',tr('Mon espace administrateur'),op==='cm-resource',null,{
    service:'',params:[op.slice(3),id],
    setup(f){
      if(op==='cm-limits'||op==='cm-resource') prepareResourceForm(f,state.community.admins.find(a=>a.id===Number(id)));
    },
  });
}

export function spacePayload(f,data) {
  const {id,form:op,revision}=f.dataset;
  const base={manager:id,revision};
  switch(op) {
    case 'cm-resource':return ['resources',{...base,action:'save',daily:data.daily,volumeMB:data.volumeMB,readerMB:data.readerMB,
      prowlarr:{url:data.indexer,key:data.key,distantResults:!!data.distantResults},
      torrent:{tag:data.tag,url:data.url,client:data.client,auth:data.auth,token:data.token,username:data.username,password:data.password,prefix:data.prefix,retrieval:data.retrieval}}];
    case 'cm-delegate':case 'cm-centralize':case 'cm-limits':case 'cm-approve':case 'cm-resume':case 'cm-suspend':case 'cm-off':
      return ['resources',{...base,...data,...(f.elements?.readerAuto?{readerAuto:f.elements.readerAuto.checked}:{}),action:op.slice(3)}];
    case 'cm-assign':case 'cm-accept-reader':case 'cm-decline-reader':
      return ['sponsor',{user:id,manager:data.manager,action:op.slice(3).split('-')[0]}];
    case 'cm-handoff':case 'cm-take':case 'cm-undo-transfer':
      return ['space',{id,revision,recipient:data.recipient,action:op==='cm-take'?'accept':op==='cm-handoff'?'offer':'decline'}];
    case 'cm-personal':case 'cm-unlink':return ['link',{id,...data,remove:op==='cm-unlink'}];
    case 'cm-admission':return ['connection',{id,config:{onlyImported:data.access==='invite'}}];
  }
}
