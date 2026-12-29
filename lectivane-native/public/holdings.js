import { tr } from './locale.js';
import {holdingKey, norm, sameWork, shelfConflict, targets, formatName, icon, esc, serviceLogoPath} from './ui.js';
import {languageCode} from './languages.js';

// A catalogue card can match on its ID or on a title even when its
// metadata changed. Keep the previous first-match order for both paths.
export function pendingLookup(rows) {
  const ids=new Map(),titles=new Map();
  const key=(book,f)=>f+':'+holdingKey(book).split('|',1)[0];
  rows.forEach((row,i)=>{
    const id=row.format+':'+row.id;
    if(!ids.has(id))ids.set(id,i);
    add(titles,key(row,row.format),i);
  });
  return (book,f)=>{
    if(!rows.length)return;
    const direct=ids.get(f+':'+book.id);
    for(const i of titles.get(key(book,f))||[]){
      if(direct!=null && i>=direct)break;
      if(sameWork(book,rows[i]))return rows[i];
    }
    return rows[direct];
  };
}

export function libraryLogo(origin) {
  if (origin !== 'local' && (!Object.hasOwn(targets, origin) || origin === 'email')) return '';
  const src = serviceLogoPath(origin.split('-')[0]);
  return `<img class="originLogo" width="18" height="18" src="${esc(src)}" alt="">`;
}

// Each format has its own locations. Keep marks and remote transfers
// distinct from the physical files stored on the Lectivane server.
export function libraryOrigins(entries, localCopies) {
  const ids = new Set();
  for (const {origin,book,format} of entries) {
    if (origin === 'local' && !localCopies?.[format+':'+book.id]) continue;
    if (libraryLogo(origin)) ids.add(origin);
  }
  return [...ids].sort((a,b) => a==='local' ? -1 : b==='local' ? 1 : targets[a].localeCompare(targets[b],'fr'));
}

export function originLabel(id, managers={}, includeServer=true) {
  if(id==='local') return 'Lectivane';
  if(id==='lectivane' && !managers?.[id]) return tr('Lectivane distante');
  const label=targets[id] || tr('Ma bibliothèque');
  if (!managers?.[id]) return label;
  const app=targets[id.split('-')[0]];
  return [...new Set([app,managers[id],(includeServer || !app) && label].filter(Boolean))].join(' · ');
}

export function downloadCandidates(entries, book, localCopies) {
  const score=c=>Number(c.origin==='local')*4+Number(c.book.id===book.id)*2+Number(!!book.isbn && c.book.isbn===book.isbn);
  return entries.filter(c=>!c.origin.startsWith('personal:') &&
    (c.origin!=='local' || localCopies?.[c.format+':'+c.book.id])).sort((a,b)=>score(b)-score(a));
}

export function availabilityBadge(groups, localCopies, requested, managers) {
  const all = new Set(), descriptions = [];
  for (const [format, entries, category] of groups) {
    if (!entries.length) continue;
    const sources = libraryOrigins(entries, localCopies);
    for (const id of sources) all.add(id);
    const labels = sources.map(id => id === 'local' ? tr('Lectivane · copie locale') : originLabel(id,managers));
    if (!labels.length) labels.push(entries.some(e => e.origin==='local') ? tr('Mention manuelle · Aucun fichier vérifié') : tr('Ma bibliothèque personnelle'));
    descriptions.push((category || formatName[format]) + ' · ' + labels.join(', '));
  }
  if (!descriptions.length && !requested) return '';
  const count=all.size>1 ? all.size+tr(' bibliothèques')+' · ' : '';
  const label = descriptions.length ? (all.size ? tr('En bibliothèque · ') : '') + count + descriptions.join(' / ') : tr('Déjà demandé');
  const first=all.has('local')?'local':all.values().next().value;
  const logos=first?`<span class="originDisc">${libraryLogo(first)}</span>`:'';
  const more=all.size>1 ? `<span class="originDisc moreOrigins">${all.size}</span>` : '';
  const kind=all.size?'available libraryBadges':'requested';
  return `<span class="have ${kind}" role="img" aria-label="${esc(label)}" title="${esc(label)}">${logos || icon(descriptions.length ? 'Check' : 'Clock',17)}${more}</span><span class="availabilityTip" aria-hidden="true">${esc(label)}</span>`;
}

function add(map,k,value) {
  if (!map.has(k)) map.set(k,[]);
  map.get(k).push(value);
}

