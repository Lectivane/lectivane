import { attachComfort,attachSeek } from './reading-comfort.js';
import { attachTurn } from './reading-turn.js';
import { attachPanels } from './reading-panels.js';
import { tr } from './locale.js';
const shadeNames = [tr('Jour'), tr('Papier'), tr('Nuit'), 'OLED'];
const papers = [
  ['#ffffff', '#202733', '#b5411a'],
  ['#fbf2df', '#3c3028', '#a33e19'],
  ['#252933', '#e3e1da', '#ff9e7b'],
  ['#000000', '#ddd9d2', '#ff9674'],
];
const faces = [
  ['Georgia', 'Georgia, "Times New Roman",serif'],
  ['Palatino', '"Palatino Linotype",Palatino,"Book Antiqua",serif'],
  ['Garamond', 'Garamond,"Baskerville","Times New Roman",serif'],
  ['Roboto', 'Roboto,Arial,sans-serif'],
  ['Verdana', 'Verdana,system-ui,sans-serif'],
  ['Monospace', 'Consolas,"Courier New",monospace'],
];
const inks = ['#ffce4d', '#81d6a6', '#f09bb7'];
const inknames = [tr('Miel'), tr('Menthe'), tr('Rose')];
const cols = ['#ed7047', '#409c91', '#9780cd', '#d49b3f', '#438fb6'];
const esc = (x) =>
  String(x).replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;').replaceAll('"', '&quot;');
const norm = (x) =>
  String(x)
    .normalize('NFD')
    .replace(/[\u0300-\u036f]/g, '')
    .replace(/[’]/g, "'")
    .toLowerCase();
const num = (n, a, b, d = a) => (Number.isFinite(n) ? Math.min(b, Math.max(a, n)) : d);
const svg = {
  back: 'M20 12H4m7-7-7 7 7 7',
  left: 'm15 6-6 6 6 6',
  right: 'm9 6 6 6-6 6',
  close: 'M6 6l12 12M6 18 18 6',
  down: 'm6 9 6 6 6-6',
  search: 'M20.5 20.5 16 16M18 10.5A7.5 7.5 0 1 1 3 10.5a7.5 7.5 0 1 1 15 0',
  bookmark: 'M6 3.5Q6 3 7 3h10q1 0 1 1v17l-6-4-6 4Z',
  maximize: 'M3 9V4h5m8 0h5v5M3 15v5h5m8 0h5v-5',
  check: 'm5 12 4 4L19 6',
  contents: 'M8 6h13M8 12h13M8 18h13M3 6h.25M3 12h.25M3 18h.25',
  pages: 'M6 3h12q1 0 1 1v16q0 1-1 1H6q-1 0-1-1V4q0-1 1-1M9 8h6M9 12h6M9 16h4',
  book: 'M12 6Q7 3 2 5v14q5-2 10 1 5-3 10-1V5q-5-2-10 1v14',
  scroll: 'M5 8h14v8H5zM10 4l2-2 2 2M10 20l2 2 2-2',
  type: 'M4 8V5h16v3M12 5v14M8 19h8',
  margin: 'M3 4v16M21 4v16M7 6h10M7 10h10M7 14h10M7 18h10',
  line: 'M10 5h11M10 12h11M10 19h11M4 4v16m-2-2 2 2 2-2M2 6l2-2 2 2',
  sun: 'M17 12a5 5 0 1 1-10 0 5 5 0 0 1 10 0M12 2v2m0 16v2M2 12h2m16 0h2M5 5l1 1m12 12 1 1M5 19l1-1M18 6l1-1',
  tune: 'M3 6h4m4 0h10M3 12h10m4 0h4M3 18h6m4 0h8M11 6a2 2 0 1 1-4 0 2 2 0 1 1 4 0M17 12a2 2 0 1 1-4 0 2 2 0 1 1 4 0M13 18a2 2 0 1 1-4 0 2 2 0 1 1 4 0',
  lines: 'M3 5h18M3 10h11M3 15h18M3 20h13',
  align: 'M3 5h18M3 10h18M3 15h18M3 20h18',
  shelf: 'M3 4v16M7 4v16M11 6v14m4-15 6 14',
  pencil: 'M15 5l4 4M4 16 17 3l4 4L8 20l-5 1Z',
  trash: 'M3 6h18m-14 0-2 0 1 15h12l1-15M9 6V3h6v3m-5 4v7m4-7v7',
  plus: 'M4 12h16M12 4v16',
  minus: 'M4 12h16',
  clock: 'M21 12a9 9 0 1 1-18 0 9 9 0 1 1 18 0M12 7v5l3 2',
  refresh: 'M3 5v5h5m-5 0a9 9 0 1 1 1 7',
  go: 'M4 12h16m-6-6 6 6-6 6',
  star: 'M12 2l3 7 7 3-7 3-3 7-3-7-7-3 7-3Z',
};
const icon = (k) => `<svg aria-hidden="true" class="ico i-${k}" viewBox="0 0 24 24"><path d="${svg[k]}"/></svg>`;
const brand = `<svg aria-hidden="true" class="symbol" viewBox="0 0 32 30"><path fill="#f46a43" d="M1 6q8 1 14 7v16Q9 23 1 22Z"/><path fill="#df502c" d="M31 6q-8 1-14 7v16q6-6 14-7Z"/><path fill="#ff8750" d="M8 1q5 1 8 4 3-3 8-4v4q-5 2-8 5-3-4-8-5Z"/></svg><span>Lectivane</span>`;
const btn = (a, t, c = '', extra = '') =>
  `<button type="button" class="${c}" data-act="${a}" ${extra}>${t}</button>`;
const ib = (a, t, k = a, c = '', extra = '') =>
  btn(a, icon(k), 'ic ' + c, `aria-label="${t}" data-tooltip="${t}" ${extra}`);
