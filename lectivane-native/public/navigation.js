// Hashes contain navigation and filters only. Searches stay in the current
// user's history entry. URLs can never invoke a command or submit a form.
const tabs={
  imports:['all','history'],
  community:['all','team','resources','deliveries','events'],
  services:['all','libraries','metadata','sources','clients','imports','access'],
  requests:['all','pending','accepted','rejected','cancelled','active','done','failed','waiting'],
  queue:['all','active','failed','done','cancelled'],
  issues:['all','open','working','resolved','archived']
};
const formats=['all','book','audio','manga','bd','review'];
const oneOf=(x,values)=>values.includes(x)?x:values[0];
export function pageLink({route,format,tab,shelfTab,seriesOptions:s,genre,sorting,available}) {
  const values=new URLSearchParams();
  if(['library','favorites','browse','home'].includes(route)){
    if(format && format!=='all')values.set('format',format);
    if(genre) values.set('genre',genre);
    if(sorting!=='default')values.set('tri',sorting);
    if(available)values.set('disponible','1');
    if(route==='favorites'&&shelfTab!=='favorites')values.set('liste',shelfTab);
  }
  if(route==='series'){
    if(s.id)values.set('id',s.id);
    values.set('format',s.f);
    if(s.filter!=='all')values.set('filtre',s.filter);
    if(s.onlyMissing)values.set('manquants','1');
    if(s.listFormat)values.set('liste',s.listFormat);
  }
  if(tabs[route]&&tab!=='all')values.set('onglet',tab);
  return '#/'+route+(values.size?'?'+values:'');
}
export function readPage(hash,user,genres) {
  const [route,raw]=hash.slice(2).split('?');
  const pages=['home','browse',...(user?['library','favorites','series','requests','issues']:[]),...(user?.admin?['admin','services','users','queue']:[]),...(['owner','manager'].includes(user?.role)?['community','imports']:[])];
  if(!hash.startsWith('#/')||!pages.includes(route))return null;
  const p=new URLSearchParams(raw);
  const f=oneOf(p.get('format'),formats);
  const id=p.get('id')||'';
  return {route,tab:oneOf(p.get('onglet'),tabs[route]||['all']), format:f,
    available:p.get('disponible')==='1',sorting:oneOf(p.get('tri'),['default','recent','title']),
    genre:oneOf(p.get('genre'),['',...genres]),shelfTab:oneOf(p.get('liste'),['favorites','read','want','alerts','kobo','reading']),
    series:{id:/^[a-zA-Z0-9:_-]{1,140}$/.test(id)?id:'', f:f==='review'?'all':f,
      filter:oneOf(p.get('filtre'),['all','missing','pending']),onlyMissing:p.get('manquants')==='1',
      listFormat:oneOf(p.get('liste'),formats)}};
}