const position = n => {
  const value=String(n??'').trim().replace(',','.');
  return /^\d+(?:\.\d+)?$/.test(value) && Number(value)<=2000 ? String(Number(value)) : '';
};
const bundle = /\b(?:integrales?|omnibus|coffret|anthologie|compilation|anthology|box set|boxed set|hors serie|[2-9] (?:in|en) 1|tomes|volumes)\b/;
const numbered = /^(.+?)[\s,.:;#\-–—([]+(?:tome|vol(?:ume)?|t)\.?\s*(\d{1,4}(?:[.,]\d+)?)(?=$|[\s:;)\]–—-])([\s\S]*)$/i;
const writer = s => norm(s).split(' ').sort().join(' ');
function writers(s) {
  if (['','auteur inconnu','unknown','anonymous','anonyme'].includes(norm(s))) return [];
  return [...new Set([writer(s),...String(s).split(/, | & /).map(writer).filter(n=>n.includes(' '))])];
}
const overlap=(a,b)=>a.some(name=>b.includes(name));
const fileTitle=b=>norm(b.title).replace(/\b(?:tome|t)\s*0*(\d+)\b/g,'t $1');

function identify(b,manual) {
  const title=String(b.title||'').trim();
  if (!title || bundle.test(norm(title)) || /\b(?:tome|vol(?:ume)?|t)\.?\s*\d+\s*(?:[-–—/&+]|à |et )\s*\d/i.test(title)) return;
  const m=title.match(numbered);
  const number=position(manual?.number ?? (b.seriesNumber || m?.[2]));
  const name=norm(manual?.name || b.seriesName || m?.[1]);
  // Reject a disagreement between the printed number and the metadata.
  if (!manual && (m && (position(m[2])!==number || name!==norm(m[1])) || b.seriesNumber && !number)) return;
  const part=m ? norm(m[3]) : norm(title);
  return {name,number,part:part===name?'':part,authors:writers(b.author)};
}

function compatible(b,probe,entry,slot) {
  const {book:copy,format}=entry;
  const lang=x=>languageCode(x[format+'Edition']?.language || x.language);
  if (lang(b) && lang(copy) && lang(b)!==lang(copy)) return false;
  const {ref,names}=slot;
  // Go verifies exceptional OPDS credits, including signed titles.
  // Search results can still arrive later, so match their author and title here.
  const credit=ref.credits?.[copy.id];
  if (credit===null) return false;
  const known=writers(ref.author);
  if (known.length && !overlap(known,probe.authors)) return false;
  const official=norm(ref.title);
  if (credit) return (!credit.signed || ref.confirmed) && overlap(writers(credit.author),probe.authors) &&
    (!probe.part || !official || probe.part===official);
  const local=identify(copy,slot.links.get(copy.id));
  if (!local || !overlap(local.authors,probe.authors) || local.name && !names.has(local.name) ||
      local.number && names.get(local.name)!==local.number) return false;
  const {part}=local;
  if (!part) return !probe.part || !official || probe.part===official;
  if (!probe.part || probe.part===part) return true;
  return !!official && known.length>0 && probe.part===official && part.startsWith(official+' ');
}

// Resolve once per library revision, never scan thousands of books per card.
// Additional series evidence is intentionally kept out of sameWork (requests,
// summaries and backgrounds must not inherit looser title comparisons).
export function buildHoldings(library,groups=[],manual=[]) {
  const direct=new Map(), slots=new Map(), titles=new Map(), entries=new Map();
  const series=new Map();
  const links=new Map(manual.map(link=>[link.bookId,link]));
  for (const entry of library) {
    const {book:b,format:f}=entry;
    add(entries,f+':'+b.id,entry);
    add(direct,f+':'+holdingKey(b),entry);
    if (b.isbn) add(direct,f+':'+b.isbn,entry);
  }
  for (const group of groups) {
    for (const ref of group.volumes) {
      const f=ref.format, pos=position(ref.number);
      if (!pos || !group.name) continue;
      const candidates=[...new Set([ref.id,...(ref.others||[])])].flatMap(id=>entries.get(f+':'+id)||[]);
      if (!candidates.length) continue;
      if (group.id) {
        const link={id:group.id,name:group.name,number:pos};
        for(const entry of candidates)series.set(f+':'+entry.book.id,link);
      }
      const names=new Map([[norm(group.name),pos]]);
      for (const alias of group.aliases||[]) {
        const shifted=position(Number(pos)-Number(alias.shift||0));
        if (shifted) names.set(norm(alias.name),shifted);
      }
      const slot={ref,candidates,names,links};
      for (const [name,n] of names) add(slots,f+':'+name+'|'+n,slot);
      if (ref.title) for (const author of writers(ref.author)) add(titles,f+':'+norm(ref.title)+'|'+author,slot);
    }
  }
  const lookup=(b,f)=>{
    const exact=[...new Set([...(entries.get(f+':'+b.id)||[]),...(direct.get(f+':'+holdingKey(b))||[]),
      ...(b.isbn?direct.get(f+':'+b.isbn)||[]:[])])].filter(c=>sameWork(b,c.book));
    if (exact.length) return exact;
    const probe=identify(b,links.get(b.id));
    if (!probe || !probe.authors.length) return [];
    const matches=probe.name && probe.number ? slots.get(f+':'+probe.name+'|'+probe.number)||[] :
      !probe.name && !probe.number ? probe.authors.flatMap(a=>titles.get(f+':'+probe.part+'|'+a)||[]) : [];
    const unique=[...new Set(matches)];
    if (unique.length!==1) return [];
    const [slot]=unique;
    const hits=slot.candidates.filter(c=>!shelfConflict(b,c.book) && compatible(b,probe,c,slot));
    if (hits.length>1 && !hits.every(c=>sameWork(c.book,hits[0].book) || fileTitle(c.book)===fileTitle(hits[0].book))) return [];
    return hits;
  };
  lookup.series=(id,f)=>series.get(f+':'+id);
  return lookup;
}