const press = (x) => `aria-pressed="${!!x}"`;
const defaults = {
  theme: 1,
  font: 0,
  size: 19,
  pad: 8,
  leading: 160,
  bright: 100,
  auto: true,
  mode: 0,
  heavy: false,
  hyphens: true,
  justify: true,
  edges: true,
  foot: true,
  colors: false,
  rtl: false,
};
const clean = (d) => {
  const v = { ...defaults };
  for (const [k, max] of Object.entries({
    theme: 3,
    font: 5,
    size: 30,
    pad: 15,
    leading: 210,
    bright: 100,
    mode: 2,
  }))
    v[k] = Math.round(num(d?.[k], { size: 14, pad: 3, leading: 125, bright: 32 }[k] || 0, max, v[k]));
  for (const k of Object.keys(v)) if (typeof v[k] === 'boolean' && typeof d?.[k] === 'boolean') v[k] = d[k];
  return v;
};
function resumeEPUB(book, point) {
  const index = book.chap.findIndex(([, , src]) => src && src === point.source);
  if (index >= 0 && point.percent < 100) {
    const start = book.starts[index], end = book.starts[index + 1] ?? book.len;
    const span = point.span && book.anchors.find((x) => x.a >= start && x.a < end && x.id === point.span);
    if (span) return span.a;
    if (Number.isFinite(point.chapter)) return Math.min(end - 1, start + Math.floor(((end - start) * point.chapter) / 100));
  }
  return Math.min(book.len - 1, Math.floor((book.len * point.percent) / 100));
}
function restore(o, b, point) {
  const ok = (x) => Number.isInteger(x) && x >= 0 && x < b.len;
  return {
    loc: b.anchors && Number.isFinite(point?.percent) ? resumeEPUB(b, point) : ok(o?.loc) ? o.loc : 0,
    marks: Array.isArray(o?.marks) ? o.marks.filter(ok).slice(0, 42) : [],
    quotes:
      Array.isArray(o?.quotes) && !b.comic
        ? o.quotes
            .filter(
              (q) =>
                q &&
                ok(q.a) &&
                ok(q.z - 1) &&
                q.z > q.a &&
                Number.isInteger(q.h) &&
                q.h >= 0 &&
                q.h < 3 &&
                typeof q.note === 'string',
            )
            .slice(0, 18)
            .map((q) => ({ a: q.a, z: q.z, h: q.h, note: q.note.slice(0, 140) }))
        : [],
  };
}
export function mountReader(el, book, saved, { onBack, onSave, signal }) {
  const state = {
    prefs: clean(saved.settings?.prefs),
    profile: saved.settings?.profile ? clean(saved.settings.profile) : null,
  };
  const mem = restore(saved.position, book, saved.resume);
  let initial = mem.loc;
  const selectionState = () => el.getRootNode().getSelection?.() || document.getSelection();
  const persist = () => {
    if (mem.loc !== initial) initial = null;
    const progress = prog();
    onSave({ position: mem, progress, settings: state, locator: locator(progress) });
  };
  el.innerHTML = `<div class="shell">
  <header class="bar">${btn('shelf', icon('back') + brand, 'brand', `aria-label="${tr('Fermer le livre')}" data-tooltip="${tr('Fermer le livre')}"`)}
  <div class="title cut"></div>
  <div class="actions row">${ib('search', tr('Rechercher un mot ou une page'))}${ib('bookmark', tr('Ajouter un signet'))}<span class="rule"></span>${btn('settings', 'Aa', 'ic aa', `aria-label="${tr('Réglages et contenu')}" data-tooltip="${tr('Réglages et contenu')}"`)}${ib('focus', tr('Lecture immersive'), 'maximize', 'focus-btn')}</div></header>
  <div class="mainbody">
  <main class="read" aria-label="${tr('Lecture')}">
   <div class="view"><div class="pages"></div><div class="metricBox"><div class="metric flow"></div></div></div>
   <div class="comicjump" hidden>${ib('zoomout', tr('Réduire'), 'minus')}${ib('zoomin', tr('Agrandir'), 'plus')}</div>
   <footer class="paperfoot">${btn('prev', icon('left'), 'turn', `aria-label="${tr('Page précédente')}"`)}
   <div class="track"><div class="legend"><span class="pnum"></span>${btn('time', '', 'estimate', `aria-label="${tr('Changer le temps restant')}"`)}<span class="percent"></span></div>
   <div class="meter"><input class="seek" aria-label="${tr('Position dans le livre')}" type="range" min="1" value="1"></div></div>
   ${btn('next', icon('right'), 'turn', `aria-label="${tr('Page suivante')}"`)}</footer>
   ${btn('wake', '<i></i><i></i><i></i>', 'unlock', `aria-label="${tr('Afficher les commandes')}"`)}
   <div class="shade"></div>
   <div class="qmenu" hidden>${inks.map((c, i) => btn('highlight-' + i, `<i style="background:${c}"></i>`, '', `aria-label="${tr('Surligner en')} ${inknames[i].toLowerCase()}"`)).join('')}<span class="rule"></span>${btn('annotate', icon('pencil') + ' ' + tr('Note'), 'quote')}${ib('dismiss', tr('Fermer'), 'close')}</div>
   <div class="announce" role="status" hidden></div>
  </main>
  <aside class="side" aria-label="${tr('Options de lecture')}" hidden>
   <div class="tabs">${btn('contents', icon('contents') + tr('Contenu'), 'tab')}${btn('styles', icon('tune') + tr('Réglages'), 'tab')}${ib('search', tr('Rechercher'), 'search', 'onlysmall')}${ib('dismissPanel', tr('Fermer le panneau'), 'close')}</div>
   <section class="sheet"></section>
  </aside>
 </div></div>`;
  const $ = (q) => el.querySelector(q),
    $$ = (q) => Array.from(el.querySelectorAll(q)),
    act = (a) => $('[data-act="' + a + '"]');
  const shell = $('.shell'),
    read = $('.read'),
    side = $('.side'),
    sheet = $('.sheet'),
    view = $('.view'),
    pages = $('.pages'),
    metric = $('.metric'),
    seek = $('.seek'),
    note = $('.announce'),
    qmenu = $('.qmenu');
  const phone = () => el.clientWidth < 700;
  let panel = phone() ? '' : 'styles',
    tab = 'chapters',
    p,
    layout = [],
    at = 0,
    two = false,
    raf,
    raf2,
    epoch = 0,
    noticeTimer,
    query = '',
    hit = null,
    selection = null,
    editing = null,
    chapterTime = true,
    zoom = 100,
    lastWidth = -1,
    lastHeight = -1,
    running = false,
    scrollSilence = 0;
  const comfort=attachComfort({view,signal,notify:tell,
    ready:()=>!!p && !running && (!panel || !phone()) && qmenu.hidden && !!selectionState()?.isCollapsed,
    immersive:()=>shell.classList.contains("focus"),toggle:immersive,
    turn:n=>step(book.comic && p.rtl ? -n : n),
    brightness:()=>p.auto?100:p.bright,canSlide:()=>p.mode!==1 && zoom===100,
    light:(v,done)=>{ if(done) choose("bright",v); else $(".shade").style.opacity=(100-v)*0.0092; },
    resize:book.comic?null:v=>v===undefined?p.size:choose("size",v),
  });
  const advance = () => (two ? 2 : 1),
    chapter = (i) =>
      Math.max(
        0,
        book.starts.findLastIndex((w) => w <= i),
      );
  const pageIndex = (i) => Math.max(0, locate(layout, i));
  const time = (words) => Math.max(1, Math.ceil(words / 210)) + ' min';
  const excerpt = (a, z) => esc(book.words.slice(a, Math.min(z, a + 34)).join(' ')) + (z > a + 34 ? '…' : '');
  const prog = () => {
    if (mem.loc === initial && saved.resume) return saved.progress;
    if (!book.comic && mem.loc === 0) return 0;
    if (at + advance() >= layout.length) return 100;
    return Math.max(mem.loc > 0 ? 1 : 0, Math.min(99, Math.round((mem.loc * 100) / book.len)));
  };
  function locator(progress) {
    if (!book.anchors) return;
    if (mem.loc === initial && saved.resume) return saved.resume;
    if (!progress || progress === 100) return { percent: progress };
    const i = chapter(mem.loc), start = book.starts[i], end = book.starts[i + 1] ?? book.len;
    const near = book.anchors[locate(book.anchors, mem.loc)];
    const span = near && near.a >= start && near.a <= mem.loc ? near.id : undefined;
    return {
      percent: (mem.loc * 100) / book.len,
      source: span ? book.chap[i][2] : undefined,
      chapter: span ? ((mem.loc - start) * 100) / (end - start) : undefined,
      span,
    };
  }
  const cname = (i) => book.chap[chapter(i)][0];
  function tell(s) {
    clearTimeout(noticeTimer);
    note.hidden = false;
    note.textContent = s;
    noticeTimer = setTimeout(() => (note.hidden = true), 2100);
  }
  function recolor() {
    const [paper, ink, initial] = papers[p.theme];
    for (const [k, v] of Object.entries({
      paper,
      ink,
      initial,
      pad: p.pad + '%',
      size: p.size + 'px',
      lh: p.leading / 100,
      face: faces[p.font][1],
      wt: p.heavy ? 650 : 400,
      align: p.justify ? 'justify' : 'left',
      hy: p.hyphens ? 'auto' : 'manual',
    }))
      read.style.setProperty('--' + k, v);
    $('.shade').style.opacity = p.auto ? 0 : ((100 - p.bright) / 100) * 0.92;
    read.classList.toggle('nofoot', !p.foot);
  }
  function stage() {
    shell.classList.toggle('open', !!panel);
    side.hidden = !panel;
    comfort.phone();
    act('settings').setAttribute('aria-expanded', String(!!panel && panel !== 'search'));
    for (const a of ['styles', 'contents'])
      act(a).setAttribute(
        'aria-pressed',
        String(panel === a || (a === 'styles' && panel === 'extra') || (a === 'contents' && panel === 'note')),
      );
    $$('[data-act=search]').forEach((e) => e.setAttribute('aria-pressed', String(panel === 'search')));
  }
  function display(force = false) {
    if (el.clientWidth < 1) return;
    p = state.prefs;
    read.classList.toggle('fixed', book.comic);
    if (/^[a-z]{2,3}([_-][a-z]+)?$/i.test(book.language || '')) pages.lang = metric.lang = book.language;
    if (force) {
      panel = phone() ? '' : 'styles';
      shell.classList.remove('focus');
      hit = null;
      zoom = 100;
      tab = 'chapters';
    }
    $('.title').textContent = book.title;
    $('.title').setAttribute('data-tooltip', book.title);
    act('settings').innerHTML = book.comic ? icon('tune') : 'Aa';
    stage();
    recolor();
    reflow();
    buildPanel();
  }
  function intro(i) {
    const title = book.chap[i][1];
    return title ? `<h2 class="chapter-start">${esc(title)}</h2>` : '';
  }
  function paragraph(a, z, decorate) {
    const overlapping = decorate ? mem.quotes.filter((q) => q.a < z && q.z > a) : [];
    const found = decorate && hit && hit.a < z && hit.z > a ? hit : null;
    const txt = (a, z) => {
      if (!book.emphasis) return esc(book.words.slice(a, z).join(' '));
      const runs = [];
      for (let from = a; from < z;) {
        const flags = book.emphasis[from];
        let to = from + 1;
        while (to < z && book.emphasis[to] === flags) to++;
        let text = esc(book.words.slice(from, to).join(' '));
        if (flags & 1) text = '<strong>' + text + '</strong>';
        if (flags & 2) text = '<em>' + text + '</em>';
        runs.push(text);
        from = to;
      }
      return runs.join(' ');
    };
    if (!overlapping.length && !found) return txt(a, z);
    let cuts = [a, z];
    for (const q of [...overlapping, ...(found ? [found] : [])]) {
      if (q.a > a) cuts.push(q.a);
      if (q.z < z) cuts.push(q.z);
    }
    cuts = [...new Set(cuts)].sort((a, b) => a - b);
    return cuts
      .slice(0, -1)
      .map((lo, i) => {
        const hi = cuts[i + 1],
          q = overlapping.find((q) => q.a <= lo && q.z > lo);
        let text = txt(lo, hi);
        if (q)
          text = `<mark data-hl="${q.a}" style="--hl:color-mix(in srgb,${inks[q.h]} ${p.theme < 2 ? 60 : 34}%,transparent)">${text}</mark>`;
        return found && found.a <= lo && found.z > lo ? `<span class="found">${text}</span>` : text;
      })
      .join(' ');
  }
  function fragment(a, z, decorate) {
    let s = '';
    for (let i = locate(book.parts, a); i < book.parts.length; i++) {
      const r = book.parts[i];
      if (r.z <= a) continue;
      if (r.a >= z) break;
      const start = Math.max(r.a, a),
        end = Math.min(r.z, z),
        first = start === r.a && r.first;
      if (first) s += intro(r.ch);
      s += `<p data-start="${start}" data-end="${end}" class="${end < r.z ? 'split' : ''}">${paragraph(start, end, decorate)}</p>`;
    }
    return s;
  }
  // Split very long chapters at paragraph boundaries. Only the segment being
  // read needs synchronous measurement. Each other segment initially contributes
  // estimated pages, then gets exact breaks while the browser is idle.
  let groups = [],
    pageHeight = 0,
    idle = 0;
  const schedule = globalThis.requestIdleCallback?.bind(globalThis) || ((f) => setTimeout(f, 80));
  const cancel = globalThis.cancelIdleCallback?.bind(globalThis) || clearTimeout;
  function locate(list, x) {
    let lo = 0,
      hi = list.length;
    while (lo < hi) {
      const mid = (lo + hi) >> 1;
      if (list[mid].a <= x) lo = mid + 1;
      else hi = mid;
    }
    return Math.max(0, lo - 1);
  }
  function measure(group) {
    if (group.exact) return;
    let start = group.a;
    const pages = [];
    while (start < group.z) {
      let lo = start,
        hi = Math.min(start + 1200, group.z);
      while (lo < hi) {
        const n = Math.ceil((lo + hi) / 2);
        metric.innerHTML = fragment(start, n, false);
        if (metric.getBoundingClientRect().height <= pageHeight - 1) lo = n;
        else hi = n - 1;
      }
      const z = Math.max(start + 1, lo);
      pages.push({ a: start, z });
      start = z;
    }
    group.pages = pages;
    group.exact = true;
    metric.replaceChildren();
  }
  function refine() {
    if (!el.isConnected || signal.aborted || book.comic || p.mode === 1) return;
    const group = groups.find((g) => !g.exact);
    if (!group) return;
    measure(group);
    layout = groups.flatMap((g) => g.pages);
    at = pageIndex(mem.loc);
    if (!seek.matches(':active')) toolbar();
    idle = schedule(refine);
  }
  function position(index) {
    if (!book.comic && p.mode !== 1) {
      const g = locate(groups, index);
      measure(groups[g]);
      if (two && groups[g + 1]) measure(groups[g + 1]);
      layout = groups.flatMap((g) => g.pages);
    }
    at = pageIndex(index);
  }
  function reflow() {
    cancel(idle);
    if (!el.clientWidth || signal.aborted) return;
    running = true;
    epoch++;
    two = p.mode === 2 && read.clientWidth > 612;
    view.classList.toggle('long', p.mode === 1);
    pages.classList.toggle('pair', two);
    pages.innerHTML = '<div class="leaf"></div>'.repeat(advance());
    const target = $('.leaf').getBoundingClientRect();
    if (!target.width || !target.height) {
      running = false;
      return;
    }
    metric.style.width = target.width + 'px';
    pageHeight = target.height;
    groups = [];
    if (book.comic) layout = book.starts.map((a) => ({ a, z: a + 1 }));
    else {
      const capacity = Math.max(
        15,
        Math.round((target.width * pageHeight) / (p.size ** 2 * (p.leading / 100) * 3)),
      );
      for (const part of book.parts) {
        if (part.first || part.a - groups.at(-1).a >= 900) groups.push({ a: part.a, pages: [] });
        groups.at(-1).z = part.z;
      }
      for (const group of groups) {
        for (let a = group.a; a < group.z; a += capacity)
          group.pages.push({ a, z: Math.min(group.z, a + capacity) });
      }
      layout = groups.flatMap((g) => g.pages);
      if (p.mode !== 1) idle = schedule(refine);
    }
    position(mem.loc);
    paint();
    running = false;
  }

  function queueFlow() {
    cancelAnimationFrame(raf);
    raf = requestAnimationFrame(reflow);
  }
  function posword(elem, index) {
    const part = [...elem.querySelectorAll('p[data-start]')].find(
      (x) => Number(x.dataset.start) <= index && Number(x.dataset.end) > index,
    );
    if (!part) return 0;
    let chars = book.words.slice(+part.dataset.start, index).reduce((sum, w) => sum + w.length + 1, 0);
    const walk = document.createTreeWalker(part, NodeFilter.SHOW_TEXT);
    let n;
    while ((n = walk.nextNode())) {
      if (chars < n.length) {
        const r = document.createRange();
        r.setStart(n, chars);
        r.setEnd(n, chars + 1);
        return r.getBoundingClientRect().top - elem.getBoundingClientRect().top + elem.scrollTop;
      }
      chars -= n.length;
    }
    return part.offsetTop;
  }
  function paint() {
    cancelTap();
    turning.cancel();
    const children = [...pages.children];
    const long = p.mode === 1,
      rtl = book.comic && p.rtl;
    view.classList.toggle('zoom', book.comic && zoom > 100);
    pages.style.flexDirection = rtl ? 'row-reverse' : 'row';
    $('.comicjump').hidden = !book.comic;
    pages.style.setProperty('--zoom', zoom + '%');
    act('zoomin').disabled = zoom >= 250;
    act('zoomout').disabled = zoom <= 100;
    scrollSilence = performance.now() + 140;
    children.forEach((el, k) => {
      const pos = at + k,
        pg = layout[pos];
      el.onscroll = null;
      if (!pg) {
        el.innerHTML = '';
        return;
      }
      el.innerHTML = book.comic
        ? long
          ? book.starts.map(comic).join('')
          : comic(pos)
        : `<div class="flow">${long ? book.starts.map((a, i) => fragment(a, book.starts[i + 1] ?? book.len, true)).join('<div class="between"></div>') : fragment(pg.a, pg.z, true)}</div>`;
      el.scrollTop = long
        ? book.comic
          ? el.children[at].offsetTop
          : book.starts.includes(mem.loc) && book.chap[chapter(mem.loc)][1]
            ? el.querySelector(`[data-start="${mem.loc}"]`)?.previousElementSibling?.offsetTop || 0
            : posword(el, mem.loc) - 6
        : 0;
      el.classList.toggle('overrun', !long && !book.comic && el.scrollHeight > el.clientHeight + 1);
      el.scrollLeft = rtl && zoom>100 ? el.scrollWidth-el.clientWidth : 0;
      if (long)
        el.onscroll = () => {
          if (scrollSilence > performance.now() || running) return;
          cancelAnimationFrame(raf2);
          const v = epoch;
          raf2 = requestAnimationFrame(() => {
            if (v !== epoch || !el.isConnected || !el.clientHeight) return;
            if (book.comic)
              mem.loc = Math.max(
                0,
                [...el.children].findLastIndex((c) => c.offsetTop < el.scrollTop + el.clientHeight * 0.38),
              );
            else {
              const threshold = el.getBoundingClientRect().top + 9;
              const nodes = el.querySelectorAll('p[data-start]');
              let low = 0,
                high = nodes.length;
              while (low < high) {
                const mid = (low + high) >> 1;
                if (nodes[mid].getBoundingClientRect().bottom < threshold) low = mid + 1;
                else high = mid;
              }
              const part = nodes[low];
              if (!part) return;
              let l = +part.dataset.start,
                h = +part.dataset.end - 1;
              while (l < h) {
                const mid = Math.ceil((l + h) / 2);
                if (posword(el, mid) <= el.scrollTop + 9) l = mid;
                else h = mid - 1;
              }
              mem.loc = l;
            }
            if (el.scrollTop + el.clientHeight >= el.scrollHeight - 2) mem.loc = layout.at(-1).a;
            at = pageIndex(mem.loc);
            toolbar();
            persist();
          });
        };
    });
    if (book.comic && !long) {
      const next=view.querySelector('.pageFold .nextPage');
      if (next) for (const block of pages.querySelectorAll('.comicpage')) {
        const ready=next.querySelector('.comicpage[data-page="'+block.dataset.page+'"]');
        if (ready && ready.querySelector('small').hidden) block.replaceWith(ready);
      }
    }
    panels?.mount(zoom>100 && !long && !two,at,rtl);
    drawVisible();
    toolbar();
  }
  // Only draw nearby sheets. Discard offscreen bitmaps and keep at most
  // two decoders busy even if the user scrolls through a large album.
  let observer,
    busy = 0;
  const pending = new Set();
  function comic(i) {
    return `<div class="comicpage ${zoom > 100 ? 'big' : ''}" data-page="${i}"><small role="status">${tr('Chargement…')}</small><canvas role="img" aria-label="${esc(cname(i))}"></canvas></div>`;
  }
  function drawNext() {
    if (busy >= 2 || !pending.size || signal.aborted) return;
    const block = pending.values().next().value;
    pending.delete(block);
    const canvas = block.querySelector('canvas'),
      status = block.querySelector('small');
    busy++;
    block.dataset.busy = '1';
    book
      .draw(canvas, Number(block.dataset.page))
      .then(() => {
        status.hidden = true;
        panels?.drawn(block);
      })
      .catch(() => {
        status.hidden = false;
        status.textContent = book.pdfIssue?.() || tr('Impossible d’afficher cette page.');
      })
      .finally(() => {
        busy--;
        delete block.dataset.busy;
        if (!block.isConnected || !block.dataset.visible) canvas.width = 0;
        drawNext();
      });
  }
  function drawVisible() {
    if (!book.comic) return;
    observer?.disconnect();
    pending.clear();
    observer = new IntersectionObserver(
      (entries) => {
        for (const { target: block, isIntersecting } of entries) {
          if (!block.isConnected) continue;
          const c = block.querySelector('canvas');
          if (isIntersecting) {
            block.dataset.visible = '1';
            if (!block.dataset.busy && !(c.width && block.querySelector('small').hidden)) {
              pending.add(block);
              drawNext();
            }
          } else {
            delete block.dataset.visible;
            pending.delete(block);
            if (!block.dataset.busy) c.width = 0;
          }
        }
      },
      { root: view, rootMargin: '250px 0px' },
    );
    for (const block of pages.querySelectorAll('.comicpage')) observer.observe(block);
  }

  function fill(el) {
    el.style.setProperty(
      '--pc',
      (100 * (el.valueAsNumber - Number(el.min))) / Math.max(1, Number(el.max) - Number(el.min)) + '%',
    );
  }
  function toolbar() {
    const now = layout[at],
      end = layout[Math.min(at + advance() - 1, layout.length - 1)];
    if (!now || !end) return;
    const n = layout.length,
      pr = prog(),
      left = (book.starts[chapter(mem.loc) + 1] ?? book.len) - mem.loc,
      remain = book.len - mem.loc;
    const marked = mem.marks.some((v) => v >= now.a && v < end.z);
    const markTitle = marked ? tr('Retirer le signet') : tr('Ajouter un signet');
    act('bookmark').setAttribute('aria-pressed', String(marked));
    act('bookmark').setAttribute('aria-label', markTitle);
    act('bookmark').setAttribute('data-tooltip', markTitle);
    $('.pnum').textContent =
      (book.comic && !book.pdf ? tr('Planche') + ' ' : tr('Page') + ' ') +
      (at + 1) +
      (two && at + 1 < n ? '–' + (at + 2) : '') +
      ' / ' +
      n;
    $('.percent').textContent = pr + ' %';
    act('time').textContent = book.comic
      ? cname(mem.loc)
      : chapterTime
        ? time(left) + ' · ' + tr('chapitre')
        : time(remain) + ' · ' + tr('livre');
    act('time').setAttribute(
      'aria-label',
      book.comic
        ? tr('Sommaire')
        : (chapterTime ? tr('Fin du chapitre dans') + ' ' : tr('Fin du livre dans') + ' ') +
            time(chapterTime ? left : remain) +
            '. ' +
            tr('Changer l’estimation'),
    );
    const rtl = book.comic && p.rtl;
    for (const a of ['next', 'prev']) {
      const next = (a === 'next') !== rtl;
      act(a).disabled = next ? at + advance() >= n : at === 0;
      act(a).setAttribute('aria-label', next ? tr('Page suivante') : tr('Page précédente'));
    }
    seek.min=book.comic ? 1 : 0;
    seek.max=book.comic ? n : book.len;
    seek.value=book.comic ? at+1 : pr===100 ? book.len : mem.loc;
    fill(seek);
    seek.setAttribute('aria-valuetext', tr('Page') + ' ' + (at + 1) + ' ' + tr('sur') + ' ' + n);
    seek.dir = rtl ? 'rtl' : 'ltr';
    seek.setAttribute('aria-valuetext',seek.getAttribute('aria-valuetext')+' · '+pr+' %');
    seek.disabled = n === 1;
    if (n === 1) seek.style.setProperty('--pc', pr+'%');
    seeker.refresh();
    if (panel === 'contents' && !sheet.contains(el.getRootNode().activeElement)) contentPanel();
  }
  function jump(index, close = true, keep = false) {
    if (!keep) hit = null;
    mem.loc = Math.max(0, Math.min(book.len - 1, index));
    if (close && panel && phone()) {
      panel = '';
      stage();
    }
    position(mem.loc);
    paint();
    persist();
  }
  function neighbour(delta) {
    if (book.comic && p.rtl) delta = -delta;
    if (delta < 0 && p.mode !== 1 && !book.comic && mem.loc > 0) {
      const previous = locate(groups, mem.loc);
      if (previous > 0) {
        measure(groups[previous - 1]);
        position(mem.loc);
      }
    }
    return Math.max(delta < 0 && at > 0 ? 0 : -2, at + advance() * delta);
  }
  function step(delta) {
    const n=neighbour(delta);
    if (n < 0 || n >= layout.length) {
      tell(n < 0 ? tr('Début du livre') : tr('Fin du livre'));
      return;
    }
    jump(layout[n].a);
  }
  const toggle = (key, name) =>
    `<label class="toggle">${name}<input type="checkbox" data-key="${key}" ${p[key] ? 'checked' : ''}></label>`;
  const dial = (key, title, ico, a, b, step) =>
    `<div class="dial"><span class="fieldname">${icon(ico)}${title}</span>${key === 'bright' ? '<label class="auto"><input type="checkbox" data-key="auto" aria-label="' + tr('Luminosité automatique') + '" ' + (p.auto ? 'checked' : '') + '> Auto</label>' : '<output data-v="' + key + '"></output>'}<input type="range" min="${a}" max="${b}" step="${step}" value="${p[key]}" data-key="${key}" aria-label="${title}"></div>`;
  const seg = (key, k1, k2, i1 = '', i2 = '') =>
    `<div class="seg">${btn(key + '-no', (i1 ? icon(i1) : '') + k1, '', press(!p[key]))}${btn(key + '-yes', (i2 ? icon(i2) : '') + k2, '', press(p[key]))}</div>`;
  const linkBooks = () =>
    `<div class="shelfLink">${btn('shelf', icon('shelf') + tr('Fermer le livre') + icon('right'))}</div>`;
  const more = (a, i, n) => btn(a, '<span class="left">' + icon(i) + n + '</span>' + icon('right'));
  const sub = (label) => btn('styles', icon('left') + label, 'sub');
  function modePanel() {
    return `<div class="label desk">${tr('Mode de lecture')}</div><div class="modes" role="group" aria-label="${tr('Mode de lecture')}">${[tr('Pages'), tr('Défilement'), tr('Double')].map((name, i) => btn('mode-' + i, icon(['pages', 'scroll', 'book'][i]) + name, '', press(p.mode === i))).join('')}</div>${p.mode === 2 && !two ? `<div class="breakhint">${tr('Deux pages côte à côte sur un écran large. Une page en portrait.')}</div>` : ''}`;
  }
  function stylePanel() {
    let fields = `<div class="label desk">${tr('Ambiance')}</div>
  <div class="themes">${papers.map(([bg, fg], i) => btn('theme-' + i, `<span class="chip" style="--sample:${bg};--ink-sample:${fg}">Aa<span class="checked">${icon('check')}</span></span>${shadeNames[i]}`, '', press(p.theme === i))).join('')}</div>`;
    if (book.comic)
      fields = `<div class="label">${tr('Sens de lecture')}</div>${seg('rtl', 'BD  →', 'Manga  ←')}<div class="fine">${p.rtl ? tr('De droite à gauche') : tr('De gauche à droite')}</div><div class="block">${fields}</div><div class="dials" style="display:flex;flex-direction:column;align-items:stretch">${dial('bright', tr('Luminosité'), 'sun', 32, 100, 1)}</div>`;
    else
      fields += `<label class="fontrow"><span class="label">${tr('Police')}</span><select data-key="font">${faces.map(([name], i) => `<option value="${i}" style="font-family:${esc(faces[i][1])}" ${i === p.font ? 'selected' : ''}>${name}</option>`).join('')}</select></label>
  <div class="dials">${dial('size', tr('Taille'), 'type', 14, 30, 1)}${dial('pad', tr('Marges'), 'margin', 3, 15, 1)}${dial('leading', tr('Interligne'), 'line', 125, 210, 5)}${dial('bright', tr('Luminosité'), 'sun', 32, 100, 1)}</div>`;
    sheet.innerHTML =
      fields +
      modePanel() +
      `<div class="more">${more('extra', 'tune', tr('Plus de réglages'))}${more('profiles', 'bookmark', tr('Mon profil de lecture'))}</div>`;
    comfort.menu(sheet);
    syncFields();
  }
  function syncFields() {
    for (const field of sheet.querySelectorAll('[data-key]')) {
      const k = field.dataset.key;
      if (field.type === 'checkbox') field.checked = p[k];
      if (k === 'font') field.style.fontFamily = faces[p.font][1];
      if (field.type !== 'range') continue;
      field.value = p[k];
      fill(field);
      const text =
        k === 'bright' && p.auto
          ? 'Auto'
          : k === 'size'
            ? p[k] + ' px'
            : k === 'leading'
              ? (p[k] / 100).toFixed(2).replace('.', ',')
              : p[k] + ' %';
      field.setAttribute('aria-valuetext', text);
      const label = sheet.querySelector('[data-v="' + k + '"]');
      if (label) label.textContent = text;
    }
    $$('.themes button').forEach((e, i) => e.setAttribute('aria-pressed', String(p.theme === i)));
  }
  function extraPanel() {
    sheet.innerHTML =
      sub(tr('Réglages avancés')) +
      (book.comic
        ? ''
        : `<div class="label">${tr('Alignement')}</div>${seg('justify', tr('À gauche'), tr('Justifié'), 'lines', 'align')}${toggle('heavy', tr('Texte en gras'))}${toggle('hyphens', tr('Césure des mots'))}`) +
      toggle('edges', tr('Toucher les bords pour tourner')) +
      toggle('foot', tr('Afficher la progression')) +
      toggle('colors', tr('Colorer les chapitres')) +
      `<div class="block"><span class="label">${tr('Orientation automatique')}</span><div class="breakhint">${tr('La page s’adapte à la largeur de l’écran.')}</div><div class="fine">${tr('En mode pages, balayez l’écran ou utilisez les flèches du clavier. Au centre, un appui affiche ou masque les commandes.')}</div></div>${btn('focus', icon('maximize') + tr('Lecture immersive'), 'outlined', 'style="margin-top:10px"')}${linkBooks()}`;
  }
  function profiles() {
    const o = state.profile;
    sheet.innerHTML =
      sub(tr('Mon profil de lecture')) +
      `<div class="fine">${tr('Mémorisez ces réglages pour les retrouver après vos essais.')}</div><div class="block"><div class="label">${tr('Réglages actuels')}</div><div class="breakhint">${shadeNames[p.theme]} · ${faces[p.font][0]} · ${p.size} px · ${[tr('Pages'), tr('Défilement'), tr('Double page')][p.mode]}</div>${btn('saveprofile', icon('bookmark') + (o ? tr('Remplacer mon profil') : tr('Enregistrer ce profil')), 'mainbtn')}</div>` +
      (o
        ? `<div class="block"><div class="label">${tr('Profil enregistré')}</div><div class="breakhint">${shadeNames[o.theme]} · ${faces[o.font][0]} · ${o.size} px · ${[tr('Pages'), tr('Défilement'), tr('Double page')][o.mode]}</div>${btn('applyprofile', icon('check') + tr('Appliquer'), 'outlined')}</div>`
        : '') +
      `<div class="block">${btn('defaults', icon('refresh') + tr('Réglages d’origine'), 'outlined')}</div>`;
  }
  function contentPanel() {
    const q = mem.quotes.slice().sort((a, b) => a.a - b.a);
    let list = '';
    if (tab === 'chapters')
      list = book.chap
        .map(([s], i) =>
          btn(
            'jump-' + book.starts[i],
            `<span class="idx">${String(i + 1).padStart(2, '0')}</span>${p.colors ? '<span class="chapcolor" style="--c:' + cols[i % cols.length] + '"></span>' : ''}<span>${esc(s)}</span><span class="pg">${book.comic ? '' : 'p. ' + (pageIndex(book.starts[i]) + 1)}</span>`,
            'choice',
            'aria-current="' + String(chapter(mem.loc) === i) + '"',
          ),
        )
        .join('');
    if (tab === 'marks')
      list =
        mem.marks
          .slice()
          .sort((a, b) => a - b)
          .map(
            (n) =>
              `<div class="entry">${btn('jump-' + n, `<span>${esc(cname(n))}<em>${book.comic && !book.pdf ? tr('Planche') + ' ' : tr('Page') + ' '}${pageIndex(n) + 1}</em></span>`, 'choice')}${ib('unmark-' + n, tr('Supprimer le signet'), 'trash')}</div>`,
          )
          .join('') ||
        `<div class="empty">${tr('Utilisez le signet en haut de la page pour retrouver un passage ici.')}</div>`;
    if (tab === 'quotes')
      list =
        q
          .map(
            (v) =>
              `<div class="entry">${btn('jump-' + v.a, `<span class="chapcolor" style="--c:${inks[v.h]}"></span><span>« ${excerpt(v.a, v.z)} »<em>p. ${pageIndex(v.a) + 1} ${v.note ? ' · ' + esc(v.note) : ''}</em></span>`, 'choice')}${ib('edit-' + v.a, tr('Modifier la citation'), 'pencil')}</div>`,
          )
          .join('') ||
        `<div class="empty">${tr('Sélectionnez des mots dans le livre, puis choisissez une couleur ou ajoutez une note.')}</div>`;
    sheet.innerHTML = `<div class="row"><div class="stack"><h3>${esc(book.title)}</h3><span class="fine" style="margin-top:5px">${esc(book.author)}</span></div></div>
  <div class="tinyline"><i style="width:${prog()}%"></i></div><div class="row spread fine"><span>${prog()} %</span><span>${book.comic ? layout.length + (book.pdf ? ' ' + tr('Pages') : ' ' + tr('Planches')) : time(book.len - mem.loc) + ' ' + tr('restantes')}</span></div>
  <div class="seg" style="margin-top:17px">${btn('chapters', book.comic ? (book.pdf ? tr('Pages') : tr('Planches')) : tr('Chapitres'), '', press(tab === 'chapters'))}${book.comic ? '' : btn('quotes', tr('Citations'), '', press(tab === 'quotes'))}${btn('marks', tr('Signets'), '', press(tab === 'marks'))}</div><div>${list}</div>${linkBooks()}`;
  }
  function searchPanel() {
    sheet.innerHTML = `<div class="panelheading">${tr('Rechercher dans ce livre')}</div><form class="jump-form"><input type="search" maxlength="96" autocomplete="off" aria-label="${tr('Mot ou numéro de page')}" placeholder="${tr('Mot ou numéro de page')}" value="${esc(query)}"><button type="submit" class="outlined" aria-label="${tr('Afficher le résultat')}">${icon('go')}</button></form><div class="matches" aria-live="polite"></div>`;
    const f = $('.jump-form');
    f.addEventListener('submit', (e) => {
      e.preventDefault();
      $('.matches button')?.click();
    });
    f.querySelector('input').oninput = (e) => {
      query = e.target.value;
      find();
    };
    find();
  }
  function find() {
    const needle = norm(query).trim().replace(/\s+/g, ' '),
      zone = $('.matches');
    if (book.comic && !/^\d+$/.test(needle)) {
      zone.textContent = tr('Saisissez un numéro de page.');
      return;
    }
    if (!needle) {
      zone.innerHTML = `<div class="empty">${tr('Un mot du texte ou une page entre 1 et {n}.').replace('{n}', layout.length)}</div>`;
      return;
    }
    if (/^\d+$/.test(needle)) {
      const n = +needle - 1;
      zone.innerHTML = layout[n]
        ? btn('jump-' + layout[n].a, icon('go') + ' ' + tr('Aller à la page') + ' ' + (n + 1), 'choice')
        : '<div class="empty">' +
          tr('Ce livre compte {n} pages avec ces réglages.').replace('{n}', layout.length) +
          '</div>';
      return;
    }
    const arr = [];
    if (book.comic)
      book.chap.forEach((v, i) => {
        if (arr.length < 41 && norm(v.join(' ')).includes(needle)) arr.push({ a: i, z: i + 1, s: v[0] });
      });
    else {
      const n = needle.split(' ').length;
      const first = needle.split(' ')[0];
      book.folded ??= book.words.map(norm);
      for (let i = 0; i < book.words.length && arr.length < 41; i++) {
        if (!book.folded[i].includes(first)) continue;
        const j = i + n;
        if (book.folded.slice(i, j).join(' ').includes(needle))
          arr.push({
            a: i,
            z: j,
            s: (i > 3 ? '… ' : '') + book.words.slice(Math.max(0, i - 3), j + 4).join(' ') + '…',
          });
      }
      for (const [i, [name]] of book.chap.entries())
        if (arr.length < 41 && norm(name).includes(needle))
          arr.unshift({ a: book.starts[i], z: book.starts[i], s: name });
    }
    zone.innerHTML =
      `<div class="breakhint">${arr.length > 40 ? '40+' : arr.length} ${arr.length === 1 ? tr('résultat') : tr('résultats')}${arr.length > 40 ? ' · ' + tr('40 premiers affichés') : ''}</div>` +
      arr
        .slice(0, 40)
        .map(
          ({ a, z, s }) =>
            `<div class="entry">${btn('hit-' + a + '-' + z, '<span>' + esc(s) + '<em>' + tr('Page') + ' ' + (pageIndex(a) + 1) + '</em></span>', 'choice')}</div>`,
        )
        .join('');
  }
  function notePanel() {
    if (!editing) {
      tab = 'quotes';
      panel = 'contents';
      contentPanel();
      return;
    }
    sheet.innerHTML = `<div class="panelheading">${tr('Ma citation')}</div><div class="noteExcerpt">« ${excerpt(editing.a, editing.z)} »</div><div class="quote-edit"><div class="swatches">${inks.map((c, i) => btn('ink-' + i, i === editing.h ? icon('check') : '', '', `style="background:${c}" aria-label="${inknames[i]}" ${press(i === editing.h)}`)).join('')}</div>
  <label class="label">${tr('Note personnelle')}<textarea maxlength="140" placeholder="${tr('Ajouter une note…')}" style="margin-top:6px" class="noteText">${esc(editing.note)}</textarea></label>
  <div class="row">${btn('savequote', icon('check') + tr('Enregistrer'), 'mainbtn')}${btn('cancelquote', tr('Annuler'), 'outlined')}</div></div>${mem.quotes.some((q) => q.a === editing.a) ? '<div class="block">' + btn('erasequote', icon('trash') + tr('Retirer la citation'), 'outlined') + '</div>' : ''}`;
  }
  function buildPanel() {
    if (!panel) return;
    const render = {
      styles: stylePanel,
      contents: contentPanel,
      extra: extraPanel,
      profiles,
      search: searchPanel,
      note: notePanel,
    };
    render[panel]();
    sheet.scrollTop = 0;
  }
  function open(name) {
    const was = !!panel,
      focus = shell.classList.contains('focus');
    panel = name;
    shell.classList.remove('focus');
    stage();
    if (was !== !!name || focus) reflow();
    buildPanel();
    if (name === 'search') $('.jump-form input').focus({ preventScroll: true });
  }
  function choose(k, v) {
    p[k] = v;
    if (k === 'bright') {
      p.auto = false;
    }
    if (k === 'auto' && v) p.bright = 100;
    recolor();
    syncFields();
    if (['pad', 'size', 'leading'].includes(k)) queueFlow();
    else if (['font', 'heavy', 'justify', 'hyphens', 'foot'].includes(k)) reflow();
    else if (k === 'colors') toolbar();
    persist();
  }
  function saveQuote(item) {
    if (mem.quotes.length >= 18 && !mem.quotes.some((q) => q.a === item.a)) {
      tell(tr('Carnet plein. Retirez une citation.'));
      return false;
    }
    mem.quotes = mem.quotes.filter((q) => q.z <= item.a || item.z <= q.a);
    mem.quotes.push({ ...item });
    hit = null;
    persist();
    return true;
  }
  function hideSelect() {
    qmenu.hidden = true;
    selection = null;
    if (el.contains(selectionState()?.anchorNode)) selectionState().removeAllRanges();
  }
  function mark() {
    const v = mem.marks.filter(
      (x) => x >= layout[at].a && x < layout[Math.min(layout.length - 1, at + advance() - 1)].z,
    );
    if (v.length) {
      mem.marks = mem.marks.filter((x) => !v.includes(x));
      tell(tr('Signet retiré'));
    } else if (mem.marks.length === 42) {
      tell(tr('Retirez un signet pour en ajouter un autre.'));
      return;
    } else {
      mem.marks.push(mem.loc);
      tell(tr('Signet ajouté'));
    }
    toolbar();
    persist();
  }
  function reading() {
    const v = selectionState();
    if (
      !v ||
      v.isCollapsed ||
      !v.rangeCount ||
      !el.clientWidth ||
      book?.comic ||
      !pages.contains(v.anchorNode) ||
      !pages.contains(v.focusNode)
    ) {
      qmenu.hidden = true;
      return;
    }
    const rng = v.getRangeAt(0);
    function offset(n, i, isEnd) {
      const par = (n.nodeType === 3 ? n.parentElement : n).closest('p[data-start]');
      if (!par) return null;
      const tmp = document.createRange();
      tmp.selectNodeContents(par);
      tmp.setEnd(n, i);
      let len = tmp.toString().length;
      const from = +par.dataset.start,
        to = +par.dataset.end;
      for (let idx = from; idx < to; idx++) {
        const w = book.words[idx].length;
        if (len <= w) return idx + (isEnd && len > 0 ? 1 : 0);
        len -= w + 1;
      }
      return to;
    }
    const a = offset(rng.startContainer, rng.startOffset, false),
      z = offset(rng.endContainer, rng.endOffset, true);
    if (a == null || z == null || z <= a) {
      qmenu.hidden = true;
      return;
    }
    selection = { a, z, h: 0, note: '' };
    qmenu.hidden = false;
    const rect = rng.getBoundingClientRect(),
      box = read.getBoundingClientRect();
    const useAbove = rect.bottom > box.bottom - 105;
    qmenu.style.bottom = 'auto';
    qmenu.style.top =
      Math.max(4, Math.min(box.height - 62, useAbove ? rect.top - box.top - 64 : rect.bottom - box.top + 10)) +
      'px';
  }
  document.addEventListener('selectionchange', reading, { signal });
  qmenu.addEventListener('pointerdown', (e) => e.preventDefault());
  function immersive() {
    if (panel) {
      panel = '';
      stage();
    }
    shell.classList.toggle('focus');
    comfort.phone();
    reflow();
  }
  function command(action) {
    const [key, arg, val] = action.split('-'),
      n = Number(arg);
    switch (key) {
      case 'shelf':
        onBack();
        break;

      case 'settings':
        open(panel && panel !== 'search' ? '' : 'styles');
        break;
      case 'contents':
      case 'extra':
      case 'profiles':
      case 'styles':
        open(key);
        break;
      case 'search':
        open(panel === 'search' ? '' : 'search');
        break;
      case 'dismissPanel':
        open('');
        break;
      case 'focus':
      case 'wake':
        panel = '';
        stage();
        if (key === 'wake' && !shell.classList.contains('focus')) open('styles');
        else immersive();
        break;
      case 'theme':
        choose('theme', n);
        break;
      case 'mode':
        p.mode = n;
        if (n === 2 || phone()) open('');
        reflow();
        buildPanel();
        persist();
        if (n === 2 && !two) tell(tr('Passez en paysage pour voir les deux pages.'));
        break;
      case 'justify':
      case 'rtl':
        choose(key, arg === 'yes');
        if (key === 'rtl') {
          paint();
          stylePanel();
        } else extraPanel();
        break;
      case 'saveprofile':
        state.profile = { ...p };
        persist();
        profiles();
        tell(tr('Profil enregistré'));
        break;
      case 'applyprofile':
      case 'defaults':
        p = state.prefs = key === 'defaults' ? { ...defaults } : clean(state.profile);
        panel = 'styles';
        display();
        persist();
        break;
      case 'time':
        if (book.comic) {
          open('contents');
        } else {
          chapterTime = !chapterTime;
          toolbar();
        }
        break;
      case 'bookmark':
        mark();
        break;
      case 'prev':
      case 'next':
        step(key === 'prev' ? -1 : 1);
        break;
      case 'jump':
        jump(n);
        break;
      case 'hit':
        hit = { a: n, z: +val };
        jump(n, true, true);
        break;
      case 'chapters':
      case 'marks':
      case 'quotes':
        tab = key;
        contentPanel();
        break;
      case 'unmark':
        mem.marks = mem.marks.filter((v) => v !== n);
        toolbar();
        persist();
        break;
      case 'highlight':
        if (selection && saveQuote({ ...selection, h: n })) {
          hideSelect();
          paint();
          tell(tr('Citation enregistrée'));
        }
        break;
      case 'annotate':
        if (selection) {
          editing = { ...selection };
          hideSelect();
          open('note');
        }
        break;
      case 'edit':
        editing = { ...mem.quotes.find((q) => q.a === n) };
        open('note');
        break;
      case 'ink':
        editing.h = n;
        editing.note = $('.noteText').value;
        notePanel();
        break;
      case 'savequote':
        if (!saveQuote({ ...editing, note: $('.noteText').value.trim() })) break;
        editing = null;
        tab = 'quotes';
        open('contents');
        paint();
        break;
      case 'erasequote':
        mem.quotes = mem.quotes.filter((q) => q.a !== editing.a);
        persist();
        paint();
        editing = null;
        tab = 'quotes';
        open('contents');
        break;
      case 'cancelquote':
        editing = null;
        tab = 'quotes';
        open('contents');
        break;
      case 'dismiss':
        hideSelect();
        break;
      case 'zoomin':
      case 'zoomout':
        setZoom(Math.min(250, Math.max(100, zoom + (key === 'zoomin' ? 25 : -25))));
        break;
    }
  }
  el.addEventListener('click', (e) => {
    const b = e.target.closest('button[data-act]');
    if (b && !b.disabled) {
      command(b.dataset.act);
      return;
    }
    if (!view.contains(e.target) || (!book.comic && !selectionState()?.isCollapsed)) return;
    const h = e.target.closest('mark[data-hl]');
    if (h) {
      command('edit-' + h.dataset.hl);
      return;
    }
    if (phone() && panel) {
      immersive();
      return;
    }
    const rect = view.getBoundingClientRect(),
      x = (e.clientX - rect.left) / rect.width;
    const edge = p.edges && p.mode !== 1 && (x < 0.23 || x > 0.77);
    const dir = (x < 0.23 ? -1 : 1) * (comfort.reverse() ? -1 : 1);
    if (!book.comic || two || p.mode === 1) {
      if (edge && zoom === 100) turning.tap(dir, e.clientY);
      else immersive();
      return;
    }
    // A second tap should zoom the current illustration, even at its edges.
    // Let the fold start immediately but only commit a single tap after the delay.
    if (tapTimer) {
      cancelTap();
      setZoom(zoom > 100 ? 100 : 200);
      return;
    }
    const delay = 245;
    const commit = !edge ? immersive : zoom > 100 ? () => step(dir) : turning.tap(dir, e.clientY, delay);
    tapTimer = setTimeout(() => {
      tapTimer = 0;
      commit?.();
    }, delay);
  });
  el.addEventListener('input', (e) => {
    const f = e.target,
      k = f.dataset.key;
    if (k) choose(k, f.type === 'checkbox' ? f.checked : Number(f.value));
  });
  let tapTimer = 0;
  function cancelTap() {
    clearTimeout(tapTimer);
    tapTimer = 0;
  }
  function setZoom(value) {
    zoom = value;
    paint();
    tell('Zoom · ' + zoom + ' %');
  }
  signal.addEventListener('abort', cancelTap, { once: true });
  window.addEventListener('blur', cancelTap, { signal });
  window.addEventListener('lectivane-pause', cancelTap, { signal });
  const panels=book.comic ? attachPanels({
    view,pages,signal,neighbour,step,zoom:()=>zoom,
    enabled:()=>!!p && !running && (!panel || !phone()) && p.mode!==1 && !two,
    setZoom, cancelTap,
    preview(n) {
      if (n<0 || n>=layout.length) return null;
      const leaf=pages.firstElementChild;
      leaf.insertAdjacentHTML('beforeend',comic(n));
      const block=leaf.lastElementChild;
      block.dataset.visible='1';
      pending.add(block);
      drawNext();
      return block;
    },
    discard(block) {
      observer?.unobserve(block);
      pending.delete(block);
      delete block.dataset.visible;
      block.remove();
      if (!block.dataset.busy) block.querySelector('canvas').width=0;
    },
  }) : null;
  const turning=attachTurn({
    view,signal,turn:step,enabled:comfort.pageCurl,started:cancelTap,
    ready:()=>!!p && !running && (!panel || !phone()) && qmenu.hidden && zoom===100 &&
      p.mode!==1 && !!selectionState()?.isCollapsed,
    preview(delta,container) {
      let n=neighbour(delta);
      if (n<0 || n>=layout.length) return null;
      if (!book.comic) {
        const group=locate(groups,layout[n].a);
        measure(groups[group]);
        if (two && groups[group+1]) measure(groups[group+1]);
        position(mem.loc);
        n=neighbour(delta);
      }
      const copy=pages.cloneNode(false);
      for (let k=0;k<advance();k++) {
        const part=layout[n+k], leaf=document.createElement('div');
        leaf.className='leaf';
        if (part) leaf.innerHTML=book.comic ? comic(n+k) :
          '<div class="flow">'+fragment(part.a,part.z,true)+'</div>';
        copy.append(leaf);
      }
      container.append(copy);
      const blocks=copy.querySelectorAll('.comicpage');
      for (const block of blocks) observer?.observe(block);
      return ()=>{
        for (const block of blocks) {
          if (!copy.contains(block)) continue;
          observer?.unobserve(block);
          pending.delete(block);
          delete block.dataset.visible;
          if (!block.dataset.busy) block.querySelector('canvas').width=0;
        }
      };
    },
  });
  window.addEventListener(
    'keydown',
    (e) => {
      e.stopPropagation();
      if (!el.clientWidth || e.altKey || e.ctrlKey || e.metaKey || !p) return;
      if (e.key === 'Escape') {
        e.preventDefault();
        if (seeker.cancelPreview()) return;
        if (!qmenu.hidden) hideSelect();
        else if (panel) open('');
        else if (shell.classList.contains('focus')) {
          immersive();
        } else onBack();
        return;
      }
      if (e.composedPath()[0]===seek && !book.comic && ['ArrowLeft','ArrowUp','ArrowDown','ArrowRight'].includes(e.key)) {
        e.preventDefault();
        step(e.key==='ArrowRight' || e.key==='ArrowUp' ? 1 : -1);
        return;
      }
      if (e.composedPath()[0].matches?.('input,textarea,select,[contenteditable=true]')) return;
      switch (e.key) {
        case 'ArrowLeft':
        case 'PageUp':
          step(-1);
          break;
        case 'ArrowRight':
        case 'PageDown':
          step(1);
          break;
        case 'Home':
          jump(0);
          break;
        case 'End':
          jump(layout.at(-1).a);
          break;
        case '/':
          open('search');
          break;
        case 'b':
        case 'B':
          mark();
          break;
        case 'a':
        case 'A':
          command('settings');
          break;
        case 'f':
        case 'F':
          command('focus');
          break;
        default:
          return;
      }
      e.preventDefault();
    },
    { signal, capture: true },
  );
  const seeker=attachSeek({
    slider:seek,signal,position:()=>mem.loc,jump,
    locate:value=>book.comic ? layout[value-1].a : Math.min(value,book.len-1),
    describe(loc) {
      const index=pageIndex(loc), last=index+advance()>=layout.length;
      const progress=!book.comic && !loc ? 0 : last ? 100 :
        Math.max(loc ? 1 : 0,Math.min(99,Math.round(100*loc/book.len)));
      const from=p.mode===1?loc:layout[index].a;
      const sample=book.comic?'':book.words.slice(from,Math.min(from+16,layout[index].z)).map(word=>word.slice(0,50)).join(' ');
      return {name:book.comic && !book.pdf ? tr('Planche') : tr('Page'),page:index+1,total:layout.length,
        progress,title:book.comic?'':String(cname(loc)||'').slice(0,120),sample};
    },
  });
  const watch = new ResizeObserver(() => {
    const w = el.clientWidth,
      h = el.clientHeight;
    const wasHidden = lastWidth <= 0;
    if (lastWidth === w && lastHeight === h) {
      if (book.comic || !shell.classList.contains('focus')) return;
      const leaf = pages.querySelector('.leaf')?.getBoundingClientRect();
      if (!leaf || !leaf.width || !leaf.height || (leaf.height === pageHeight &&
          Math.abs(leaf.width - parseFloat(metric.style.width)) < 0.1)) return;
    }
    lastWidth = w;
    lastHeight = h;
    if (!w) return;
    if (wasHidden) {
      display(true);
      return;
    }

    if (panel === 'note' && editing && $('.noteText')) editing.note = $('.noteText').value;
    reflow();
    if (panel !== 'search' && panel !== 'note') buildPanel();
  });
  if (el.clientWidth) {
    lastWidth = el.clientWidth;
    lastHeight = el.clientHeight;
    display(true);
  }
  watch.observe(el);
  if (!book.comic) watch.observe(pages);
  persist();
  signal.addEventListener(
    'abort',
    () => {
      cancelAnimationFrame(raf);
      cancelAnimationFrame(raf2);
      clearTimeout(noticeTimer);
      cancel(idle);
      watch.disconnect();
      observer?.disconnect();
      pending.clear();
    },
    { once: true },
  );
  return tell;
}
