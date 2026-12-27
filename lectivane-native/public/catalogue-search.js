import {norm, holdingKey} from './ui.js';
import {displayKind} from './media.js';

// Search can tolerate punctuation and partial words. It never grants ownership
// or starts a transfer. The server verifies the selected edition independently.
const roman=['','i','ii','iii','iv','v','vi','vii','viii','ix','x','xi','xii'];
const phrase=s=>norm(String(s||'').replace(/['’‘ʼ]/g,'')).replace(
  /\b(?:tome|vol(?:ume)?|t)(?: *(0*\d{1,3})| +(i{1,3}|iv|vi{0,3}|ix|xi{0,2}))\b/g,
  (_,n,r)=>'t '+(r?roman.indexOf(r):Number(n))
);
const compact=s=>String(s||'').replace(/[-\s]/g,'').toUpperCase();
// The server stores ISBN-10 values as ISBN-13.
export function catalogueISBN(value) {
  const digits=compact(value).replace(/^(?:URN:)?ISBN:/,'');
  if(/^97[89]\d{10}$/.test(digits))return digits;
  if(!/^\d{9}[\dX]$/.test(digits))return '';
  const prefix='978'+digits.slice(0,9);
  const sum=[...prefix].reduce((s,c,i)=>s+Number(c)*(i%2?3:1),0);
  return prefix+(10-sum%10)%10;
}
const volume=s=>s.match(/\bt (\d+)\b/)?.[1];
const index=new WeakMap();

// Normalize the catalogue once per record, including the volume supplied
// separately by OPDS. Rebuild if enrichment changes any of these fields.
function indexed(b) {
  const cached=index.get(b);
  if(cached && cached.rawTitle===b.title && cached.rawAuthor===b.author && cached.rawGenre===b.genre &&
    cached.rawSeries===b.seriesName && cached.rawNumber===b.seriesNumber && cached.rawIsbn===b.isbn) return cached;
  const title=phrase(b.title), author=phrase(b.author), series=phrase(b.seriesName);
  const number=volume(title) || (/^\d{1,4}$/.test(b.seriesNumber)?String(Number(b.seriesNumber)):'');
  const numbered=number ? (series||title)+' t '+number : '';
  const row={title,author,number,numbered,rawTitle:b.title,rawAuthor:b.author,rawGenre:b.genre,rawSeries:b.seriesName,
    rawNumber:b.seriesNumber,rawIsbn:b.isbn,words:[title,author,series,numbered].join(' ').split(' '),
    text:norm([b.title,b.author,b.genre,b.seriesName,b.isbn].join(' '))};
  index.set(b,row);
  return row;
}
function prepare(query) {
  const term=phrase(query), isbn=catalogueISBN(query);
  return {term,isbn,number:volume(term),terms:term.split(' '),words:norm(query).split(' ')};
}
function rank(b,{term,isbn,number,terms}) {
  if(!term)return 3;
  if(isbn) return [b.isbn,b.bookEdition?.isbn,b.audioEdition?.isbn].some(id=>catalogueISBN(id)===isbn)?0:3;
  const row=indexed(b), {title,author,numbered}=row;
  if(title===term)return 0;
  if(number && number!==row.number)return 3;
  if(numbered===term || author===term || title.startsWith(term+' ') || title+' '+author===term ||
     author+' '+title===term || numbered && numbered+' '+author===term)return 1;
  if(terms.every(t=>row.words.some(w=>w===t || t.length>2 && w.startsWith(t))))return 2;
  return 3;
}
export function catalogueRank(b,query) {
  return rank(b,prepare(query));
}

// Keep related results visible after closer matches. Sort before deduplication
// so that adding a related edition cannot displace an exact match.
export function searchResults(books,query,classification) {
  const q=prepare(query);
  if(!q.term)return catalogueSelection(books,classification);
  const score=b=>rank(b,q);
  const ranked=books.map(book=>({book,rank:score(book)}))
    .sort((a,b)=>a.rank-b.rank || Number(!!b.book.cover)-Number(!!a.book.cover));
  return catalogueSelection(ranked.map(item=>item.book),classification,score);
}

export function localSearch(query) {
  const q=prepare(query);
  return b=>rank(b,q)<3 || !q.isbn && !q.number && q.words.every(word=>indexed(b).text.includes(word));
}

// Two volumes under the same title must survive a merge, as must anonymous
// works for which there is no shared identifier.
export function catalogueKey(b) {
  const author=norm(b.author);
  const identity=(!author || ['auteur inconnu','anonyme','unknown'].includes(author)) ? b.isbn||b.id : '';
  const raw=String(b.seriesNumber??'').trim();
  const number=/^\d+(?:[.,]\d+)?$/.test(raw)?Number(raw.replace(',','.')):raw;
  return [holdingKey(b),number,identity].join('|');
}

// Rank whole records. Mixing title, ISBN and cover from different editions
// would create a record that no source actually supplied.
export function catalogueSelection(list,classification,rank=()=>0){
  const groups=new Map();
  const quality=b=>Number(!!b.cover)*8+Number(!!b.isbn)*4+Number(!!b.description)*2+Number(!!b.year);
  for(const book of list){
    const preferred=book.preferred || book.formats?.[0] || 'book';
    const identity=catalogueKey(book);
    const group=identity+'|'+displayKind(book,preferred,classification);
    const paired=preferred==='audio' ? groups.get(identity+'|book') : groups.get(identity+'|audio');
    if(paired?.formats?.includes(preferred))continue;
    const previous=groups.get(group);
    if(!previous || (previous.formats?.length||1)===(book.formats?.length||1) && rank(book)<=rank(previous) && quality(book)>quality(previous))
      groups.set(group,book);
  }
  return [...groups.values()].map(book=>({...book}));
}
